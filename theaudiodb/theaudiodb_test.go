package theaudiodb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testClient(server *httptest.Server) *Client {
	client := New("123")
	client.baseURL = server.URL + "/api/v1/json"
	client.httpClient = server.Client()
	client.requestInterval = 0
	return client
}

func TestGetArtistUsesMusicBrainzID(t *testing.T) {
	const mbid = "cc197bad-dc9c-440d-a5b5-d52ba2e14234"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/json/123/artist-mb.php" {
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("i"); got != mbid {
			t.Fatalf("unexpected MusicBrainz ID: %s", got)
		}
		_, _ = w.Write([]byte(`{"artists":[{"strArtist":"Coldplay","strMusicBrainzID":"cc197bad-dc9c-440d-a5b5-d52ba2e14234","strArtistThumb":"https://www.theaudiodb.com/images/artist.jpg","strBiographyEN":"English biography","strBiographyRU":"Русская биография"}]}`))
	}))
	defer server.Close()

	mbidValue := mbid
	got, err := testClient(server).GetArtist(context.Background(), "Coldplay", &mbidValue)
	if err != nil {
		t.Fatalf("GetArtist returned an error: %v", err)
	}
	if got.Name != "Coldplay" || got.ImageURL() == "" || got.BiographyText() != "Русская биография" {
		t.Fatalf("unexpected artist result: %#v", got)
	}
}

func TestGetArtistRejectsNameMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"artists":[{"strArtist":"Coldplay Tribute","strArtistThumb":"https://www.theaudiodb.com/images/artist.jpg"}]}`))
	}))
	defer server.Close()

	_, err := testClient(server).GetArtist(context.Background(), "Coldplay", nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGetAlbumUsesMusicBrainzID(t *testing.T) {
	const mbid = "1dc4c347-a1db-32aa-b14f-bc9cc507b843"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/json/123/album-mb.php" {
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("i"); got != mbid {
			t.Fatalf("unexpected MusicBrainz ID: %s", got)
		}
		_, _ = w.Write([]byte(`{"album":[{"strAlbum":"Parachutes","strArtist":"Coldplay","strDescriptionEN":"English album notes","strDescriptionRU":"Русское описание альбома"}]}`))
	}))
	defer server.Close()

	mbidValue := mbid
	got, err := testClient(server).GetAlbum(context.Background(), "Parachutes", "Coldplay", &mbidValue)
	if err != nil {
		t.Fatalf("GetAlbum returned an error: %v", err)
	}
	if got.DescriptionText() != "Русское описание альбома" {
		t.Fatalf("unexpected album result: %#v", got)
	}
}

func TestDownloadImageRejectsNonTheAudioDBHosts(t *testing.T) {
	client := New("123")
	if _, err := client.DownloadImage(context.Background(), "https://example.com/image.jpg"); err == nil {
		t.Fatal("expected unsupported image URL error")
	}
}

func TestRequestHandlesRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	client := testClient(server)
	var result artistResponse
	err := client.request(context.Background(), "artist-mb.php", nil, &result)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}
}


func TestGetArtistFallsBackToNameSearchWhenMBIDHasNoImage(t *testing.T) {
	const mbid = "5ec40a2d-9424-4aa4-bafc-3c185053e4c6"
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/api/v1/json/123/artist-mb.php":
			_, _ = w.Write([]byte(`{"artists":[{"strArtist":"Michael Stern","strMusicBrainzID":"5ec40a2d-9424-4aa4-bafc-3c185053e4c6","strBiography":"MBID biography"}]}`))
		case "/api/v1/json/123/search.php":
			if got := r.URL.Query().Get("s"); got != "Michael Stern" {
				t.Fatalf("unexpected artist search: %s", got)
			}
			_, _ = w.Write([]byte(`{"artists":[{"strArtist":"Michael Stern","strMusicBrainzID":"5ec40a2d-9424-4aa4-bafc-3c185053e4c6","strArtistThumb":"https://r2.theaudiodb.com/images/artist.jpg"}]}`))
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := testClient(server)
	mbidValue := mbid
	got, err := client.GetArtist(context.Background(), "Michael Stern", &mbidValue)
	if err != nil {
		t.Fatalf("GetArtist returned an error: %v", err)
	}
	if requests != 2 {
		t.Fatalf("expected MBID and name lookup, got %d requests", requests)
	}
	if got.ImageURL() != "https://r2.theaudiodb.com/images/artist.jpg" {
		t.Fatalf("expected image URL from name lookup, got %q", got.ImageURL())
	}
	if got.BiographyText() != "MBID biography" {
		t.Fatalf("expected missing biography to be merged from MBID result, got %q", got.BiographyText())
	}
}


func TestImageURLAllowsTheAudioDBR2Host(t *testing.T) {
	if !isAllowedImageURL("https://r2.theaudiodb.com/images/media/artist/thumb/swsxpv1526298270.jpg") {
		t.Fatal("expected TheAudioDB R2 image host to be allowed")
	}
}

func TestAlbumDescriptionFallsBackToEnglish(t *testing.T) {
	album := Album{DescriptionEN: "English description"}
	if got := album.DescriptionText(); got != "English description" {
		t.Fatalf("expected English fallback, got %q", got)
	}
}

func TestArtistBiographyFallsBackToEnglish(t *testing.T) {
	artist := Artist{BiographyEN: "English biography"}
	if got := artist.BiographyText(); got != "English biography" {
		t.Fatalf("expected English fallback, got %q", got)
	}
}

func TestMergeMissingArtistFieldsCopiesRussianBiography(t *testing.T) {
	target := &Artist{Name: "Coldplay"}
	fallback := &Artist{BiographyRU: "Русская биография"}
	mergeMissingArtistFields(target, fallback)
	if target.BiographyRU != "Русская биография" || target.BiographyText() != "Русская биография" {
		t.Fatalf("Russian biography was not merged: %#v", target)
	}
}
