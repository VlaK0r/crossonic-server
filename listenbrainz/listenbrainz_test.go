package listenbrainz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/juho05/crossonic-server"
	"github.com/juho05/crossonic-server/config"
)

func TestDeletePlayingNowUsesSubmissionClientAndTreatsNotFoundAsSuccess(t *testing.T) {
	var submittedClient string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Token test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Token test-token")
		}
		var request struct {
			Client string `json:"client"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		submittedClient = request.Client
		// ListenBrainz returns 404 when this client has no active playing_now
		// entry. Clearing that absent entry is an idempotent success.
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	lb := &ListenBrainz{
		config: config.Config{ListenBrainzURL: server.URL},
	}
	err := lb.DeletePlayingNow(context.Background(), Connection{
		Token:    "test-token",
		Scrobble: true,
	}, "desktop-user-agent")
	if err != nil {
		t.Fatalf("DeletePlayingNow() error = %v, want nil", err)
	}
	if submittedClient != crossonic.ServerName {
		t.Fatalf("client = %q, want server submission client %q", submittedClient, crossonic.ServerName)
	}
}
