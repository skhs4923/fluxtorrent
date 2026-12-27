class TorrentSummary {
  final String infoHash;
  final String name;
  final String state;
  final double progress;
  final int totalSize;
  final int downloaded;
  final int uploaded;
  final int missing;
  final double downloadRate;
  final double uploadRate;
  final int eta;
  final double ratio;
  final int peersActive;
  final int seeders;
  final int numPieces;
  final int piecesComplete;
  final String category;
  final List<String> tags;
  final bool sequential;
  final bool paused;
  final bool hasMetadata;
  final int addedAt;
  final String? error;

  const TorrentSummary({
    required this.infoHash,
    required this.name,
    required this.state,
    required this.progress,
    required this.totalSize,
    required this.downloaded,
    required this.uploaded,
    required this.missing,
    required this.downloadRate,
    required this.uploadRate,
    required this.eta,
    required this.ratio,
    required this.peersActive,
    required this.seeders,
    required this.numPieces,
    required this.piecesComplete,
    required this.category,
    required this.tags,
    required this.sequential,
    required this.paused,
    required this.hasMetadata,
    required this.addedAt,
    this.error,
  });

  factory TorrentSummary.fromJson(Map<String, dynamic> j) => TorrentSummary(
        infoHash: j['infoHash'] as String? ?? '',
        name: j['name'] as String? ?? 'Unknown',
        state: j['state'] as String? ?? 'downloading',
        progress: (j['progress'] as num?)?.toDouble() ?? 0,
        totalSize: (j['totalSize'] as num?)?.toInt() ?? 0,
        downloaded: (j['downloaded'] as num?)?.toInt() ?? 0,
        uploaded: (j['uploaded'] as num?)?.toInt() ?? 0,
        missing: (j['missing'] as num?)?.toInt() ?? 0,
        downloadRate: (j['downloadRate'] as num?)?.toDouble() ?? 0,
        uploadRate: (j['uploadRate'] as num?)?.toDouble() ?? 0,
        eta: (j['eta'] as num?)?.toInt() ?? -1,
        ratio: (j['ratio'] as num?)?.toDouble() ?? 0,
        peersActive: (j['peersActive'] as num?)?.toInt() ?? 0,
        seeders: (j['seeders'] as num?)?.toInt() ?? 0,
        numPieces: (j['numPieces'] as num?)?.toInt() ?? 0,
        piecesComplete: (j['piecesComplete'] as num?)?.toInt() ?? 0,
        category: j['category'] as String? ?? 'General',
        tags: ((j['tags'] as List?) ?? const []).map((e) => '$e').toList(),
        sequential: j['sequential'] as bool? ?? false,
        paused: j['paused'] as bool? ?? false,
        hasMetadata: j['hasMetadata'] as bool? ?? false,
        addedAt: (j['addedAt'] as num?)?.toInt() ?? 0,
        error: j['error'] as String?,
      );
}

class FileItem {
  final int index;
  final String path;
  final int length;
  final int completed;
  final double progress;
  final String priority;
  final bool streamable;
  final String mimeType;

  const FileItem({
    required this.index,
    required this.path,
    required this.length,
    required this.completed,
    required this.progress,
    required this.priority,
    required this.streamable,
    required this.mimeType,
  });

  factory FileItem.fromJson(Map<String, dynamic> j) => FileItem(
        index: (j['index'] as num?)?.toInt() ?? 0,
        path: j['path'] as String? ?? '',
        length: (j['length'] as num?)?.toInt() ?? 0,
        completed: (j['completed'] as num?)?.toInt() ?? 0,
        progress: (j['progress'] as num?)?.toDouble() ?? 0,
        priority: j['priority'] as String? ?? 'normal',
        streamable: j['streamable'] as bool? ?? false,
        mimeType: j['mimeType'] as String? ?? 'application/octet-stream',
      );
}

class PeerItem {
  final String addr;
  final String network;
  final String discovery;
  final double downloadRate;
  final double uploadRate;
  final double progress;

  const PeerItem({
    required this.addr,
    required this.network,
    required this.discovery,
    required this.downloadRate,
    required this.uploadRate,
    required this.progress,
  });

