package qobuz

import (
	"strings"
	"testing"
)

func TestParseSearchResults(t *testing.T) {
	body := []byte(`<!doctype html>
<html><head>
<script type="application/ld+json">
{
  "@context": "https://schema.org",
  "@type": "SearchResultsPage",
  "mainEntity": {
    "@type": "ItemList",
    "itemListElement": [
      {
        "@type": "ListItem",
        "position": 1,
        "url": "https://www.qobuz.com/nl-nl/album/the-three-seasons-of-antonio-vivaldi-giuliano-carmignola/ws8b76v6hbb3a",
        "item": {
          "@type": "MusicAlbum",
          "name": "The Three Seasons of Antonio Vivaldi",
          "url": "https://www.qobuz.com/nl-nl/album/the-three-seasons-of-antonio-vivaldi-giuliano-carmignola/ws8b76v6hbb3a"
        }
      },
      {
        "@type": "ListItem",
        "position": 2,
        "url": "https://example.com/not-qobuz",
        "item": {
          "@type": "MusicAlbum",
          "name": "The Three Seasons of Antonio Vivaldi"
        }
      }
    ]
  }
}
</script>
</head><body></body></html>`)

	results := parseSearchResults(body)
	if len(results) != 1 {
		t.Fatalf("expected 1 valid Qobuz result, got %d", len(results))
	}
	if results[0].Name != "The Three Seasons of Antonio Vivaldi" {
		t.Fatalf("unexpected result name: %q", results[0].Name)
	}
	if results[0].Position != 1 {
		t.Fatalf("unexpected result position: %d", results[0].Position)
	}
	if !strings.HasSuffix(results[0].URL, "/ws8b76v6hbb3a") {
		t.Fatalf("unexpected result URL: %q", results[0].URL)
	}
}

func TestParseReviewStripsCopyright(t *testing.T) {
	body := []byte(`<!doctype html>
<html><body>
<section class="album-block" id="description">
  <h2 class="album-block__title">Review: Artist - Album</h2>
  <p class="album-block__text">
    An excellent recording with a distinctive sound &amp; expressive performances.
    © James Manheim /TiVo
  </p>
</section>
</body></html>`)

	review, err := parseReview(body)
	if err != nil {
		t.Fatalf("parseReview returned an error: %v", err)
	}
	if review.Title != "Review: Artist - Album" {
		t.Fatalf("unexpected title: %q", review.Title)
	}
	want := "An excellent recording with a distinctive sound & expressive performances. © James Manheim"
	if review.Text != want {
		t.Fatalf("unexpected review text:\nwant: %q\n got: %q", want, review.Text)
	}
}

