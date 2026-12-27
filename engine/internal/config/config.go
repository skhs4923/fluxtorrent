package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type ScheduleRule struct {
	Enabled  bool  `json:"enabled"`
	Days     []int `json:"days"`     // 0=Sun..6=Sat
	StartMin int   `json:"startMin"` // minutes from midnight
	EndMin   int   `json:"endMin"`
}

type RSSFeed struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Enabled     bool     `json:"enabled"`
	IntervalMin int      `json:"intervalMin"`
	IncludeRe   string   `json:"includeRegex"`
	ExcludeRe   string   `json:"excludeRegex"`
	Category    string   `json:"category"`
	AutoStart   bool     `json:"autoStart"`
	LastCheck   int64    `json:"lastCheck"`
	LastError   string   `json:"lastError,omitempty"`
	SeenGUIDs   []string `json:"seenGuids,omitempty"`
}

type SearchIndexer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	APIKey  string `json:"apiKey,omitempty"`
	Type    string `json:"type"` // "torznab" or "rss"
	Enabled bool   `json:"enabled"`
}

type Config struct {
	DataDir             string       `json:"dataDir"`
	StateDir            string       `json:"stateDir"`
	ListenPort          int          `json:"listenPort"`
	DownloadLimitBps    int64        `json:"downloadLimitBps"`    // 0 = unlimited
	UploadLimitBps      int64        `json:"uploadLimitBps"`      // 0 = unlimited
	AltDownloadLimitBps int64        `json:"altDownloadLimitBps"` // bytes/sec
	AltUploadLimitBps   int64        `json:"altUploadLimitBps"`   // bytes/sec
	AltSpeedEnabled     bool         `json:"altSpeedEnabled"`
	Scheduler           ScheduleRule `json:"scheduler"`

	DHTEnabled        bool   `json:"dhtEnabled"`
	PEXEnabled        bool   `json:"pexEnabled"`
	UTPEnabled        bool   `json:"utpEnabled"`
	TCPEnabled        bool   `json:"tcpEnabled"`
	WebSeedsEnabled   bool   `json:"webSeedsEnabled"`
	WebTorrentEnabled bool   `json:"webTorrentEnabled"`
	IPv6Enabled       bool   `json:"ipv6Enabled"`
	EncryptionMode    string `json:"encryptionMode"` // "prefer", "require", "disable"
	SeedEnabled       bool   `json:"seedEnabled"`

	MaxActiveDownloads int             `json:"maxActiveDownloads"`
	MaxActiveUploads   int             `json:"maxActiveUploads"`
	MaxRatio           float64         `json:"maxRatio"`       // 0 = unlimited
	MaxSeedMinutes     int             `json:"maxSeedMinutes"` // 0 = unlimited
	MaxConnsPerTorrent int             `json:"maxConnsPerTorrent"`
	Categories         []string        `json:"categories"`
	DefaultTrackers    []string        `json:"defaultTrackers"`
	RSSFeeds           []RSSFeed       `json:"rssFeeds"`
	SearchIndexers     []SearchIndexer `json:"searchIndexers"`

	AuthEnabled  bool   `json:"authEnabled"`
	AuthUsername string `json:"authUsername"`
	AuthPassword string `json:"authPassword,omitempty"` // stored only if AuthEnabled
	APIToken     string `json:"apiToken,omitempty"`
}

func Default(baseDir string) *Config {
	dataDir := filepath.Join(baseDir, "downloads")
	stateDir := filepath.Join(baseDir, "state")
	return &Config{
		DataDir:             dataDir,
		StateDir:            stateDir,
		ListenPort:          42069,
		DownloadLimitBps:    0,
		UploadLimitBps:      0,
		AltDownloadLimitBps: 512 * 1024,
		AltUploadLimitBps:   128 * 1024,
		AltSpeedEnabled:     false,
		Scheduler: ScheduleRule{
			Enabled:  false,
			Days:     []int{1, 2, 3, 4, 5},
			StartMin: 9 * 60,
			EndMin:   18 * 60,
		},
		DHTEnabled:         true,
		PEXEnabled:         true,
		UTPEnabled:         true,
		TCPEnabled:         true,
		WebSeedsEnabled:    true,
		WebTorrentEnabled:  true,
		IPv6Enabled:        true,
		EncryptionMode:     "prefer",
		SeedEnabled:        true,
		MaxActiveDownloads: 5,
		MaxActiveUploads:   5,
		MaxRatio:           0,
		MaxSeedMinutes:     0,
		MaxConnsPerTorrent: 80,
		Categories:         []string{"General", "Linux & OS", "Datasets", "Media", "Backups", "Archives"},
		DefaultTrackers:    []string{},
		RSSFeeds:           []RSSFeed{},
		SearchIndexers:     []SearchIndexer{},
		AuthEnabled:        false,
		AuthUsername:       "admin",
		APIToken:           "",
	}
}

func GenerateToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type Store struct {
	mu   sync.RWMutex
	path string
	cfg  *Config
}

func LoadStore(path string, baseDir string) (*Store, error) {
	cfg := Default(baseDir)
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	}
	if cfg.DataDir == "" {
		cfg.DataDir = filepath.Join(baseDir, "downloads")
	}
	if cfg.StateDir == "" {
		cfg.StateDir = filepath.Join(baseDir, "state")
	}
	if len(cfg.Categories) == 0 {
		cfg.Categories = []string{"General", "Linux & OS", "Datasets", "Media", "Backups", "Archives"}
	}
	if cfg.MaxConnsPerTorrent <= 0 {
		cfg.MaxConnsPerTorrent = 80
	}
	s := &Store{path: path, cfg: cfg}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.StateDir, 0o755); err != nil {
		return nil, err
	}
	_ = s.Save()
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.cfg
	cp.Categories = append([]string(nil), s.cfg.Categories...)
	cp.DefaultTrackers = append([]string(nil), s.cfg.DefaultTrackers...)
	cp.Scheduler.Days = append([]int(nil), s.cfg.Scheduler.Days...)
	cp.RSSFeeds = make([]RSSFeed, len(s.cfg.RSSFeeds))
	for i, f := range s.cfg.RSSFeeds {
		f.SeenGUIDs = append([]string(nil), f.SeenGUIDs...)
		cp.RSSFeeds[i] = f
	}
	return cp
}

func (s *Store) Update(fn func(c *Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.cfg)
	return s.saveLocked()
}

func (s *Store) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
