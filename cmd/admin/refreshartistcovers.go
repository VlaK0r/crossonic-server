package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/juho05/crossonic-server/artistcovers"
	"github.com/juho05/crossonic-server/config"
	"github.com/juho05/crossonic-server/repos"
	"github.com/juho05/crossonic-server/theaudiodb"
)

func refreshArtistCovers(args []string, db repos.DB, conf config.Config) error {
	flags := flag.NewFlagSet("refresh-artist-covers", flag.ContinueOnError)
	all := flags.Bool("all", false, "refresh all artists")
	artistName := flags.String("artist", "", "refresh one artist by exact name")
	apply := flags.Bool("apply", false, "write downloaded images (default: dry run)")
	if err := flags.Parse(args[2:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	mode := "DRY RUN — no files will be changed"
	if *apply {
		mode = "APPLY — matching images will be backed up and replaced"
	}
	fmt.Printf("Artist cover refresh: %s\n", mode)

	stats, err := artistcovers.Refresh(
		context.Background(),
		db,
		conf,
		theaudiodb.New(conf.TheAudioDBApiKey),
		nil,
		artistcovers.RefreshOptions{
			All:        *all,
			ArtistName: *artistName,
			Force:      true,
			DryRun:     !*apply,
		},
	)
	if err != nil {
		return err
	}

	fmt.Printf("Artists selected: %d\n", stats.Selected)
	for _, name := range stats.PlannedArtists {
		fmt.Printf("WOULD QUERY TheAudioDB: %s\n", name)
	}
	fmt.Printf("\nSummary: checked=%d updated=%d local_images_skipped=%d not_found=%d not_due=%d errors=%d\n",
		stats.Checked, stats.Updated, stats.LocalSkip, stats.NotFound, stats.NotDue, stats.Failed)
	if *apply && stats.Updated > 0 {
		fmt.Println("Restart crossonic-server so its in-memory cover cache is reloaded.")
	}
	if stats.Failed > 0 {
		return fmt.Errorf("artist cover refresh completed with %d error(s)", stats.Failed)
	}
	return nil
}
