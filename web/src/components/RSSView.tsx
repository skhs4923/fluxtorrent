import { useState } from 'react';
import { Rss, Plus, Trash2, RefreshCw, Play } from 'lucide-react';
import { api } from '../api';
import type { RSSFeed, RSSPreviewItem } from '../types';
import { formatBytes, formatRelativeTime } from '../utils';

interface Props {
  feeds: RSSFeed[];
  categories: string[];
  onRefresh: () => void;
  onToast: (msg: string) => void;
}

export function RSSView({ feeds, categories, onRefresh, onToast }: Props) {
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [includeRegex, setIncludeRegex] = useState('');
  const [excludeRegex, setExcludeRegex] = useState('');
  const [category, setCategory] = useState(categories[0] || 'General');
  const [intervalMin, setIntervalMin] = useState(15);
  const [preview, setPreview] = useState<{ feedId: string; items: RSSPreviewItem[] } | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const addFeed = async () => {
    setErr('');
    if (!url.trim()) {
      setErr('Feed URL is required.');
      return;
    }
    setBusy(true);
    try {
      await api.saveRSS({
        name: name.trim() || url.trim(),
        url: url.trim(),
        enabled: true,
        intervalMin,
        includeRegex: includeRegex.trim(),
        excludeRegex: excludeRegex.trim(),
        category,
        autoStart: true,
      });
      setName('');
      setUrl('');
      setIncludeRegex('');
      setExcludeRegex('');
      onRefresh();
      onToast('RSS feed added.');
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to add RSS feed');
    } finally {
      setBusy(false);
    }
  };

  const checkFeed = async (id: string, autoAdd: boolean) => {
    setErr('');
    try {
      const items = await api.checkRSS(id, autoAdd);
      setPreview({ feedId: id, items: items || [] });
      onRefresh();
      onToast(autoAdd ? 'RSS auto-download check complete.' : `Fetched ${items?.length || 0} feed items.`);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'RSS check failed');
    }
  };

  const removeFeed = async (id: string) => {
    try {
      await api.deleteRSS(id);
      if (preview?.feedId === id) setPreview(null);
      onRefresh();
      onToast('RSS feed removed.');
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Delete failed');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="stat-card" style={{ gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 600 }}>
          <Rss size={18} color="#38bdf8" /> Add RSS Auto-Download Feed
        </div>
        {err && <div className="error-banner">{err}</div>}
        <div className="grid-2">
          <div className="field">
            <label>Feed Name</label>
            <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Linux Distro Releases" />
          </div>
          <div className="field">
            <label>RSS / Atom Feed URL</label>
            <input className="input" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://example.org/torrents.xml" />
          </div>
          <div className="field">
            <label>Include Regex (optional)</label>
            <input className="input" value={includeRegex} onChange={(e) => setIncludeRegex(e.target.value)} placeholder="amd64|LTS" />
          </div>
          <div className="field">
            <label>Exclude Regex (optional)</label>
            <input className="input" value={excludeRegex} onChange={(e) => setExcludeRegex(e.target.value)} placeholder="alpha|beta" />
          </div>
          <div className="field">
            <label>Category</label>
            <select className="select" value={category} onChange={(e) => setCategory(e.target.value)}>
              {categories.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label>Poll Interval (minutes)</label>
            <input
              className="input"
              type="number"
              min={5}
              value={intervalMin}
              onChange={(e) => setIntervalMin(Math.max(5, Number(e.target.value)))}
            />
          </div>
        </div>
        <div>
          <button className="btn btn-primary" onClick={addFeed} disabled={busy}>
            <Plus size={15} /> Add RSS Rule
          </button>
        </div>
      </div>

      {feeds.length === 0 ? (
        <div className="empty-state">
          <div className="empty-icon">
            <Rss size={24} />
          </div>
          <strong>No RSS feeds configured</strong>
          <div>Add any RSS/Atom torrent feed above to automatically match and download new releases.</div>
        </div>
      ) : (
        <div className="torrent-list">
          {feeds.map((f) => (
            <div className="torrent-card" key={f.id} style={{ cursor: 'default' }}>
              <div className="tc-top">
                <div className="tc-title-wrap">
                  <div className="tc-name">{f.name}</div>
                  <div style={{ fontSize: '0.77rem', color: '#8ea0c3', marginTop: 3, wordBreak: 'break-all' }}>{f.url}</div>
                  <div className="tc-badges">
                    <span className="badge badge-downloading">{f.category}</span>
                    <span className="badge">Every {f.intervalMin}m</span>
                    {f.includeRegex && <span className="badge badge-seeding">+{f.includeRegex}</span>}
                    {f.excludeRegex && <span className="badge badge-error">-{f.excludeRegex}</span>}
                    <span className="badge">Last check: {formatRelativeTime(f.lastCheck)}</span>
                  </div>
                  {f.lastError && <div className="error-banner" style={{ marginTop: 8 }}>{f.lastError}</div>}
                </div>
                <div className="tc-actions">
                  <button className="btn" onClick={() => checkFeed(f.id, false)} title="Preview items">
                    <RefreshCw size={14} /> Preview
                  </button>
                  <button className="btn btn-primary" onClick={() => checkFeed(f.id, true)} title="Auto-add matched">
                    <Play size={14} /> Run
                  </button>
                  <button className="btn btn-danger btn-icon" onClick={() => removeFeed(f.id)} title="Delete feed">
                    <Trash2 size={14} />
                  </button>
                </div>
              </div>

              {preview?.feedId === f.id && (
                <div className="table-wrap" style={{ marginTop: 8 }}>
                  <table className="table">
                    <thead>
                      <tr>
                        <th>Title</th>
                        <th>Size</th>
                        <th>Rule</th>
                        <th>Status</th>
                      </tr>
                    </thead>
                    <tbody>
                      {preview.items.slice(0, 25).map((it) => (
                        <tr key={it.guid}>
                          <td>{it.title}</td>
                          <td>{it.size > 0 ? formatBytes(it.size) : '—'}</td>
                          <td>
                            <span className={`badge ${it.matched ? 'badge-seeding' : 'badge-paused'}`}>
                              {it.matched ? 'Match' : 'Skipped'}
                            </span>
                          </td>
                          <td>{it.alreadySeen ? 'Added' : 'New'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