  factory PeerItem.fromJson(Map<String, dynamic> j) => PeerItem(
        addr: j['addr'] as String? ?? '',
        network: j['network'] as String? ?? '',
        discovery: j['discovery'] as String? ?? '',
        downloadRate: (j['downloadRate'] as num?)?.toDouble() ?? 0,
        uploadRate: (j['uploadRate'] as num?)?.toDouble() ?? 0,
        progress: (j['progress'] as num?)?.toDouble() ?? 0,
      );
}

class TrackerItem {
  final String url;
  final int tier;

  const TrackerItem({required this.url, required this.tier});

  factory TrackerItem.fromJson(Map<String, dynamic> j) => TrackerItem(
        url: j['url'] as String? ?? '',
        tier: (j['tier'] as num?)?.toInt() ?? 0,
      );
}

class TorrentDetail {
  final TorrentSummary summary;
  final int pieceLength;
  final String savePath;
  final String magnetUri;
  final bool isPrivate;
  final int wastedRead;
  final List<FileItem> files;
  final List<PeerItem> peers;
  final List<TrackerItem> trackers;
  final List<int> pieceMap;

  const TorrentDetail({
    required this.summary,
    required this.pieceLength,
    required this.savePath,
    required this.magnetUri,
    required this.isPrivate,
    required this.wastedRead,
    required this.files,
    required this.peers,
    required this.trackers,
    required this.pieceMap,
  });

  factory TorrentDetail.fromJson(Map<String, dynamic> j) => TorrentDetail(
        summary: TorrentSummary.fromJson(j),
        pieceLength: (j['pieceLength'] as num?)?.toInt() ?? 0,
        savePath: j['savePath'] as String? ?? '',
        magnetUri: j['magnetUri'] as String? ?? '',
        isPrivate: j['isPrivate'] as bool? ?? false,
        wastedRead: (j['wastedRead'] as num?)?.toInt() ?? 0,
        files: ((j['files'] as List?) ?? const [])
            .map((e) => FileItem.fromJson(e as Map<String, dynamic>))
            .toList(),
        peers: ((j['peers'] as List?) ?? const [])
            .map((e) => PeerItem.fromJson(e as Map<String, dynamic>))
            .toList(),
        trackers: ((j['trackers'] as List?) ?? const [])
            .map((e) => TrackerItem.fromJson(e as Map<String, dynamic>))
            .toList(),
        pieceMap: ((j['pieceMap'] as List?) ?? const [])
            .map((e) => (e as num).toInt())
            .toList(),
      );
}

class SpeedPoint {
  final double downloadRate;
  final double uploadRate;
  const SpeedPoint(this.downloadRate, this.uploadRate);
}

class GlobalStats {
  final double downloadRate;
  final double uploadRate;
  final int totalDownloaded;
  final int totalUploaded;
  final int downloadingCount;
  final int seedingCount;
  final int pausedCount;
  final int totalPeers;
  final bool altSpeedEnabled;
  final bool schedulerActive;
  final int downloadLimitBps;
  final int uploadLimitBps;
  final bool dhtEnabled;
  final int listenPort;
  final int freeDiskBytes;
  final int totalDiskBytes;
  final String engineVersion;

  const GlobalStats({
    required this.downloadRate,
    required this.uploadRate,
    required this.totalDownloaded,
    required this.totalUploaded,
    required this.downloadingCount,
    required this.seedingCount,
    required this.pausedCount,
    required this.totalPeers,
    required this.altSpeedEnabled,
    required this.schedulerActive,
    required this.downloadLimitBps,
    required this.uploadLimitBps,
    required this.dhtEnabled,
    required this.listenPort,
    required this.freeDiskBytes,
    required this.totalDiskBytes,
    required this.engineVersion,
  });

