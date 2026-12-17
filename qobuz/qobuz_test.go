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
