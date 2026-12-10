package listenbrainz

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCloseBeforePeriodicSyncStart(t *testing.T) {
	l := &ListenBrainz{}

	if err := l.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}

	// Starting after Close must be a no-op, not a nil-function panic.
	l.StartPeriodicSync(time.Millisecond)

	if err := l.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestStartPeriodicSyncRacingWithClose(t *testing.T) {
	l := &ListenBrainz{}

	// Keep the periodic body away from the database; this test targets only
	// the synchronization between StartPeriodicSync and Close.
	l.submittingMissingListens.Store(true)
	l.syncingFavorites.Store(true)

	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)

	go func() {
		defer waitGroup.Done()
		<-start
		l.StartPeriodicSync(time.Hour)
	}()

	go func() {
		defer waitGroup.Done()
		<-start
		if err := l.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	close(start)
	waitGroup.Wait()

	if err := l.Close(); err != nil {
		t.Fatalf("final Close() error = %v", err)
	}
}

func TestCloseWaitsForPeriodicSync(t *testing.T) {
	l := &ListenBrainz{}

	started := make(chan struct{})
	cancellationObserved := make(chan struct{})
	release := make(chan struct{})
	var submitCalls atomic.Int32
	var feedbackCalls atomic.Int32

	submitMissingListens := func(ctx context.Context) error {
		call := submitCalls.Add(1)
		if call == 1 {
			close(started)
			<-ctx.Done()
			close(cancellationObserved)
			<-release
		}
		return nil
	}
	syncSongFeedback := func(context.Context) error {
		feedbackCalls.Add(1)
		return nil
	}

	l.startPeriodicSync(time.Hour, submitMissingListens, syncSongFeedback)

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("periodic sync did not start")
	}

	// A second start must not create another periodic worker.
	l.startPeriodicSync(time.Hour, submitMissingListens, syncSongFeedback)

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- l.Close()
	}()

	select {
	case <-cancellationObserved:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("periodic sync did not observe cancellation")
	}

	// The callback deliberately remains active after cancellation. Close must
	// wait for the periodic goroutine rather than returning immediately.
	select {
	case err := <-closeDone:
		close(release)
		t.Fatalf("Close returned before the periodic goroutine finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not return after the periodic goroutine finished")
	}

	if got := submitCalls.Load(); got != 1 {
		t.Errorf("SubmitMissingListens calls = %d, want 1", got)
	}
	if got := feedbackCalls.Load(); got != 0 {
		t.Errorf("SyncSongFeedback calls = %d, want 0 after cancellation", got)
	}

	if err := l.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}
