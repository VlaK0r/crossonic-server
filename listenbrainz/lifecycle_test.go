package listenbrainz

import (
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
