package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/juho05/crossonic-server/repos"
	"github.com/stretchr/testify/require"
)

func TestGetTopSongsByDurationPutsUnknownDurationsLast(t *testing.T) {
	db, _ := thSetupDatabase(t)
	ctx := context.Background()
	user := thCreateUser(t, db)
	folderID := thCreateMusicFolder(t, db, user)

	unknownDurationSongID := thCreateSong(t, db, nil, folderID)
	knownDurationSongID := thCreateSong(t, db, nil, folderID)

	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0)
	listenedAt := start.Add(time.Hour)

	err := db.Scrobble().CreateMultiple(ctx, []repos.CreateScrobbleParams{
		{
			User:         user,
			SongID:       unknownDurationSongID,
			Time:         listenedAt,
			SongDuration: repos.NewDurationMS(180_000),
			NowPlaying:   false,
		},
		{
			User:         user,
			SongID:       knownDurationSongID,
			Time:         listenedAt.Add(time.Minute),
			SongDuration: repos.NewDurationMS(180_000),
			Duration: repos.NullDurationMS{
				Duration: repos.NewDurationMS(60_000),
				Valid:    true,
			},
			NowPlaying: false,
		},
	})
	require.NoError(t, err)

	limit := 10
	songs, err := db.Scrobble().GetTopSongsByDuration(
		ctx,
		user,
		start,
		end,
		repos.Paginate{Limit: &limit},
		repos.IncludeSongInfoBare(),
	)
	require.NoError(t, err)
	require.Len(t, songs, 2)

	require.Equal(t, knownDurationSongID, songs[0].ID)
	require.EqualValues(t, 60_000, songs[0].TotalDuration.Millis())

	require.Equal(t, unknownDurationSongID, songs[1].ID)
	require.Zero(t, songs[1].TotalDuration.Millis())
}
