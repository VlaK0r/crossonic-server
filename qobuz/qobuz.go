package qobuz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

const (
	baseURL       = "https://www.qobuz.com/nl-nl"
	homeURL       = "https://www.qobuz.com/nl-nl/"
	maxHTMLSize   = 5 << 20
	userAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:162.0) Gecko/20100101 Firefox/162.0"
)

var ErrNotFound = errors.New("Qobuz album review not found")

type Client struct {
	cookie     string
	httpClient *http.Client
}

type Review struct {
	Title string
	Text  string
	URL   string
}

type searchResult struct {
	Position   int
	Name       string
	URL        string
	Score      int
	TitleScore int
}

// New creates a Qobuz website client. An empty cookie disables the integration.
func New(cookie string) *Client {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return nil
	}

	return &Client{
		cookie: cookie,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many Qobuz redirects")
				}
				if req.URL.Scheme != "https" || !isQobuzHost(req.URL.Hostname()) {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

// GetAlbumReview searches Qobuz by album title and MusicBrainz artist credits,
// then extracts the editorial review from the matching album page.
func (c *Client) GetAlbumReview(ctx context.Context, album string, artists []string) (*Review, error) {
	if c == nil || strings.TrimSpace(album) == "" {
		return nil, ErrNotFound
	}

	queries := buildSearchQueries(album, artists)
	var results []searchResult
	var lastErr error

	// Search every query before choosing a result. A broad query can find a
	// better album match than the first artist-heavy query, especially for
	// classical compilations with several credited artists.
	for _, query := range queries {
		queryResults, err := c.search(ctx, query)
		if err != nil {
			lastErr = err
			continue
		}
		results = append(results, queryResults...)
	}

	candidates := rankSearchResults(results, album, artists)
	for _, candidate := range candidates {
		pageURL, err := validateAlbumURL(candidate.URL)
		if err != nil {
			continue
		}
		review, err := c.fetchReview(ctx, pageURL)
		if err == nil {
			return review, nil
		}
		if !errors.Is(err, ErrNotFound) {
			lastErr = err
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ErrNotFound
}

// rankSearchResults keeps only title-compatible Qobuz albums, removes duplicate
// URLs across searches, and ranks candidates by artist-credit and title matches.
func rankSearchResults(results []searchResult, album string, artists []string) []searchResult {
	candidates := make([]searchResult, 0, len(results))
	byURL := make(map[string]int, len(results))

	for _, result := range results {
		result.TitleScore = albumTitleMatchScore(result.Name, album)
		if result.TitleScore == 0 {
			continue
		}
		result.Score = countArtistMatches(album, result.URL, artists)
		// A title-prefix match is intentionally weaker than an exact title.
		// Require at least one credited-artist match before accepting it, so a
		// different edition with the same base title is not selected by accident.
		if result.TitleScore == 1 && result.Score == 0 {
			continue
		}

		if index, exists := byURL[result.URL]; exists {
			if isBetterSearchResult(result, candidates[index]) {
				candidates[index] = result
			}
			continue
		}
		byURL[result.URL] = len(candidates)
		candidates = append(candidates, result)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].TitleScore != candidates[j].TitleScore {
			return candidates[i].TitleScore > candidates[j].TitleScore
		}
		if candidates[i].Position == 0 {
			return false
		}
		if candidates[j].Position == 0 {
			return true
		}
		return candidates[i].Position < candidates[j].Position
	})
	return candidates
}

func isBetterSearchResult(candidate, current searchResult) bool {
	if candidate.Score != current.Score {
		return candidate.Score > current.Score
	}
	if candidate.TitleScore != current.TitleScore {
		return candidate.TitleScore > current.TitleScore
	}
	if candidate.Position == 0 {
		return false
	}
	return current.Position == 0 || candidate.Position < current.Position
}

// albumTitleMatchScore accepts exact titles and titles where one is a complete
// word-prefix of the other. The latter handles MusicBrainz release subtitles
// that Qobuz omits (for example, "The Collectors' Edition") without accepting
// arbitrary substring matches.
func albumTitleMatchScore(candidate, requested string) int {
	candidateWords := normalizedTitleWords(candidate)
	requestedWords := normalizedTitleWords(requested)
	if len(candidateWords) == 0 || len(requestedWords) == 0 {
		return 0
	}
	if equalWords(candidateWords, requestedWords) {
		return 2
	}

	const minPrefixWords = 3
	if len(candidateWords) >= minPrefixWords && len(candidateWords) < len(requestedWords) &&
		isWordPrefix(candidateWords, requestedWords) {
		return 1
	}
	if len(requestedWords) >= minPrefixWords && len(requestedWords) < len(candidateWords) &&
		isWordPrefix(requestedWords, candidateWords) {
		return 1
	}
	return 0
}

func normalizedTitleWords(value string) []string {
	var builder strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(value)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			builder.WriteRune(r)
		} else {
			builder.WriteByte(' ')
		}
	}
	return strings.Fields(builder.String())
}

