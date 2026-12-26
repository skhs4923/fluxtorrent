package manager

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fluxtorrent/internal/config"
)

type rssDocument struct {
	Channel struct {
		Items []rssItemXML `xml:"item"`
	} `xml:"channel"`
	Entries []atomEntryXML `xml:"entry"`
}

type rssItemXML struct {
	Title     string `xml:"title"`
	Link      string `xml:"link"`
	GUID      string `xml:"guid"`
	PubDate   string `xml:"pubDate"`
	Enclosure struct {
		URL    string `xml:"url,attr"`
		Length string `xml:"length,attr"`
		Type   string `xml:"type,attr"`
	} `xml:"enclosure"`
}

type atomEntryXML struct {
	Title   string `xml:"title"`
	ID      string `xml:"id"`
	Updated string `xml:"updated"`
	Links   []struct {
		Href   string `xml:"href,attr"`
		Rel    string `xml:"rel,attr"`
		Type   string `xml:"type,attr"`
		Length string `xml:"length,attr"`
	} `xml:"link"`
}

func fetchRSSItems(ctx context.Context, feedURL string) ([]RSSPreviewItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FluxTorrent/1.0")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d from feed", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return nil, err
	}
	return parseRSSBytes(body)
}

func parseRSSBytes(data []byte) ([]RSSPreviewItem, error) {
	var doc rssDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []RSSPreviewItem
	for _, it := range doc.Channel.Items {
		link := strings.TrimSpace(it.Enclosure.URL)
		if link == "" {
			link = strings.TrimSpace(it.Link)
		}
		guid := strings.TrimSpace(it.GUID)
		if guid == "" {
			guid = link
		}
		size, _ := strconv.ParseInt(strings.TrimSpace(it.Enclosure.Length), 10, 64)
		if link == "" {
			continue
		}
		out = append(out, RSSPreviewItem{
			Title:   strings.TrimSpace(it.Title),
			Link:    link,
			GUID:    guid,
			PubDate: strings.TrimSpace(it.PubDate),
			Size:    size,
		})
	}
	for _, en := range doc.Entries {
		link := ""
		var size int64
		for _, l := range en.Links {
			if l.Rel == "enclosure" || strings.Contains(l.Type, "bittorrent") || strings.HasPrefix(l.Href, "magnet:") {
				link = l.Href
				size, _ = strconv.ParseInt(strings.TrimSpace(l.Length), 10, 64)
				break
			}
		}
		if link == "" && len(en.Links) > 0 {
			link = en.Links[0].Href
		}
		guid := strings.TrimSpace(en.ID)
		if guid == "" {
			guid = link
		}
		if link == "" {
			continue
		}
		out = append(out, RSSPreviewItem{
			Title:   strings.TrimSpace(en.Title),
			Link:    strings.TrimSpace(link),
			GUID:    guid,
			PubDate: strings.TrimSpace(en.Updated),
			Size:    size,
		})
	}
	return out, nil
}

func matchesRSSRule(item RSSPreviewItem, feed config.RSSFeed) (bool, error) {
	if inc := strings.TrimSpace(feed.IncludeRe); inc != "" {
		re, err := regexp.Compile("(?i)" + inc)
		if err != nil {
			return false, err
		}
		if !re.MatchString(item.Title) {
			return false, nil
		}
	}
	if exc := strings.TrimSpace(feed.ExcludeRe); exc != "" {
		re, err := regexp.Compile("(?i)" + exc)
		if err != nil {
			return false, err
		}
		if re.MatchString(item.Title) {
			return false, nil
		}
	}
	return true, nil
}
