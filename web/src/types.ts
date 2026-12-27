export type TorrentState =
  | 'metadata'
  | 'downloading'
  | 'seeding'
  | 'paused'
  | 'queued'
  | 'checking'
  | 'complete'
  | 'error';

export interface TorrentSummary {
  infoHash: string;
  name: string;
  state: TorrentState;
  progress: number;
  totalSize: number;
  downloaded: number;
  uploaded: number;
  missing: number;
  downloadRate: number;
  uploadRate: number;
  eta: number;
  ratio: number;
  peersActive: number;
  peersTotal: number;
  seeders: number;
  halfOpen: number;
  numPieces: number;
  piecesComplete: number;
  category: string;
  tags: string[];
  sequential: boolean;
  forceStart: boolean;
  paused: boolean;
  hasMetadata: boolean;
  addedAt: number;
  completedAt: number;
  queuePos: number;
  error?: string;
}

export interface FileItem {
  index: number;
  path: string;
  length: number;
  completed: number;
  progress: number;
  priority: 'skip' | 'low' | 'normal' | 'high';
  streamable: boolean;
  mimeType: string;
}

export interface PeerItem {
  addr: string;
  network: string;
  discovery: string;
  downloadRate: number;
  uploadRate: number;
  downloaded: number;
  uploaded: number;
  progress: number;
  pieces: number;
}

export interface TrackerItem {
  url: string;
  tier: number;
}

export interface TorrentDetail extends TorrentSummary {
  comment?: string;
  createdBy?: string;
  pieceLength: number;
  savePath: string;
  magnetUri: string;
  isPrivate: boolean;
  files: FileItem[];
  peers: PeerItem[];
  trackers: TrackerItem[];
  pieceMap: number[];
  note?: string;
  wastedRead: number;
}

export interface SpeedPoint {
  time: number;
  downloadRate: number;
  uploadRate: number;
}

export interface GlobalStats {
  downloadRate: number;
  uploadRate: number;
  totalDownloaded: number;
  totalUploaded: number;
  activeCount: number;
  downloadingCount: number;
  seedingCount: number;
  pausedCount: number;
  totalCount: number;
  totalPeers: number;
  altSpeedEnabled: boolean;
  schedulerActive: boolean;
  downloadLimitBps: number;
  uploadLimitBps: number;
  dhtEnabled: boolean;
  listenPort: number;
  freeDiskBytes: number;
  totalDiskBytes: number;
  uptimeSeconds: number;
  engineVersion: string;
  dataDir: string;
}

export interface ScheduleRule {
  enabled: boolean;
  days: number[];
  startMin: number;
  endMin: number;
}

export interface RSSFeed {
  id: string;
  name: string;
  url: string;
  enabled: boolean;
  intervalMin: number;
  includeRegex: string;
  excludeRegex: string;
  category: string;
  autoStart: boolean;
  lastCheck: number;
  lastError?: string;
  seenGuids?: string[];
}

export interface RSSPreviewItem {
  title: string;
  link: string;
  guid: string;
  pubDate: string;
  size: number;
  matched: boolean;
  alreadySeen: boolean;
}

export interface SearchResult {
  title: string;
  source: string;
  category: string;
  size: number;
  downloads: number;
  seeders?: number;
  torrentUrl?: string;
  magnetUri?: string;
  infoHash?: string;
  detailsUrl?: string;
  date?: string;
}

export interface SearchIndexer {
  id: string;
  name: string;
  url: string;
  apiKey?: string;
  type: 'torznab' | 'rss';
  enabled: boolean;
}

export interface EngineConfig {
  dataDir: string;
  stateDir: string;
  listenPort: number;
  downloadLimitBps: number;
  uploadLimitBps: number;
  altDownloadLimitBps: number;
  altUploadLimitBps: number;
  altSpeedEnabled: boolean;
  scheduler: ScheduleRule;
  dhtEnabled: boolean;
  pexEnabled: boolean;
  utpEnabled: boolean;
  tcpEnabled: boolean;
  webSeedsEnabled: boolean;
  webTorrentEnabled: boolean;
  ipv6Enabled: boolean;
  encryptionMode: 'prefer' | 'require' | 'disable';
  seedEnabled: boolean;
  maxActiveDownloads: number;
  maxActiveUploads: number;
  maxRatio: number;
  maxSeedMinutes: number;
  maxConnsPerTorrent: number;
  categories: string[];
  defaultTrackers: string[];
  rssFeeds: RSSFeed[];
  searchIndexers?: SearchIndexer[];
  authEnabled: boolean;
  authUsername: string;
  authPassword?: string;
  apiToken?: string;
}

export interface StateSnapshot {
  stats: GlobalStats;
  history: SpeedPoint[];
  torrents: TorrentSummary[];
  rssFeeds: RSSFeed[];
}