func equalWords(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	return isWordPrefix(left, right)
}

func isWordPrefix(prefix, words []string) bool {
	if len(prefix) > len(words) {
		return false
	}
	for i := range prefix {
		if prefix[i] != words[i] {
			return false
		}
	}
	return true
}

func buildSearchQueries(album string, artists []string) []string {
	album = strings.TrimSpace(album)
	unique := make([]string, 0, len(artists))
	seen := make(map[string]struct{}, len(artists))
	for _, artist := range artists {
		artist = strings.TrimSpace(artist)
		key := normalize(artist)
		if artist == "" || key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, artist)
	}

	// Large classical releases may have dozens of credited composers and
	// performers. Keep the query useful without sending an excessively long
	// search string: retain the first two and the last four credits.
	credits := unique
	if len(credits) > 6 {
		credits = append(append([]string{}, credits[:2]...), credits[len(credits)-4:]...)
	}

	queries := make([]string, 0, 3)
	querySeen := make(map[string]struct{}, 3)
	add := func(value string) {
		value = strings.Join(strings.Fields(value), " ")
		key := normalize(value)
		if value == "" {
			return
		}
		if _, exists := querySeen[key]; exists {
			return
		}
		querySeen[key] = struct{}{}
		queries = append(queries, value)
	}

	if len(credits) > 0 {
		add(album + " " + strings.Join(credits, " "))
		if len(credits) > 3 {
			add(album + " " + strings.Join(credits[len(credits)-3:], " "))
		}
	}
	add(album)
	return queries
}

func (c *Client) search(ctx context.Context, query string) ([]searchResult, error) {
	parsed, err := url.Parse(baseURL + "/search")
	if err != nil {
		return nil, fmt.Errorf("build Qobuz search URL: %w", err)
	}
	values := parsed.Query()
	values.Set("q", query)
	parsed.RawQuery = values.Encode()

	body, err := c.getHTML(ctx, parsed.String())
	if err != nil {
		return nil, fmt.Errorf("search Qobuz for %q: %w", query, err)
	}
	return parseSearchResults(body), nil
}

func (c *Client) fetchReview(ctx context.Context, pageURL string) (*Review, error) {
	body, err := c.getHTML(ctx, pageURL)
	if err != nil {
		return nil, fmt.Errorf("fetch Qobuz album page: %w", err)
	}

	review, err := parseReview(body)
	if err != nil {
		return nil, err
	}
	review.URL = pageURL
	return review, nil
}

func (c *Client) getHTML(ctx context.Context, rawURL string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse Qobuz URL: %w", err)
	}
	if parsed.Scheme != "https" || !isQobuzHost(parsed.Hostname()) {
		return nil, fmt.Errorf("refusing to request a non-Qobuz URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create Qobuz request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Referer", homeURL)
	req.Header.Set("Cookie", c.cookie)
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request Qobuz: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Qobuz returned HTTP status %d", res.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxHTMLSize+1))
	if err != nil {
		return nil, fmt.Errorf("read Qobuz response: %w", err)
	}
	if len(body) == 0 || len(body) > maxHTMLSize {
		return nil, fmt.Errorf("Qobuz HTML response has an invalid size")
	}
	return body, nil
}

func parseSearchResults(body []byte) []searchResult {
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil
	}

	var results []searchResult
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "script" && hasAttr(node, "type", "application/ld+json") {
			var value any
			if json.Unmarshal([]byte(nodeText(node)), &value) == nil {
				collectSearchResults(value, &results)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)

	unique := make([]searchResult, 0, len(results))
	seen := make(map[string]struct{}, len(results))
	for _, result := range results {
		validURL, err := validateAlbumURL(result.URL)
		if err != nil {
			continue
		}
		result.URL = validURL
		if _, exists := seen[result.URL]; exists {
			continue
		}
		seen[result.URL] = struct{}{}
		unique = append(unique, result)
	}
	return unique
}

