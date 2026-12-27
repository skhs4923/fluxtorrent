package manager

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"fluxtorrent/internal/config"
)

// SearchResult represents a single verified torrent item discovered from public web catalogs
// or user-configured Torznab/RSS indexers.
type SearchResult struct {
	Title      string `json:"title"`
	Source     string `json:"source"`
	Category   string `json:"category"`
	Size       int64  `json:"size"`
	Downloads  int64  `json:"downloads"`
	Seeders    int    `json:"seeders"`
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

	defaultPublicTrackers = []string{
		"udp://tracker.opentrackr.org:1337/announce",
		"udp://open.stealth.si:80/announce",
		"udp://tracker.torrent.eu.org:451/announce",
	}

	ltRowRe    = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	ltLinkRe   = regexp.MustCompile(`(?is)<a[^>]*class="torrent-name"[^>]*href="/torrents/([a-fA-F0-9]{40})/"[^>]*>(.*?)</a>`)
	ltCatRe    = regexp.MustCompile(`(?is)<span[^>]*class="category-badge"[^>]*>(.*?)</span>`)
	ltStrongRe = regexp.MustCompile(`(?is)<strong>\s*(\d+)\s*</strong>`)
	ltSizeRe   = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(B|KB|KiB|MB|MiB|GB|GiB|TB|TiB)`)
	tagStripRe = regexp.MustCompile(`<[^>]+>`)
)

func buildMagnetURI(hash, title string) string {
	h := strings.ToLower(strings.TrimSpace(hash))
	if len(h) != 40 {
		return ""
	}
	var b strings.Builder
	b.WriteString("magnet:?xt=urn:btih:")
	b.WriteString(h)
	if t := strings.TrimSpace(title); t != "" {
		b.WriteString("&dn=")
		b.WriteString(url.QueryEscape(t))
	}
	for _, tr := range defaultPublicTrackers {
		b.WriteString("&tr=")
		b.WriteString(url.QueryEscape(tr))
	}
	return b.String()
}

// SearchTorrents queries public, torrent-only catalogs (Internet Archive BitTorrent items
// excluding access-restricted entries, Academic Torrents, LinuxTracker search) plus any
// user-configured Torznab/RSS indexers, returning balanced torrent-only results.
func (m *Manager) SearchTorrents(ctx context.Context, query, source, category string, limit, page int) ([]SearchResult, error) {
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
		limit = 50
	}
	if page <= 0 {
		page = 1
	}

	type bucket struct {
		order int
		items []SearchResult
	}

	var (
		wg      sync.WaitGroup
		resMu   sync.Mutex
		buckets []bucket
	)

	addBucket := func(order int, items []SearchResult) {
		if len(items) == 0 {
			return
		}
		resMu.Lock()
		buckets = append(buckets, bucket{order: order, items: items})
		resMu.Unlock()
	}

	if src == "all" || src == "archive" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchInternetArchive(ctx, q, cat, limit, page)
			if err == nil {
				addBucket(1, items)
			}
		}()
	}

	if src == "all" || src == "academic" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchAcademicTorrents(ctx, q, cat, page)
			if err == nil {
				addBucket(2, items)
			}
		}()
	}

	if src == "all" || src == "linuxtracker" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := searchLinuxTracker(ctx, q, cat, page)
			if err == nil {
				addBucket(3, items)
			}
		}()
	}

	if src == "all" || src == "custom" {
		indexers := m.cfgStore.Get().SearchIndexers
		for idx, ix := range indexers {
			if !ix.Enabled || strings.TrimSpace(ix.URL) == "" {
				continue
			}
			ixCopy := ix
			ord := 10 + idx
			wg.Add(1)
			go func() {
				defer wg.Done()
				items, err := searchCustomIndexer(ctx, ixCopy, q, limit)
				if err == nil {
					addBucket(ord, items)
				}
			}()
		}
	}

	wg.Wait()

	// Sort buckets deterministically (custom first if present, then Archive, Academic, LinuxTracker).
	for i := 0; i < len(buckets); i++ {
		for j := i + 1; j < len(buckets); j++ {
			if buckets[j].order < buckets[i].order {
				buckets[i], buckets[j] = buckets[j], buckets[i]
			}
		}
	}

	// Round-robin interleave so no single source buries the others when source=all.
	seen := make(map[string]bool)
	filtered := make([]SearchResult, 0, limit)
	maxLen := 0
	for _, b := range buckets {
		if len(b.items) > maxLen {
			maxLen = len(b.items)
		}
	}
	for round := 0; round < maxLen && len(filtered) < limit; round++ {
		for _, b := range buckets {
			if round >= len(b.items) {
				continue
			}
			it := b.items[round]
			if it.TorrentURL == "" && it.MagnetURI == "" {
				continue
			}
			key := strings.ToLower(it.InfoHash)
			if key == "" {
				key = strings.ToLower(it.TorrentURL)
			}
			if key == "" {
				key = strings.ToLower(it.MagnetURI)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			filtered = append(filtered, it)
			if len(filtered) >= limit {
				break
			}
		}
	}
	return filtered, nil
}

func searchInternetArchive(ctx context.Context, query, category string, limit, page int) ([]SearchResult, error) {
	rows := limit
	if rows > 40 {
		rows = 40
	}
	// Exclude access-restricted-item:true so Archive.org does not return HTTP 401 on download.
	clauses := []string{
		`format:"Archive BitTorrent"`,
		`NOT mediatype:collection`,
		`NOT access-restricted-item:true`,
	}
	if query != "" {
		safe := strings.ReplaceAll(query, `"`, " ")
		clauses = append(clauses, fmt.Sprintf(`(title:(%s) OR identifier:(%s) OR subject:(%s))`, safe, safe, safe))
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
	u.Add("fl[]", "btih")
	u.Add("fl[]", "date")
	u.Add("sort[]", "downloads desc")
	u.Set("rows", strconv.Itoa(rows))
	u.Set("page", strconv.Itoa(page))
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
				BTIH       string `json:"btih"`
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
		hash := strings.ToLower(strings.TrimSpace(d.BTIH))
		if len(hash) != 40 {
			hash = ""
		}
		out = append(out, SearchResult{
			Title:      title,
			Source:     "Internet Archive",
			Category:   d.MediaType,
			Size:       d.ItemSize,
			Downloads:  d.Downloads,
			InfoHash:   hash,
			TorrentURL: fmt.Sprintf("https://archive.org/download/%s/%s_archive.torrent", esc, esc),
			MagnetURI:  buildMagnetURI(hash, title),
			DetailsURL: fmt.Sprintf("https://archive.org/details/%s", esc),
			Date:       d.Date,
		})
	}
	return out, nil
}

