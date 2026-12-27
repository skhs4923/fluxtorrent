import { useState } from 'react';
import { Download, ExternalLink, Globe, Search } from 'lucide-react';
import { api } from '../api';
import type { SearchResult } from '../types';
import { formatBytes } from '../utils';

interface Props {
  onAdded: (msg: string) => void;
}

const SOURCES = [
  ['all', 'All Sources'],
  ['archive', 'Internet Archive'],
  ['academic', 'Academic Torrents'],
  ['linuxtracker', 'LinuxTracker'],
] as const;

const CATEGORIES = [
  ['all', 'All Categories'],
  ['software', 'Software & ISOs'],
  ['movies', 'Movies / Video'],
  ['audio', 'Audio'],
  ['books', 'Books & Texts'],
  ['datasets', 'Datasets & Courses'],
] as const;

export function SearchView({ onAdded }: Props) {
  const [query, setQuery] = useState('');
  const [source, setSource] = useState('all');
  const [category, setCategory] = useState('all');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [busy, setBusy] = useState(false);
  const [addingKey, setAddingKey] = useState('');
  const [searched, setSearched] = useState(false);
  const [err, setErr] = useState('');

  const runSearch = async (overrideSource?: string, overrideCategory?: string) => {
    setErr('');
    setBusy(true);
    setSearched(true);
    try {
      const data = await api.search(
        query.trim(),
        overrideSource ?? source,
        overrideCategory ?? category,
        40
      );
      setResults(data || []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Search failed');
    } finally {
      setBusy(false);
    }
  };

  const addItem = async (item: SearchResult) => {
    const key = item.infoHash || item.torrentUrl || item.title;
    setAddingKey(key);
    setErr('');
    try {
      if (item.magnetUri) {
        await api.addMagnetOrUrl({
          magnet: item.magnetUri,
          name: item.title,
          category: item.source === 'LinuxTracker' ? 'Linux & OS' : item.source === 'Academic Torrents' ? 'Datasets' : 'General',
          start: true,
        });
      } else if (item.torrentUrl) {
        await api.addMagnetOrUrl({
          url: item.torrentUrl,
          name: item.title,
          category: item.source === 'LinuxTracker' ? 'Linux & OS' : item.source === 'Academic Torrents' ? 'Datasets' : 'General',
          start: true,
        });
      }
      onAdded(`Started downloading: ${item.title}`);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to add torrent');
    } finally {
      setAddingKey('');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="stat-card" style={{ gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600 }}>
          <Globe size={18} color="#38bdf8" /> Search Public Torrents Only
        </div>
        <div style={{ fontSize: '0.78rem', color: '#8ea0c3' }}>
          Searches only verified downloadable torrent catalogs (Internet Archive BitTorrent items, Academic Torrents, and LinuxTracker).
        </div>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <div className="search-box" style={{ flex: 1, minWidth: 220 }}>
            <Search size={15} />
            <input
              style={{ width: '100%' }}
              placeholder="Search Linux ISOs, datasets, books, open media…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') runSearch();
              }}
            />
          </div>
          <select
            className="select"
            value={category}
            onChange={(e) => {
              setCategory(e.target.value);
              if (searched) runSearch(source, e.target.value);
            }}
          >
            {CATEGORIES.map(([v, label]) => (
              <option key={v} value={v}>
                {label}
              </option>
            ))}
          </select>
          <button className="btn btn-primary" onClick={() => runSearch()} disabled={busy}>
            <Search size={15} /> {busy ? 'Searching…' : 'Search Torrents'}
          </button>
        </div>

        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {SOURCES.map(([v, label]) => (
            <button
              key={v}
              className={`tab ${source === v ? 'active' : ''}`}
              onClick={() => {
                setSource(v);
                if (searched) runSearch(v, category);
              }}
            >
              {label}
            </button>
          ))}
        </div>

        {err && <div className="error-banner">{err}</div>}
      </div>

      {!searched ? (
        <div className="empty-state">
          <div className="empty-icon">
            <Globe size={24} />
          </div>
          <strong>Search torrent-only web catalogs</strong>
          <div style={{ maxWidth: 460, fontSize: '0.85rem' }}>
            Try searching for <code>ubuntu</code>, <code>blender</code>, <code>probability</code>, or leave blank and click Search to browse top public torrents.
          </div>
        </div>
      ) : busy ? (
        <div className="empty-state">Searching torrent catalogs…</div>
      ) : results.length === 0 ? (
        <div className="empty-state">
          <strong>No matching torrents found</strong>
          <div>Try a broader keyword or switch source to All Sources.</div>
        </div>
      ) : (
        <div className="torrent-list">
          {results.map((item) => {
            const key = item.infoHash || item.torrentUrl || item.title;
            return (
              <div className="torrent-card" key={key} style={{ cursor: 'default' }}>
                <div className="tc-top">
                  <div className="tc-title-wrap">
                    <div className="tc-name">{item.title}</div>
                    <div className="tc-badges">
                      <span className="badge badge-downloading">{item.source}</span>
                      {item.category && <span className="badge">{item.category}</span>}
                      {item.size > 0 && <span className="badge">{formatBytes(item.size)}</span>}
                      {item.downloads > 0 && (
                        <span className="badge badge-seeding">{item.downloads.toLocaleString()} downloads</span>
                      )}
                    </div>
                  </div>
                  <div className="tc-actions">
                    {item.detailsUrl && (
                      <a
                        className="btn btn-icon"
                        href={item.detailsUrl}
                        target="_blank"
                        rel="noreferrer"
                        title="Open source page"
                      >
                        <ExternalLink size={14} />
                      </a>
                    )}
                    <button
                      className="btn btn-primary"
                      disabled={addingKey === key}
                      onClick={() => addItem(item)}
                    >
                      <Download size={14} /> {addingKey === key ? 'Adding…' : 'Download'}
                    </button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
