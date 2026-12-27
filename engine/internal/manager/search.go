package manager

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SearchResult represents a single verified torrent item discovered from public web catalogs.
type SearchResult struct {
	Title      string `json:"title"`
	Source     string `json:"source"`
	Category   string `json:"category"`
	Size       int64  `json:"size"`
	Downloads  int64  `json:"downloads"`
	TorrentURL string `json:"torrentUrl,omitempty"`
	MagnetURI  string `json:"magnetUri,omitempty"`
	InfoHash   string `json:"infoHash,omitempty"`
	DetailsURL string `json:"detailsUrl,omitempty"`
	Date       string `json:"date,omitempty"`
}

type searchCacheEntry struct {
	fetchedAt time.Time
	items     []SearchResult
}

var (
	searchCacheMu sync.Mutex
	searchCache   = make(map[string]searchCacheEntry)
	searchHTTP    = &http.Client{Timeout: 18 * time.Second}
)

// SearchTorrents queries public, torrent-only catalogs (Internet Archive BitTorrent items,
// Academic Torrents, and LinuxTracker) and returns only downloadable torrent results.
func (m *Manager) SearchTorrents(ctx context.Context, query, source, category string, limit int) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	src := strings.ToLower(strings.TrimSpace(source))
	if src == "" {
		src = "all"
	}
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = "all"
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}

	var (
		wg      sync.WaitGroup
		resMu   sync.Mutex
		results []SearchResult
	)

	addAll := func(items []SearchResult) {
		if len(items) == 0 {
			return
		}
		resMu.Lock()
		results = append(results, items...)
		resMu.Unlock()
	}

	if src == "all" || src == "archive" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchInternetArchive(ctx, q, cat, limit)
			if err == nil {
				addAll(items)
			}
		}()
	}

	if src == "all" || src == "academic" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchAcademicTorrents(ctx, q, cat)
			if err == nil {
				addAll(items)
			}
		}()
	}

	if src == "all" || src == "linuxtracker" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchLinuxTracker(ctx, q, cat)
			if err == nil {
				addAll(items)
			}
		}()
	}

	wg.Wait()

	// Deduplicate by torrentUrl / infoHash and enforce torrent-only requirement.
	seen := make(map[string]bool)
	filtered := make([]SearchResult, 0, len(results))
	for _, it := range results {
		if it.TorrentURL == "" && it.MagnetURI == "" {
			continue
		}
		key := strings.ToLower(it.InfoHash)
		if key == "" {
			key = strings.ToLower(it.TorrentURL)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		filtered = append(filtered, it)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Downloads != filtered[j].Downloads {
			return filtered[i].Downloads > filtered[j].Downloads
		}
		return filtered[i].Size > filtered[j].Size
	})

	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered, nil
}

