package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/juho05/crossonic-server"
	"github.com/juho05/crossonic-server/handlers/responses"
	"github.com/juho05/crossonic-server/listenbrainz"
	"github.com/juho05/crossonic-server/repos"
	"github.com/juho05/log"
)

// reportedPlayback is the short-lived state published by OpenSubsonic's
// playbackReport extension. It is intentionally kept separate from permanent
// scrobble history.
type reportedPlayback struct {
	user           string
	client         string
	song           *repos.CompleteSong
	state          string
	position       time.Duration
	playbackRate   float64
	updatedAt      time.Time
	startedAt      time.Time
	listenDuration time.Duration
	ignoreScrobble bool
}

func (p *reportedPlayback) advance(now time.Time) {
	if p.state == "playing" && now.After(p.updatedAt) {
		elapsed := now.Sub(p.updatedAt)
		played := time.Duration(float64(elapsed) * p.playbackRate)
		p.position += played
		p.listenDuration += played
	}
	p.updatedAt = now
}

func (p *reportedPlayback) expired(now time.Time) bool {
	if p.state == "playing" {
		remaining := p.song.Duration.ToStd() - p.position
		if remaining < 0 {
			remaining = 0
		}
		rate := p.playbackRate
		if rate <= 0 {
			rate = 1
		}
		untilEnd := time.Duration(float64(remaining) / rate)
		return now.After(p.updatedAt.Add(untilEnd).Add(30 * time.Minute))
	}
	return now.After(p.updatedAt.Add(30 * time.Minute))
}

func (p *reportedPlayback) positionAt(now time.Time) time.Duration {
	position := p.position
	if p.state == "playing" && now.After(p.updatedAt) {
		position += time.Duration(float64(now.Sub(p.updatedAt)) * p.playbackRate)
	}
	duration := p.song.Duration.ToStd()
	if duration > 0 && position > duration {
		position = duration
	}
	if position < 0 {
		position = 0
	}
	return position
}

