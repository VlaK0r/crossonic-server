package handlers

import (
	"strings"

	"github.com/juho05/crossonic-server/qobuz"
	"github.com/juho05/crossonic-server/theaudiodb"
)

type albumDescriptionSource uint8

const (
	albumDescriptionNone albumDescriptionSource = iota
	albumDescriptionTheAudioDBRussian
	albumDescriptionQobuz
	albumDescriptionTheAudioDBFallback
)

// selectAlbumDescription prefers TheAudioDB's Russian text, then Qobuz's
// editorial review, and finally TheAudioDB's generic or English description.
func selectAlbumDescription(external *theaudiodb.Album, review *qobuz.Review) (*string, albumDescriptionSource) {
	if external != nil {
		if description := strings.TrimSpace(external.DescriptionRU); description != "" {
			return &description, albumDescriptionTheAudioDBRussian
		}
	}

	if review != nil {
		description := strings.TrimSpace(strings.Join([]string{
			review.Title,
			review.Text,
		}, "\n\n"))
		if description != "" {
			if reviewURL := strings.TrimSpace(review.URL); reviewURL != "" {
				description += "\n\nQobuz: " + reviewURL
			}
			return &description, albumDescriptionQobuz
		}
	}

	if external != nil {
		if description := external.DescriptionText(); description != "" {
			return &description, albumDescriptionTheAudioDBFallback
		}
	}

	return nil, albumDescriptionNone
}
