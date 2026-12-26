import { useEffect, useState } from 'react';
import { Settings, X, KeyRound, Copy } from 'lucide-react';
import { api, setSavedToken } from '../api';
import type { EngineConfig } from '../types';
import { hhmmToMinutes, minutesToHHMM } from '../utils';

interface Props {
  onClose: () => void;
  onSaved: (cfg: EngineConfig) => void;
}

const DAY_LABELS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

export function SettingsModal({ onClose, onSaved }: Props) {
  const [tab, setTab] = useState<'speed' | 'protocols' | 'queue' | 'meta' | 'auth'>('speed');
  const [cfg, setCfg] = useState<EngineConfig | null>(null);
  const [catsText, setCatsText] = useState('');
  const [trackersText, setTrackersText] = useState('');
  const [passwordInput, setPasswordInput] = useState('');
  const [err, setErr] = useState('');
  const [msg, setMsg] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api
      .getSettings()
      .then((data) => {
        setCfg(data);
        setCatsText(data.categories.join('\n'));
        setTrackersText((data.defaultTrackers || []).join('\n'));
      })
      .catch((e) => setErr(e.message));
  }, []);

  const save = async () => {
    if (!cfg) return;
    setSaving(true);
    setErr('');
    setMsg('');
    try {
      const payload: EngineConfig = {
        ...cfg,
        categories: catsText
          .split('\n')
          .map((s) => s.trim())
          .filter(Boolean),
        defaultTrackers: trackersText
          .split('\n')
          .map((s) => s.trim())
          .filter(Boolean),
        authPassword: passwordInput.trim() || undefined,
      };
      const updated = await api.saveSettings(payload);
      if (updated.apiToken) setSavedToken(updated.apiToken);
      setCfg(updated);
      setMsg('Settings saved and applied.');
      onSaved(updated);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Save failed');
    } finally {
      setSaving(false);
    }
  };

  const genToken = async () => {
    try {
      const { apiToken } = await api.generateToken();
      setSavedToken(apiToken);
      setCfg((c) => (c ? { ...c, apiToken } : c));
      setMsg('Generated new API token for Android & remote clients.');
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to generate token');
    }
  };

  const toggleDay = (d: number) => {
    if (!cfg) return;
    const exists = cfg.scheduler.days.includes(d);
    const days = exists
      ? cfg.scheduler.days.filter((x) => x !== d)
      : [...cfg.scheduler.days, d].sort();
    setCfg({ ...cfg, scheduler: { ...cfg.scheduler, days } });
  };

  return (
    <div className="backdrop" onClick={onClose}>
      <div className="modal modal-wide" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2 style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <Settings size={18} color="#38bdf8" /> Engine Settings
          </h2>
          <button className="btn btn-icon" onClick={onClose}>
            <X size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div className="tabs">
            <button className={`tab ${tab === 'speed' ? 'active' : ''}`} onClick={() => setTab('speed')}>
              Speed & Scheduler
            </button>
            <button className={`tab ${tab === 'protocols' ? 'active' : ''}`} onClick={() => setTab('protocols')}>
              Protocols
            </button>
            <button className={`tab ${tab === 'queue' ? 'active' : ''}`} onClick={() => setTab('queue')}>
              Queue & Ratios
            </button>
            <button className={`tab ${tab === 'meta' ? 'active' : ''}`} onClick={() => setTab('meta')}>
              Categories & Trackers
            </button>
            <button className={`tab ${tab === 'auth' ? 'active' : ''}`} onClick={() => setTab('auth')}>
              Security & Android Token
            </button>
          </div>

          {err && <div className="error-banner">{err}</div>}
          {msg && <div className="ok-banner">{msg}</div>}
          {!cfg && !err && <div style={{ color: '#8ea0c3' }}>Loading settings…</div>}

          {cfg && tab === 'speed' && (
            <>
              <div className="grid-2">
                <div className="field">
                  <label>Global Download Limit (KB/s, 0 = unlimited)</label>
                  <input
                    className="input"
                    type="number"
                    min={0}
                    value={Math.round(cfg.downloadLimitBps / 1024)}
                    onChange={(e) => setCfg({ ...cfg, downloadLimitBps: Math.max(0, Number(e.target.value)) * 1024 })}
                  />
                </div>
                <div className="field">
                  <label>Global Upload Limit (KB/s, 0 = unlimited)</label>
                  <input
                    className="input"
                    type="number"
                    min={0}
                    value={Math.round(cfg.uploadLimitBps / 1024)}
                    onChange={(e) => setCfg({ ...cfg, uploadLimitBps: Math.max(0, Number(e.target.value)) * 1024 })}
                  />
                </div>
                <div className="field">
                  <label>Alt-Speed Download Limit (KB/s)</label>
                  <input
                    className="input"
                    type="number"
                    min={0}
                    value={Math.round(cfg.altDownloadLimitBps / 1024)}
                    onChange={(e) => setCfg({ ...cfg, altDownloadLimitBps: Math.max(0, Number(e.target.value)) * 1024 })}
                  />
                </div>
                <div className="field">
                  <label>Alt-Speed Upload Limit (KB/s)</label>
                  <input
                    className="input"
                    type="number"
                    min={0}
                    value={Math.round(cfg.altUploadLimitBps / 1024)}
                    onChange={(e) => setCfg({ ...cfg, altUploadLimitBps: Math.max(0, Number(e.target.value)) * 1024 })}
                  />
                </div>
              </div>

              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={cfg.scheduler.enabled}
                  onChange={(e) => setCfg({ ...cfg, scheduler: { ...cfg.scheduler, enabled: e.target.checked } })}
                />
                Enable Bandwidth Scheduler (auto-apply Alt-Speed during window)
              </label>

              {cfg.scheduler.enabled && (
                <>
                  <div className="grid-2">
                    <div className="field">
                      <label>Start Time</label>
                      <input
                        className="input"
                        type="time"
                        value={minutesToHHMM(cfg.scheduler.startMin)}
                        onChange={(e) =>
                          setCfg({ ...cfg, scheduler: { ...cfg.scheduler, startMin: hhmmToMinutes(e.target.value) } })
                        }
                      />
                    </div>
                    <div className="field">
                      <label>End Time</label>
                      <input
                        className="input"
                        type="time"
                        value={minutesToHHMM(cfg.scheduler.endMin)}
                        onChange={(e) =>
                          setCfg({ ...cfg, scheduler: { ...cfg.scheduler, endMin: hhmmToMinutes(e.target.value) } })
                        }
                      />
                    </div>
                  </div>
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    {DAY_LABELS.map((lbl, idx) => (
                      <button
                        key={lbl}
                        type="button"
                        className={`tab ${cfg.scheduler.days.includes(idx) ? 'active' : ''}`}
                        onClick={() => toggleDay(idx)}
                      >
                        {lbl}
                      </button>
                    ))}
                  </div>
                </>
              )}
            </>
          )}

          {cfg && tab === 'protocols' && (
            <>
              <div className="grid-2">
                <div className="field">
                  <label>Listen Port (restart to rebind)</label>
                  <input
                    className="input"
                    type="number"
                    value={cfg.listenPort}
                    onChange={(e) => setCfg({ ...cfg, listenPort: Number(e.target.value) })}
                  />
                </div>
                <div className="field">
                  <label>Header Encryption Mode</label>
                  <select
                    className="select"
                    value={cfg.encryptionMode}
                    onChange={(e) =>
                      setCfg({ ...cfg, encryptionMode: e.target.value as EngineConfig['encryptionMode'] })
                    }
                  >
                    <option value="prefer">Prefer Encrypted</option>
                    <option value="require">Require Encrypted</option>
                    <option value="disable">Disabled</option>
                  </select>
                </div>
              </div>

              <div className="grid-2">
                {(
                  [
                    ['dhtEnabled', 'DHT (BEP-5 distributed peer discovery)'],
                    ['pexEnabled', 'PEX (Peer Exchange)'],
                    ['utpEnabled', 'uTP (UDP Micro Transport Protocol)'],
                    ['tcpEnabled', 'TCP Peer Connections'],
                    ['webSeedsEnabled', 'WebSeeds (BEP-19 HTTP/HTTPS)'],
                    ['webTorrentEnabled', 'WebTorrent Hybrid Peers (WebRTC)'],
                    ['ipv6Enabled', 'IPv6 Support'],
                    ['seedEnabled', 'Allow Seeding / Uploading'],
                  ] as const
                ).map(([key, label]) => (
                  <label className="checkbox-row" key={key}>
                    <input
                      type="checkbox"
                      checked={Boolean(cfg[key])}
                      onChange={(e) => setCfg({ ...cfg, [key]: e.target.checked })}
                    />
                    {label}
                  </label>
                ))}
              </div>
              <div style={{ fontSize: '0.76rem', color: '#8ea0c3' }}>
                Note: Protocol toggles and listen port take effect after restarting the FluxTorrent engine.
              </div>
            </>
          )}

          {cfg && tab === 'queue' && (
            <div className="grid-2">
              <div className="field">
                <label>Max Active Downloads</label>
                <input
                  className="input"
                  type="number"
                  min={1}
                  value={cfg.maxActiveDownloads}
                  onChange={(e) => setCfg({ ...cfg, maxActiveDownloads: Math.max(1, Number(e.target.value)) })}
                />
              </div>
              <div className="field">
                <label>Max Active Uploads</label>
                <input
                  className="input"
                  type="number"
                  min={1}
                  value={cfg.maxActiveUploads}
                  onChange={(e) => setCfg({ ...cfg, maxActiveUploads: Math.max(1, Number(e.target.value)) })}
                />
              </div>
              <div className="field">
                <label>Max Connections Per Torrent</label>
                <input
                  className="input"
                  type="number"
                  min={5}
                  value={cfg.maxConnsPerTorrent}
                  onChange={(e) => setCfg({ ...cfg, maxConnsPerTorrent: Math.max(5, Number(e.target.value)) })}
                />
              </div>
              <div className="field">
                <label>Stop Seeding At Ratio (0 = unlimited)</label>
                <input
                  className="input"
                  type="number"
                  step="0.1"
                  min={0}
                  value={cfg.maxRatio}
                  onChange={(e) => setCfg({ ...cfg, maxRatio: Math.max(0, Number(e.target.value)) })}
                />
              </div>
              <div className="field">
                <label>Stop Seeding After Minutes (0 = unlimited)</label>
                <input
                  className="input"
                  type="number"
                  min={0}
                  value={cfg.maxSeedMinutes}
                  onChange={(e) => setCfg({ ...cfg, maxSeedMinutes: Math.max(0, Number(e.target.value)) })}
                />
              </div>
              <div className="field">
                <label>Downloads Directory</label>
                <input className="input" value={cfg.dataDir} readOnly />
              </div>
            </div>
          )}

          {cfg && tab === 'meta' && (
            <>
              <div className="field">
                <label>Categories (one per line)</label>
                <textarea className="textarea" value={catsText} onChange={(e) => setCatsText(e.target.value)} />
              </div>
              <div className="field">
                <label>Default Trackers Auto-Added to New Torrents (one per line)</label>
                <textarea className="textarea" value={trackersText} onChange={(e) => setTrackersText(e.target.value)} />
              </div>
            </>
          )}

          {cfg && tab === 'auth' && (
            <>
              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={cfg.authEnabled}
                  onChange={(e) => setCfg({ ...cfg, authEnabled: e.target.checked })}
                />
                Require API token or Basic auth for API / WebSocket access
              </label>
              <div className="grid-2">
                <div className="field">
                  <label>Username</label>
                  <input
                    className="input"
                    value={cfg.authUsername}
                    onChange={(e) => setCfg({ ...cfg, authUsername: e.target.value })}
                  />
                </div>
                <div className="field">
                  <label>New Password (optional)</label>
                  <input
                    className="input"
                    type="password"
                    placeholder="Leave blank to keep existing"
                    value={passwordInput}
                    onChange={(e) => setPasswordInput(e.target.value)}
                  />
                </div>
              </div>
              <div className="field">
                <label>API Token (paste into the FluxTorrent Android app)</label>
                <div style={{ display: 'flex', gap: 8 }}>
                  <input className="input" value={cfg.apiToken || ''} readOnly placeholder="No token generated yet" />
                  <button className="btn" type="button" onClick={genToken}>
                    <KeyRound size={15} /> Generate
                  </button>
                  {cfg.apiToken && (
                    <button
                      className="btn"
                      type="button"
                      onClick={() => {
                        navigator.clipboard?.writeText(cfg.apiToken || '');
                        setMsg('Token copied to clipboard.');
                      }}
                    >
                      <Copy size={15} />
                    </button>
                  )}
                </div>
              </div>
            </>
          )}
        </div>

        <div className="modal-foot">
          <button className="btn" onClick={onClose}>
            Close
          </button>
          <button className="btn btn-primary" onClick={save} disabled={saving || !cfg}>
            {saving ? 'Saving…' : 'Save Settings'}
          </button>
        </div>
      </div>
    </div>
  );
}
