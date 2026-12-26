package manager

import "fluxtorrent/internal/config"

// TorrentState mirrors common BitTorrent client states.
type TorrentState string

const (
	StateMetadata    TorrentState = "metadata"
	StateDownloading TorrentState = "downloading"
	StateSeeding     TorrentState = "seeding"
	StatePaused      TorrentState = "paused"
	StateQueued      TorrentState = "queued"
	StateChecking    TorrentState = "checking"
	StateComplete    TorrentState = "complete"
	StateError       TorrentState = "error"
)

type TorrentSummary struct {
	InfoHash       string       `json:"infoHash"`
	Name           string       `json:"name"`
	State          TorrentState `json:"state"`
	Progress       float64      `json:"progress"` // 0..100
	TotalSize      int64        `json:"totalSize"`
	Downloaded     int64        `json:"downloaded"`
	Uploaded       int64        `json:"uploaded"`
	Missing        int64        `json:"missing"`
	DownloadRate   float64      `json:"downloadRate"` // bytes/sec
	UploadRate     float64      `json:"uploadRate"`   // bytes/sec
	ETA            int64        `json:"eta"`          // seconds, -1 unknown
	Ratio          float64      `json:"ratio"`
	PeersActive    int          `json:"peersActive"`
	PeersTotal     int          `json:"peersTotal"`
	Seeders        int          `json:"seeders"`
	HalfOpen       int          `json:"halfOpen"`
	NumPieces      int          `json:"numPieces"`
	PiecesComplete int          `json:"piecesComplete"`
	Category       string       `json:"category"`
	Tags           []string     `json:"tags"`
	Sequential     bool         `json:"sequential"`
	ForceStart     bool         `json:"forceStart"`
	Paused         bool         `json:"paused"`
	HasMetadata    bool         `json:"hasMetadata"`
	AddedAt        int64        `json:"addedAt"`
	CompletedAt    int64        `json:"completedAt"`
	QueuePos       int          `json:"queuePos"`
	Error          string       `json:"error,omitempty"`
}

type FileItem struct {
	Index      int     `json:"index"`
	Path       string  `json:"path"`
	Length     int64   `json:"length"`
	Completed  int64   `json:"completed"`
	Progress   float64 `json:"progress"` // 0..100
	Priority   string  `json:"priority"` // "skip", "low", "normal", "high"
	Streamable bool    `json:"streamable"`
	MimeType   string  `json:"mimeType"`
}

type PeerItem struct {
	Addr         string  `json:"addr"`
	Network      string  `json:"network"`
	Discovery    string  `json:"discovery"`
	DownloadRate float64 `json:"downloadRate"`
	UploadRate   float64 `json:"uploadRate"`
	Downloaded   int64   `json:"downloaded"`
	Uploaded     int64   `json:"uploaded"`
	Progress     float64 `json:"progress"` // 0..100
	Pieces       int     `json:"pieces"`
}

type TrackerItem struct {
	URL  string `json:"url"`
	Tier int    `json:"tier"`
}

type TorrentDetail struct {
	TorrentSummary
	Comment    string        `json:"comment,omitempty"`
	CreatedBy  string        `json:"createdBy,omitempty"`
	PieceLen   int64         `json:"pieceLength"`
	SavePath   string        `json:"savePath"`
	MagnetURI  string        `json:"magnetUri"`
	IsPrivate  bool          `json:"isPrivate"`
	Files      []FileItem    `json:"files"`
	Peers      []PeerItem    `json:"peers"`
	Trackers   []TrackerItem `json:"trackers"`
	PieceMap   []int         `json:"pieceMap"` // 0=missing, 1=partial/hashing, 2=complete (downsampled <=240)
	Note       string        `json:"note,omitempty"`
	WastedRead int64         `json:"wastedRead"`
}

type SpeedPoint struct {
	Time         int64   `json:"time"`
	DownloadRate float64 `json:"downloadRate"`
	UploadRate   float64 `json:"uploadRate"`
}

type GlobalStats struct {
	DownloadRate        float64 `json:"downloadRate"`
	UploadRate          float64 `json:"uploadRate"`
	TotalDownloaded     int64   `json:"totalDownloaded"`
	TotalUploaded       int64   `json:"totalUploaded"`
	ActiveCount         int     `json:"activeCount"`
	DownloadingCount    int     `json:"downloadingCount"`
	SeedingCount        int     `json:"seedingCount"`
	PausedCount         int     `json:"pausedCount"`
	TotalCount          int     `json:"totalCount"`
	TotalPeers          int     `json:"totalPeers"`
	AltSpeedEnabled     bool    `json:"altSpeedEnabled"`
	SchedulerActive     bool    `json:"schedulerActive"`
	DownloadLimitBps    int64   `json:"downloadLimitBps"`
	UploadLimitBps      int64   `json:"uploadLimitBps"`
	DHTEnabled          bool    `json:"dhtEnabled"`
	ListenPort          int     `json:"listenPort"`
	FreeDiskBytes       uint64  `json:"freeDiskBytes"`
	TotalDiskBytes      uint64  `json:"totalDiskBytes"`
	UptimeSeconds       int64   `json:"uptimeSeconds"`
	EngineVersion       string  `json:"engineVersion"`
	DataDir             string  `json:"dataDir"`
}

type StateSnapshot struct {
	Stats    GlobalStats      `json:"stats"`
	History  []SpeedPoint     `json:"history"`
	Torrents []TorrentSummary `json:"torrents"`
	RSSFeeds []config.RSSFeed `json:"rssFeeds"`
}

type AddTorrentRequest struct {
	Magnet     string   `json:"magnet"`
	URL        string   `json:"url"`
	Category   string   `json:"category"`
	Tags       []string `json:"tags"`
	Sequential bool     `json:"sequential"`
	Start      *bool    `json:"start"`
	Trackers   []string `json:"trackers"`
	Name       string   `json:"name"`
	Note       string   `json:"note"`
}

type CreateTorrentRequest struct {
	SourcePath string   `json:"sourcePath"`
	Name       string   `json:"name"`
	Trackers   []string `json:"trackers"`
	Comment    string   `json:"comment"`
	PieceSize  int64    `json:"pieceSize"` // 0 = auto
	Private    bool     `json:"private"`
	AutoSeed   bool     `json:"autoSeed"`
}

type RSSPreviewItem struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	GUID        string `json:"guid"`
	PubDate     string `json:"pubDate"`
	Size        int64  `json:"size"`
	Matched     bool   `json:"matched"`
	AlreadySeen bool   `json:"alreadySeen"`
}