  factory GlobalStats.fromJson(Map<String, dynamic> j) => GlobalStats(
        downloadRate: (j['downloadRate'] as num?)?.toDouble() ?? 0,
        uploadRate: (j['uploadRate'] as num?)?.toDouble() ?? 0,
        totalDownloaded: (j['totalDownloaded'] as num?)?.toInt() ?? 0,
        totalUploaded: (j['totalUploaded'] as num?)?.toInt() ?? 0,
        downloadingCount: (j['downloadingCount'] as num?)?.toInt() ?? 0,
        seedingCount: (j['seedingCount'] as num?)?.toInt() ?? 0,
        pausedCount: (j['pausedCount'] as num?)?.toInt() ?? 0,
        totalPeers: (j['totalPeers'] as num?)?.toInt() ?? 0,
        altSpeedEnabled: j['altSpeedEnabled'] as bool? ?? false,
        schedulerActive: j['schedulerActive'] as bool? ?? false,
        downloadLimitBps: (j['downloadLimitBps'] as num?)?.toInt() ?? 0,
        uploadLimitBps: (j['uploadLimitBps'] as num?)?.toInt() ?? 0,
        dhtEnabled: j['dhtEnabled'] as bool? ?? true,
        listenPort: (j['listenPort'] as num?)?.toInt() ?? 42069,
        freeDiskBytes: (j['freeDiskBytes'] as num?)?.toInt() ?? 0,
        totalDiskBytes: (j['totalDiskBytes'] as num?)?.toInt() ?? 0,
        engineVersion: j['engineVersion'] as String? ?? '1.0.0',
      );
}

class RSSFeed {
  final String id;
  final String name;
  final String url;
  final String includeRegex;
  final String excludeRegex;
  final String category;
  final int intervalMin;
  final String? lastError;

  const RSSFeed({
    required this.id,
    required this.name,
    required this.url,
    required this.includeRegex,
    required this.excludeRegex,
    required this.category,
    required this.intervalMin,
    this.lastError,
  });

  factory RSSFeed.fromJson(Map<String, dynamic> j) => RSSFeed(
        id: j['id'] as String? ?? '',
        name: j['name'] as String? ?? '',
        url: j['url'] as String? ?? '',
        includeRegex: j['includeRegex'] as String? ?? '',
        excludeRegex: j['excludeRegex'] as String? ?? '',
        category: j['category'] as String? ?? 'General',
        intervalMin: (j['intervalMin'] as num?)?.toInt() ?? 15,
        lastError: j['lastError'] as String?,
      );
}

class StateSnapshot {
  final GlobalStats stats;
  final List<SpeedPoint> history;
  final List<TorrentSummary> torrents;
  final List<RSSFeed> rssFeeds;

  const StateSnapshot({
    required this.stats,
    required this.history,
    required this.torrents,
    required this.rssFeeds,
  });

  factory StateSnapshot.fromJson(Map<String, dynamic> j) => StateSnapshot(
        stats: GlobalStats.fromJson(j['stats'] as Map<String, dynamic>? ?? {}),
        history: ((j['history'] as List?) ?? const [])
            .map((e) => SpeedPoint(
                  ((e as Map)['downloadRate'] as num?)?.toDouble() ?? 0,
                  (e['uploadRate'] as num?)?.toDouble() ?? 0,
                ))
            .toList(),
        torrents: ((j['torrents'] as List?) ?? const [])
            .map((e) => TorrentSummary.fromJson(e as Map<String, dynamic>))
            .toList(),
        rssFeeds: ((j['rssFeeds'] as List?) ?? const [])
            .map((e) => RSSFeed.fromJson(e as Map<String, dynamic>))
            .toList(),
      );
}

class SearchResult {
  final String title;
  final String source;
  final String category;
  final int size;
  final int downloads;
  final int seeders;
  final String torrentUrl;
  final String magnetUri;
  final String infoHash;
  final String detailsUrl;
  final String date;

  const SearchResult({
    required this.title,
    required this.source,
    required this.category,
    required this.size,
    required this.downloads,
    this.seeders = 0,
    this.torrentUrl = '',
    this.magnetUri = '',
    this.infoHash = '',
    this.detailsUrl = '',
    this.date = '',
  });

  factory SearchResult.fromJson(Map<String, dynamic> j) => SearchResult(
        title: j['title'] as String? ?? 'Untitled',
        source: j['source'] as String? ?? '',
        category: j['category'] as String? ?? '',
        size: (j['size'] as num?)?.toInt() ?? 0,
        downloads: (j['downloads'] as num?)?.toInt() ?? 0,
        seeders: (j['seeders'] as num?)?.toInt() ?? 0,
        torrentUrl: j['torrentUrl'] as String? ?? '',
        magnetUri: j['magnetUri'] as String? ?? '',
        infoHash: j['infoHash'] as String? ?? '',
        detailsUrl: j['detailsUrl'] as String? ?? '',
        date: j['date'] as String? ?? '',
      );
}
