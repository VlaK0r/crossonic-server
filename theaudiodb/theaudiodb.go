package theaudiodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultAPIKey    = "123"
	defaultBaseURL   = "https://www.theaudiodb.com/api/v1/json"
	maxResponseSize  = 5 << 20
	maxImageSize     = 20 << 20
)

var (
	ErrNotFound    = errors.New("TheAudioDB entry not found")
	ErrRateLimited = errors.New("TheAudioDB rate limit exceeded")
)

type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client

	requestMu       sync.Mutex
	lastRequest     time.Time
	requestInterval time.Duration
}

func New(apiKey string) *Client {
	if strings.TrimSpace(apiKey) == "" {
		apiKey = DefaultAPIKey
	}
	httpClient := &http.Client{Timeout: 15 * time.Second}
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many TheAudioDB redirects")
		}
		if !isAllowedImageURL(req.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &Client{
		apiKey:          apiKey,
		baseURL:         defaultBaseURL,
		httpClient:      httpClient,
		requestInterval: 2200 * time.Millisecond,
	}
}

type Artist struct {
	Name            string `json:"strArtist"`
	MusicBrainzID   string `json:"strMusicBrainzID"`
	Biography       string `json:"strBiography"`
	BiographyEN     string `json:"strBiographyEN"`
	BiographyRU     string `json:"strBiographyRU"`
	ArtistThumb     string `json:"strArtistThumb"`
	ArtistWideThumb string `json:"strArtistWideThumb"`
	ArtistFanart    string `json:"strArtistFanart"`
}

func (a Artist) BiographyText() string {
	if text := strings.TrimSpace(a.BiographyRU); text != "" {
		return text
	}
	if text := strings.TrimSpace(a.Biography); text != "" {
		return text
	}
	return strings.TrimSpace(a.BiographyEN)
}

func (a Artist) ImageURL() string {
	for _, candidate := range []string{
		a.ArtistThumb,
		a.ArtistWideThumb,
		a.ArtistFanart,
	} {
		if isAllowedImageURL(candidate) {
			return candidate
		}
	}
	return ""
}

type Album struct {
	Name            string `json:"strAlbum"`
	Artist          string `json:"strArtist"`
	MusicBrainzID   string `json:"strMusicBrainzID"`
	Description     string `json:"strDescription"`
	DescriptionEN   string `json:"strDescriptionEN"`
	DescriptionRU   string `json:"strDescriptionRU"`
	Thumb           string `json:"strAlbumThumb"`
	ThumbHQ         string `json:"strAlbumThumbHQ"`
}

func (a Album) DescriptionText() string {
	if text := strings.TrimSpace(a.DescriptionRU); text != "" {
		return text
	}
	if text := strings.TrimSpace(a.Description); text != "" {
		return text
	}
	return strings.TrimSpace(a.DescriptionEN)
}

type artistResponse struct {
	Artists []Artist `json:"artists"`
}

type albumResponse struct {
	Albums []Album `json:"album"`
}

