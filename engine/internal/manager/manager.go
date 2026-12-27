package manager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/types"
	"golang.org/x/time/rate"

	"fluxtorrent/internal/config"
)

const EngineVersion = "1.3.1"

type persistedTorrent struct {
	InfoHash       string            `json:"infoHash"`
	Magnet         string            `json:"magnet,omitempty"`
	HasTorrentFile bool              `json:"hasTorrentFile"`
	CustomName     string            `json:"customName,omitempty"`
	Category       string            `json:"category"`
	Tags           []string          `json:"tags,omitempty"`
	Note           string            `json:"note,omitempty"`
	Sequential     bool              `json:"sequential"`
	ForceStart     bool              `json:"forceStart"`
	Paused         bool              `json:"paused"`
	AddedAt        int64             `json:"addedAt"`
	CompletedAt    int64             `json:"completedAt"`
	QueuePos       int               `json:"queuePos"`
	FilePriorities map[int]string    `json:"filePriorities,omitempty"`
	ExtraTrackers  []string          `json:"extraTrackers,omitempty"`
}

type managedTorrent struct {
	t        *torrent.Torrent
	meta     persistedTorrent
	lastRead int64
	lastSent int64
	dlRate   float64
	ulRate   float64
	checking bool
	errMsg   string
}

type Manager struct {
	cfgStore *config.Store
	client   *torrent.Client
	dlLimit  *rate.Limiter
	ulLimit  *rate.Limiter

	mu        sync.RWMutex
	torrents  map[string]*managedTorrent
	history   []SpeedPoint
	startedAt time.Time
	lastTick  time.Time
	lastRSS   map[string]time.Time
	stopCh    chan struct{}
	wg        sync.WaitGroup

	// Listeners receive JSON snapshots every second.
	subMu sync.RWMutex
	subs  map[chan StateSnapshot]struct{}
}

func New(cfgStore *config.Store) (*Manager, error) {
	c := cfgStore.Get()

	dlLim := rate.NewLimiter(rate.Inf, 1<<20)
	ulLim := rate.NewLimiter(rate.Inf, 1<<20)

	tc := torrent.NewDefaultClientConfig()
	tc.DataDir = c.DataDir
	tc.ListenPort = c.ListenPort
	tc.NoDHT = !c.DHTEnabled
	tc.DisablePEX = !c.PEXEnabled
	tc.DisableUTP = !c.UTPEnabled
	tc.DisableTCP = !c.TCPEnabled
	tc.DisableWebseeds = !c.WebSeedsEnabled
	tc.DisableWebtorrent = !c.WebTorrentEnabled
	tc.DisableIPv6 = !c.IPv6Enabled
	tc.Seed = c.SeedEnabled
	tc.EstablishedConnsPerTorrent = c.MaxConnsPerTorrent
	tc.DownloadRateLimiter = dlLim
	tc.UploadRateLimiter = ulLim
	switch c.EncryptionMode {
	case "require":
		tc.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: true}
	case "disable":
		tc.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{Preferred: false, RequirePreferred: false}
	default:
		tc.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{Preferred: true, RequirePreferred: false}
	}

	cl, err := torrent.NewClient(tc)
	if err != nil {
		return nil, fmt.Errorf("create torrent client: %w", err)
	}

	m := &Manager{
		cfgStore:  cfgStore,
		client:    cl,
		dlLimit:   dlLim,
		ulLimit:   ulLim,
		torrents:  make(map[string]*managedTorrent),
		history:   make([]SpeedPoint, 0, 60),
		startedAt: time.Now(),
		lastTick:  time.Now(),
		lastRSS:   make(map[string]time.Time),
		stopCh:    make(chan struct{}),
		subs:      make(map[chan StateSnapshot]struct{}),
	}

	if err := os.MkdirAll(filepath.Join(c.StateDir, "torrents"), 0o755); err != nil {
		cl.Close()
		return nil, err
	}

	m.applySpeedLimits(c)
	m.restoreState()

	m.wg.Add(1)
	go m.loop()

	return m, nil
}

func (m *Manager) Close() {
	select {
	case <-m.stopCh:
		return
	default:
		close(m.stopCh)
	}
	m.wg.Wait()
	_ = m.saveState()
	m.client.Close()
}

func (m *Manager) Subscribe() chan StateSnapshot {
	ch := make(chan StateSnapshot, 4)
	m.subMu.Lock()
	m.subs[ch] = struct{}{}
	m.subMu.Unlock()
	return ch
}

func (m *Manager) Unsubscribe(ch chan StateSnapshot) {
	m.subMu.Lock()
	delete(m.subs, ch)
	m.subMu.Unlock()
	close(ch)
}

func (m *Manager) broadcast(snap StateSnapshot) {
	m.subMu.RLock()
	defer m.subMu.RUnlock()
	for ch := range m.subs {
		select {
		case ch <- snap:
		default:
		}
	}
}

func (m *Manager) loop() {
	defer m.wg.Done()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	saveCounter := 0
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			m.tick(now)
			saveCounter++
			if saveCounter%15 == 0 {
				_ = m.saveState()
			}
			m.maybePollRSS(now)
		}
	}
}

