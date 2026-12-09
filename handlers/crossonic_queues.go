package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/juho05/crossonic-server"
	"github.com/juho05/crossonic-server/handlers/responses"
	"github.com/juho05/crossonic-server/repos"
)

func (h *Handler) handleGetQueues(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)
	queues, err := h.DB.Queue().FindAll(r.Context(), q.User())
	if err != nil {
		respondErr(w, q.Format(), fmt.Errorf("get queues: %w", err))
		return
	}
	result := make([]*responses.QueueResponse, 0, len(queues))
	for _, queue := range queues {
		result = append(result, newQueueResponse(queue, nil))
	}
	res := responses.New()
	res.Queues = &responses.Queues{Queue: result}
	res.EncodeOrLog(w, q.Format())
}

func (h *Handler) handleGetQueue(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)
	id, ok := q.StrReq("id")
	if !ok {
		return
	}
	queue, err := h.DB.Queue().FindByID(r.Context(), q.User(), id)
	if err != nil {
		respondErr(w, q.Format(), fmt.Errorf("get queue: %w", err))
		return
	}
	songs, ok := h.queueSongs(r.Context(), q, queue.SongIDs)
	if !ok {
		return
	}
	res := responses.New()
	res.Queue = newQueueResponse(queue, songs)
	res.EncodeOrLog(w, q.Format())
}

func (h *Handler) handleSaveQueue(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)
	id, ok := q.StrReq("id")
	if !ok {
		return
	}
	name, ok := q.StrReq("name")
	if !ok {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 {
		respondGenericErr(w, q.Format(), "invalid queue name")
		return
	}
	songIDs, ok := q.IDsType("songId", []crossonic.IDType{crossonic.IDTypeSong})
	if !ok {
		return
	}
	currentIndexValue, ok := q.Int("currentIndex")
	if !ok {
		return
	}
	if currentIndexValue == nil {
		respondGenericErr(w, q.Format(), "missing currentIndex parameter")
		return
	}
	currentIndex := *currentIndexValue
	if currentIndex < -1 || currentIndex >= len(songIDs) {
		respondGenericErr(w, q.Format(), "currentIndex is outside the queue")
		return
	}
	if len(songIDs) == 0 && currentIndex != -1 {
		respondGenericErr(w, q.Format(), "empty queue must have currentIndex -1")
		return
	}
	loop, ok := q.BoolDef("loop", false)
	if !ok {
		return
	}

	// Validate the full snapshot before the transaction replaces the stored queue.
	songs, ok := h.queueSongs(r.Context(), q, songIDs)
	if !ok {
		return
	}
	queue, err := h.DB.Queue().Save(r.Context(), q.User(), repos.Queue{
		ID:           id,
		Name:         name,
		SongIDs:      songIDs,
		CurrentIndex: currentIndex,
		Loop:         loop,
	})
	if err != nil {
		respondErr(w, q.Format(), fmt.Errorf("save queue: %w", err))
		return
	}
	res := responses.New()
	res.Queue = newQueueResponse(queue, songs)
	res.EncodeOrLog(w, q.Format())
}

func (h *Handler) handleDeleteQueue(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)
	id, ok := q.StrReq("id")
	if !ok {
		return
	}
	if id == "crossonic_default" {
		respondGenericErr(w, q.Format(), "cannot delete the default queue")
		return
	}
	if err := h.DB.Queue().Delete(r.Context(), q.User(), id); err != nil {
		respondErr(w, q.Format(), fmt.Errorf("delete queue: %w", err))
		return
	}
	responses.New().EncodeOrLog(w, q.Format())
}

func newQueueResponse(queue *repos.Queue, songs []*responses.Song) *responses.QueueResponse {
	result := &responses.QueueResponse{
		ID:           queue.ID,
		Name:         queue.Name,
		TrackCount:   queue.TrackCount,
		CurrentIndex: queue.CurrentIndex,
		Loop:         queue.Loop,
		Revision:     queue.Revision,
		Updated:      queue.Updated,
	}
	if songs != nil {
		result.Song = songs
	}
	return result
}

// queueSongs returns metadata in queue order and preserves duplicate entries.
func (h *Handler) queueSongs(ctx context.Context, q UrlQuery, songIDs []string) ([]*responses.Song, bool) {
	if len(songIDs) == 0 {
		return []*responses.Song{}, true
	}

	folderIDs, ok := q.MusicFolderIDs(ctx, h.DB)
	if !ok {
		return nil, false
	}
	allowedFolders := make(map[int]struct{}, len(folderIDs))
	for _, id := range folderIDs {
		allowedFolders[id] = struct{}{}
	}

	uniqueIDs := make([]string, 0, len(songIDs))
	seen := make(map[string]struct{}, len(songIDs))
	for _, id := range songIDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	completeSongs, err := h.DB.Song().FindByIDs(ctx, uniqueIDs, repos.IncludeSongInfoFull(q.User()))
	if err != nil {
		respondErr(q.responseWriter, q.Format(), fmt.Errorf("load queue tracks: %w", err))
		return nil, false
	}
	songByID := make(map[string]*repos.CompleteSong, len(completeSongs))
	for _, song := range completeSongs {
		if song.MusicFolderID == nil {
			respondNotFoundErr(q.responseWriter, q.Format(), "queue track not found")
			return nil, false
		}
		if _, allowed := allowedFolders[*song.MusicFolderID]; !allowed {
			respondNotFoundErr(q.responseWriter, q.Format(), "queue track not found")
			return nil, false
		}
		songByID[song.ID] = song
	}

	result := make([]*responses.Song, 0, len(songIDs))
	for _, id := range songIDs {
		song, exists := songByID[id]
		if !exists {
			respondNotFoundErr(q.responseWriter, q.Format(), "queue track not found")
			return nil, false
		}
		result = append(result, responses.NewSong(song, h.Config))
	}
	return result, true
}
