package listenbrainz

import (
	"sync"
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