func (m *Manager) isSchedulerActive(c config.Config, now time.Time) bool {
	if !c.Scheduler.Enabled {
		return false
	}
	wd := int(now.Weekday())
	dayMatch := false
	for _, d := range c.Scheduler.Days {
		if d == wd {
			dayMatch = true
			break
		}
	}
	if !dayMatch {
		return false
	}
	mins := now.Hour()*60 + now.Minute()
	start, end := c.Scheduler.StartMin, c.Scheduler.EndMin
	if start <= end {
		return mins >= start && mins < end
	}
	// Overnight window (e.g., 22:00 -> 06:00)
	return mins >= start || mins < end
}

func (m *Manager) applySpeedLimits(c config.Config) {
	useAlt := c.AltSpeedEnabled || m.isSchedulerActive(c, time.Now())
	var dl, ul int64
	if useAlt {
		dl = c.AltDownloadLimitBps
		ul = c.AltUploadLimitBps
	} else {
		dl = c.DownloadLimitBps
		ul = c.UploadLimitBps
	}
	if dl <= 0 {
		m.dlLimit.SetLimit(rate.Inf)
		m.dlLimit.SetBurst(1 << 20)
	} else {
		burst := int(dl)
		if burst < 32*1024 {
			burst = 32 * 1024
		}
		m.dlLimit.SetLimit(rate.Limit(dl))
		m.dlLimit.SetBurst(burst)
	}
	if ul <= 0 {
		m.ulLimit.SetLimit(rate.Inf)
		m.ulLimit.SetBurst(1 << 20)
	} else {
		burst := int(ul)
		if burst < 32*1024 {
			burst = 32 * 1024
		}
		m.ulLimit.SetLimit(rate.Limit(ul))
		m.ulLimit.SetBurst(burst)
	}
}

func (m *Manager) tick(now time.Time) {
	c := m.cfgStore.Get()
	m.applySpeedLimits(c)

	m.mu.Lock()
	elapsed := now.Sub(m.lastTick).Seconds()
	if elapsed <= 0 {
		elapsed = 1
	}
	m.lastTick = now

	var totalDlRate, totalUlRate float64
	var activeDownloads, activeUploads int

	// Order by queuePos for deterministic queue enforcement.
	list := make([]*managedTorrent, 0, len(m.torrents))
	for _, mt := range m.torrents {
		list = append(list, mt)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].meta.QueuePos == list[j].meta.QueuePos {
			return list[i].meta.AddedAt < list[j].meta.AddedAt
		}
		return list[i].meta.QueuePos < list[j].meta.QueuePos
	})

	for _, mt := range list {
		st := mt.t.Stats()
		readNow := st.BytesReadData.Int64()
		sentNow := st.BytesWrittenData.Int64()
		dRead := readNow - mt.lastRead
		dSent := sentNow - mt.lastSent
		if dRead < 0 {
			dRead = 0
		}
		if dSent < 0 {
			dSent = 0
		}
		mt.lastRead = readNow
		mt.lastSent = sentNow

		mt.dlRate = float64(dRead) / elapsed
		mt.ulRate = float64(dSent) / elapsed
		totalDlRate += mt.dlRate
		totalUlRate += mt.ulRate

		// Record completion timestamp & enforce ratio / seed time caps.
		if mt.t.Info() != nil && mt.t.BytesMissing() == 0 && mt.t.Length() > 0 {
			if mt.meta.CompletedAt == 0 {
				mt.meta.CompletedAt = now.Unix()
			}
			if !mt.meta.Paused && !mt.meta.ForceStart && c.SeedEnabled {
				ratio := 0.0
				if mt.t.Length() > 0 {
					ratio = float64(sentNow) / float64(mt.t.Length())
				}
				hitRatio := c.MaxRatio > 0 && ratio >= c.MaxRatio
				hitTime := c.MaxSeedMinutes > 0 && (now.Unix()-mt.meta.CompletedAt) >= int64(c.MaxSeedMinutes)*60
				if hitRatio || hitTime {
					mt.meta.Paused = true
					m.applyTorrentStateLocked(mt, c)
				}
			}
		}

		// Apply sequential sliding piece priority window when downloading.
		if mt.meta.Sequential && !mt.meta.Paused && mt.t.Info() != nil && mt.t.BytesMissing() > 0 {
			applySequentialPriorities(mt.t)
		}

		if !mt.meta.Paused && mt.t.Info() != nil {
			if mt.t.BytesMissing() > 0 {
				activeDownloads++
			} else if c.SeedEnabled {
				activeUploads++
			}
		}
	}

	m.history = append(m.history, SpeedPoint{
		Time:         now.Unix(),
		DownloadRate: totalDlRate,
		UploadRate:   totalUlRate,
	})
	if len(m.history) > 60 {
		m.history = m.history[len(m.history)-60:]
	}
	m.mu.Unlock()

	snap := m.Snapshot()
	m.broadcast(snap)
}

func applySequentialPriorities(t *torrent.Torrent) {
	numPieces := t.NumPieces()
	window := 12
	assigned := 0
	for i := 0; i < numPieces && assigned < window; i++ {
		ps := t.PieceState(i)
		if ps.Complete {
			continue
		}
		p := t.Piece(i)
		switch {
		case assigned == 0:
			p.SetPriority(types.PiecePriorityNow)
		case assigned < 4:
			p.SetPriority(types.PiecePriorityReadahead)
		default:
			p.SetPriority(types.PiecePriorityHigh)
		}
		assigned++
	}
}

