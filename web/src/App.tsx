import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Download,
  Upload,
  Plus,
  Pause,
  Play,
  Trash2,
  Settings,
  Rss,
  PackagePlus,
  Search,
  Gauge,
  Folder,
  Layers,
  AlertCircle,
  CheckCircle2,
  RefreshCw,
  ListOrdered,
  Menu,
  X,
  HardDrive,
  Users,
  FileDown,
} from 'lucide-react';
import { api, exportTorrentUrl, getSavedToken, setSavedToken, wsUrl } from './api';
import type { EngineConfig, StateSnapshot, TorrentState, TorrentSummary } from './types';
import { formatBytes, formatETA, formatSpeed, formatUptime } from './utils';
import { SpeedGraph } from './components/SpeedGraph';
import { AddTorrentModal } from './components/AddTorrentModal';
import { CreateTorrentModal } from './components/CreateTorrentModal';
import { SettingsModal } from './components/SettingsModal';
import { RSSView } from './components/RSSView';
import { SearchView } from './components/SearchView';
import { DetailDrawer } from './components/DetailDrawer';

type ViewMode = 'torrents' | 'search' | 'rss';
type StatusFilter = 'all' | TorrentState;
type SortKey = 'addedAt' | 'name' | 'progress' | 'totalSize' | 'downloadRate' | 'ratio';