func TestParseReviewNotFound(t *testing.T) {
	_, err := parseReview([]byte("<html><body><p>No editorial review here.</p></body></html>"))
	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestBuildSearchQueriesUsesArtistCredits(t *testing.T) {
	queries := buildSearchQueries(
		"The Three Seasons of Antonio Vivaldi",
		[]string{
			"Antonio Vivaldi",
			"Giuliano Carmignola",
			"Accademia dell’Annunciata",
			"Riccardo Doni",
		},
	)

	if len(queries) != 3 {
		t.Fatalf("expected 3 search queries, got %d: %#v", len(queries), queries)
	}
	if !strings.Contains(queries[0], "Antonio Vivaldi Giuliano Carmignola") {
		t.Fatalf("first query does not contain the full artist credit: %q", queries[0])
	}
	if !strings.Contains(queries[1], "Giuliano Carmignola Accademia dell’Annunciata Riccardo Doni") {
		t.Fatalf("second query does not prioritize the final three credits: %q", queries[1])
	}
	if queries[2] != "The Three Seasons of Antonio Vivaldi" {
		t.Fatalf("unexpected broad fallback query: %q", queries[2])
	}
}

func TestCountArtistMatchesNormalizesAccentsAndPunctuation(t *testing.T) {
	pageURL := "https://www.qobuz.com/nl-nl/album/andres-segovia-giuliano-carmignola/abc123"
	got := countArtistMatches("A Different Album", pageURL, []string{
		"Andrés Segovia",
		"Giuliano Carmignola",
		"Not On This Recording",
	})
	if got != 2 {
		t.Fatalf("expected 2 matching artists, got %d", got)
	}
}

func TestValidateAlbumURLRejectsOtherHosts(t *testing.T) {
	if _, err := validateAlbumURL("https://example.com/nl-nl/album/test/123"); err == nil {
		t.Fatal("expected a non-Qobuz URL to be rejected")
	}
}


func TestAlbumTitleMatchAllowsReleaseSubtitle(t *testing.T) {
	got := albumTitleMatchScore(
		"111 Years of Deutsche Grammophon",
		"111 Years of Deutsche Grammophon: The Collectors’ Edition",
	)
	if got != 1 {
		t.Fatalf("expected a title-prefix match, got score %d", got)
	}
}

func TestAlbumTitleMatchKeepsWholeWordBoundaries(t *testing.T) {
	got := albumTitleMatchScore(
		"111 Years of Deutsche Grammophon Remastered",
		"111 Years of Deutsche Grammophon: The Collectors’ Edition",
	)
	if got != 0 {
		t.Fatalf("expected different subtitles not to match, got score %d", got)
	}

	got = albumTitleMatchScore(
		"Years of Deutsche Grammophon",
		"111 Years of Deutsche Grammophon: The Collectors’ Edition",
	)
	if got != 0 {
		t.Fatalf("expected a non-prefix title not to match, got score %d", got)
	}
}

func TestRankSearchResultsMatchesShorterQobuzTitleUsingArtistCredits(t *testing.T) {
	album := "111 Years of Deutsche Grammophon: The Collectors’ Edition"
	artists := []string{
		"Claudio Abbado",
		"Myung-Whun Chung",
		"Daniel Hope",
		"Ferdinand Leitner",
		"Luciano Pavarotti",
		"Andrés Segovia",
	}
	results := []searchResult{
		{
			Position: 1,
			Name:     "111 Years of Deutsche Grammophon",
			URL:      "https://www.qobuz.com/nl-nl/album/111-years-of-deutsche-grammophon-various-artists/0002894778167",
		},
		{
			Position: 2,
			Name:     "111 Years of Deutsche Grammophon",
			URL:      "https://www.qobuz.com/nl-nl/album/111-years-of-deutsche-grammophon-claudio-abbado-myung-whun-chung-daniel-hope-ferdinand-leitner-luciano-pavarotti-andres-segovia/0002894778168",
		},
	}

	got := rankSearchResults(results, album, artists)
	if len(got) != 1 {
		t.Fatalf("expected only the artist-compatible edition, got %d candidates", len(got))
	}
	if !strings.HasSuffix(got[0].URL, "/0002894778168") {
		t.Fatalf("expected the six-artist Qobuz edition, got %q", got[0].URL)
	}
	if got[0].Score != len(artists) {
		t.Fatalf("expected all %d artist credits to match, got %d", len(artists), got[0].Score)
	}
}

func TestRankSearchResultsMatchesVariousArtistsCollectorEdition(t *testing.T) {
	album := "111 Years of Deutsche Grammophon: The Collectors’ Edition"
	results := []searchResult{
		{
			Position: 1,
			Name:     "111 Years of Deutsche Grammophon",
			URL:      "https://www.qobuz.com/nl-nl/album/111-years-of-deutsche-grammophon-various-artists/0002894778167",
		},
		{
			Position: 2,
			Name:     "111 Years of Deutsche Grammophon",
			URL:      "https://www.qobuz.com/nl-nl/album/111-years-of-deutsche-grammophon-claudio-abbado-myung-whun-chung-daniel-hope-ferdinand-leitner-luciano-pavarotti-andres-segovia/0002894778168",
		},
	}

	got := rankSearchResults(results, album, []string{"Various Artists"})
	if len(got) != 1 {
		t.Fatalf("expected only the Various Artists edition, got %d candidates", len(got))
	}
	if !strings.HasSuffix(got[0].URL, "/0002894778167") {
		t.Fatalf("expected the Various Artists Qobuz edition, got %q", got[0].URL)
	}
}

func TestRankSearchResultsPrefersExactTitleToUnconfirmedSubtitleMatch(t *testing.T) {
	results := []searchResult{
		{
			Position: 1,
			Name:     "A Different Album",
			URL:      "https://www.qobuz.com/nl-nl/album/a-different-album/other",
		},
		{
			Position: 2,
			Name:     "The Three Seasons of Antonio Vivaldi",
			URL:      "https://www.qobuz.com/nl-nl/album/the-three-seasons-of-antonio-vivaldi/valid",
		},
	}

	got := rankSearchResults(results, "The Three Seasons of Antonio Vivaldi", []string{"Giuliano Carmignola"})
	if len(got) != 1 {
		t.Fatalf("expected one exact-title candidate, got %d", len(got))
	}
	if !strings.HasSuffix(got[0].URL, "/valid") {
		t.Fatalf("unexpected candidate: %q", got[0].URL)
	}
}