func (m *Manager) applyTorrentStateLocked(mt *managedTorrent, c config.Config) {
	if mt.meta.Paused {
		mt.t.DisallowDataDownload()
		mt.t.DisallowDataUpload()
		mt.t.SetMaxEstablishedConns(0)
		return
	}
	mt.t.SetMaxEstablishedConns(c.MaxConnsPerTorrent)
	mt.t.AllowDataDownload()
	if c.SeedEnabled {
		mt.t.AllowDataUpload()
	} else {
		mt.t.DisallowDataUpload()
	}
	if mt.t.Info() != nil {
		applyFilePriorities(mt.t, mt.meta.FilePriorities)
	}
}

func applyFilePriorities(t *torrent.Torrent, prios map[int]string) {
	files := t.Files()
	if len(files) == 0 {
		return
	}
	for i, f := range files {
		mode := "normal"
		if prios != nil {
			if v, ok := prios[i]; ok {
				mode = v
			}
		}
		switch mode {
		case "skip", "none":
			f.SetPriority(types.PiecePriorityNone)
		case "high":
			f.SetPriority(types.PiecePriorityHigh)
		default:
			f.SetPriority(types.PiecePriorityNormal)
		}
	}
}

func (m *Manager) registerTorrent(t *torrent.Torrent, meta persistedTorrent, rawTorrent []byte) {
	c := m.cfgStore.Get()
	hash := t.InfoHash().HexString()
	meta.InfoHash = hash
	if meta.Category == "" {
		meta.Category = "General"
	}
	if meta.AddedAt == 0 {
		meta.AddedAt = time.Now().Unix()
	}

	if len(rawTorrent) > 0 {
		p := filepath.Join(c.StateDir, "torrents", hash+".torrent")
		if err := os.WriteFile(p, rawTorrent, 0o644); err == nil {
			meta.HasTorrentFile = true
		}
	}

	if len(meta.ExtraTrackers) > 0 {
		tiers := make([][]string, 0, len(meta.ExtraTrackers))
		for _, tr := range meta.ExtraTrackers {
			tr = strings.TrimSpace(tr)
			if tr != "" {
				tiers = append(tiers, []string{tr})
			}
		}
		if len(tiers) > 0 {
			t.AddTrackers(tiers)
		}
	}

	mt := &managedTorrent{t: t, meta: meta}
	m.mu.Lock()
	if meta.QueuePos == 0 {
		meta.QueuePos = len(m.torrents) + 1
		mt.meta.QueuePos = meta.QueuePos
	}
	m.torrents[hash] = mt
	m.applyTorrentStateLocked(mt, c)
	m.mu.Unlock()

	// Once metadata resolves, apply file priorities and start downloading unless paused.
	go func() {
		select {
		case <-t.GotInfo():
			// Save metainfo file if we came from magnet.
			mi := t.Metainfo()
			var buf bytes.Buffer
			if err := mi.Write(&buf); err == nil {
				p := filepath.Join(c.StateDir, "torrents", hash+".torrent")
				if err := os.WriteFile(p, buf.Bytes(), 0o644); err == nil {
					m.mu.Lock()
					if cur, ok := m.torrents[hash]; ok {
						cur.meta.HasTorrentFile = true
					}
					m.mu.Unlock()
				}
			}
			m.mu.Lock()
			if cur, ok := m.torrents[hash]; ok {
				m.applyTorrentStateLocked(cur, m.cfgStore.Get())
			}
			m.mu.Unlock()
			_ = m.saveState()
		case <-m.stopCh:
		}
	}()

	_ = m.saveState()
}

func (m *Manager) AddFromRequest(ctx context.Context, req AddTorrentRequest) (TorrentSummary, error) {
	c := m.cfgStore.Get()
	start := true
	if req.Start != nil {
		start = *req.Start
	}
	extraTrackers := append([]string(nil), c.DefaultTrackers...)
	extraTrackers = append(extraTrackers, req.Trackers...)

	meta := persistedTorrent{
		Magnet:        strings.TrimSpace(req.Magnet),
		CustomName:    strings.TrimSpace(req.Name),
		Category:      strings.TrimSpace(req.Category),
		Tags:          cleanStrings(req.Tags),
		Note:          strings.TrimSpace(req.Note),
		Sequential:    req.Sequential,
		Paused:        !start,
		AddedAt:       time.Now().Unix(),
		ExtraTrackers: cleanStrings(extraTrackers),
	}

	rawURL := strings.TrimSpace(req.URL)
	if rawURL != "" {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err == nil {
			httpReq.Header.Set("User-Agent", "FluxTorrent/"+EngineVersion)
			resp, doErr := (&http.Client{Timeout: 30 * time.Second}).Do(httpReq)
			if doErr == nil {
				raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
				resp.Body.Close()
				if resp.StatusCode < 400 && readErr == nil && len(raw) > 0 && raw[0] == 'd' {
					if sum, addErr := m.AddFromBytes(raw, meta); addErr == nil {
						return sum, nil
					} else if meta.Magnet == "" {
						return TorrentSummary{}, addErr
					}
				} else if meta.Magnet == "" {
					if resp.StatusCode >= 400 {
						return TorrentSummary{}, fmt.Errorf("HTTP %d fetching .torrent URL", resp.StatusCode)
					}
					if readErr != nil {
						return TorrentSummary{}, readErr
					}
					return TorrentSummary{}, errors.New("URL did not return a valid .torrent file")
				}
			} else if meta.Magnet == "" {
				return TorrentSummary{}, fmt.Errorf("fetch .torrent URL: %w", doErr)
			}
		} else if meta.Magnet == "" {
			return TorrentSummary{}, err
		}
	}

	if meta.Magnet != "" {
		if !strings.HasPrefix(strings.ToLower(meta.Magnet), "magnet:?") {
			return TorrentSummary{}, errors.New("invalid magnet URI (must start with magnet:?)")
		}
		t, err := m.client.AddMagnet(meta.Magnet)
		if err != nil {
			return TorrentSummary{}, fmt.Errorf("add magnet: %w", err)
		}
		m.registerTorrent(t, meta, nil)
		return m.getSummary(t.InfoHash().HexString())
	}

	return TorrentSummary{}, errors.New("provide a magnet URI, .torrent file, or .torrent URL")
}

