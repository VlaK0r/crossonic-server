package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"github.com/juho05/crossonic-server/handlers/responses"
	"github.com/juho05/crossonic-server/repos"
)

func (h *Handler) handleGetServerStats(w http.ResponseWriter, r *http.Request) {
	q := getQuery(w, r)
	ctx := r.Context()

	user, err := h.DB.User().FindByName(ctx, q.User())
	if err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			respondNotFoundErr(w, q.Format(), "user not found")
		} else {
			respondInternalErr(w, q.Format(), fmt.Errorf("get server stats: load user: %w", err))
		}
		return
	}
	if !user.IsAdmin {
		w.WriteHeader(http.StatusForbidden)
		responses.EncodeError(w, q.Format(), "administrator access required", responses.SubsonicErrorUserNotAuthorized)
		return
	}

	songCount, err := h.DB.Song().Count(ctx)
	if err != nil {
		respondInternalErr(w, q.Format(), fmt.Errorf("get server stats: count songs: %w", err))
		return
	}
	users, err := h.DB.User().FindAll(ctx)
	if err != nil {
		respondInternalErr(w, q.Format(), fmt.Errorf("get server stats: count users: %w", err))
		return
	}

	var lastScan *time.Time
	scanTime, err := h.DB.System().LastScan(ctx)
	if err == nil {
		lastScan = &scanTime
	} else if !errors.Is(err, repos.ErrNotFound) {
		respondInternalErr(w, q.Format(), fmt.Errorf("get server stats: get last scan: %w", err))
		return
	}

	var scanStartedAt *time.Time
	if started := h.Scanner.ScanStart(); !started.IsZero() {
		scanStartedAt = &started
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)

	now := time.Now()
	res := responses.New()
	res.ServerStats = &responses.ServerStats{
		Version:        res.ServerVersion,
		StartedAt:      h.startedAt,
		UptimeSeconds:  int64(now.Sub(h.startedAt).Seconds()),
		SongCount:      songCount,
		UserCount:      len(users),
		Scanning:       h.Scanner.Scanning(),
		ScannedCount:   h.Scanner.Count(),
		FullScan:       h.Scanner.IsFullScan(),
		ScanStartedAt:  scanStartedAt,
		LastScan:       lastScan,
		GoroutineCount: runtime.NumGoroutine(),
		HeapAllocBytes: memory.HeapAlloc,
		MemorySysBytes: memory.Sys,
	}
	res.EncodeOrLog(w, q.Format())
}
