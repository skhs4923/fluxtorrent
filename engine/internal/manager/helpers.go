package manager

import "time"

// TorrentMetaFromUpload constructs persisted metadata from a multipart .torrent upload.
func TorrentMetaFromUpload(category string, tags []string, sequential bool, paused bool, name string, note string) persistedTorrent {
	if category == "" {
		category = "General"
	}
	return persistedTorrent{
		Category:   category,
		Tags:       cleanStrings(tags),
		Sequential: sequential,
		Paused:     paused,
		CustomName: name,
		Note:       note,
		AddedAt:    time.Now().Unix(),
	}
}
