import type { SpeedPoint } from '../types';
import { formatSpeed } from '../utils';

interface Props {
  history: SpeedPoint[];
}

export function SpeedGraph({ history }: Props) {
  const w = 320;
  const h = 68;
  const points = history.length > 1 ? history : [{ time: 0, downloadRate: 0, uploadRate: 0 }, { time: 1, downloadRate: 0, uploadRate: 0 }];
  const maxVal = Math.max(
    1024,
    ...points.map((p) => Math.max(p.downloadRate, p.uploadRate))
  );

  const toPath = (vals: number[]) =>
    vals
      .map((v, i) => {
        const x = (i / (vals.length - 1)) * w;
        const y = h - (v / maxVal) * (h - 6) - 3;
        return `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(' ');

  const dlVals = points.map((p) => p.downloadRate);
  const ulVals = points.map((p) => p.uploadRate);
  const dlLine = toPath(dlVals);
  const ulLine = toPath(ulVals);
  const dlArea = `${dlLine} L${w},${h} L0,${h} Z`;
  const ulArea = `${ulLine} L${w},${h} L0,${h} Z`;

  return (
    <div className="graph-card">
      <div className="graph-head">
        <span>
          <span className="legend-dot" style={{ background: '#38bdf8' }} />
          Download
          <span style={{ marginLeft: 10 }}>
            <span className="legend-dot" style={{ background: '#10b981' }} />
            Upload
          </span>
        </span>
        <span>Peak {formatSpeed(maxVal)}</span>
      </div>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" style={{ width: '100%', height: 64 }}>
        <defs>
          <linearGradient id="dlFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#38bdf8" stopOpacity="0.32" />
            <stop offset="100%" stopColor="#38bdf8" stopOpacity="0.01" />
          </linearGradient>
          <linearGradient id="ulFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#10b981" stopOpacity="0.25" />
            <stop offset="100%" stopColor="#10b981" stopOpacity="0.01" />
          </linearGradient>
        </defs>
        <path d={ulArea} fill="url(#ulFill)" />
        <path d={dlArea} fill="url(#dlFill)" />
        <path d={ulLine} fill="none" stroke="#10b981" strokeWidth="1.7" />
        <path d={dlLine} fill="none" stroke="#38bdf8" strokeWidth="2" />
      </svg>
    </div>
  );
}