func searchAcademicTorrents(ctx context.Context, query, category string, page int) ([]SearchResult, error) {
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
				MagnetURI:  buildMagnetURI(h, t),
				DetailsURL: strings.TrimSpace(it.Link),
				Date:       strings.TrimSpace(it.PubDate),
			})
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return filterSearchItemsPage(items, query, category, 25, page), nil
}

func searchLinuxTracker(ctx context.Context, query, category string, page int) ([]SearchResult, error) {
	if category != "all" && category != "software" && category != "iso" && category != "linux" {
		return nil, nil
	}
	u := url.Values{}
	if query != "" {
		u.Set("q", query)
	}
	if page > 1 {
		u.Set("page", strconv.Itoa(page))
	}
	target := "https://linuxtracker.org/torrents/"
	if enc := u.Encode(); enc != "" {
		target += "?" + enc
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	htmlStr := string(body)
	rows := ltRowRe.FindAllStringSubmatch(htmlStr, -1)
	out := make([]SearchResult, 0, 25)
	for _, row := range rows {
		cell := row[1]
		linkMatch := ltLinkRe.FindStringSubmatch(cell)
		if len(linkMatch) < 3 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(linkMatch[1]))
		title := strings.TrimSpace(html.UnescapeString(tagStripRe.ReplaceAllString(linkMatch[2], "")))
		if title == "" {
			continue
		}
		cat := "Linux ISO"
		if cm := ltCatRe.FindStringSubmatch(cell); len(cm) >= 2 {
			c := strings.TrimSpace(html.UnescapeString(tagStripRe.ReplaceAllString(cm[1], "")))
			if c != "" {
				cat = c
			}
		}
		size := parseHumanSize(cell)
		strongs := ltStrongRe.FindAllStringSubmatch(cell, -1)
		seeders := 0
		downloads := int64(0)
		if len(strongs) >= 1 {
			seeders, _ = strconv.Atoi(strongs[0][1])
		}
		if len(strongs) >= 3 {
			downloads, _ = strconv.ParseInt(strongs[2][1], 10, 64)
		}
		out = append(out, SearchResult{
			Title:      title,
			Source:     "LinuxTracker",
			Category:   cat,
			Size:       size,
			Seeders:    seeders,
			Downloads:  downloads,
			InfoHash:   hash,
			TorrentURL: fmt.Sprintf("https://linuxtracker.org/torrents/%s/download/", hash),
			MagnetURI:  buildMagnetURI(hash, title),
			DetailsURL: fmt.Sprintf("https://linuxtracker.org/torrents/%s/", hash),
		})
		if len(out) >= 25 {
			break
		}
	}
	return out, nil
}

