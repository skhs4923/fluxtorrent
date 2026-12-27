import type {
  EngineConfig,
  RSSFeed,
  RSSPreviewItem,
  StateSnapshot,
  TorrentDetail,
  TorrentSummary,
} from './types';

const TOKEN_KEY = 'fluxtorrent_api_token';

export function getSavedToken(): string {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setSavedToken(tok: string): void {
  if (tok) localStorage.setItem(TOKEN_KEY, tok);
  else localStorage.removeItem(TOKEN_KEY);
}

function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const h: Record<string, string> = { ...(extra || {}) };
  const tok = getSavedToken();
  if (tok) h['X-API-Key'] = tok;
  return h;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: authHeaders(init?.headers as Record<string, string> | undefined),
  });
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const data = await res.json();
      if (data?.error) msg = data.error;
    } catch {
      // ignore non-JSON error
    }
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

export function streamUrl(hash: string, fileIndex: number, download = false): string {
  const params = new URLSearchParams();
  if (download) params.set('download', 'true');
  const tok = getSavedToken();
  if (tok) params.set('token', tok);
  const qs = params.toString();
  return `/api/torrents/${encodeURIComponent(hash)}/files/${fileIndex}/stream${qs ? `?${qs}` : ''}`;
}

export function exportTorrentUrl(hash: string): string {
  const tok = getSavedToken();
  return `/api/torrents/${encodeURIComponent(hash)}/export${tok ? `?token=${encodeURIComponent(tok)}` : ''}`;
}

export function wsUrl(): string {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const tok = getSavedToken();
  return `${proto}//${location.host}/ws${tok ? `?token=${encodeURIComponent(tok)}` : ''}`;
}

export const api = {
  health: () => req<{ ok: boolean; version: string; authEnabled: boolean }>('/api/health'),
  state: () => req<StateSnapshot>('/api/state'),
  detail: (hash: string) => req<TorrentDetail>(`/api/torrents/${encodeURIComponent(hash)}`),

  addMagnetOrUrl: (body: {
    magnet?: string;
    url?: string;
    category?: string;
    tags?: string[];
    sequential?: boolean;
    start?: boolean;
    trackers?: string[];
    name?: string;
    note?: string;
  }) =>
    req<TorrentSummary>('/api/torrents', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),

  uploadTorrent: (form: FormData) =>
    req<TorrentSummary>('/api/torrents/upload', { method: 'POST', body: form }),

  createTorrentDownload: async (body: {
    sourcePath: string;
    name?: string;
    trackers: string[];
    comment?: string;
    pieceSize: number;
    private: boolean;
    autoSeed: boolean;
  }) => {
    const res = await fetch('/api/torrents/create?download=true', {
      method: 'POST',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      let msg = `HTTP ${res.status}`;
      try {
        const d = await res.json();
        if (d?.error) msg = d.error;
      } catch {
        // ignore
      }
      throw new Error(msg);
    }
    const blob = await res.blob();
    const infoHash = res.headers.get('X-InfoHash') || '';
    return { blob, infoHash };
  },

  pause: (hash: string) => req(`/api/torrents/${encodeURIComponent(hash)}/pause`, { method: 'POST' }),
  resume: (hash: string, force = false) =>
    req(`/api/torrents/${encodeURIComponent(hash)}/resume${force ? '?force=true' : ''}`, {
      method: 'POST',
    }),
  pauseAll: () => req('/api/torrents/pause-all', { method: 'POST' }),
  resumeAll: () => req('/api/torrents/resume-all', { method: 'POST' }),
  recheck: (hash: string) =>
    req(`/api/torrents/${encodeURIComponent(hash)}/recheck`, { method: 'POST' }),
  remove: (hash: string, deleteFiles: boolean) =>
    req(`/api/torrents/${encodeURIComponent(hash)}?deleteFiles=${deleteFiles}`, {
      method: 'DELETE',
    }),
  setSequential: (hash: string, enabled: boolean) =>
    req(`/api/torrents/${encodeURIComponent(hash)}/sequential`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    }),
  setFilePriority: (hash: string, fileIndex: number, priority: string) =>
    req(`/api/torrents/${encodeURIComponent(hash)}/files/${fileIndex}/priority`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ priority }),
    }),
  patchMeta: (
    hash: string,
    body: { category?: string; tags?: string[]; name?: string; note?: string; sequential?: boolean }
  ) =>
    req(`/api/torrents/${encodeURIComponent(hash)}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  addTrackers: (hash: string, trackers: string[]) =>
    req(`/api/torrents/${encodeURIComponent(hash)}/trackers`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ trackers }),
    }),

  getSettings: () => req<EngineConfig>('/api/settings'),
  saveSettings: (cfg: EngineConfig) =>
    req<EngineConfig>('/api/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(cfg),
    }),
  setAltSpeed: (enabled: boolean) =>
    req<{ enabled: boolean }>('/api/settings/alt-speed', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    }),
  generateToken: () => req<{ apiToken: string }>('/api/settings/token', { method: 'POST' }),

  listRSS: () => req<RSSFeed[]>('/api/rss'),
  saveRSS: (feed: Partial<RSSFeed>) =>
    req<RSSFeed>('/api/rss', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(feed),
    }),
  deleteRSS: (id: string) => req(`/api/rss/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  checkRSS: (id: string, autoAdd = false) =>
    req<RSSPreviewItem[]>(`/api/rss/${encodeURIComponent(id)}/check?autoAdd=${autoAdd}`, {
      method: 'POST',
    }),

  search: (query: string, source = 'all', category = 'all', limit = 50, page = 1) => {
    const params = new URLSearchParams({
      q: query,
      source,
      category,
      limit: String(limit),
      page: String(page),
    });
    return req<import('./types').SearchResult[]>(`/api/search?${params.toString()}`);
  },
};