func (c *Client) GetArtist(ctx context.Context, name string, mbid *string) (*Artist, error) {
	var mbidArtist *Artist
	if mbid != nil && strings.TrimSpace(*mbid) != "" {
		var result artistResponse
		err := c.request(ctx, "artist-mb.php", url.Values{"i": []string{*mbid}}, &result)
		if err == nil && len(result.Artists) > 0 {
			artist := result.Artists[0]
			if artist.MusicBrainzID == "" || strings.EqualFold(artist.MusicBrainzID, *mbid) {
				mbidArtist = &artist
				if artist.ImageURL() != "" {
					return &artist, nil
				}
			}
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}

	if strings.TrimSpace(name) == "" {
		if mbidArtist != nil {
			return mbidArtist, nil
		}
		return nil, ErrNotFound
	}

	var result artistResponse
	if err := c.request(ctx, "search.php", url.Values{"s": []string{name}}, &result); err != nil {
		if errors.Is(err, ErrNotFound) && mbidArtist != nil {
			return mbidArtist, nil
		}
		return nil, err
	}
	for i := range result.Artists {
		artist := &result.Artists[i]
		if !strings.EqualFold(strings.TrimSpace(artist.Name), strings.TrimSpace(name)) {
			continue
		}
		if mbid != nil && *mbid != "" && artist.MusicBrainzID != "" &&
			!strings.EqualFold(artist.MusicBrainzID, *mbid) {
			continue
		}
		if mbidArtist != nil {
			mergeMissingArtistFields(artist, mbidArtist)
		}
		return artist, nil
	}
	if mbidArtist != nil {
		return mbidArtist, nil
	}
	return nil, ErrNotFound
}

func mergeMissingArtistFields(target, fallback *Artist) {
	if target.Name == "" {
		target.Name = fallback.Name
	}
	if target.MusicBrainzID == "" {
		target.MusicBrainzID = fallback.MusicBrainzID
	}
	if target.Biography == "" {
		target.Biography = fallback.Biography
	}
	if target.BiographyEN == "" {
		target.BiographyEN = fallback.BiographyEN
	}
	if target.BiographyRU == "" {
		target.BiographyRU = fallback.BiographyRU
	}
	if target.ArtistThumb == "" {
		target.ArtistThumb = fallback.ArtistThumb
	}
	if target.ArtistWideThumb == "" {
		target.ArtistWideThumb = fallback.ArtistWideThumb
	}
	if target.ArtistFanart == "" {
		target.ArtistFanart = fallback.ArtistFanart
	}
}

func (c *Client) GetAlbum(ctx context.Context, name, artist string, mbid *string) (*Album, error) {
	if mbid != nil && strings.TrimSpace(*mbid) != "" {
		var result albumResponse
		err := c.request(ctx, "album-mb.php", url.Values{"i": []string{*mbid}}, &result)
		if err == nil && len(result.Albums) > 0 {
			return &result.Albums[0], nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}

	if strings.TrimSpace(name) == "" || strings.TrimSpace(artist) == "" {
		return nil, ErrNotFound
	}

	var result albumResponse
	params := url.Values{
		"s": []string{artist},
		"a": []string{name},
	}
	if err := c.request(ctx, "searchalbum.php", params, &result); err != nil {
		return nil, err
	}
	for i := range result.Albums {
		album := &result.Albums[i]
		if strings.EqualFold(strings.TrimSpace(album.Name), strings.TrimSpace(name)) &&
			strings.EqualFold(strings.TrimSpace(album.Artist), strings.TrimSpace(artist)) {
			return album, nil
		}
	}
	return nil, ErrNotFound
}

func (c *Client) DownloadImage(ctx context.Context, imageURL string) ([]byte, error) {
	if !isAllowedImageURL(imageURL) {
		return nil, fmt.Errorf("TheAudioDB returned an unsupported image URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create image request: %w", err)
	}
	req.Header.Set("User-Agent", "Crossonic-Server")
	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download image: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download image: unexpected HTTP status %d", res.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageSize+1))
	if err != nil {
		return nil, fmt.Errorf("read image response: %w", err)
	}
	if len(data) == 0 || len(data) > maxImageSize {
		return nil, fmt.Errorf("image response has an invalid size")
	}
	return data, nil
}

func (c *Client) request(ctx context.Context, endpoint string, params url.Values, target any) error {
	if err := c.waitForRequest(ctx); err != nil {
		return err
	}

	uri := fmt.Sprintf("%s/%s/%s", strings.TrimRight(c.baseURL, "/"), url.PathEscape(c.apiKey), endpoint)
	parsed, err := url.Parse(uri)
	if err != nil {
		return fmt.Errorf("parse TheAudioDB URL: %w", err)
	}
	parsed.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return fmt.Errorf("create TheAudioDB request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Crossonic-Server")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request TheAudioDB: %w", err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		retryAfter := res.Header.Get("Retry-After")
		return fmt.Errorf("%w (Retry-After: %s)", ErrRateLimited, retryAfter)
	case http.StatusOK:
	default:
		return fmt.Errorf("TheAudioDB returned HTTP status %d", res.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("read TheAudioDB response: %w", err)
	}
	if len(data) > maxResponseSize {
		return fmt.Errorf("TheAudioDB response exceeds %d bytes", maxResponseSize)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode TheAudioDB response: %w", err)
	}
	return nil
}

func isAllowedImageURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "theaudiodb.com" || strings.HasSuffix(host, ".theaudiodb.com")
}


func (c *Client) waitForRequest(ctx context.Context) error {
	c.requestMu.Lock()
	defer c.requestMu.Unlock()

	if c.requestInterval <= 0 || c.lastRequest.IsZero() {
		c.lastRequest = time.Now()
		return nil
	}

	wait := time.Until(c.lastRequest.Add(c.requestInterval))
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}

	c.lastRequest = time.Now()
	return nil
}
