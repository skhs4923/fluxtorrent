import { useRef, useState } from 'react';
import { Link2, Upload, Globe, X } from 'lucide-react';
import { api } from '../api';

interface Props {
  categories: string[];
  initialFile?: File | null;
  onClose: () => void;
  onAdded: (msg: string) => void;
}

export function AddTorrentModal({ categories, initialFile, onClose, onAdded }: Props) {
  const [tab, setTab] = useState<'magnet' | 'file' | 'url'>(initialFile ? 'file' : 'magnet');
  const [magnet, setMagnet] = useState('');
  const [url, setUrl] = useState('');
  const [file, setFile] = useState<File | null>(initialFile || null);
  const [name, setName] = useState('');
  const [category, setCategory] = useState(categories[0] || 'General');
  const [tags, setTags] = useState('');
  const [trackers, setTrackers] = useState('');
  const [note, setNote] = useState('');
  const [sequential, setSequential] = useState(false);
  const [start, setStart] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);

  const submit = async () => {
    setErr('');
    setBusy(true);
    try {
      const tagList = tags
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean);
      const trackerList = trackers
        .split('\n')
        .map((t) => t.trim())
        .filter(Boolean);

      if (tab === 'file') {
        if (!file) throw new Error('Choose a .torrent file first');
        const form = new FormData();
        form.append('file', file);
        form.append('category', category);
        form.append('tags', tagList.join(','));
        form.append('sequential', String(sequential));
        form.append('start', String(start));
        form.append('name', name.trim());
        form.append('note', note.trim());
        const added = await api.uploadTorrent(form);
        onAdded(`Added ${added.name}`);
      } else if (tab === 'magnet') {
        const added = await api.addMagnetOrUrl({
          magnet: magnet.trim(),
          category,
          tags: tagList,
          trackers: trackerList,
          sequential,
          start,
          name: name.trim() || undefined,
          note: note.trim() || undefined,
        });
        onAdded(`Added ${added.name}`);
      } else {
        const added = await api.addMagnetOrUrl({
          url: url.trim(),
          category,
          tags: tagList,
          trackers: trackerList,
          sequential,
          start,
          name: name.trim() || undefined,
          note: note.trim() || undefined,
        });
        onAdded(`Added ${added.name}`);
      }
      onClose();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to add torrent');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2>Add Torrent</h2>
          <button className="btn btn-icon" onClick={onClose} aria-label="Close">
            <X size={16} />
          </button>
        </div>
        <div className="modal-body">
          <div className="tabs">
            <button className={`tab ${tab === 'magnet' ? 'active' : ''}`} onClick={() => setTab('magnet')}>
              <Link2 size={14} style={{ verticalAlign: -2, marginRight: 5 }} />
              Magnet URI
            </button>
            <button className={`tab ${tab === 'file' ? 'active' : ''}`} onClick={() => setTab('file')}>
              <Upload size={14} style={{ verticalAlign: -2, marginRight: 5 }} />
              .torrent File
            </button>
            <button className={`tab ${tab === 'url' ? 'active' : ''}`} onClick={() => setTab('url')}>
              <Globe size={14} style={{ verticalAlign: -2, marginRight: 5 }} />
              .torrent URL
            </button>
          </div>

          {err && <div className="error-banner">{err}</div>}

          {tab === 'magnet' && (
            <div className="field">
              <label>Magnet Link</label>
              <textarea
                className="textarea"
                placeholder="magnet:?xt=urn:btih:..."
                value={magnet}
                onChange={(e) => setMagnet(e.target.value)}
                autoFocus
              />
            </div>
          )}

          {tab === 'file' && (
            <div className="field">
              <label>.torrent File</label>
              <div className="file-drop" onClick={() => inputRef.current?.click()}>
                <Upload size={22} style={{ marginBottom: 6, color: '#38bdf8' }} />
                <div>{file ? file.name : 'Click to choose a .torrent file'}</div>
                {file && <div style={{ fontSize: '0.75rem', marginTop: 4 }}>{(file.size / 1024).toFixed(1)} KB</div>}
                <input
                  ref={inputRef}
                  type="file"
                  accept=".torrent,application/x-bittorrent"
                  style={{ display: 'none' }}
                  onChange={(e) => setFile(e.target.files?.[0] || null)}
                />
              </div>
            </div>
          )}

          {tab === 'url' && (
            <div className="field">
              <label>Direct HTTP/HTTPS URL to .torrent</label>
              <input
                className="input"
                placeholder="https://example.org/release.torrent"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                autoFocus
              />
            </div>
          )}

          <div className="grid-2">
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
              <label>Custom Name (optional)</label>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Leave blank for default" />
            </div>
          </div>

          <div className="grid-2">
            <div className="field">
              <label>Tags (comma separated)</label>
              <input className="input" value={tags} onChange={(e) => setTags(e.target.value)} placeholder="iso, backup, 2026" />
            </div>
            <div className="field">
              <label>Note (optional)</label>
              <input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="Personal notes" />
            </div>
          </div>

          {tab !== 'file' && (
            <div className="field">
              <label>Extra Trackers (one per line, optional)</label>
              <textarea
                className="textarea"
                style={{ minHeight: 58 }}
                placeholder="udp://tracker.opentrackr.org:1337/announce"
                value={trackers}
                onChange={(e) => setTrackers(e.target.value)}
              />
            </div>
          )}

          <div style={{ display: 'flex', gap: 18, flexWrap: 'wrap' }}>
            <label className="checkbox-row">
              <input type="checkbox" checked={start} onChange={(e) => setStart(e.target.checked)} />
              Start immediately
            </label>
            <label className="checkbox-row">
              <input type="checkbox" checked={sequential} onChange={(e) => setSequential(e.target.checked)} />
              Sequential download (streaming order)
            </label>
          </div>
        </div>
        <div className="modal-foot">
          <button className="btn" onClick={onClose}>
            Cancel
          </button>
          <button className="btn btn-primary" onClick={submit} disabled={busy}>
            {busy ? 'Adding…' : 'Add Torrent'}
          </button>
        </div>
      </div>
    </div>
  );
}