func searchCustomIndexer(ctx context.Context, ix config.SearchIndexer, query string, limit int) ([]SearchResult, error) {
	rawURL := strings.TrimSpace(ix.URL)
	if rawURL == "" {
		return nil, nil
	}
	if strings.ToLower(ix.Type) == "torznab" {
		u, err := url.Parse(rawURL)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("t", "search")
		q.Set("q", query)
		if ix.APIKey != "" {
			q.Set("apikey", ix.APIKey)
		}
		u.RawQuery = q.Encode()
		rawURL = u.String()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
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
		return nil, fmt.Errorf("%s HTTP %d", ix.Name, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Channel struct {
			Items []struct {
				Title     string `xml:"title"`
				Link      string `xml:"link"`
				GUID      string `xml:"guid"`
				Comments  string `xml:"comments"`
				Category  string `xml:"category"`
				PubDate   string `xml:"pubDate"`
				Size      int64  `xml:"size"`
				Enclosure struct {
					URL    string `xml:"url,attr"`
					Length string `xml:"length,attr"`
				} `xml:"enclosure"`
				Attrs []struct {
					Name  string `xml:"name,attr"`
					Value string `xml:"value,attr"`
				} `xml:"http://torznab.com/schemas/2015/feed attr"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	srcName := strings.TrimSpace(ix.Name)
	if srcName == "" {
		srcName = "Custom Indexer"
	}
	items := make([]SearchResult, 0, len(doc.Channel.Items))
	for _, it := range doc.Channel.Items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		tURL := strings.TrimSpace(it.Enclosure.URL)
		if tURL == "" {
			tURL = strings.TrimSpace(it.Link)
		}
		magnet := ""
		if strings.HasPrefix(strings.ToLower(tURL), "magnet:") {
			magnet = tURL
			tURL = ""
		}
		sz := it.Size
		if sz == 0 && it.Enclosure.Length != "" {
			sz, _ = strconv.ParseInt(strings.TrimSpace(it.Enclosure.Length), 10, 64)
		}
		hash := ""
		seeders := 0
		for _, a := range it.Attrs {
			switch strings.ToLower(a.Name) {
			case "magneturl":
				if magnet == "" {
					magnet = strings.TrimSpace(a.Value)
				}
			case "infohash":
				h := strings.ToLower(strings.TrimSpace(a.Value))
				if len(h) == 40 {
					hash = h
				}
			case "seeders":
				seeders, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "size":
				if sz == 0 {
					sz, _ = strconv.ParseInt(strings.TrimSpace(a.Value), 10, 64)
				}
			}
		}
		if hash == "" && len(strings.TrimSpace(it.GUID)) == 40 {
			hash = strings.ToLower(strings.TrimSpace(it.GUID))
		}
		if magnet == "" && hash != "" {
			magnet = buildMagnetURI(hash, title)
		}
		if tURL == "" && magnet == "" {
			continue
		}
		items = append(items, SearchResult{
			Title:      title,
			Source:     srcName,
			Category:   strings.TrimSpace(it.Category),
			Size:       sz,
			Seeders:    seeders,
			InfoHash:   hash,
			TorrentURL: tURL,
			MagnetURI:  magnet,
			DetailsURL: strings.TrimSpace(it.Comments),
			Date:       strings.TrimSpace(it.PubDate),
		})
	}
	if strings.ToLower(ix.Type) == "rss" {
		return filterSearchItemsPage(items, query, "all", limit, 1), nil
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func parseHumanSize(s string) int64 {
	m := ltSizeRe.FindStringSubmatch(s)
	if len(m) < 3 {
		return 0
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(m[2]) {
	case "TB", "TIB":
		return int64(val * 1024 * 1024 * 1024 * 1024)
	case "GB", "GIB":
		return int64(val * 1024 * 1024 * 1024)
	case "MB", "MIB":
		return int64(val * 1024 * 1024)
	case "KB", "KIB":
		return int64(val * 1024)
	default:
		return int64(val)
	}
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

func filterSearchItemsPage(items []SearchResult, query, category string, pageSize, page int) []SearchResult {
	terms := strings.Fields(strings.ToLower(query))
	matches := make([]SearchResult, 0, pageSize*page)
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
		matches = append(matches, it)
	}
	start := (page - 1) * pageSize
	if start >= len(matches) {
		return nil
	}
	end := start + pageSize
	if end > len(matches) {
		end = len(matches)
	}
	return matches[start:end]
}