func (m *Manager) AddFromBytes(raw []byte, meta persistedTorrent) (TorrentSummary, error) {
	mi, err := metainfo.Load(bytes.NewReader(raw))
	if err != nil {
		return TorrentSummary{}, fmt.Errorf("invalid .torrent file: %w", err)
	}
	t, err := m.client.AddTorrent(mi)
	if err != nil {
		return TorrentSummary{}, fmt.Errorf("add torrent: %w", err)
	}
	m.registerTorrent(t, meta, raw)
	return m.getSummary(t.InfoHash().HexString())
}

func (m *Manager) CreateTorrent(req CreateTorrentRequest) (string, []byte, error) {
	src := filepath.Clean(strings.TrimSpace(req.SourcePath))
	if src == "" {
		return "", nil, errors.New("sourcePath is required")
	}
	stat, err := os.Stat(src)
	if err != nil {
		return "", nil, fmt.Errorf("stat sourcePath: %w", err)
	}

	pieceLen := req.PieceSize
	if pieceLen <= 0 {
		pieceLen = 256 * 1024
		if stat.IsDir() {
			pieceLen = 512 * 1024
		}
	}

	priv := req.Private
	info := metainfo.Info{
		PieceLength: pieceLen,
		Private:     &priv,
	}
	if err := info.BuildFromFilePath(src); err != nil {
		return "", nil, fmt.Errorf("build torrent info: %w", err)
	}
	if strings.TrimSpace(req.Name) != "" {
		info.Name = strings.TrimSpace(req.Name)
	}

	mi := metainfo.MetaInfo{
		Comment:      strings.TrimSpace(req.Comment),
		CreatedBy:    "FluxTorrent/" + EngineVersion,
		CreationDate: time.Now().Unix(),
	}
	trackers := cleanStrings(req.Trackers)
	if len(trackers) > 0 {
		mi.Announce = trackers[0]
		list := make(metainfo.AnnounceList, 0, len(trackers))
		for _, tr := range trackers {
			list = append(list, []string{tr})
		}
		mi.AnnounceList = list
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		return "", nil, err
	}
	mi.InfoBytes = infoBytes

	var buf bytes.Buffer
	if err := mi.Write(&buf); err != nil {
		return "", nil, err
	}
	raw := buf.Bytes()
	hash := mi.HashInfoBytes().HexString()

	if req.AutoSeed {
		c := m.cfgStore.Get()
		dest := filepath.Join(c.DataDir, filepath.Clean(info.Name))
		if filepath.Clean(src) != filepath.Clean(dest) {
			_ = copyPath(src, dest)
		}
		if _, addErr := m.AddFromBytes(raw, persistedTorrent{
			Category:      "Backups",
			AddedAt:       time.Now().Unix(),
			CompletedAt:   time.Now().Unix(),
			ExtraTrackers: trackers,
		}); addErr == nil {
			_ = m.Recheck(hash)
		}
	}
	return hash, raw, nil
}