export function App() {
  const [snap, setSnap] = useState<StateSnapshot | null>(null);
  const [categories, setCategories] = useState<string[]>([
    'General',
    'Linux & OS',
    'Datasets',
    'Media',
    'Backups',
    'Archives',
  ]);
  const [wsOnline, setWsOnline] = useState(false);
  const [view, setView] = useState<ViewMode>('torrents');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [catFilter, setCatFilter] = useState<string>('all');
  const [query, setQuery] = useState('');
  const [sortKey, setSortKey] = useState<SortKey>('addedAt');
  const [selectedHash, setSelectedHash] = useState<string | null>(null);
  const [showAdd, setShowAdd] = useState(false);
  const [droppedFile, setDroppedFile] = useState<File | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<{ hash: string; name: string } | null>(null);
  const [deleteFiles, setDeleteFiles] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const [toast, setToast] = useState('');
  const [needsAuth, setNeedsAuth] = useState(false);
  const [tokenInput, setTokenInput] = useState(getSavedToken());
  const toastTimer = useRef<number | null>(null);

  const notify = (msg: string) => {
    setToast(msg);
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToast(''), 3200);
  };

  const fetchInitial = async () => {
    try {
      const [s, cfg] = await Promise.all([api.state(), api.getSettings()]);
      setSnap(s);
      if (cfg.categories?.length) setCategories(cfg.categories);
      setNeedsAuth(false);
    } catch (e) {
      if (e instanceof Error && /authentication required|401/i.test(e.message)) {
        setNeedsAuth(true);
      }
    }
  };

  useEffect(() => {
    fetchInitial();
  }, []);

  useEffect(() => {
    if (needsAuth) return;
    let closed = false;
    let ws: WebSocket | null = null;
    let retryTimer: number | null = null;

    const connect = () => {
      if (closed) return;
      ws = new WebSocket(wsUrl());
      ws.onopen = () => setWsOnline(true);
      ws.onmessage = (ev) => {
        try {
          setSnap(JSON.parse(ev.data) as StateSnapshot);
        } catch {
          // ignore malformed frame
        }
      };
      ws.onclose = () => {
        setWsOnline(false);
        if (!closed) retryTimer = window.setTimeout(connect, 2000);
      };
      ws.onerror = () => ws?.close();
    };

    connect();
    return () => {
      closed = true;
      if (retryTimer) window.clearTimeout(retryTimer);
      ws?.close();
    };
  }, [needsAuth]);

  // Global drag-and-drop .torrent file support
  useEffect(() => {
    let counter = 0;
    const onEnter = (e: DragEvent) => {
      e.preventDefault();
      counter++;
      if (e.dataTransfer?.types.includes('Files')) setDragActive(true);
    };
    const onLeave = (e: DragEvent) => {
      e.preventDefault();
      counter--;
      if (counter <= 0) {
        counter = 0;
        setDragActive(false);
      }
    };
    const onOver = (e: DragEvent) => e.preventDefault();
    const onDrop = (e: DragEvent) => {
      e.preventDefault();
      counter = 0;
      setDragActive(false);
      const f = e.dataTransfer?.files?.[0];
      if (f) {
        setDroppedFile(f);
        setShowAdd(true);
      }
    };
    window.addEventListener('dragenter', onEnter);
    window.addEventListener('dragleave', onLeave);
    window.addEventListener('dragover', onOver);
    window.addEventListener('drop', onDrop);
    return () => {
      window.removeEventListener('dragenter', onEnter);
      window.removeEventListener('dragleave', onLeave);
      window.removeEventListener('dragover', onOver);
      window.removeEventListener('drop', onDrop);
    };
  }, []);

  const torrents = snap?.torrents || [];
  const stats = snap?.stats;

  const counts = useMemo(() => {
    const map: Record<string, number> = { all: torrents.length };
    for (const t of torrents) {
      map[t.state] = (map[t.state] || 0) + 1;
    }
    return map;
  }, [torrents]);

  const catCounts = useMemo(() => {
    const map: Record<string, number> = {};
    for (const t of torrents) {
      map[t.category] = (map[t.category] || 0) + 1;
    }
    return map;
  }, [torrents]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return torrents
      .filter((t) => (statusFilter === 'all' ? true : t.state === statusFilter))
      .filter((t) => (catFilter === 'all' ? true : t.category === catFilter))
      .filter((t) =>
        !q
          ? true
          : t.name.toLowerCase().includes(q) ||
            t.infoHash.toLowerCase().includes(q) ||
            (t.tags || []).some((tag) => tag.toLowerCase().includes(q))
      )
      .sort((a, b) => {
        if (sortKey === 'name') return a.name.localeCompare(b.name);
        return (b[sortKey] as number) - (a[sortKey] as number);
      });
  }, [torrents, statusFilter, catFilter, query, sortKey]);

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    try {
      await api.remove(deleteTarget.hash, deleteFiles);
      if (selectedHash === deleteTarget.hash) setSelectedHash(null);
      notify(deleteFiles ? 'Torrent and files removed.' : 'Torrent removed.');
      setDeleteTarget(null);
      setDeleteFiles(false);
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Delete failed');
    }
  };

  const toggleAltSpeed = async () => {
    try {
      const next = !stats?.altSpeedEnabled;
      await api.setAltSpeed(next);
      notify(`Alt-Speed ${next ? 'enabled' : 'disabled'}.`);
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Failed to toggle alt-speed');
    }
  };

  const diskPct =
    stats && stats.totalDiskBytes > 0
      ? ((stats.totalDiskBytes - stats.freeDiskBytes) / stats.totalDiskBytes) * 100
      : 0;

  if (needsAuth) {
    return (
      <div className="backdrop" style={{ background: '#080c15' }}>
        <div className="modal" style={{ width: 420 }}>
          <div className="modal-head">
            <h2>FluxTorrent Sign In</h2>
          </div>
          <div className="modal-body">
            <div style={{ color: '#8ea0c3', fontSize: '0.86rem' }}>
              This FluxTorrent engine requires an API token. Enter your token from engine settings or <code>config.json</code>.
            </div>
            <div className="field">
              <label>API Token</label>
              <input
                className="input"
                type="password"
                value={tokenInput}
                onChange={(e) => setTokenInput(e.target.value)}
                placeholder="Paste API token…"
              />
            </div>
          </div>
          <div className="modal-foot">
            <button
              className="btn btn-primary"
              onClick={() => {
                setSavedToken(tokenInput.trim());
                fetchInitial();
              }}
            >
              Connect
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      {dragActive && (
        <div className="drop-overlay">
          <div className="drop-box">
            <Upload size={38} color="#38bdf8" />
            <strong style={{ fontSize: '1.15rem' }}>Drop .torrent file to add</strong>
            <span style={{ color: '#8ea0c3', fontSize: '0.85rem' }}>Instant upload with full file selection & sequential options</span>
          </div>
        </div>
      )}

      {/* Sidebar */}
      <aside className={`sidebar ${sidebarOpen ? 'open' : ''}`}>
        <div className="brand">
          <img src="/icon.svg" alt="FluxTorrent" />
          <div>
            <div className="brand-title">FluxTorrent</div>
            <div className="brand-sub">
              <span className={`status-dot ${wsOnline ? 'online' : ''}`} />
              {wsOnline ? `Live · v${stats?.engineVersion || '1.0'}` : 'Connecting…'}
            </div>
          </div>
          <button
            className="btn btn-icon mobile-menu-btn"
            style={{ marginLeft: 'auto' }}
            onClick={() => setSidebarOpen(false)}
          >
            <X size={16} />
          </button>
        </div>

        <div className="nav-section">
          <div className="nav-label">Transfers</div>
          {(
            [
              ['all', 'All Torrents', Layers],
              ['downloading', 'Downloading', Download],
              ['seeding', 'Seeding', Upload],
              ['paused', 'Paused', Pause],
              ['checking', 'Checking', RefreshCw],
              ['metadata', 'Metadata', ListOrdered],
              ['complete', 'Completed', CheckCircle2],
              ['error', 'Errors', AlertCircle],
            ] as const
          ).map(([key, label, Icon]) => (
            <button
              key={key}
              className={`nav-item ${view === 'torrents' && statusFilter === key ? 'active' : ''}`}
              onClick={() => {
                setView('torrents');
                setStatusFilter(key);
                setSidebarOpen(false);
              }}
            >
              <span className="nav-item-left">
                <Icon size={15} /> {label}
              </span>
              <span className="nav-count">{counts[key] || 0}</span>
            </button>
          ))}
        </div>

        <div className="nav-section">
          <div className="nav-label">Categories</div>
          <button
            className={`nav-item ${view === 'torrents' && catFilter === 'all' ? 'active' : ''}`}
            onClick={() => {
              setView('torrents');
              setCatFilter('all');
              setSidebarOpen(false);
            }}
          >
            <span className="nav-item-left">
              <Folder size={15} /> All Categories
            </span>
            <span className="nav-count">{torrents.length}</span>
          </button>
          {categories.map((c) => (
            <button
              key={c}
              className={`nav-item ${view === 'torrents' && catFilter === c ? 'active' : ''}`}
              onClick={() => {
                setView('torrents');
                setCatFilter(c);
                setSidebarOpen(false);
              }}
            >
              <span className="nav-item-left">
                <Folder size={15} /> {c}
              </span>
              <span className="nav-count">{catCounts[c] || 0}</span>
            </button>
          ))}
        </div>

        <div className="nav-section">
          <div className="nav-label">Tools</div>
          <button
            className={`nav-item ${view === 'search' ? 'active' : ''}`}
            onClick={() => {
              setView('search');
              setSidebarOpen(false);
            }}
          >
            <span className="nav-item-left">
              <Search size={15} /> Search Torrents
            </span>
          </button>
          <button
            className={`nav-item ${view === 'rss' ? 'active' : ''}`}
            onClick={() => {
              setView('rss');
              setSidebarOpen(false);
            }}
          >
            <span className="nav-item-left">
              <Rss size={15} /> RSS Auto-Downloader
            </span>
            <span className="nav-count">{snap?.rssFeeds?.length || 0}</span>
          </button>
          <button className="nav-item" onClick={() => { setShowCreate(true); setSidebarOpen(false); }}>
            <span className="nav-item-left">
              <PackagePlus size={15} /> Create .torrent
            </span>
          </button>
          <button className="nav-item" onClick={() => { setShowSettings(true); setSidebarOpen(false); }}>
            <span className="nav-item-left">
              <Settings size={15} /> Settings
            </span>
          </button>
        </div>

        <div className="disk-card">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <span style={{ display: 'flex', alignItems: 'center', gap: 6, color: '#cbd5e1', fontWeight: 600 }}>
              <HardDrive size={14} /> Storage
            </span>
            <span style={{ color: '#8ea0c3' }}>{formatBytes(stats?.freeDiskBytes || 0)} free</span>
          </div>
          <div className="disk-bar">
            <span style={{ width: `${Math.min(100, Math.max(0, diskPct))}%` }} />
          </div>
          <div style={{ color: '#5e7094', fontSize: '0.7rem' }}>
            Port {stats?.listenPort || 42069} · DHT {stats?.dhtEnabled ? 'ON' : 'OFF'} · Up {formatUptime(stats?.uptimeSeconds || 0)}
          </div>
        </div>
      </aside>

      {/* Main Content */}
      <div className="main">
        <header className="topbar">
          <div className="topbar-left">
            <button className="btn btn-icon mobile-menu-btn" onClick={() => setSidebarOpen(true)}>
              <Menu size={18} />
            </button>
            <div className="search-box">
              <Search size={15} />
              <input
                placeholder="Search name, hash, tag…"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
          </div>
          <div className="topbar-right">
            <button
              className={`btn ${stats?.altSpeedEnabled || stats?.schedulerActive ? 'btn-active' : ''}`}
              onClick={toggleAltSpeed}
              title="Toggle alternative speed limits"
            >
              <Gauge size={15} />
              {stats?.altSpeedEnabled || stats?.schedulerActive ? 'Alt Speed' : 'Full Speed'}
            </button>
            <button className="btn" onClick={() => api.resumeAll().then(() => notify('Resumed all torrents.'))} title="Resume all">
              <Play size={15} />
            </button>
            <button className="btn" onClick={() => api.pauseAll().then(() => notify('Paused all torrents.'))} title="Pause all">
              <Pause size={15} />
            </button>
            <button className="btn btn-primary" onClick={() => { setDroppedFile(null); setShowAdd(true); }}>
              <Plus size={16} /> Add Torrent
            </button>
          </div>
        </header>

        <main className="content">
          {/* Telemetry Row */}
          <section className="stats-grid">
            <div className="stat-card">
              <div className="stat-label">
                <Download size={14} color="#38bdf8" /> Download Speed
              </div>
              <div className="stat-value" style={{ color: '#7dd3fc' }}>
                {formatSpeed(stats?.downloadRate || 0)}
              </div>
              <div className="stat-sub">
                Limit: {stats?.downloadLimitBps ? formatSpeed(stats.downloadLimitBps) : 'Unlimited'}
              </div>
            </div>
            <div className="stat-card">
              <div className="stat-label">
                <Upload size={14} color="#10b981" /> Upload Speed
              </div>
              <div className="stat-value" style={{ color: '#6ee7b7' }}>
                {formatSpeed(stats?.uploadRate || 0)}
              </div>
              <div className="stat-sub">
                Limit: {stats?.uploadLimitBps ? formatSpeed(stats.uploadLimitBps) : 'Unlimited'}
              </div>
            </div>
            <div className="stat-card">
              <div className="stat-label">
                <Users size={14} color="#a5b4fc" /> Active Swarm
              </div>
              <div className="stat-value">{stats?.totalPeers || 0} peers</div>
              <div className="stat-sub">
                {stats?.downloadingCount || 0} DL · {stats?.seedingCount || 0} seed · {stats?.pausedCount || 0} paused
              </div>
            </div>
            <div className="stat-card">
              <div className="stat-label">
                <Layers size={14} color="#fcd34d" /> Session Data
              </div>
              <div className="stat-value">{formatBytes(stats?.totalDownloaded || 0)}</div>
              <div className="stat-sub">Uploaded: {formatBytes(stats?.totalUploaded || 0)}</div>
            </div>
            <SpeedGraph history={snap?.history || []} />
          </section>

          {view === 'search' ? (
            <SearchView onAdded={notify} />
          ) : view === 'rss' ? (
            <RSSView
              feeds={snap?.rssFeeds || []}
              categories={categories}
              onRefresh={fetchInitial}
              onToast={notify}
            />
          ) : (
            <>
              <div className="list-toolbar">
                <div className="list-title">
                  {statusFilter === 'all' ? 'All Torrents' : statusFilter.toUpperCase()}
                  {catFilter !== 'all' ? ` · ${catFilter}` : ''} ({filtered.length})
                </div>
                <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                  <span style={{ fontSize: '0.78rem', color: '#8ea0c3' }}>Sort</span>
                  <select className="select" value={sortKey} onChange={(e) => setSortKey(e.target.value as SortKey)}>
                    <option value="addedAt">Recently Added</option>
                    <option value="name">Name</option>
                    <option value="progress">Progress</option>
                    <option value="totalSize">Size</option>
                    <option value="downloadRate">Download Speed</option>
                    <option value="ratio">Share Ratio</option>
                  </select>
                </div>
              </div>

              {filtered.length === 0 ? (
                <div className="empty-state">
                  <div className="empty-icon">
                    <Download size={26} />
                  </div>
                  <strong style={{ color: '#e8eefc', fontSize: '1rem' }}>
                    {torrents.length === 0 ? 'No torrents added yet' : 'No torrents match this filter'}
                  </strong>
                  <div style={{ maxWidth: 460, fontSize: '0.86rem' }}>
                    Add a magnet URI, upload or drag-and-drop a <code>.torrent</code> file, paste a direct URL, or configure RSS rules.
                  </div>
                  <div style={{ display: 'flex', gap: 10, marginTop: 4 }}>
                    <button className="btn btn-primary" onClick={() => setShowAdd(true)}>
                      <Plus size={15} /> Add Torrent
                    </button>
                    <button className="btn" onClick={() => setShowCreate(true)}>
                      <PackagePlus size={15} /> Create .torrent
                    </button>
                  </div>
                </div>
              ) : (
                <div className="torrent-list">
                  {filtered.map((t: TorrentSummary) => (
                    <div
                      key={t.infoHash}
                      className={`torrent-card ${selectedHash === t.infoHash ? 'selected' : ''}`}
                      onClick={() => setSelectedHash(t.infoHash)}
                    >
                      <div className="tc-top">
                        <div className="tc-title-wrap">
                          <div className="tc-name">{t.name}</div>
                          <div className="tc-badges">
                            <span className={`badge badge-${t.state}`}>{t.state}</span>
                            <span className="badge">{t.category}</span>
                            {t.sequential && <span className="badge badge-seq">Sequential</span>}
                            {(t.tags || []).map((tag) => (
                              <span key={tag} className="badge">
                                #{tag}
                              </span>
                            ))}
                          </div>
                        </div>
                        <div className="tc-actions" onClick={(e) => e.stopPropagation()}>
                          {t.paused ? (
                            <button
                              className="btn btn-icon"
                              title="Resume"
                              onClick={() => api.resume(t.infoHash).then(() => notify(`Resumed ${t.name}`))}
                            >
                              <Play size={14} />
                            </button>
                          ) : (
                            <button
                              className="btn btn-icon"
                              title="Pause"
                              onClick={() => api.pause(t.infoHash).then(() => notify(`Paused ${t.name}`))}
                            >
                              <Pause size={14} />
                            </button>
                          )}
                          <button
                            className={`btn btn-icon ${t.sequential ? 'btn-active' : ''}`}
                            title="Toggle sequential streaming order"
                            onClick={() => api.setSequential(t.infoHash, !t.sequential).then(() => notify(`Sequential ${!t.sequential ? 'ON' : 'OFF'}`))}
                          >
                            <ListOrdered size={14} />
                          </button>
                          <a className="btn btn-icon" title="Export .torrent" href={exportTorrentUrl(t.infoHash)}>
                            <FileDown size={14} />
                          </a>
                          <button
                            className="btn btn-danger btn-icon"
                            title="Remove"
                            onClick={() => setDeleteTarget({ hash: t.infoHash, name: t.name })}
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </div>

                      <div className="progress-track">
                        <div
                          className={`progress-fill ${t.state}`}
                          style={{ width: `${Math.min(100, Math.max(t.state === 'metadata' ? 30 : 0, t.progress))}%` }}
                        />
                      </div>

                      <div className="tc-metrics">
                        <span>
                          <strong>{t.progress.toFixed(1)}%</strong>
                        </span>
                        <span>
                          {formatBytes(t.downloaded)} / <strong>{t.hasMetadata ? formatBytes(t.totalSize) : 'Metadata…'}</strong>
                        </span>
                        <span>
                          ↓ <strong>{formatSpeed(t.downloadRate)}</strong>
                        </span>
                        <span>
                          ↑ <strong>{formatSpeed(t.uploadRate)}</strong>
                        </span>
                        <span>
                          ETA <strong>{formatETA(t.eta)}</strong>
                        </span>
                        <span>
                          Peers <strong>{t.peersActive}</strong> ({t.seeders} seed)
                        </span>
                        <span>
                          Ratio <strong>{t.ratio.toFixed(2)}</strong>
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </main>
      </div>

      {selectedHash && (
        <DetailDrawer
          hash={selectedHash}
          categories={categories}
          onClose={() => setSelectedHash(null)}
          onAction={notify}
          onDeleteRequest={(h, n) => setDeleteTarget({ hash: h, name: n })}
        />
      )}

      {showAdd && (
        <AddTorrentModal
          categories={categories}
          initialFile={droppedFile}
          onClose={() => {
            setShowAdd(false);
            setDroppedFile(null);
          }}
          onAdded={notify}
        />
      )}

      {showCreate && <CreateTorrentModal onClose={() => setShowCreate(false)} onCreated={notify} />}

      {showSettings && (
        <SettingsModal
          onClose={() => setShowSettings(false)}
          onSaved={(cfg: EngineConfig) => {
            if (cfg.categories?.length) setCategories(cfg.categories);
          }}
        />
      )}

      {deleteTarget && (
        <div className="backdrop" onClick={() => setDeleteTarget(null)}>
          <div className="modal" style={{ width: 440 }} onClick={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <h2>Remove Torrent</h2>
              <button className="btn btn-icon" onClick={() => setDeleteTarget(null)}>
                <X size={16} />
              </button>
            </div>
            <div className="modal-body">
              <div style={{ fontSize: '0.9rem', wordBreak: 'break-word' }}>
                Remove <strong>{deleteTarget.name}</strong> from FluxTorrent?
              </div>
              <label className="checkbox-row">
                <input type="checkbox" checked={deleteFiles} onChange={(e) => setDeleteFiles(e.target.checked)} />
                Also delete downloaded files from disk
              </label>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={() => setDeleteTarget(null)}>
                Cancel
              </button>
              <button className="btn btn-danger" onClick={confirmDelete}>
                Remove
              </button>
            </div>
          </div>
        </div>
      )}

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}
export default App;
