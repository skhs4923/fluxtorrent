package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"fluxtorrent/internal/config"
	"fluxtorrent/internal/manager"
)

type Server struct {
	mgr      *manager.Manager
	cfgStore *config.Store
	webDir   string
	upgrader websocket.Upgrader
}

func NewServer(mgr *manager.Manager, cfgStore *config.Store, webDir string) *Server {
	return &Server{
		mgr:      mgr,
		cfgStore: cfgStore,
		webDir:   webDir,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/state", s.auth(s.handleState))
	mux.HandleFunc("GET /ws", s.auth(s.handleWS))

	mux.HandleFunc("GET /api/torrents", s.auth(s.handleListTorrents))
	mux.HandleFunc("POST /api/torrents", s.auth(s.handleAddTorrent))
	mux.HandleFunc("POST /api/torrents/upload", s.auth(s.handleUploadTorrent))
	mux.HandleFunc("POST /api/torrents/create", s.auth(s.handleCreateTorrent))
	mux.HandleFunc("POST /api/torrents/pause-all", s.auth(s.handlePauseAll))
	mux.HandleFunc("POST /api/torrents/resume-all", s.auth(s.handleResumeAll))

	mux.HandleFunc("GET /api/torrents/{hash}", s.auth(s.handleGetTorrent))
	mux.HandleFunc("PATCH /api/torrents/{hash}", s.auth(s.handlePatchTorrent))
	mux.HandleFunc("DELETE /api/torrents/{hash}", s.auth(s.handleDeleteTorrent))
	mux.HandleFunc("POST /api/torrents/{hash}/pause", s.auth(s.handlePauseTorrent))
	mux.HandleFunc("POST /api/torrents/{hash}/resume", s.auth(s.handleResumeTorrent))
	mux.HandleFunc("POST /api/torrents/{hash}/recheck", s.auth(s.handleRecheckTorrent))
	mux.HandleFunc("POST /api/torrents/{hash}/sequential", s.auth(s.handleSequential))
	mux.HandleFunc("POST /api/torrents/{hash}/trackers", s.auth(s.handleAddTrackers))
	mux.HandleFunc("PUT /api/torrents/{hash}/files/{index}/priority", s.auth(s.handleFilePriority))
	mux.HandleFunc("GET /api/torrents/{hash}/files/{index}/stream", s.auth(s.handleStreamFile))
	mux.HandleFunc("GET /api/torrents/{hash}/export", s.auth(s.handleExportTorrent))

	mux.HandleFunc("GET /api/settings", s.auth(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.auth(s.handleUpdateSettings))
	mux.HandleFunc("POST /api/settings/alt-speed", s.auth(s.handleAltSpeed))
	mux.HandleFunc("POST /api/settings/token", s.auth(s.handleGenerateToken))

	mux.HandleFunc("GET /api/rss", s.auth(s.handleListRSS))
	mux.HandleFunc("POST /api/rss", s.auth(s.handleUpsertRSS))
	mux.HandleFunc("DELETE /api/rss/{id}", s.auth(s.handleDeleteRSS))
	mux.HandleFunc("POST /api/rss/{id}/check", s.auth(s.handleCheckRSS))
	mux.HandleFunc("GET /api/search", s.auth(s.handleSearch))

	// Static Web PWA fallback
	mux.HandleFunc("/", s.handleStatic)

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := s.cfgStore.Get()
		if !c.AuthEnabled {
			next(w, r)
			return
		}
		token := r.Header.Get("X-API-Key")
		if token == "" {
			if ah := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(ah), "bearer ") {
				token = strings.TrimSpace(ah[7:])
			}
		}
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if c.APIToken != "" && token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(c.APIToken)) == 1 {
			next(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		if ok && c.AuthPassword != "" &&
			subtle.ConstantTimeCompare([]byte(u), []byte(c.AuthUsername)) == 1 &&
			subtle.ConstantTimeCompare([]byte(p), []byte(c.AuthPassword)) == 1 {
			next(w, r)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	c := s.cfgStore.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"name":        "FluxTorrent",
		"version":     manager.EngineVersion,
		"authEnabled": c.AuthEnabled,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.mgr.Snapshot())
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ch := s.mgr.Subscribe()
	defer s.mgr.Unsubscribe(ch)

	// Send initial snapshot immediately.
	if err := conn.WriteJSON(s.mgr.Snapshot()); err != nil {
		return
	}

	// Read pump so client disconnects are detected quickly.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case snap, ok := <-ch:
			if !ok {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteJSON(snap); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleListTorrents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.mgr.Snapshot().Torrents)
}

func (s *Server) handleAddTorrent(w http.ResponseWriter, r *http.Request) {
	var req manager.AddTorrentRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sum, err := s.mgr.AddFromRequest(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, sum)
}

func (s *Server) handleUploadTorrent(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing multipart field 'file'"))
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	start := r.FormValue("start") != "false"
	seq := r.FormValue("sequential") == "true"
	var tags []string
	if rawTags := strings.TrimSpace(r.FormValue("tags")); rawTags != "" {
		for _, t := range strings.Split(rawTags, ",") {
			if strings.TrimSpace(t) != "" {
				tags = append(tags, strings.TrimSpace(t))
			}
		}
	}
	sum, err := s.mgr.AddFromBytes(raw, manager.TorrentMetaFromUpload(
		r.FormValue("category"),
		tags,
		seq,
		!start,
		r.FormValue("name"),
		r.FormValue("note"),
	))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, sum)
}

func (s *Server) handleCreateTorrent(w http.ResponseWriter, r *http.Request) {
	var req manager.CreateTorrentRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	hash, raw, err := s.mgr.CreateTorrent(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if r.URL.Query().Get("download") == "true" {
		name := req.Name
		if name == "" {
			name = filepath.Base(req.SourcePath)
		}
		w.Header().Set("Content-Type", "application/x-bittorrent")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.torrent"`, sanitizeFilename(name)))
		w.Header().Set("X-InfoHash", hash)
		_, _ = w.Write(raw)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"infoHash": hash,
		"size":     len(raw),
		"seeded":   req.AutoSeed,
	})
}

func (s *Server) handlePauseAll(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.PauseAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResumeAll(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.ResumeAll(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetTorrent(w http.ResponseWriter, r *http.Request) {
	det, err := s.mgr.Detail(r.PathValue("hash"))
	if errors.Is(err, os.ErrNotExist) {
		writeErr(w, http.StatusNotFound, errors.New("torrent not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handlePatchTorrent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Category   string   `json:"category"`
		Tags       []string `json:"tags"`
		Name       string   `json:"name"`
		Note       string   `json:"note"`
		Sequential *bool    `json:"sequential"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	hash := r.PathValue("hash")
	if err := s.mgr.UpdateMeta(hash, body.Category, body.Tags, body.Name, body.Note); err != nil {
		writeStatusErr(w, err)
		return
	}
	if body.Sequential != nil {
		if err := s.mgr.SetSequential(hash, *body.Sequential); err != nil {
			writeStatusErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteTorrent(w http.ResponseWriter, r *http.Request) {
	delFiles := r.URL.Query().Get("deleteFiles") == "true"
	if err := s.mgr.Delete(r.PathValue("hash"), delFiles); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePauseTorrent(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Pause(r.PathValue("hash")); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResumeTorrent(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "true"
	if err := s.mgr.Resume(r.PathValue("hash"), force); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRecheckTorrent(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Recheck(r.PathValue("hash")); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSequential(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.mgr.SetSequential(r.PathValue("hash"), body.Enabled); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAddTrackers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Trackers []string `json:"trackers"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.mgr.AddTrackers(r.PathValue("hash"), body.Trackers); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFilePriority(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid file index"))
		return
	}
	var body struct {
		Priority string `json:"priority"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.mgr.SetFilePriority(r.PathValue("hash"), idx, body.Priority); err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStreamFile(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid file index"))
		return
	}
	reader, item, err := s.mgr.OpenFileReader(r.PathValue("hash"), idx)
	if err != nil {
		writeStatusErr(w, err)
		return
	}
	defer reader.Close()

	base := filepath.Base(item.Path)
	w.Header().Set("Content-Type", item.MimeType)
	if r.URL.Query().Get("download") == "true" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeFilename(base)))
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, sanitizeFilename(base)))
	}
	http.ServeContent(w, r, base, time.Time{}, reader)
}

func (s *Server) handleExportTorrent(w http.ResponseWriter, r *http.Request) {
	name, raw, err := s.mgr.ExportTorrentFile(r.PathValue("hash"))
	if err != nil {
		writeStatusErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-bittorrent")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeFilename(name)))
	_, _ = w.Write(raw)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	c := s.cfgStore.Get()
	c.AuthPassword = "" // never expose password over API
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in config.Config
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	err := s.mgr.ApplyConfigUpdate(func(c *config.Config) {
		c.DownloadLimitBps = in.DownloadLimitBps
		c.UploadLimitBps = in.UploadLimitBps
		c.AltDownloadLimitBps = in.AltDownloadLimitBps
		c.AltUploadLimitBps = in.AltUploadLimitBps
		c.AltSpeedEnabled = in.AltSpeedEnabled
		c.Scheduler = in.Scheduler
		c.DHTEnabled = in.DHTEnabled
		c.PEXEnabled = in.PEXEnabled
		c.UTPEnabled = in.UTPEnabled
		c.TCPEnabled = in.TCPEnabled
		c.WebSeedsEnabled = in.WebSeedsEnabled
		c.WebTorrentEnabled = in.WebTorrentEnabled
		c.IPv6Enabled = in.IPv6Enabled
		if in.EncryptionMode != "" {
			c.EncryptionMode = in.EncryptionMode
		}
		c.SeedEnabled = in.SeedEnabled
		if in.MaxActiveDownloads > 0 {
			c.MaxActiveDownloads = in.MaxActiveDownloads
		}
		if in.MaxActiveUploads > 0 {
			c.MaxActiveUploads = in.MaxActiveUploads
		}
		c.MaxRatio = in.MaxRatio
		c.MaxSeedMinutes = in.MaxSeedMinutes
		if in.MaxConnsPerTorrent > 0 {
			c.MaxConnsPerTorrent = in.MaxConnsPerTorrent
		}
		if len(in.Categories) > 0 {
			c.Categories = in.Categories
		}
		c.DefaultTrackers = in.DefaultTrackers
		if in.AuthUsername != "" {
			c.AuthUsername = in.AuthUsername
		}
		if in.AuthPassword != "" {
			c.AuthPassword = in.AuthPassword
		}
		c.AuthEnabled = in.AuthEnabled
		if in.APIToken != "" {
			c.APIToken = in.APIToken
		}
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	c := s.cfgStore.Get()
	c.AuthPassword = ""
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleAltSpeed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.mgr.ToggleAltSpeed(body.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": body.Enabled})
}

func (s *Server) handleGenerateToken(w http.ResponseWriter, r *http.Request) {
	tok := config.GenerateToken()
	if err := s.cfgStore.Update(func(c *config.Config) {
		c.APIToken = tok
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"apiToken": tok})
}

func (s *Server) handleListRSS(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfgStore.Get().RSSFeeds)
}

func (s *Server) handleUpsertRSS(w http.ResponseWriter, r *http.Request) {
	var feed config.RSSFeed
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&feed); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(feed.URL) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("RSS URL is required"))
		return
	}
	if feed.ID == "" {
		feed.ID = fmt.Sprintf("rss-%d", time.Now().UnixNano())
	}
	if feed.IntervalMin <= 0 {
		feed.IntervalMin = 15
	}
	if feed.Category == "" {
		feed.Category = "General"
	}
	err := s.cfgStore.Update(func(c *config.Config) {
		for i := range c.RSSFeeds {
			if c.RSSFeeds[i].ID == feed.ID {
				feed.SeenGUIDs = c.RSSFeeds[i].SeenGUIDs
				c.RSSFeeds[i] = feed
				return
			}
		}
		c.RSSFeeds = append(c.RSSFeeds, feed)
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, feed)
}

func (s *Server) handleDeleteRSS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.cfgStore.Update(func(c *config.Config) {
		out := make([]config.RSSFeed, 0, len(c.RSSFeeds))
		for _, f := range c.RSSFeeds {
			if f.ID != id {
				out = append(out, f)
			}
		}
		c.RSSFeeds = out
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCheckRSS(w http.ResponseWriter, r *http.Request) {
	autoAdd := r.URL.Query().Get("autoAdd") == "true"
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	items, err := s.mgr.CheckRSSFeed(ctx, r.PathValue("id"), autoAdd)
	if err != nil {
		writeStatusErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	source := r.URL.Query().Get("source")
	category := r.URL.Query().Get("category")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	items, err := s.mgr.SearchTorrents(ctx, q, source, category, limit, page)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.webDir == "" {
		http.NotFound(w, r)
		return
	}
	clean := filepath.Clean(r.URL.Path)
	if clean == "/" {
		clean = "/index.html"
	}
	target := filepath.Join(s.webDir, strings.TrimPrefix(clean, "/"))
	if !strings.HasPrefix(target, filepath.Clean(s.webDir)) {
		http.NotFound(w, r)
		return
	}
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		http.ServeFile(w, r, target)
		return
	}
	indexPath := filepath.Join(s.webDir, "index.html")
	if _, err := os.Stat(indexPath); err == nil {
		http.ServeFile(w, r, indexPath)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"name":    "FluxTorrent Engine",
		"version": manager.EngineVersion,
		"hint":    "Build web/dist to serve the Web PWA here.",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeStatusErr(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	writeErr(w, http.StatusBadRequest, err)
}

func sanitizeFilename(name string) string {
	r := strings.NewReplacer(`"`, "_", "\n", "_", "\r", "_", "/", "_", `\`, "_")
	return r.Replace(name)
}