func collectSearchResults(value any, results *[]searchResult) {
	switch item := value.(type) {
	case []any:
		for _, child := range item {
			collectSearchResults(child, results)
		}
	case map[string]any:
		if isSearchResultsPage(item["@type"]) {
			mainEntity, _ := item["mainEntity"].(map[string]any)
			items, _ := mainEntity["itemListElement"].([]any)
			for _, rawEntry := range items {
				entry, _ := rawEntry.(map[string]any)
				if entry == nil {
					continue
				}
				product, _ := entry["item"].(map[string]any)
				if product == nil {
					continue
				}
				name, _ := product["name"].(string)
				link, _ := product["url"].(string)
				if link == "" {
					link, _ = entry["url"].(string)
				}
				if link == "" || name == "" {
					continue
				}
				position := 0
				switch p := entry["position"].(type) {
				case float64:
					position = int(p)
				case string:
					position, _ = strconv.Atoi(p)
				}
				*results = append(*results, searchResult{
					Position: position,
					Name:     strings.TrimSpace(name),
					URL:      strings.TrimSpace(link),
				})
			}
		}
		for _, child := range item {
			collectSearchResults(child, results)
		}
	}
}

func isSearchResultsPage(value any) bool {
	switch value := value.(type) {
	case string:
		return value == "SearchResultsPage"
	case []any:
		for _, item := range value {
			if item == "SearchResultsPage" {
				return true
			}
		}
	}
	return false
}

func parseReview(body []byte) (*Review, error) {
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("parse Qobuz album HTML: %w", err)
	}

	var section *html.Node
	var findSection func(*html.Node)
	findSection = func(node *html.Node) {
		if section != nil {
			return
		}
		if node.Type == html.ElementNode && node.Data == "section" && attr(node, "id") == "description" {
			section = node
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			findSection(child)
		}
	}
	findSection(doc)
	if section == nil {
		return nil, ErrNotFound
	}

	review := &Review{}
	var paragraphs []string
	var collect func(*html.Node)
	collect = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "h2":
				if review.Title == "" && hasClass(node, "album-block__title") {
					review.Title = cleanText(nodeText(node))
				}
			case "p":
				if hasClass(node, "album-block__text") {
					text := cleanText(nodeText(node))
					text = stripCopyright(text)
					if text != "" {
						paragraphs = append(paragraphs, text)
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(section)

	review.Text = strings.Join(paragraphs, "\n\n")
	if review.Text == "" {
		return nil, ErrNotFound
	}
	return review, nil
}

func stripCopyright(value string) string {
	value = strings.TrimSpace(value)
	// Keep the reviewer's attribution while removing Qobuz/TiVo's suffix.
	if strings.HasSuffix(strings.ToLower(value), "/tivo") {
		value = strings.TrimSpace(value[:len(value)-len("/tivo")])
	}
	// Some reviews only carry the generic TiVo marker.
	if strings.HasSuffix(strings.ToLower(value), "© tivo") {
		value = strings.TrimSpace(value[:len(value)-len("© tivo")])
	}
	return value
}

func cleanText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func nodeText(node *html.Node) string {
	var builder strings.Builder
	var visit func(*html.Node)
	visit = func(current *html.Node) {
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
			builder.WriteByte(' ')
			return
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return builder.String()
}

func hasAttr(node *html.Node, key, expected string) bool {
	return strings.Contains(strings.ToLower(attr(node, key)), strings.ToLower(expected))
}

func attr(node *html.Node, key string) string {
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			return attribute.Val
		}
	}
	return ""
}

func hasClass(node *html.Node, expected string) bool {
	for _, class := range strings.Fields(attr(node, "class")) {
		if class == expected {
			return true
		}
	}
	return false
}

func validateAlbumURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "www.qobuz.com") ||
		parsed.User != nil || !strings.HasPrefix(parsed.Path, "/nl-nl/album/") {
		return "", fmt.Errorf("Qobuz returned an invalid album URL")
	}
	return parsed.String(), nil
}

func isQobuzHost(host string) bool {
	host = strings.ToLower(host)
	return host == "www.qobuz.com" || host == "qobuz.com"
}

func countArtistMatches(album, rawURL string, artists []string) int {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return 0
	}
	slug := normalize(parts[len(parts)-2])
	if slug == "" {
		return 0
	}

	albumKey := normalize(album)
	matches := 0
	seen := make(map[string]struct{}, len(artists))
	for _, artist := range artists {
		key := normalize(artist)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		// An artist name repeated in the album title is not useful for
		// distinguishing different recordings of the same work.
		if albumKey != "" && strings.Contains(albumKey, key) {
			continue
		}
		if strings.Contains(slug, key) {
			matches++
		}
	}
	return matches
}

func normalize(value string) string {
	var builder strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(value)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}
