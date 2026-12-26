import { useEffect, useState } from 'react';
import {
  X,
  Copy,
  Download,
  Play,
  Pause,
  RefreshCw,
  Trash2,
  ListOrdered,
  FileDown,
  Tv,
  Plus,
} from 'lucide-react';
import { api, exportTorrentUrl, streamUrl } from '../api';
import type { FileItem, TorrentDetail } from '../types';
import { formatBytes, formatETA, formatSpeed } from '../utils';

interface Props {
  hash: string;
  categories: string[];
  onClose: () => void;
  onAction: (msg: string) => void;
  onDeleteRequest: (hash: string, name: string) => void;
}

export function DetailDrawer({ hash, categories, onClose, onAction, onDeleteRequest }: Props) {
  const [tab, setTab] = useState<'overview' | 'files' | 'peers' | 'trackers'>('overview');
  const [detail, setDetail] = useState<TorrentDetail | null>(null);
  const [err, setErr] = useState('');
  const [newTracker, setNewTracker] = useState('');
  const [previewFile, setPreviewFile] = useState<FileItem | null>(null);
  const [editCat, setEditCat] = useState('');
  const [editTags, setEditTags] = useState('');
  const [editNote, setEditNote] = useState('');

  const load = async () => {
    try {
      const d = await api.detail(hash);
      setDetail(d);
      setErr('');
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to load details');
    }
  };

  useEffect(() => {
    load();
    const id = setInterval(load, 1500);
    return () => clearInterval(id);
  }, [hash]);

  useEffect(() => {
    if (detail) {
      setEditCat(detail.category);
      setEditTags((detail.tags || []).join(', '));
      setEditNote(detail.note || '');
    }
  }, [detail?.infoHash]);

  const setPrio = async (fileIdx: number, priority: string) => {
    try {
      await api.setFilePriority(hash, fileIdx, priority);
      onAction(`Updated file priority to ${priority}.`);
      load();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Priority update failed');
    }
  };

  const addTracker = async () => {
    if (!newTracker.trim()) return;
    try {
      await api.addTrackers(hash, [newTracker.trim()]);
      setNewTracker('');
      onAction('Tracker added.');
      load();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to add tracker');
    }
  };

  const saveMeta = async () => {
    try {
      await api.patchMeta(hash, {
        category: editCat,
        tags: editTags
          .split(',')
          .map((t) => t.trim())
          .filter(Boolean),
        note: editNote,
      });
      onAction('Metadata saved.');
      load();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Save failed');
    }
  };

  return (
    <div className="drawer-backdrop" onClick={onClose}>
      <div className="drawer" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <div style={{ minWidth: 0 }}>
            <h2 style={{ wordBreak: 'break-word' }}>{detail?.name || 'Loading…'}</h2>
            {detail && (
              <div style={{ fontSize: '0.75rem', color: '#8ea0c3', marginTop: 3 }}>
                {detail.progress.toFixed(1)}% · {formatBytes(detail.downloaded)} / {formatBytes(detail.totalSize)} · ETA{' '}
                {formatETA(detail.eta)}
              </div>
            )}
          </div>
          <button className="btn btn-icon" onClick={onClose}>
            <X size={16} />
          </button>
        </div>

        <div className="modal-body" style={{ flex: 1 }}>
          {detail && (
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              {detail.paused ? (
                <button className="btn btn-primary" onClick={() => api.resume(hash).then(() => { onAction('Resumed.'); load(); })}>
                  <Play size={14} /> Resume
                </button>
              ) : (
                <button className="btn" onClick={() => api.pause(hash).then(() => { onAction('Paused.'); load(); })}>
                  <Pause size={14} /> Pause
                </button>
              )}
              <button
                className={`btn ${detail.sequential ? 'btn-active' : ''}`}
                onClick={() => api.setSequential(hash, !detail.sequential).then(() => { onAction(`Sequential ${!detail.sequential ? 'enabled' : 'disabled'}.`); load(); })}
              >
                <ListOrdered size={14} /> Sequential {detail.sequential ? 'ON' : 'OFF'}
              </button>
              <button className="btn" onClick={() => api.recheck(hash).then(() => { onAction('Hash recheck started.'); load(); })}>
                <RefreshCw size={14} /> Recheck
              </button>
              <a className="btn" href={exportTorrentUrl(hash)}>
                <FileDown size={14} /> .torrent
              </a>
              <button className="btn btn-danger" onClick={() => onDeleteRequest(hash, detail.name)}>
                <Trash2 size={14} /> Remove
              </button>
            </div>
          )}

          <div className="tabs">
            <button className={`tab ${tab === 'overview' ? 'active' : ''}`} onClick={() => setTab('overview')}>
              Overview & Pieces
            </button>
            <button className={`tab ${tab === 'files' ? 'active' : ''}`} onClick={() => setTab('files')}>
              Files ({detail?.files.length || 0})
            </button>
            <button className={`tab ${tab === 'peers' ? 'active' : ''}`} onClick={() => setTab('peers')}>
              Peers ({detail?.peers.length || 0})
            </button>
            <button className={`tab ${tab === 'trackers' ? 'active' : ''}`} onClick={() => setTab('trackers')}>
              Trackers ({detail?.trackers.length || 0})
            </button>
          </div>

          {err && <div className="error-banner">{err}</div>}

          {detail && tab === 'overview' && (
            <>
              <div className="kv-grid">
                <div className="kv">
                  <div className="kv-k">Info Hash</div>
                  <div className="kv-v" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                    <span>{detail.infoHash}</span>
                    <button
                      className="btn btn-icon"
                      onClick={() => {
                        navigator.clipboard?.writeText(detail.infoHash);
                        onAction('Info hash copied.');
                      }}
                    >
                      <Copy size={13} />
                    </button>
                  </div>
                </div>
                <div className="kv">
                  <div className="kv-k">Save Path</div>
                  <div className="kv-v">{detail.savePath}</div>
                </div>
                <div className="kv">
                  <div className="kv-k">Pieces</div>
                  <div className="kv-v">
                    {detail.piecesComplete} / {detail.numPieces} ({formatBytes(detail.pieceLength)} each)
                  </div>
                </div>
                <div className="kv">
                  <div className="kv-k">Share Ratio / Uploaded</div>
                  <div className="kv-v">
                    {detail.ratio.toFixed(2)} · {formatBytes(detail.uploaded)}
                  </div>
                </div>
                <div className="kv">
                  <div className="kv-k">Speeds</div>
                  <div className="kv-v">
                    ↓ {formatSpeed(detail.downloadRate)} · ↑ {formatSpeed(detail.uploadRate)}
                  </div>
                </div>
                <div className="kv">
                  <div className="kv-k">Privacy / Wasted</div>
                  <div className="kv-v">
                    {detail.isPrivate ? 'Private' : 'Public'} · {detail.wastedRead} wasted chunks
                  </div>
                </div>
              </div>

              <div className="field">
                <label>Magnet URI</label>
                <div style={{ display: 'flex', gap: 8 }}>
                  <input className="input" value={detail.magnetUri} readOnly />
                  <button
                    className="btn"
                    onClick={() => {
                      navigator.clipboard?.writeText(detail.magnetUri);
                      onAction('Magnet URI copied.');
                    }}
                  >
                    <Copy size={14} />
                  </button>
                </div>
              </div>

              {detail.pieceMap.length > 0 && (
                <div className="field">
                  <label>Piece Availability Map ({detail.piecesComplete}/{detail.numPieces} verified)</label>
                  <div className="piece-grid">
                    {detail.pieceMap.map((state, idx) => (
                      <div key={idx} className={`piece-cell p${state}`} title={`Bucket ${idx + 1}: ${state === 2 ? 'Complete' : state === 1 ? 'Partial' : 'Missing'}`} />
                    ))}
                  </div>
                </div>
              )}

              <div className="grid-2">
                <div className="field">
                  <label>Category</label>
                  <select className="select" value={editCat} onChange={(e) => setEditCat(e.target.value)}>
                    {categories.map((c) => (
                      <option key={c} value={c}>
                        {c}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="field">
                  <label>Tags (comma separated)</label>
                  <input className="input" value={editTags} onChange={(e) => setEditTags(e.target.value)} />
                </div>
              </div>
              <div className="field">
                <label>Personal Note</label>
                <input className="input" value={editNote} onChange={(e) => setEditNote(e.target.value)} />
              </div>
              <div>
                <button className="btn btn-primary" onClick={saveMeta}>
                  Save Metadata
                </button>
              </div>
            </>
          )}

          {detail && tab === 'files' && (
            <>
              {previewFile && (
                <div className="kv" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <strong style={{ fontSize: '0.84rem' }}>Streaming: {previewFile.path}</strong>
                    <button className="btn btn-icon" onClick={() => setPreviewFile(null)}>
                      <X size={14} />
                    </button>
                  </div>
                  {previewFile.mimeType.startsWith('video/') && (
                    <video controls autoPlay style={{ width: '100%', borderRadius: 8, maxHeight: 280 }} src={streamUrl(hash, previewFile.index)} />
                  )}
                  {previewFile.mimeType.startsWith('audio/') && (
                    <audio controls autoPlay style={{ width: '100%' }} src={streamUrl(hash, previewFile.index)} />
                  )}
                  {previewFile.mimeType.startsWith('image/') && (
                    <img alt={previewFile.path} style={{ maxWidth: '100%', maxHeight: 280, borderRadius: 8 }} src={streamUrl(hash, previewFile.index)} />
                  )}
                  {(previewFile.mimeType === 'application/pdf' || previewFile.mimeType.startsWith('text/')) && (
                    <iframe title={previewFile.path} style={{ width: '100%', height: 260, border: '1px solid #1e2a45', borderRadius: 8 }} src={streamUrl(hash, previewFile.index)} />
                  )}
                </div>
              )}

              {detail.files.length === 0 ? (
                <div style={{ color: '#8ea0c3' }}>Waiting for torrent metadata from peers/DHT…</div>
              ) : (
                <div className="table-wrap">
                  <table className="table">
                    <thead>
                      <tr>
                        <th>File</th>
                        <th>Size</th>
                        <th>Progress</th>
                        <th>Priority</th>
                        <th>Actions</th>
                      </tr>
                    </thead>
                    <tbody>
                      {detail.files.map((f) => (
                        <tr key={f.index}>
                          <td style={{ maxWidth: 240, wordBreak: 'break-word' }}>{f.path}</td>
                          <td>{formatBytes(f.length)}</td>
                          <td>{f.progress.toFixed(1)}%</td>
                          <td>
                            <select
                              className="select"
                              style={{ padding: '4px 6px', fontSize: '0.75rem' }}
                              value={f.priority}
                              onChange={(e) => setPrio(f.index, e.target.value)}
                            >
                              <option value="skip">Skip</option>
                              <option value="normal">Normal</option>
                              <option value="high">High</option>
                            </select>
                          </td>
                          <td>
                            <div style={{ display: 'flex', gap: 5 }}>
                              {f.streamable && (
                                <button className="btn btn-icon" title="Stream / Preview" onClick={() => setPreviewFile(f)}>
                                  <Tv size={13} />
                                </button>
                              )}
                              <a className="btn btn-icon" title="Download file" href={streamUrl(hash, f.index, true)}>
                                <Download size={13} />
                              </a>
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </>
          )}

          {detail && tab === 'peers' && (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Peer</th>
                    <th>Proto</th>
                    <th>Source</th>
                    <th>Progress</th>
                    <th>↓ Rate</th>
                    <th>↑ Rate</th>
                  </tr>
                </thead>
                <tbody>
                  {detail.peers.length === 0 ? (
                    <tr>
                      <td colSpan={6} style={{ color: '#8ea0c3', textAlign: 'center', padding: 18 }}>
                        No active peer connections yet.
                      </td>
                    </tr>
                  ) : (
                    detail.peers.map((p, idx) => (
                      <tr key={`${p.addr}-${idx}`}>
                        <td>{p.addr}</td>
                        <td>{p.network}</td>
                        <td>{p.discovery || '—'}</td>
                        <td>{p.progress.toFixed(1)}%</td>
                        <td>{formatSpeed(p.downloadRate)}</td>
                        <td>{formatSpeed(p.uploadRate)}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          )}

          {detail && tab === 'trackers' && (
            <>
              <div style={{ display: 'flex', gap: 8 }}>
                <input
                  className="input"
                  placeholder="udp://tracker.opentrackr.org:1337/announce"
                  value={newTracker}
                  onChange={(e) => setNewTracker(e.target.value)}
                />
                <button className="btn btn-primary" onClick={addTracker}>
                  <Plus size={14} /> Add
                </button>
              </div>
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>Tier</th>
                      <th>Tracker URL</th>
                    </tr>
                  </thead>
                  <tbody>
                    {detail.trackers.length === 0 ? (
                      <tr>
                        <td colSpan={2} style={{ color: '#8ea0c3', textAlign: 'center', padding: 18 }}>
                          No trackers (using DHT / PEX).
                        </td>
                      </tr>
                    ) : (
                      detail.trackers.map((tr) => (
                        <tr key={tr.url}>
                          <td>{tr.tier}</td>
                          <td style={{ wordBreak: 'break-all' }}>{tr.url}</td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
