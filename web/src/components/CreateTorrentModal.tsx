import { useState } from 'react';
import { PackagePlus, X } from 'lucide-react';
import { api } from '../api';

interface Props {
  onClose: () => void;
  onCreated: (msg: string) => void;
}

export function CreateTorrentModal({ onClose, onCreated }: Props) {
  const [sourcePath, setSourcePath] = useState('');
  const [name, setName] = useState('');
  const [trackers, setTrackers] = useState('');
  const [comment, setComment] = useState('');
  const [pieceSize, setPieceSize] = useState(0);
  const [isPrivate, setIsPrivate] = useState(false);
  const [autoSeed, setAutoSeed] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  const submit = async () => {
    setErr('');
    setBusy(true);
    try {
      const { blob, infoHash } = await api.createTorrentDownload({
        sourcePath: sourcePath.trim(),
        name: name.trim() || undefined,
        trackers: trackers
          .split('\n')
          .map((t) => t.trim())
          .filter(Boolean),
        comment: comment.trim() || undefined,
        pieceSize,
        private: isPrivate,
        autoSeed,
      });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${name.trim() || 'created'}.torrent`;
      a.click();
      URL.revokeObjectURL(url);
      onCreated(`Created .torrent (${infoHash.slice(0, 10)}…)`);
      onClose();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to create torrent');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2 style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <PackagePlus size={18} color="#38bdf8" /> Create .torrent File
          </h2>
          <button className="btn btn-icon" onClick={onClose}>
            <X size={16} />
          </button>
        </div>
        <div className="modal-body">
          {err && <div className="error-banner">{err}</div>}
          <div className="field">
            <label>Local File or Folder Path (on Engine Host)</label>
            <input
              className="input"
              placeholder="/path/to/your/file-or-folder"
              value={sourcePath}
              onChange={(e) => setSourcePath(e.target.value)}
            />
          </div>
          <div className="grid-2">
            <div className="field">
              <label>Torrent Name (optional)</label>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Defaults to filename" />
            </div>
            <div className="field">
              <label>Piece Size</label>
              <select className="select" value={pieceSize} onChange={(e) => setPieceSize(Number(e.target.value))}>
                <option value={0}>Auto (256 KB / 512 KB)</option>
                <option value={65536}>64 KB</option>
                <option value={131072}>128 KB</option>
                <option value={262144}>256 KB</option>
                <option value={524288}>512 KB</option>
                <option value={1048576}>1 MB</option>
                <option value={2097152}>2 MB</option>
                <option value={4194304}>4 MB</option>
              </select>
            </div>
          </div>
          <div className="field">
            <label>Tracker Announce URLs (one per line)</label>
            <textarea
              className="textarea"
              placeholder="udp://tracker.opentrackr.org:1337/announce"
              value={trackers}
              onChange={(e) => setTrackers(e.target.value)}
            />
          </div>
          <div className="field">
            <label>Comment (optional)</label>
            <input className="input" value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Shared via FluxTorrent" />
          </div>
          <div style={{ display: 'flex', gap: 18, flexWrap: 'wrap' }}>
            <label className="checkbox-row">
              <input type="checkbox" checked={isPrivate} onChange={(e) => setIsPrivate(e.target.checked)} />
              Private torrent (disable DHT/PEX)
            </label>
            <label className="checkbox-row">
              <input type="checkbox" checked={autoSeed} onChange={(e) => setAutoSeed(e.target.checked)} />
              Start seeding immediately
            </label>
          </div>
        </div>
        <div className="modal-foot">
          <button className="btn" onClick={onClose}>
            Cancel
          </button>
          <button className="btn btn-primary" onClick={submit} disabled={busy}>
            {busy ? 'Building…' : 'Create & Download .torrent'}
          </button>
        </div>
      </div>
    </div>
  );
}
