package responses

import "time"

type ListenBrainzConfig struct {
	ListenBrainzUsername *string `xml:"listenBrainzUsername,attr" json:"listenBrainzUsername"`
	SyncFeedback         *bool   `xml:"syncFeedback,attr" json:"syncFeedback"`
	Scrobble             *bool   `xml:"scrobble,attr" json:"scrobble"`
}

type Recap struct {
	TotalDurationMS int64 `xml:"totalDurationMs,attr" json:"totalDurationMs"`
	SongCount       int   `xml:"songCount,attr" json:"songCount"`
	AlbumCount      int   `xml:"albumCount,attr" json:"albumCount"`
	ArtistCount     int   `xml:"artistCount,attr" json:"artistCount"`
}

type TopSongsRecap struct {
	Songs []*TopSongsRecapSong `xml:"song" json:"song"`
}

type TopSongsRecapSong struct {
	*Song
	TotalDurationMS int64 `xml:"totalDurationMs,attr" json:"totalDurationMs"`
}

type ServerStats struct {
	Version            string     `xml:"version,attr" json:"version"`
	StartedAt          time.Time  `xml:"startedAt,attr" json:"startedAt"`
	UptimeSeconds      int64      `xml:"uptimeSeconds,attr" json:"uptimeSeconds"`
	SongCount          int        `xml:"songCount,attr" json:"songCount"`
	UserCount          int        `xml:"userCount,attr" json:"userCount"`
	Scanning           bool       `xml:"scanning,attr" json:"scanning"`
	ScannedCount       int        `xml:"scannedCount,attr" json:"scannedCount"`
	FullScan           bool       `xml:"fullScan,attr" json:"fullScan"`
	ScanStartedAt      *time.Time `xml:"scanStartedAt,attr,omitempty" json:"scanStartedAt,omitempty"`
	LastScan           *time.Time `xml:"lastScan,attr,omitempty" json:"lastScan,omitempty"`
	GoroutineCount     int        `xml:"goroutineCount,attr" json:"goroutineCount"`
	HeapAllocBytes     uint64     `xml:"heapAllocBytes,attr" json:"heapAllocBytes"`
	MemorySysBytes     uint64     `xml:"memorySysBytes,attr" json:"memorySysBytes"`
}

type AppearsOn struct {
	Albums []*Album `xml:"album" json:"album"`
}

type AlbumVersions struct {
	Albums []*Album `xml:"album" json:"album"`
}

type Songs struct {
	Songs []*Song `xml:"song" json:"song"`
}

type QueueResponse struct {
	ID           string    `xml:"id,attr" json:"id"`
	Name         string    `xml:"name,attr" json:"name"`
	TrackCount   int       `xml:"trackCount,attr" json:"trackCount"`
	CurrentIndex int       `xml:"currentIndex,attr" json:"currentIndex"`
	Loop         bool      `xml:"loop,attr" json:"loop"`
	Revision     int64     `xml:"revision,attr" json:"revision"`
	Updated      time.Time `xml:"updated,attr" json:"updated"`
	Song         []*Song   `xml:"song,omitempty" json:"song,omitempty"`
}

type Queues struct {
	Queue []*QueueResponse `xml:"queue" json:"queue"`
}
