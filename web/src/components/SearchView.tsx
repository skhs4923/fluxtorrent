import { useEffect, useState } from 'react';
import { Download, ExternalLink, Globe, Plus, Search, Settings2, Trash2, X } from 'lucide-react';
import { api } from '../api';
import type { EngineConfig, SearchIndexer, SearchResult } from '../types';
import { formatBytes } from '../utils';

interface Props {
  onAdded: (msg: string) => void;
}

const SOURCES = [
  ['all', 'All Sources'],
  ['archive', 'Internet Archive'],
  ['academic', 'Academic Torrents'],
  ['linuxtracker', 'LinuxTracker'],
  ['custom', 'Custom Indexers'],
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
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [addingKey, setAddingKey] = useState('');
  const [searched, setSearched] = useState(false);
  const [err, setErr] = useState('');

  const [showIndexers, setShowIndexers] = useState(false);
  const [fullCfg, setFullCfg] = useState<EngineConfig | null>(null);
  const [indexers, setIndexers] = useState<SearchIndexer[]>([]);
  const [ixName, setIxName] = useState('');
  const [ixUrl, setIxUrl] = useState('');
  const [ixKey, setIxKey] = useState('');
  const [ixType, setIxType] = useState<'torznab' | 'rss'>('torznab');

  useEffect(() => {
    api
      .getSettings()
      .then((cfg) => {
        setFullCfg(cfg);
        setIndexers(Array.isArray(cfg.searchIndexers) ? cfg.searchIndexers : []);
      })
      .catch(() => {});
  }, []);

  const saveIndexers = async (next: SearchIndexer[]) => {
    setIndexers(next);
    try {
      const base = fullCfg ?? (await api.getSettings());
      const updated = await api.saveSettings({ ...base, searchIndexers: next });
      setFullCfg(updated);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to save indexers');
    }
  };

  const addIndexer = async () => {
    if (!ixUrl.trim()) return;
    const item: SearchIndexer = {
      id: `ix-${Date.now()}`,
      name: ixName.trim() || ixUrl.trim(),
      url: ixUrl.trim(),
      apiKey: ixKey.trim() || undefined,
      type: ixType,
      enabled: true,
    };
    await saveIndexers([...indexers, item]);
    setIxName('');
    setIxUrl('');
    setIxKey('');
  };

  const runSearch = async (overrideSource?: string, overrideCategory?: string, targetPage = 1) => {
    const append = targetPage > 1;
    setErr('');
    if (append) setLoadingMore(true);
    else {
      setBusy(true);
      setSearched(true);
    }
    try {
      const data = await api.search(
        query.trim(),
        overrideSource ?? source,
        overrideCategory ?? category,
        50,
        targetPage
      );
      const list = data || [];
      setPage(targetPage);
      setHasMore(list.length >= 10);
      if (append) {
        setResults((prev) => {
          const seen = new Set(prev.map((r) => (r.infoHash || r.torrentUrl || r.magnetUri || r.title).toLowerCase()));
          const extra = list.filter((r) => !seen.has((r.infoHash || r.torrentUrl || r.magnetUri || r.title).toLowerCase()));
          return [...prev, ...extra];
        });
      } else {
        setResults(list);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Search failed');
    } finally {
      setBusy(false);
      setLoadingMore(false);
    }
  };

  const addItem = async (item: SearchResult) => {
    const key = item.infoHash || item.torrentUrl || item.magnetUri || item.title;
    setAddingKey(key);
    setErr('');
    try {
      // Send both url and magnet so the engine tries the fast .torrent file first
      // and automatically falls back to magnet if the HTTP download fails.
      await api.addMagnetOrUrl({
        url: item.torrentUrl || undefined,
        magnet: item.magnetUri || undefined,
        name: item.title,
        category:
          item.source === 'LinuxTracker'
            ? 'Linux & OS'
            : item.source === 'Academic Torrents'
              ? 'Datasets'
              : 'General',
        start: true,
      });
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
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600 }}>
            <Globe size={18} color="#38bdf8" /> Search Public Torrents & Indexers
          </div>
          <button className="btn" onClick={() => setShowIndexers((v) => !v)}>
            <Settings2 size={14} /> Custom Indexers ({indexers.filter((i) => i.enabled).length})
          </button>
        </div>
        <div style={{ fontSize: '0.78rem', color: '#8ea0c3' }}>
          Searches Internet Archive (downloadable only), Academic Torrents (3,700+ datasets), LinuxTracker, plus any Torznab/RSS indexers you add.
        </div>

        {showIndexers && (
          <div style={{ border: '1px solid #1e2a45', borderRadius: 10, padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <strong style={{ fontSize: '0.86rem' }}>Custom Torznab / RSS Indexers</strong>
              <button className="btn btn-icon" onClick={() => setShowIndexers(false)}>
                <X size={14} />
              </button>
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <input className="input" placeholder="Name (e.g. Prowlarr)" value={ixName} onChange={(e) => setIxName(e.target.value)} style={{ flex: 1, minWidth: 140 }} />
              <input className="input" placeholder="API or RSS URL" value={ixUrl} onChange={(e) => setIxUrl(e.target.value)} style={{ flex: 2, minWidth: 220 }} />
              <input className="input" placeholder="API Key (optional)" value={ixKey} onChange={(e) => setIxKey(e.target.value)} style={{ flex: 1, minWidth: 140 }} />
              <select className="select" value={ixType} onChange={(e) => setIxType(e.target.value as 'torznab' | 'rss')}>
                <option value="torznab">Torznab</option>
                <option value="rss">RSS</option>
              </select>
              <button className="btn btn-primary" onClick={addIndexer}>
                <Plus size={14} /> Add
              </button>
            </div>
            {indexers.length === 0 ? (
              <div style={{ fontSize: '0.78rem', color: '#8ea0c3' }}>
                No custom indexers configured yet. Add any Jackett/Prowlarr Torznab endpoint or torrent RSS feed to search your own sources directly.
              </div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                {indexers.map((ix) => (
                  <div key={ix.id} style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, fontSize: '0.82rem' }}>
                    <label style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <input
                        type="checkbox"
                        checked={ix.enabled}
                        onChange={() => saveIndexers(indexers.map((x) => (x.id === ix.id ? { ...x, enabled: !x.enabled } : x)))}
                      />
                      <span>
                        <strong>{ix.name}</strong> <span style={{ color: '#8ea0c3' }}>({ix.type.toUpperCase()}) · {ix.url}</span>
                      </span>
                    </label>
                    <button className="btn btn-icon" onClick={() => saveIndexers(indexers.filter((x) => x.id !== ix.id))}>
                      <Trash2 size={14} />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <div className="search-box" style={{ flex: 1, minWidth: 220 }}>
            <Search size={15} />
            <input
              style={{ width: '100%' }}
              placeholder="Search Linux ISOs, datasets, books, open media…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') runSearch(source, category, 1);
              }}
            />
          </div>
          <select
            className="select"
            value={category}
            onChange={(e) => {
              setCategory(e.target.value);
              if (searched) runSearch(source, e.target.value, 1);
            }}
          >
            {CATEGORIES.map(([v, label]) => (
              <option key={v} value={v}>
                {label}
              </option>
            ))}
          </select>
          <button className="btn btn-primary" onClick={() => runSearch(source, category, 1)} disabled={busy}>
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
                if (searched) runSearch(v, category, 1);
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
          <strong>Search torrent-only catalogs</strong>
          <div style={{ maxWidth: 480, fontSize: '0.85rem' }}>
            Try <code>ubuntu</code>, <code>blender</code>, <code>python</code>, or <code>imagenet</code>. Need more sources? Click <strong>Custom Indexers</strong> above to connect Jackett, Prowlarr, or any RSS torrent feed.
          </div>
        </div>
      ) : busy ? (
        <div className="empty-state">Searching torrent catalogs…</div>
      ) : results.length === 0 ? (
        <div className="empty-state">
          <strong>No matching torrents found</strong>
          <div>Try a broader keyword, switch to All Sources, or add a custom Torznab/RSS indexer.</div>
        </div>
      ) : (
        <div className="torrent-list">
          {results.map((item) => {
            const key = item.infoHash || item.torrentUrl || item.magnetUri || item.title;
            return (
              <div className="torrent-card" key={key} style={{ cursor: 'default' }}>
                <div className="tc-top">
                  <div className="tc-title-wrap">
                    <div className="tc-name">{item.title}</div>
                    <div className="tc-badges">
                      <span className="badge badge-downloading">{item.source}</span>
                      {item.category && <span className="badge">{item.category}</span>}
                      {item.size > 0 && <span className="badge">{formatBytes(item.size)}</span>}
                      {(item.seeders ?? 0) > 0 && (
                        <span className="badge badge-seeding">{item.seeders} seeds</span>
                      )}
                      {item.downloads > 0 && (
                        <span className="badge">{item.downloads.toLocaleString()} dl</span>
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
          {hasMore && (
            <button
              className="btn"
              style={{ alignSelf: 'center', marginTop: 8 }}
              disabled={loadingMore}
              onClick={() => runSearch(source, category, page + 1)}
            >
              {loadingMore ? 'Loading more…' : 'Load more results'}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
