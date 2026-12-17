# Crossonic Server

Crossonic-Server is a Subsonic-compatible music server with the aim to support modern features of the [OpenSubsonic API](https://opensubsonic.netlify.app/) and custom extensions
for use with the [Crossonic client application](https://crossonic.org/app).

It works by scanning a directory containing your music files and making your music library available to [Crossonic](https://crossonic.org/app)
and all other (Open)Subsonic compatible clients, that can be used to browse
and stream your music on all your devices similar to popular streaming services.

## Installation 

Follow the [installation guide](https://crossonic.org/server/install).

## Features

- Robust library scanning
  - Takes MusicBrainz IDs into account
  - Stores crossonic song ID in the file metadata to prevent losing favorites/scrobbles when renaming files and/or changing metadata
  - Multiple artists/genres per song
  - Release groups, labels, disc subtitles, replay gain, lyrics, bpm, …
  - Incremental scanning (only scans files that have changed)
- Multi-user
  - Each with their own playlists, scrobbles, favorites, …
  - Add internet radio stations per user
- Multi-library support
  - Per-user access controls
  - Select multiple libraries simultaneously in the app
- ListenBrainz integration
  - Scrobbling
  - Two-way favorites sync
  - Configurable for each user
- Fetch album editorial reviews from [Qobuz](https://www.qobuz.com), with [TheAudioDB](https://www.theaudiodb.com) as a fallback; fetch artist images and biographies from TheAudioDB
- On-the-fly transcoding and caching
  - Configurable `format=` and `maxBitRate=` parameters
  - `raw`, `mp3`, `opus`, `vorbis`
- Receive scrobbles from clients (including playback duration)
- Proper handling of different release versions
- Compatible with your favorite (Open)Subsonic clients

TheAudioDB's free API key is used by default. Override it with `THEAUDIODB_API_KEY` when needed. The free API is limited to 30 requests per minute.


### Qobuz album reviews

Set `QOBUZ_COOKIE` to the value of the `Cookie` request header from an authenticated Qobuz website session.
The server searches the Qobuz website using the local album title and MusicBrainz artist credits, extracts
the editorial review from the album page, and appends the Qobuz page URL to the end of the description.
The integration uses Qobuz website HTML and does not call its private API.

For album descriptions, TheAudioDB's Russian text (`strDescriptionRU`) is preferred when present.
Otherwise, the server uses a Qobuz editorial review when available, then falls back to TheAudioDB's
generic description (`strDescription`) or English text (`strDescriptionEN`). Artist biographies
prefer TheAudioDB's Russian text (`strBiographyRU`), with the existing generic and English fields
as fallbacks. Without `QOBUZ_COOKIE`, album descriptions use TheAudioDB's Russian description when
available, followed by its generic or English description. The session cookie is secret, can expire,
and must be supplied through the server's environment or secret manager; do not commit it to the
repository. Existing external metadata cached before this provider-priority change is refreshed once;
subsequent successful lookups and confirmed misses are cached for 30 days.

### Automatic artist cover refresh

Automatic TheAudioDB artist cover synchronization is enabled by default. It starts
after the initial library scan, checks existing and new artists in the background,
and revisits each artist approximately every 30 days. It does not block server
startup or music playback.

On the first run, artists with no local image matching `ARTIST_IMAGE_PRIORITY`
are looked up in TheAudioDB. When a matching image is available, it replaces the
currently stored artist cover, including legacy covers that may be placeholders.
The previous cover is preserved as the first rollback copy at
`DATA_DIR/covers/.backups/theaudiodb/<artist-id>.original`. Local artist images
such as `artist.*` are never replaced. Artists without a TheAudioDB image keep
their existing cover.

New artists are picked up by the daily background scan. API requests are paced
centrally by the server to stay below TheAudioDB's free API rate limit. Refresh
state is stored in `DATA_DIR/covers/.theaudiodb-refresh`, so a restart resumes an
unfinished first pass rather than repeatedly downloading completed artists.

Set `THEAUDIODB_AUTO_REFRESH_ARTIST_COVERS=false` to disable background
synchronization. The admin CLI can still be used to manually refresh an artist
or the full library; it performs a dry run unless `--apply` is specified:

```sh
crossonic-admin refresh-artist-covers --artist "Michael Stern"
crossonic-admin refresh-artist-covers --artist "Michael Stern" --apply
crossonic-admin refresh-artist-covers --all
crossonic-admin refresh-artist-covers --all --apply
```

## Documentation

All documentation can be found on the [Crossonic website](https://crossonic.org/server).

Some useful links:
- [Installation](https://crossonic.org/server/install)
- [Configuration](https://crossonic.org/server/configuration)
- [Music library organization](https://crossonic.org/server/music-library)

## License

Copyright (c) 2024-2026 Julian Hofmann

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
