package handlers

import (
	"testing"
	"time"

	"github.com/juho05/crossonic-server/repos"
)

func testReportedSong(duration time.Duration) *repos.CompleteSong {
	return &repos.CompleteSong{
		Song: repos.Song{
			Duration: repos.NewDurationMS(duration.Milliseconds()),
		},
	}
}

func TestReportedPlaybackAdvanceCountsOnlyPlayingTime(t *testing.T) {
	start := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	playback := &reportedPlayback{
		song:           testReportedSong(5 * time.Minute),
		state:          "playing",
		position:       2 * time.Second,
		playbackRate:   1.5,
		updatedAt:      start,
		listenDuration: 10 * time.Second,
	}

	playback.advance(start.Add(4 * time.Second))

	if got, want := playback.position, 8*time.Second; got != want {
		t.Fatalf("position = %s, want %s", got, want)
	}
	if got, want := playback.listenDuration, 16*time.Second; got != want {
		t.Fatalf("listenDuration = %s, want %s", got, want)
	}

	// A paused interval must not contribute to either position or listen time.
	playback.state = "paused"
	playback.advance(start.Add(14 * time.Second))
	if got, want := playback.position, 8*time.Second; got != want {
		t.Fatalf("paused position = %s, want %s", got, want)
	}
	if got, want := playback.listenDuration, 16*time.Second; got != want {
		t.Fatalf("paused listenDuration = %s, want %s", got, want)
	}
}

func TestReportedPlaybackPositionAtUsesPlaybackRateAndTrackLimit(t *testing.T) {
	start := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	playback := &reportedPlayback{
		song:         testReportedSong(time.Minute),
		state:        "playing",
		position:     55 * time.Second,
		playbackRate: 2,
		updatedAt:    start,
	}

	got := playback.positionAt(start.Add(10 * time.Second))
	if want := time.Minute; got != want {
		t.Fatalf("positionAt = %s, want %s", got, want)
	}
}

func TestReportedPlaybackExpiration(t *testing.T) {
	start := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	playback := &reportedPlayback{
		song:         testReportedSong(time.Minute),
		state:        "playing",
		position:     time.Minute,
		playbackRate: 1,
		updatedAt:    start,
	}

	if playback.expired(start.Add(29 * time.Minute)) {
		t.Fatal("playback expired before the 30-minute grace period")
	}
	if !playback.expired(start.Add(31 * time.Minute)) {
		t.Fatal("playback did not expire after the 30-minute grace period")
	}

	playback.state = "paused"
	playback.updatedAt = start
	if !playback.expired(start.Add(31 * time.Minute)) {
		t.Fatal("paused playback did not expire after 30 minutes")
	}
}