func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return filepath.Walk(src, func(p string, fi os.FileInfo, wErr error) error {
			if wErr != nil {
				return wErr
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			target := filepath.Join(dst, rel)
			if fi.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			return copyFile(p, target)
		})
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func (m *Manager) Pause(hash string) error {
	c := m.cfgStore.Get()
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	mt.meta.Paused = true
	mt.meta.ForceStart = false
	m.applyTorrentStateLocked(mt, c)
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) Resume(hash string, force bool) error {
	c := m.cfgStore.Get()
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	mt.meta.Paused = false
	mt.meta.ForceStart = force
	m.applyTorrentStateLocked(mt, c)
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) PauseAll() error {
	c := m.cfgStore.Get()
	m.mu.Lock()
	for _, mt := range m.torrents {
		mt.meta.Paused = true
		mt.meta.ForceStart = false
		m.applyTorrentStateLocked(mt, c)
	}
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) ResumeAll() error {
	c := m.cfgStore.Get()
	m.mu.Lock()
	for _, mt := range m.torrents {
		mt.meta.Paused = false
		m.applyTorrentStateLocked(mt, c)
	}
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) SetSequential(hash string, enabled bool) error {
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	mt.meta.Sequential = enabled
	if enabled && !mt.meta.Paused && mt.t.Info() != nil {
		applySequentialPriorities(mt.t)
	} else if mt.t.Info() != nil {
		applyFilePriorities(mt.t, mt.meta.FilePriorities)
	}
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) SetFilePriority(hash string, fileIndex int, priority string) error {
	p := strings.ToLower(strings.TrimSpace(priority))
	if p != "skip" && p != "none" && p != "low" && p != "normal" && p != "high" {
		return errors.New("priority must be skip, low, normal, or high")
	}
	if p == "none" {
		p = "skip"
	}
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	if mt.meta.FilePriorities == nil {
		mt.meta.FilePriorities = make(map[int]string)
	}
	mt.meta.FilePriorities[fileIndex] = p
	if mt.t.Info() != nil {
		files := mt.t.Files()
		if fileIndex < 0 || fileIndex >= len(files) {
			m.mu.Unlock()
			return errors.New("file index out of range")
		}
		switch p {
		case "skip":
			files[fileIndex].SetPriority(types.PiecePriorityNone)
		case "high":
			files[fileIndex].SetPriority(types.PiecePriorityHigh)
		default:
			files[fileIndex].SetPriority(types.PiecePriorityNormal)
		}
	}
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) UpdateMeta(hash string, category string, tags []string, name string, note string) error {
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	if strings.TrimSpace(category) != "" {
		mt.meta.Category = strings.TrimSpace(category)
	}
	if tags != nil {
		mt.meta.Tags = cleanStrings(tags)
	}
	if name != "" {
		mt.meta.CustomName = strings.TrimSpace(name)
	}
	mt.meta.Note = strings.TrimSpace(note)
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) AddTrackers(hash string, trackers []string) error {
	cleaned := cleanStrings(trackers)
	if len(cleaned) == 0 {
		return errors.New("no trackers provided")
	}
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	tiers := make([][]string, 0, len(cleaned))
	for _, tr := range cleaned {
		tiers = append(tiers, []string{tr})
		mt.meta.ExtraTrackers = append(mt.meta.ExtraTrackers, tr)
	}
	mt.meta.ExtraTrackers = cleanStrings(mt.meta.ExtraTrackers)
	mt.t.AddTrackers(tiers)
	m.mu.Unlock()
	return m.saveState()
}

func (m *Manager) Recheck(hash string) error {
	m.mu.Lock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	if mt.t.Info() == nil {
		m.mu.Unlock()
		return errors.New("metadata not available yet")
	}
	mt.checking = true
	t := mt.t
	m.mu.Unlock()

	go func() {
		err := t.VerifyDataContext(context.Background())
		m.mu.Lock()
		if cur, ok := m.torrents[strings.ToLower(hash)]; ok {
			cur.checking = false
			if err != nil {
				cur.errMsg = err.Error()
			} else {
				cur.errMsg = ""
			}
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *Manager) Delete(hash string, deleteFiles bool) error {
	c := m.cfgStore.Get()
	key := strings.ToLower(hash)
	m.mu.Lock()
	mt, ok := m.torrents[key]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	name := ""
	if info := mt.t.Info(); info != nil {
		name = info.Name
	}
	mt.t.Drop()
	delete(m.torrents, key)
	m.mu.Unlock()

	_ = os.Remove(filepath.Join(c.StateDir, "torrents", key+".torrent"))
	if deleteFiles && name != "" {
		target := filepath.Join(c.DataDir, filepath.Clean(name))
		if strings.HasPrefix(target, filepath.Clean(c.DataDir)+string(os.PathSeparator)) {
			_ = os.RemoveAll(target)
		}
	}
	return m.saveState()
}

func (m *Manager) OpenFileReader(hash string, fileIndex int) (torrent.Reader, FileItem, error) {
	m.mu.RLock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	m.mu.RUnlock()
	if !ok {
		return nil, FileItem{}, os.ErrNotExist
	}
	if mt.t.Info() == nil {
		return nil, FileItem{}, errors.New("metadata not ready")
	}
	files := mt.t.Files()
	if fileIndex < 0 || fileIndex >= len(files) {
		return nil, FileItem{}, errors.New("file index out of range")
	}
	f := files[fileIndex]
	r := f.NewReader()
	r.SetReadahead(2 * 1024 * 1024)
	r.SetResponsive()

	item := buildFileItem(fileIndex, f, mt.meta.FilePriorities)
	return r, item, nil
}

func (m *Manager) ExportTorrentFile(hash string) (string, []byte, error) {
	c := m.cfgStore.Get()
	key := strings.ToLower(hash)
	m.mu.RLock()
	mt, ok := m.torrents[key]
	m.mu.RUnlock()
	if !ok {
		return "", nil, os.ErrNotExist
	}
	p := filepath.Join(c.StateDir, "torrents", key+".torrent")
	if b, err := os.ReadFile(p); err == nil {
		return mt.displayName() + ".torrent", b, nil
	}
	if mt.t.Info() == nil {
		return "", nil, errors.New("metadata not available yet")
	}
	mi := mt.t.Metainfo()
	var buf bytes.Buffer
	if err := mi.Write(&buf); err != nil {
		return "", nil, err
	}
	return mt.displayName() + ".torrent", buf.Bytes(), nil
}

func (mt *managedTorrent) displayName() string {
	if mt.meta.CustomName != "" {
		return mt.meta.CustomName
	}
	if n := mt.t.Name(); n != "" {
		return n
	}
	return mt.t.InfoHash().HexString()[:12]
}

func (m *Manager) summaryLocked(mt *managedTorrent, c config.Config) TorrentSummary {
	st := mt.t.Stats()
	hasMeta := mt.t.Info() != nil
	var total, completed, missing int64
	var progress float64
	var numPieces int
	if hasMeta {
		total = mt.t.Length()
		completed = mt.t.BytesCompleted()
		missing = mt.t.BytesMissing()
		numPieces = mt.t.NumPieces()
		if total > 0 {
			progress = float64(completed) / float64(total) * 100
		}
	}
	uploaded := st.BytesWrittenData.Int64()
	ratio := 0.0
	if completed > 0 {
		ratio = float64(uploaded) / float64(completed)
	}
	eta := int64(-1)
	if !mt.meta.Paused && missing > 0 && mt.dlRate > 1 {
		eta = int64(float64(missing) / mt.dlRate)
	}

	state := StateDownloading
	switch {
	case mt.errMsg != "":
		state = StateError
	case mt.checking || st.PiecesHashing > 0 || st.PiecesQueuedForHash > 0:
		state = StateChecking
	case mt.meta.Paused:
		state = StatePaused
	case !hasMeta:
		state = StateMetadata
	case missing == 0 && total > 0:
		if c.SeedEnabled {
			state = StateSeeding
		} else {
			state = StateComplete
		}
	}

	return TorrentSummary{
		InfoHash:       mt.t.InfoHash().HexString(),
		Name:           mt.displayName(),
		State:          state,
		Progress:       progress,
		TotalSize:      total,
		Downloaded:     completed,
		Uploaded:       uploaded,
		Missing:        missing,
		DownloadRate:   mt.dlRate,
		UploadRate:     mt.ulRate,
		ETA:            eta,
		Ratio:          ratio,
		PeersActive:    st.ActivePeers,
		PeersTotal:     st.TotalPeers,
		Seeders:        st.ConnectedSeeders,
		HalfOpen:       st.HalfOpenPeers,
		NumPieces:      numPieces,
		PiecesComplete: st.PiecesComplete,
		Category:       mt.meta.Category,
		Tags:           append([]string(nil), mt.meta.Tags...),
		Sequential:     mt.meta.Sequential,
		ForceStart:     mt.meta.ForceStart,
		Paused:         mt.meta.Paused,
		HasMetadata:    hasMeta,
		AddedAt:        mt.meta.AddedAt,
		CompletedAt:    mt.meta.CompletedAt,
		QueuePos:       mt.meta.QueuePos,
		Error:          mt.errMsg,
	}
}

func (m *Manager) getSummary(hash string) (TorrentSummary, error) {
	c := m.cfgStore.Get()
	m.mu.RLock()
	defer m.mu.RUnlock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		return TorrentSummary{}, os.ErrNotExist
	}
	return m.summaryLocked(mt, c), nil
}

func (m *Manager) Detail(hash string) (TorrentDetail, error) {
	c := m.cfgStore.Get()
	m.mu.RLock()
	defer m.mu.RUnlock()
	mt, ok := m.torrents[strings.ToLower(hash)]
	if !ok {
		return TorrentDetail{}, os.ErrNotExist
	}

	sum := m.summaryLocked(mt, c)
	st := mt.t.Stats()
	det := TorrentDetail{
		TorrentSummary: sum,
		SavePath:       c.DataDir,
		Note:           mt.meta.Note,
		WastedRead:     st.ChunksReadWasted.Int64(),
		Files:          []FileItem{},
		Peers:          []PeerItem{},
		Trackers:       []TrackerItem{},
		PieceMap:       []int{},
	}

	mi := mt.t.Metainfo()
	det.Comment = mi.Comment
	det.CreatedBy = mi.CreatedBy
	if mi.Announce != "" {
		det.Trackers = append(det.Trackers, TrackerItem{URL: mi.Announce, Tier: 0})
	}
	for tierIdx, tier := range mi.AnnounceList {
		for _, u := range tier {
			det.Trackers = append(det.Trackers, TrackerItem{URL: u, Tier: tierIdx})
		}
	}
	for _, extra := range mt.meta.ExtraTrackers {
		det.Trackers = append(det.Trackers, TrackerItem{URL: extra, Tier: len(mi.AnnounceList) + 1})
	}
	det.Trackers = dedupeTrackers(det.Trackers)

	if mt.meta.Magnet != "" {
		det.MagnetURI = mt.meta.Magnet
	} else {
		det.MagnetURI = mi.Magnet(nil, mt.t.Info()).String()
	}

	if info := mt.t.Info(); info != nil {
		det.PieceLen = info.PieceLength
		det.IsPrivate = info.Private != nil && *info.Private
		for i, f := range mt.t.Files() {
			det.Files = append(det.Files, buildFileItem(i, f, mt.meta.FilePriorities))
		}
		det.PieceMap = buildPieceMap(mt.t, 240)
	}

	totalPieces := 0
	if mt.t.Info() != nil {
		totalPieces = mt.t.NumPieces()
	}
	for _, pc := range mt.t.PeerConns() {
		ps := pc.Stats()
		prog := 0.0
		if totalPieces > 0 {
			prog = float64(ps.RemotePieceCount) / float64(totalPieces) * 100
			if prog > 100 {
				prog = 100
			}
		}
		det.Peers = append(det.Peers, PeerItem{
			Addr:         pc.RemoteAddr.String(),
			Network:      pc.Network,
			Discovery:    string(pc.Discovery),
			DownloadRate: ps.DownloadRate,
			UploadRate:   ps.LastWriteUploadRate,
			Downloaded:   ps.BytesReadData.Int64(),
			Uploaded:     ps.BytesWrittenData.Int64(),
			Progress:     prog,
			Pieces:       ps.RemotePieceCount,
		})
	}

	return det, nil
}

func buildFileItem(index int, f *torrent.File, prios map[int]string) FileItem {
	length := f.Length()
	completed := f.BytesCompleted()
	prog := 0.0
	if length > 0 {
		prog = float64(completed) / float64(length) * 100
	}
	prio := "normal"
	if prios != nil {
		if v, ok := prios[index]; ok && v != "" {
			prio = v
		}
	}
	if f.Priority() == types.PiecePriorityNone {
		prio = "skip"
	}
	ext := strings.ToLower(filepath.Ext(f.DisplayPath()))
	mt := mime.TypeByExtension(ext)
	if mt == "" {
		mt = "application/octet-stream"
	}
	streamable := strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "audio/") || strings.HasPrefix(mt, "image/") || mt == "application/pdf" || strings.HasPrefix(mt, "text/")
	return FileItem{
		Index:      index,
		Path:       f.DisplayPath(),
		Length:     length,
		Completed:  completed,
		Progress:   prog,
		Priority:   prio,
		Streamable: streamable,
		MimeType:   mt,
	}
}

func buildPieceMap(t *torrent.Torrent, maxBuckets int) []int {
	n := t.NumPieces()
	if n <= 0 {
		return []int{}
	}
	if n <= maxBuckets {
		res := make([]int, n)
		for i := 0; i < n; i++ {
			ps := t.PieceState(i)
			switch {
			case ps.Complete:
				res[i] = 2
			case ps.Partial || ps.Hashing || ps.QueuedForHash:
				res[i] = 1
			default:
				res[i] = 0
			}
		}
		return res
	}
	res := make([]int, maxBuckets)
	for b := 0; b < maxBuckets; b++ {
		start := b * n / maxBuckets
		end := (b + 1) * n / maxBuckets
		if end <= start {
			end = start + 1
		}
		complete := 0
		partial := false
		for i := start; i < end && i < n; i++ {
			ps := t.PieceState(i)
			if ps.Complete {
				complete++
			} else if ps.Partial || ps.Hashing || ps.QueuedForHash {
				partial = true
			}
		}
		if complete == (end - start) {
			res[b] = 2
		} else if complete > 0 || partial {
			res[b] = 1
		} else {
			res[b] = 0
		}
	}
	return res
}

func (m *Manager) Snapshot() StateSnapshot {
	c := m.cfgStore.Get()
	schedActive := m.isSchedulerActive(c, time.Now())
	effDl := c.DownloadLimitBps
	effUl := c.UploadLimitBps
	if c.AltSpeedEnabled || schedActive {
		effDl = c.AltDownloadLimitBps
		effUl = c.AltUploadLimitBps
	}

	m.mu.RLock()
	summaries := make([]TorrentSummary, 0, len(m.torrents))
	var stats GlobalStats
	for _, mt := range m.torrents {
		s := m.summaryLocked(mt, c)
		summaries = append(summaries, s)
		stats.DownloadRate += s.DownloadRate
		stats.UploadRate += s.UploadRate
		stats.TotalDownloaded += s.Downloaded
		stats.TotalUploaded += s.Uploaded
		stats.TotalPeers += s.PeersActive
		switch s.State {
		case StateDownloading, StateMetadata, StateChecking:
			stats.DownloadingCount++
			stats.ActiveCount++
		case StateSeeding:
			stats.SeedingCount++
			stats.ActiveCount++
		case StatePaused:
			stats.PausedCount++
		}
	}
	hist := append([]SpeedPoint(nil), m.history...)
	m.mu.RUnlock()

	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].AddedAt > summaries[j].AddedAt
	})

	free, total := diskUsage(c.DataDir)
	stats.TotalCount = len(summaries)
	stats.AltSpeedEnabled = c.AltSpeedEnabled
	stats.SchedulerActive = schedActive
	stats.DownloadLimitBps = effDl
	stats.UploadLimitBps = effUl
	stats.DHTEnabled = c.DHTEnabled
	stats.ListenPort = c.ListenPort
	stats.FreeDiskBytes = free
	stats.TotalDiskBytes = total
	stats.UptimeSeconds = int64(time.Since(m.startedAt).Seconds())
	stats.EngineVersion = EngineVersion
	stats.DataDir = c.DataDir

	return StateSnapshot{
		Stats:    stats,
		History:  hist,
		Torrents: summaries,
		RSSFeeds: c.RSSFeeds,
	}
}