func searchInternetArchive(ctx context.Context, query, category string, limit int) ([]SearchResult, error) {
	if limit > 30 {
		limit = 30
	}
	clauses := []string{`format:"Archive BitTorrent"`, `NOT mediatype:collection`}
	if query != "" {
		safe := strings.ReplaceAll(query, `"`, " ")
		clauses = append(clauses, fmt.Sprintf(`title:(%s)`, safe))
	}
	switch category {
	case "software", "iso", "linux":
		clauses = append(clauses, `mediatype:software`)
	case "movies", "video":
		clauses = append(clauses, `mediatype:movies`)
	case "audio", "music":
		clauses = append(clauses, `mediatype:audio`)
	case "books", "texts":
		clauses = append(clauses, `mediatype:texts`)
	case "datasets", "courses":
		clauses = append(clauses, `mediatype:data`)
	}

	u := url.Values{}
	u.Set("q", strings.Join(clauses, " AND "))
	u.Add("fl[]", "identifier")
	u.Add("fl[]", "title")
	u.Add("fl[]", "item_size")
	u.Add("fl[]", "mediatype")
	u.Add("fl[]", "downloads")
	u.Add("fl[]", "date")
	u.Add("sort[]", "downloads desc")
	u.Set("rows", strconv.Itoa(limit))
	u.Set("output", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://archive.org/advancedsearch.php?"+u.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FluxTorrent/"+EngineVersion)
	resp, err := searchHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("archive.org HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Response struct {
			Docs []struct {
				Identifier string `json:"identifier"`
				Title      string `json:"title"`
				ItemSize   int64  `json:"item_size"`
				MediaType  string `json:"mediatype"`
				Downloads  int64  `json:"downloads"`
				Date       string `json:"date"`
			} `json:"docs"`
		} `json:"response"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&parsed); err != nil {
		return nil, err
	}

	out := make([]SearchResult, 0, len(parsed.Response.Docs))
	for _, d := range parsed.Response.Docs {
		id := strings.TrimSpace(d.Identifier)
		if id == "" {
			continue
		}
		title := strings.TrimSpace(d.Title)
		if title == "" {
			title = id
		}
		esc := url.PathEscape(id)
		out = append(out, SearchResult{
			Title:      title,
			Source:     "Internet Archive",
			Category:   d.MediaType,
			Size:       d.ItemSize,
			Downloads:  d.Downloads,
			TorrentURL: fmt.Sprintf("https://archive.org/download/%s/%s_archive.torrent", esc, esc),
			DetailsURL: fmt.Sprintf("https://archive.org/details/%s", esc),
			Date:       d.Date,
		})
	}
	return out, nil
}

func searchAcademicTorrents(ctx context.Context, query, category string) ([]SearchResult, error) {
	items, err := cachedFeed(ctx, "academic", 30*time.Minute, func(c context.Context) ([]SearchResult, error) {
		req, err := http.NewRequestWithContext(c, http.MethodGet, "https://academictorrents.com/database.xml", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "FluxTorrent/"+EngineVersion)
		resp, err := searchHTTP.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("academictorrents HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
		if err != nil {
			return nil, err
		}
		var doc struct {
			Channel struct {
				Items []struct {
					Title    string `xml:"title"`
					Category string `xml:"category"`
					InfoHash string `xml:"infohash"`
					Link     string `xml:"link"`
					Size     int64  `xml:"size"`
					PubDate  string `xml:"pubDate"`
				} `xml:"item"`
			} `xml:"channel"`
		}
		if err := xml.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		out := make([]SearchResult, 0, len(doc.Channel.Items))
		for _, it := range doc.Channel.Items {
			h := strings.ToLower(strings.TrimSpace(it.InfoHash))
			if len(h) != 40 {
				continue
			}
			t := strings.TrimSpace(it.Title)
			if t == "" {
				continue
			}
			out = append(out, SearchResult{
				Title:      t,
				Source:     "Academic Torrents",
				Category:   strings.TrimSpace(it.Category),
				Size:       it.Size,
				InfoHash:   h,
				TorrentURL: fmt.Sprintf("https://academictorrents.com/download/%s.torrent", h),
				MagnetURI:  fmt.Sprintf("magnet:?xt=urn:btih:%s&dn=%s", h, url.QueryEscape(t)),
				DetailsURL: strings.TrimSpace(it.Link),
				Date:       strings.TrimSpace(it.PubDate),
			})
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return filterSearchItems(items, query, category, 25), nil
}

func searchLinuxTracker(ctx context.Context, query, category string) ([]SearchResult, error) {
	if category != "all" && category != "software" && category != "iso" && category != "linux" {
		return nil, nil
	}
	items, err := cachedFeed(ctx, "linuxtracker", 10*time.Minute, func(c context.Context) ([]SearchResult, error) {
		req, err := http.NewRequestWithContext(c, http.MethodGet, "https://rss.linuxtracker.org/feed.xml", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "FluxTorrent/"+EngineVersion)
		resp, err := searchHTTP.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("linuxtracker HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return nil, err
		}
		var doc struct {
			Channel struct {
				Items []struct {
					Title     string `xml:"title"`
					Link      string `xml:"link"`
					GUID      string `xml:"guid"`
					Category  string `xml:"category"`
					PubDate   string `xml:"pubDate"`
					Enclosure struct {
						URL    string `xml:"url,attr"`
						Length string `xml:"length,attr"`
					} `xml:"enclosure"`
				} `xml:"item"`
			} `xml:"channel"`
		}
		if err := xml.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		out := make([]SearchResult, 0, len(doc.Channel.Items))
		for _, it := range doc.Channel.Items {
			tURL := strings.TrimSpace(it.Enclosure.URL)
			if tURL == "" {
				continue
			}
			sz, _ := strconv.ParseInt(strings.TrimSpace(it.Enclosure.Length), 10, 64)
			h := strings.ToLower(strings.TrimSpace(it.GUID))
			if len(h) != 40 {
				h = ""
			}
			cat := strings.TrimSpace(it.Category)
			if cat == "" {
				cat = "Linux ISO"
			}
			out = append(out, SearchResult{
				Title:      strings.TrimSpace(it.Title),
				Source:     "LinuxTracker",
				Category:   cat,
				Size:       sz,
				InfoHash:   h,
				TorrentURL: tURL,
				DetailsURL: strings.TrimSpace(it.Link),
				Date:       strings.TrimSpace(it.PubDate),
			})
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return filterSearchItems(items, query, "all", 25), nil
}

func cachedFeed(ctx context.Context, key string, ttl time.Duration, fetch func(context.Context) ([]SearchResult, error)) ([]SearchResult, error) {
	searchCacheMu.Lock()
	if ent, ok := searchCache[key]; ok && time.Since(ent.fetchedAt) < ttl && len(ent.items) > 0 {
		items := ent.items
		searchCacheMu.Unlock()
		return items, nil
	}
	searchCacheMu.Unlock()

	items, err := fetch(ctx)
	if err != nil {
		return nil, err
	}
	searchCacheMu.Lock()
	searchCache[key] = searchCacheEntry{fetchedAt: time.Now(), items: items}
	searchCacheMu.Unlock()
	return items, nil
}

func filterSearchItems(items []SearchResult, query, category string, max int) []SearchResult {
	terms := strings.Fields(strings.ToLower(query))
	out := make([]SearchResult, 0, max)
	for _, it := range items {
		hay := strings.ToLower(it.Title + " " + it.Category)
		match := true
		for _, term := range terms {
			if !strings.Contains(hay, term) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if category == "datasets" || category == "courses" {
			cLow := strings.ToLower(it.Category)
			if !strings.Contains(cLow, "data") && !strings.Contains(cLow, "course") && !strings.Contains(cLow, "paper") {
				continue
			}
		}
		out = append(out, it)
		if len(out) >= max {
			break
		}
	}
	return out
}