func (h *Handler) playbackReportLock(user string) *sync.Mutex {
	lock, _ := h.playbackReportLocks.LoadOrStore(user, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

func (h *Handler) activePlaybackReports(now time.Time) []reportedPlayback {
	h.playbackReportsMu.Lock()
	defer h.playbackReportsMu.Unlock()

	reports := make([]reportedPlayback, 0, len(h.playbackReports))
	for user, report := range h.playbackReports {
		if report.expired(now) {
			delete(h.playbackReports, user)
			continue
		}
		copy := *report
		copy.position = report.positionAt(now)
		copy.updatedAt = report.updatedAt
		reports = append(reports, copy)
	}
	return reports
}

// https://opensubsonic.netlify.app/docs/endpoints/reportplayback/
func (h *Handler) handleReportPlayback(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)

	mediaType, ok := q.StrReq("mediaType")
	if !ok {
		return
	}
	if mediaType != "song" {
		respondNotFoundErr(w, q.Format(), "media type not found")
		return
	}

	mediaID, ok := q.IDTypeReq("mediaId", []crossonic.IDType{crossonic.IDTypeSong})
	if !ok {
		return
	}

	positionMs, ok := q.Int64("positionMs")
	if !ok || positionMs == nil || *positionMs < 0 {
		if ok {
			q.invalidParameter("positionMs")
		}
		return
	}

	state, ok := q.StrReq("state")
	if !ok {
		return
	}
	switch state {
	case "starting", "playing", "paused", "stopped":
	default:
		q.invalidParameter("state")
		return
	}

	playbackRate := 1.0
	if q.Has("playbackRate") {
		rate, err := strconv.ParseFloat(q.Str("playbackRate"), 64)
		if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 16 {
			q.invalidParameter("playbackRate")
			return
		}
		playbackRate = rate
	}

	ignoreScrobble, ok := q.BoolDef("ignoreScrobble", false)
	if !ok {
		return
	}

	song, err := h.DB.Song().FindByID(r.Context(), mediaID, q.User(), repos.IncludeSongInfoFull(q.User()))
	if err != nil {
		respondNotFoundErr(w, q.Format(), "song not found")
		return
	}

	now := time.Now()
	var completed []*reportedPlayback
	var sendPlayingNow bool
	var clearPlayingNow bool

	// Serialize state transitions per user so a failed DB write can be retried
	// without losing the previous in-memory session. Other users remain
	// independent and are not blocked by this user's persistence work.
	userLock := h.playbackReportLock(q.User())
	userLock.Lock()

	h.playbackReportsMu.Lock()
	var previous *reportedPlayback
	if stored := h.playbackReports[q.User()]; stored != nil {
		copy := *stored
		previous = &copy
	}
	h.playbackReportsMu.Unlock()

	var next *reportedPlayback
	if state == "starting" {
		if previous != nil {
			previous.advance(now)
			if !previous.ignoreScrobble {
				completed = append(completed, previous)
			}
		}

		next = &reportedPlayback{
			user:           q.User(),
			client:         q.Client(),
			song:           song,
			state:          state,
			position:       time.Duration(*positionMs) * time.Millisecond,
			playbackRate:   playbackRate,
			updatedAt:      now,
			startedAt:      now,
			ignoreScrobble: ignoreScrobble,
		}
		clearPlayingNow = true
	} else {
		session := previous
		if session == nil || session.song.ID != song.ID {
			if session != nil {
				session.advance(now)
				if !session.ignoreScrobble {
					completed = append(completed, session)
				}
			}
			session = &reportedPlayback{
				user:           q.User(),
				client:         q.Client(),
				song:           song,
				state:          "starting",
				position:       0,
				playbackRate:   1,
				updatedAt:      now,
				startedAt:      now,
				ignoreScrobble: ignoreScrobble,
			}
			clearPlayingNow = true
		} else {
			session.advance(now)
		}

		previousState := session.state
		session.client = q.Client()
		session.state = state
		session.position = time.Duration(*positionMs) * time.Millisecond
		session.playbackRate = playbackRate
		session.updatedAt = now

		if state == "playing" && previousState != "playing" {
			sendPlayingNow = true
			clearPlayingNow = false
		}
		if state == "paused" || state == "stopped" {
			clearPlayingNow = true
			sendPlayingNow = false
		}

		if state == "stopped" {
			if !session.ignoreScrobble {
				completed = append(completed, session)
			}
		} else {
			next = session
		}
	}

	// Persist completed server-managed sessions before replacing the active
	// state. If PostgreSQL fails, keep the old state so the client can retry.
	for _, finished := range completed {
		if err := h.persistReportedPlayback(r.Context(), finished); err != nil {
			userLock.Unlock()
			respondInternalErr(w, q.Format(), fmt.Errorf("save reported playback: %w", err))
			return
		}
	}

	h.playbackReportsMu.Lock()
	if next == nil {
		delete(h.playbackReports, q.User())
	} else {
		h.playbackReports[q.User()] = next
	}
	h.playbackReportsMu.Unlock()
	userLock.Unlock()

	if clearPlayingNow {
		// Remove any legacy scrobble(submission=false) row as well as the
		// temporary ListenBrainz playing_now notification. This keeps both
		// Now Playing surfaces consistent across pause, stop and track changes.
		if err := h.DB.Scrobble().DeleteNowPlaying(r.Context(), q.User()); err != nil {
			respondInternalErr(w, q.Format(), fmt.Errorf("clear now playing: %w", err))
			return
		}
		h.deleteReportedPlayingNow(r.Context(), q.User(), q.Client())
	} else if sendPlayingNow && next != nil && !next.ignoreScrobble {
		// ignoreScrobble=true is used by Crossonic clients that submit the
		// standard scrobble event separately for ListenBrainz Now Playing.
		h.submitReportedPlayingNow(r.Context(), q.User(), q.Client(), song)
	}

	if state == "stopped" || len(completed) > 0 {
		h.ListenBrainz.Wake()
	}

	responses.New().EncodeOrLog(w, q.Format())
}

func (h *Handler) persistReportedPlayback(ctx context.Context, playback *reportedPlayback) error {
	if playback.ignoreScrobble || playback.listenDuration < time.Second {
		return nil
	}

	duration := repos.NewDurationMS(playback.listenDuration.Milliseconds())
	return h.DB.Scrobble().CreateMultiple(ctx, []repos.CreateScrobbleParams{{
		User:          playback.user,
		SongID:        playback.song.ID,
		AlbumID:       playback.song.AlbumID,
		Time:          playback.startedAt,
		SongDuration:  playback.song.Duration,
		Duration:      repos.NullDurationMS{Duration: duration, Valid: true},
		NowPlaying:    false,
	}})
}

func (h *Handler) submitReportedPlayingNow(ctx context.Context, user, client string, song *repos.CompleteSong) {
	con, err := h.ListenBrainz.GetListenbrainzConnection(ctx, user)
	if err != nil {
		if !errors.Is(err, listenbrainz.ErrUnauthenticated) {
			log.Errorf("get ListenBrainz connection for user %s: %s", user, err)
		}
		return
	}
	if !con.Scrobble {
		return
	}

	var artistName *string
	if len(song.Artists) > 0 {
		artistName = &song.Artists[0].Name
	}
	artistMBIDs := make([]string, 0, len(song.Artists))
	for _, artist := range song.Artists {
		if artist.MusicBrainzID != nil {
			artistMBIDs = append(artistMBIDs, *artist.MusicBrainzID)
		}
	}
	listen := &listenbrainz.Listen{
		ListenedAt:  time.Now(),
		SongName:    song.Title,
		AlbumName:   song.AlbumName,
		SongMBID:    song.MusicBrainzID,
		AlbumMBID:   song.AlbumMusicBrainzID,
		ReleaseMBID: song.AlbumReleaseMBID,
		TrackNumber: song.Track,
		Duration:    &song.Duration,
		ArtistName:  artistName,
		ArtistMBIDs: artistMBIDs,
	}
	if err := h.ListenBrainz.SubmitPlayingNow(ctx, con, listen, client); err != nil {
		if !errors.Is(err, listenbrainz.ErrDisabled) && !errors.Is(err, listenbrainz.ErrUnauthenticated) {
			log.Errorf("submit ListenBrainz now playing for user %s: %s", user, err)
		}
	}
}

func (h *Handler) deleteReportedPlayingNow(ctx context.Context, user, client string) {
	con, err := h.ListenBrainz.GetListenbrainzConnection(ctx, user)
	if err != nil {
		if !errors.Is(err, listenbrainz.ErrUnauthenticated) {
			log.Errorf("get ListenBrainz connection for user %s: %s", user, err)
		}
		return
	}
	if err := h.ListenBrainz.DeletePlayingNow(ctx, con, client); err != nil {
		if !errors.Is(err, listenbrainz.ErrDisabled) && !errors.Is(err, listenbrainz.ErrUnauthenticated) {
			log.Errorf("delete ListenBrainz now playing for user %s: %s", user, err)
		}
	}
}
