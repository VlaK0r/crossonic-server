package handlers

import (
	"testing"

	"github.com/juho05/crossonic-server/qobuz"
	"github.com/juho05/crossonic-server/theaudiodb"
)

func TestSelectAlbumDescriptionPrefersRussianTheAudioDB(t *testing.T) {
	external := &theaudiodb.Album{
		DescriptionRU: "Русское описание",
		Description:   "Generic description",
		DescriptionEN: "English description",
	}
	review := &qobuz.Review{
		Title: "Qobuz review",
		Text:  "Editorial text",
		URL:   "https://www.qobuz.com/nl-nl/album/example/id",
	}

	got, source := selectAlbumDescription(external, review)
	if got == nil || *got != "Русское описание" {
		t.Fatalf("expected Russian TheAudioDB description, got %v", got)
	}
	if source != albumDescriptionTheAudioDBRussian {
		t.Fatalf("unexpected source: %v", source)
	}
}

func TestSelectAlbumDescriptionPrefersQobuzOverGenericTheAudioDB(t *testing.T) {
	external := &theaudiodb.Album{
		Description:   "Generic description",
		DescriptionEN: "English description",
	}
	review := &qobuz.Review{
		Title: "Qobuz review",
		Text:  "Editorial text",
		URL:   "https://www.qobuz.com/nl-nl/album/example/id",
	}

	got, source := selectAlbumDescription(external, review)
	want := "Qobuz review\n\nEditorial text\n\nQobuz: https://www.qobuz.com/nl-nl/album/example/id"
	if got == nil || *got != want {
		t.Fatalf("expected Qobuz review, got %v", got)
	}
	if source != albumDescriptionQobuz {
		t.Fatalf("unexpected source: %v", source)
	}
}

func TestSelectAlbumDescriptionFallsBackToGenericTheAudioDB(t *testing.T) {
	external := &theaudiodb.Album{Description: "Generic description"}

	got, source := selectAlbumDescription(external, nil)
	if got == nil || *got != "Generic description" {
		t.Fatalf("expected generic TheAudioDB description, got %v", got)
	}
	if source != albumDescriptionTheAudioDBFallback {
		t.Fatalf("unexpected source: %v", source)
	}
}

func TestSelectAlbumDescriptionPrefersGenericBeforeEnglish(t *testing.T) {
	external := &theaudiodb.Album{
		Description:   "Generic description",
		DescriptionEN: "English description",
	}

	got, source := selectAlbumDescription(external, nil)
	if got == nil || *got != "Generic description" {
		t.Fatalf("expected generic description before English fallback, got %v", got)
	}
	if source != albumDescriptionTheAudioDBFallback {
		t.Fatalf("unexpected source: %v", source)
	}
}

func TestSelectAlbumDescriptionFallsBackToEnglishTheAudioDB(t *testing.T) {
	external := &theaudiodb.Album{DescriptionEN: "English description"}

	got, source := selectAlbumDescription(external, nil)
	if got == nil || *got != "English description" {
		t.Fatalf("expected English TheAudioDB description, got %v", got)
	}
	if source != albumDescriptionTheAudioDBFallback {
		t.Fatalf("unexpected source: %v", source)
	}
}

func TestSelectAlbumDescriptionReturnsNoDescriptionWhenSourcesAreEmpty(t *testing.T) {
	got, source := selectAlbumDescription(&theaudiodb.Album{}, nil)
	if got != nil {
		t.Fatalf("expected no description, got %q", *got)
	}
	if source != albumDescriptionNone {
		t.Fatalf("unexpected source: %v", source)
	}
}