func (m *Manager) ToggleAltSpeed(enabled bool) error {
	err := m.cfgStore.Update(func(c *config.Config) {
		c.AltSpeedEnabled = enabled
	})
	if err == nil {
		m.applySpeedLimits(m.cfgStore.Get())
	}
	return err
}

func (m *Manager) ApplyConfigUpdate(fn func(c *config.Config)) error {
	err := m.cfgStore.Update(fn)
	if err == nil {
		c := m.cfgStore.Get()
		m.applySpeedLimits(c)
		m.mu.Lock()
		for _, mt := range m.torrents {
			m.applyTorrentStateLocked(mt, c)
		}
		m.mu.Unlock()
	}
	return err
}

func (m *Manager) CheckRSSFeed(ctx context.Context, feedID string, autoAdd bool) ([]RSSPreviewItem, error) {
	c := m.cfgStore.Get()
	var target *config.RSSFeed
	for i := range c.RSSFeeds {
		if c.RSSFeeds[i].ID == feedID {
			cp := c.RSSFeeds[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return nil, os.ErrNotExist
	}

	items, err := fetchRSSItems(ctx, target.URL)
	now := time.Now().Unix()
	if err != nil {
		_ = m.cfgStore.Update(func(cfg *config.Config) {
			for i := range cfg.RSSFeeds {
				if cfg.RSSFeeds[i].ID == feedID {
					cfg.RSSFeeds[i].LastCheck = now
					cfg.RSSFeeds[i].LastError = err.Error()
				}
			}
		})
		return nil, err
	}

	seen := make(map[string]bool, len(target.SeenGUIDs))
	for _, g := range target.SeenGUIDs {
		seen[g] = true
	}

	newSeen := make([]string, 0)
	for i := range items {
		matched, mErr := matchesRSSRule(items[i], *target)
		if mErr != nil {
			return nil, mErr
		}
		items[i].Matched = matched
		items[i].AlreadySeen = seen[items[i].GUID]
		if autoAdd && matched && !items[i].AlreadySeen {
			req := AddTorrentRequest{
				Category: target.Category,
				Start:    &target.AutoStart,
			}
			if strings.HasPrefix(strings.ToLower(items[i].Link), "magnet:") {
				req.Magnet = items[i].Link
			} else {
				req.URL = items[i].Link
			}
			if _, addErr := m.AddFromRequest(ctx, req); addErr == nil {
				newSeen = append(newSeen, items[i].GUID)
				items[i].AlreadySeen = true
			}
		}
	}

	_ = m.cfgStore.Update(func(cfg *config.Config) {
		for i := range cfg.RSSFeeds {
			if cfg.RSSFeeds[i].ID == feedID {
				cfg.RSSFeeds[i].LastCheck = now
				cfg.RSSFeeds[i].LastError = ""
				if len(newSeen) > 0 {
					cfg.RSSFeeds[i].SeenGUIDs = append(cfg.RSSFeeds[i].SeenGUIDs, newSeen...)
					if len(cfg.RSSFeeds[i].SeenGUIDs) > 200 {
						cfg.RSSFeeds[i].SeenGUIDs = cfg.RSSFeeds[i].SeenGUIDs[len(cfg.RSSFeeds[i].SeenGUIDs)-200:]
					}
				}
			}
		}
	})

	return items, nil
}

func (m *Manager) maybePollRSS(now time.Time) {
	c := m.cfgStore.Get()
	for _, feed := range c.RSSFeeds {
		if !feed.Enabled || feed.URL == "" {
			continue
		}
		interval := time.Duration(feed.IntervalMin) * time.Minute
		if interval < 5*time.Minute {
			interval = 15 * time.Minute
		}
		m.mu.Lock()
		last := m.lastRSS[feed.ID]
		if now.Sub(last) < interval {
			m.mu.Unlock()
			continue
		}
		m.lastRSS[feed.ID] = now
		m.mu.Unlock()

		id := feed.ID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_, _ = m.CheckRSSFeed(ctx, id, true)
		}()
	}
}

func (m *Manager) stateFilePath() string {
	return filepath.Join(m.cfgStore.Get().StateDir, "torrents.json")
}

func (m *Manager) saveState() error {
	m.mu.RLock()
	list := make([]persistedTorrent, 0, len(m.torrents))
	for _, mt := range m.torrents {
		list = append(list, mt.meta)
	}
	m.mu.RUnlock()

	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	p := m.stateFilePath()
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (m *Manager) restoreState() {
	c := m.cfgStore.Get()
	data, err := os.ReadFile(m.stateFilePath())
	if err != nil {
		return
	}
	var list []persistedTorrent
	if err := json.Unmarshal(data, &list); err != nil {
		return
	}
	for _, pt := range list {
		if pt.HasTorrentFile {
			tp := filepath.Join(c.StateDir, "torrents", pt.InfoHash+".torrent")
			if raw, err := os.ReadFile(tp); err == nil {
				_, _ = m.AddFromBytes(raw, pt)
				continue
			}
		}
		if pt.Magnet != "" {
			if t, err := m.client.AddMagnet(pt.Magnet); err == nil {
				m.registerTorrent(t, pt, nil)
			}
		}
	}
}

func cleanStrings(in []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func dedupeTrackers(in []TrackerItem) []TrackerItem {
	seen := make(map[string]bool)
	out := make([]TrackerItem, 0, len(in))
	for _, t := range in {
		if t.URL == "" || seen[t.URL] {
			continue
		}
		seen[t.URL] = true
		out = append(out, t)
	}
	return out
}
