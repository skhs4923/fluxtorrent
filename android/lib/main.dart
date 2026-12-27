import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api_client.dart';
import 'app_bridge.dart';
import 'format.dart';
import 'models.dart';
import 'screens/detail_screen.dart';
import 'screens/rss_screen.dart';
import 'screens/search_screen.dart';
import 'screens/settings_screen.dart';

void main() {
  runApp(const FluxTorrentApp());
}

class FluxTorrentApp extends StatelessWidget {
  const FluxTorrentApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'FluxTorrent',
      debugShowCheckedModeBanner: false,
      themeMode: ThemeMode.dark,
      darkTheme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        scaffoldBackgroundColor: const Color(0xFF080C15),
        colorScheme: const ColorScheme.dark(
          primary: Color(0xFF38BDF8),
          secondary: Color(0xFF10B981),
          surface: Color(0xFF11192D),
          error: Color(0xFFF43F5E),
        ),
        appBarTheme: const AppBarTheme(
          backgroundColor: Color(0xFF0E1424),
          surfaceTintColor: Colors.transparent,
        ),
        cardTheme: CardThemeData(
          color: const Color(0xFF11192D),
          elevation: 0,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(14),
            side: const BorderSide(color: Color(0xFF1E2A45)),
          ),
        ),
        navigationBarTheme: NavigationBarThemeData(
          backgroundColor: const Color(0xFF0E1424),
          indicatorColor: const Color(0x2E38BDF8),
          iconTheme: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.selected)) {
              return const IconThemeData(color: Color(0xFF38BDF8), size: 24);
            }
            return const IconThemeData(color: Color(0xFF8EA0C3), size: 22);
          }),
          labelTextStyle: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.selected)) {
              return const TextStyle(color: Color(0xFF7DD3FC), fontWeight: FontWeight.w600, fontSize: 12);
            }
            return const TextStyle(color: Color(0xFF8EA0C3), fontSize: 12);
          }),
        ),
      ),
      home: const HomeShell(),
    );
  }
}

class HomeShell extends StatefulWidget {
  const HomeShell({super.key});

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  static const _intentChannel = AppBridge.channel;

  FluxApiClient? _api;
  StateSnapshot? _snap;
  String? _error;
  bool _startingEngine = true;
  int _tab = 0;
  String _statusFilter = 'all';
  String _query = '';
  Timer? _pollTimer;
  Map<String, dynamic>? _updateBanner;

  @override
  void initState() {
    super.initState();
    _init();
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  Future<void> _init() async {
    AppBridge.init();
    final api = await FluxApiClient.load();
    if (!mounted) return;
    setState(() => _api = api);
    if (api.isStandalone) {
      try {
        await _intentChannel.invokeMethod('ensureEngineStarted');
      } catch (_) {}
    }
    _setupIntents();
    await _refresh();
    // Give the embedded native engine a short grace period on cold boot.
    Future.delayed(const Duration(seconds: 6), () {
      if (mounted && _startingEngine) setState(() => _startingEngine = false);
    });
    _pollTimer = Timer.periodic(const Duration(seconds: 2), (_) => _refresh());
    _silentUpdateCheck();
  }

  Future<void> _silentUpdateCheck() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final tok = prefs.getString('flux_github_token') ?? '';
      final res = await _intentChannel.invokeMethod<Map<dynamic, dynamic>>(
        'checkForUpdate',
        {'token': tok},
      );
      if (res != null && res['isUpdateAvailable'] == true && mounted) {
        setState(() => _updateBanner = Map<String, dynamic>.from(res));
      }
    } catch (_) {}
  }

  void _setupIntents() {
    AppBridge.onIncomingIntent = _handleIncomingIntent;
    _intentChannel.invokeMethod('getInitialIntent').then((payload) {
      if (payload is Map) {
        _handleIncomingIntent(Map<dynamic, dynamic>.from(payload));
      }
    }).catchError((_) {});
  }

  Future<void> _handleIncomingIntent(Map<dynamic, dynamic> data) async {
    final api = _api;
    if (api == null) return;
    final type = data['type']?.toString();
    try {
      if (type == 'magnet' && data['value'] is String) {
        await api.addMagnetOrUrl(magnet: data['value'] as String);
        _toast('Added magnet link from Android');
        _refresh();
      } else if (type == 'torrent' && data['bytes'] is Uint8List) {
        await api.uploadTorrentBytes(
          data['bytes'] as Uint8List,
          data['name']?.toString() ?? 'upload.torrent',
        );
        _toast('Uploaded .torrent file');
        _refresh();
      }
    } catch (e) {
      _toast('Failed to handle torrent intent: $e');
    }
  }

  Future<void> _refresh() async {
    final api = _api;
    if (api == null) return;
    try {
      final snap = await api.getState();
      if (mounted) {
        setState(() {
          _snap = snap;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() => _error = '$e');
      }
    }
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _showAddSheet() async {
    final api = _api;
    if (api == null) return;
    final inputCtrl = TextEditingController();
    final tagsCtrl = TextEditingController();
    String category = 'General';
    bool sequential = false;
    bool start = true;

    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: const Color(0xFF0E1424),
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(20))),
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => Padding(
          padding: EdgeInsets.fromLTRB(18, 18, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text('Add Torrent', style: TextStyle(fontSize: 18, fontWeight: FontWeight.bold)),
              const SizedBox(height: 12),
              TextField(
                controller: inputCtrl,
                maxLines: 3,
                minLines: 2,
                decoration: const InputDecoration(
                  labelText: 'Magnet URI or .torrent URL',
                  hintText: 'magnet:?xt=urn:btih:... or https://.../file.torrent',
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: category,
                      decoration: const InputDecoration(labelText: 'Category', border: OutlineInputBorder(), isDense: true),
                      items: const ['General', 'Linux & OS', 'Datasets', 'Media', 'Backups', 'Archives']
                          .map((c) => DropdownMenuItem(value: c, child: Text(c)))
                          .toList(),
                      onChanged: (v) => setS(() => category = v ?? 'General'),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: TextField(
                      controller: tagsCtrl,
                      decoration: const InputDecoration(labelText: 'Tags', hintText: 'iso, 2026', border: OutlineInputBorder(), isDense: true),
                    ),
                  ),
                ],
              ),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Start immediately'),
                value: start,
                onChanged: (v) => setS(() => start = v ?? true),
              ),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Sequential download (streaming)'),
                value: sequential,
                onChanged: (v) => setS(() => sequential = v ?? false),
              ),
              const SizedBox(height: 6),
              FilledButton.icon(
                onPressed: () async {
                  final raw = inputCtrl.text.trim();
                  if (raw.isEmpty) return;
                  final tags = tagsCtrl.text.split(',').map((t) => t.trim()).where((t) => t.isNotEmpty).toList();
                  try {
                    if (raw.toLowerCase().startsWith('magnet:')) {
                      await api.addMagnetOrUrl(magnet: raw, category: category, tags: tags, sequential: sequential, start: start);
                    } else {
                      await api.addMagnetOrUrl(url: raw, category: category, tags: tags, sequential: sequential, start: start);
                    }
                    if (ctx.mounted) Navigator.pop(ctx);
                    _toast('Torrent added');
                    _refresh();
                  } catch (e) {
                    _toast('Error: $e');
                  }
                },
                icon: const Icon(Icons.add),
                label: const Text('Add Torrent'),
              ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final api = _api;
    if (api == null) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    final stats = _snap?.stats;
    final all = _snap?.torrents ?? const <TorrentSummary>[];
    final q = _query.trim().toLowerCase();
    final filtered = all
        .where((t) => _statusFilter == 'all' || t.state == _statusFilter)
        .where((t) => q.isEmpty || t.name.toLowerCase().contains(q) || t.infoHash.toLowerCase().contains(q))
        .toList();

    return Scaffold(
      appBar: AppBar(
        title: Row(
          children: [
            const Icon(Icons.download_for_offline_rounded, color: Color(0xFF38BDF8)),
            const SizedBox(width: 8),
            const Text('FluxTorrent', style: TextStyle(fontWeight: FontWeight.bold)),
            const SizedBox(width: 8),
            Container(
              width: 8,
              height: 8,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: _error == null && _snap != null ? const Color(0xFF10B981) : const Color(0xFFF43F5E),
              ),
            ),
          ],
        ),
        actions: [
          if (_tab == 0) ...[
            IconButton(
              tooltip: 'Alt-Speed',
              onPressed: () async {
                final next = !(stats?.altSpeedEnabled ?? false);
                await api.setAltSpeed(next);
                _toast('Alt-Speed ${next ? 'ON' : 'OFF'}');
                _refresh();
              },
              icon: Icon(
                Icons.speed,
                color: (stats?.altSpeedEnabled ?? false) || (stats?.schedulerActive ?? false)
                    ? const Color(0xFFF59E0B)
                    : null,
              ),
            ),
            IconButton(
              tooltip: 'Resume All',
              onPressed: () async {
                await api.resumeAll();
                _refresh();
              },
              icon: const Icon(Icons.play_arrow),
            ),
            IconButton(
              tooltip: 'Pause All',
              onPressed: () async {
                await api.pauseAll();
                _refresh();
              },
              icon: const Icon(Icons.pause),
            ),
          ],
        ],
      ),
      body: IndexedStack(
        index: _tab,
        children: [
          _buildTorrentsTab(api, stats, filtered),
          SearchScreen(
            api: api,
            onAdded: () {
              _refresh();
              setState(() => _tab = 0);
            },
          ),
          RssScreen(api: api, feeds: _snap?.rssFeeds ?? const [], onChanged: _refresh),
          SettingsScreen(api: api, onSaved: _refresh),
        ],
      ),
      floatingActionButton: _tab == 0
          ? FloatingActionButton.extended(
              onPressed: _showAddSheet,
              icon: const Icon(Icons.add),
              label: const Text('Add'),
            )
          : null,
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const [
          NavigationDestination(icon: Icon(Icons.swap_vert_rounded), label: 'Torrents'),
          NavigationDestination(icon: Icon(Icons.travel_explore_rounded), label: 'Search'),
          NavigationDestination(icon: Icon(Icons.rss_feed), label: 'RSS'),
          NavigationDestination(icon: Icon(Icons.settings_outlined), label: 'Settings'),
        ],
      ),
    );
  }

  Widget _buildTorrentsTab(FluxApiClient api, GlobalStats? stats, List<TorrentSummary> list) {
    return RefreshIndicator(
      onRefresh: _refresh,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 92),
        children: [
          if (_updateBanner != null)
            Card(
              color: const Color(0x2610B981),
              child: ListTile(
                leading: const Icon(Icons.system_update_rounded, color: Color(0xFF6EE7B7)),
                title: Text(
                  'Update available: ${_updateBanner!['latestTag']}',
                  style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13),
                ),
                subtitle: const Text(
                  'Tap Update to download & install right in the app.',
                  style: TextStyle(fontSize: 11, color: Color(0xFFA7F3D0)),
                ),
                trailing: FilledButton(
                  style: FilledButton.styleFrom(backgroundColor: const Color(0xFF10B981)),
                  onPressed: () => setState(() => _tab = 3),
                  child: const Text('Update'),
                ),
              ),
            ),
          if (_error != null && _startingEngine && api.isStandalone)
            const Card(
              color: Color(0x1F38BDF8),
              child: Padding(
                padding: EdgeInsets.all(12),
                child: Row(
                  children: [
                    SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)),
                    SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        'Starting on-device BitTorrent engine (libtorrent 2.1)…',
                        style: TextStyle(fontSize: 13, color: Color(0xFF7DD3FC)),
                      ),
                    ),
                  ],
                ),
              ),
            )
          else if (_error != null)
            Card(
              color: const Color(0x26F43F5E),
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('Engine offline: ${api.baseUrl}', style: const TextStyle(fontWeight: FontWeight.w600, color: Color(0xFFFDA4AF))),
                    const SizedBox(height: 4),
                    Text(
                      api.isStandalone
                          ? 'On-device engine is still starting. Pull to refresh or restart the app.'
                          : 'Open Settings tab to configure your FluxTorrent engine URL/token.',
                      style: const TextStyle(fontSize: 12, color: Color(0xFFFECDD3)),
                    ),
                  ],
                ),
              ),
            ),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      _miniStat('↓ Download', formatSpeed(stats?.downloadRate ?? 0), const Color(0xFF7DD3FC)),
                      _miniStat('↑ Upload', formatSpeed(stats?.uploadRate ?? 0), const Color(0xFF6EE7B7)),
                      _miniStat('Peers', '${stats?.totalPeers ?? 0}', const Color(0xFFA5B4FC)),
                      _miniStat('Free Disk', formatBytes(stats?.freeDiskBytes ?? 0), const Color(0xFFFCD34D)),
                    ],
                  ),
                  const SizedBox(height: 8),
                  SizedBox(
                    height: 46,
                    width: double.infinity,
                    child: CustomPaint(painter: _SpeedPainter(_snap?.history ?? const [])),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 8),
          TextField(
            decoration: const InputDecoration(
              prefixIcon: Icon(Icons.search, size: 18),
              hintText: 'Search torrents…',
              isDense: true,
              border: OutlineInputBorder(),
            ),
            onChanged: (v) => setState(() => _query = v),
          ),
          const SizedBox(height: 8),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: ['all', 'downloading', 'seeding', 'paused', 'checking', 'metadata']
                  .map((s) => Padding(
                        padding: const EdgeInsets.only(right: 6),
                        child: ChoiceChip(
                          label: Text(s.toUpperCase(), style: const TextStyle(fontSize: 11)),
                          selected: _statusFilter == s,
                          onSelected: (_) => setState(() => _statusFilter = s),
                        ),
                      ))
                  .toList(),
            ),
          ),
          const SizedBox(height: 8),
          if (list.isEmpty)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 48),
              child: Center(
                child: Column(
                  children: [
                    Icon(Icons.cloud_download_outlined, size: 42, color: Color(0xFF38BDF8)),
                    SizedBox(height: 10),
                    Text('No torrents yet', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
                    SizedBox(height: 4),
                    Text('Tap Add below to paste a magnet link or .torrent URL.',
                        style: TextStyle(color: Color(0xFF8EA0C3), fontSize: 13)),
                  ],
                ),
              ),
            )
          else
            ...list.map((t) => _torrentCard(api, t)),
        ],
      ),
    );
  }

  Widget _miniStat(String label, String value, Color color) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: const TextStyle(fontSize: 11, color: Color(0xFF8EA0C3))),
          const SizedBox(height: 2),
          Text(value, style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: color)),
        ],
      );

  Widget _torrentCard(FluxApiClient api, TorrentSummary t) {
    final isDone = t.state == 'seeding' || t.state == 'complete';
    final barColor = isDone
        ? const Color(0xFF10B981)
        : t.paused
            ? const Color(0xFF64748B)
            : t.state == 'error'
                ? const Color(0xFFF43F5E)
                : const Color(0xFF38BDF8);

    return Card(
      margin: const EdgeInsets.only(bottom: 8),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: () async {
          await Navigator.push(
            context,
            MaterialPageRoute(
              builder: (_) => DetailScreen(api: api, infoHash: t.infoHash, initialName: t.name),
            ),
          );
          _refresh();
        },
        child: Padding(
          padding: const EdgeInsets.all(13),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(t.name, maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600)),
                  ),
                  IconButton(
                    icon: Icon(t.paused ? Icons.play_arrow : Icons.pause, size: 20),
                    onPressed: () async {
                      if (t.paused) {
                        await api.resume(t.infoHash);
                      } else {
                        await api.pause(t.infoHash);
                      }
                      _refresh();
                    },
                  ),
                ],
              ),
              const SizedBox(height: 4),
              ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: LinearProgressIndicator(
                  minHeight: 6,
                  value: (t.progress / 100).clamp(0, 1),
                  color: barColor,
                  backgroundColor: Colors.white12,
                ),
              ),
              const SizedBox(height: 8),
              Wrap(
                spacing: 10,
                runSpacing: 4,
                children: [
                  Text('${t.progress.toStringAsFixed(1)}%', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 12)),
                  Text('${formatBytes(t.downloaded)} / ${t.hasMetadata ? formatBytes(t.totalSize) : 'Meta…'}',
                      style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3))),
                  Text('↓ ${formatSpeed(t.downloadRate)}', style: const TextStyle(fontSize: 12, color: Color(0xFF7DD3FC))),
                  Text('↑ ${formatSpeed(t.uploadRate)}', style: const TextStyle(fontSize: 12, color: Color(0xFF6EE7B7))),
                  Text('ETA ${formatEta(t.eta)}', style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3))),
                  Text('${t.peersActive}p', style: const TextStyle(fontSize: 12, color: Color(0xFFA5B4FC))),
                  if (t.sequential) const Text('SEQ', style: TextStyle(fontSize: 11, color: Color(0xFFFCD34D), fontWeight: FontWeight.bold)),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SpeedPainter extends CustomPainter {
  final List<SpeedPoint> history;
  _SpeedPainter(this.history);

  @override
  void paint(Canvas canvas, Size size) {
    final pts = history.length > 1 ? history : const [SpeedPoint(0, 0), SpeedPoint(0, 0)];
    final maxVal = pts.fold<double>(1024, (m, p) => math.max(m, math.max(p.downloadRate, p.uploadRate)));

    void drawSeries(double Function(SpeedPoint) getY, Color color) {
      final path = Path();
      for (var i = 0; i < pts.length; i++) {
        final x = i / (pts.length - 1) * size.width;
        final y = size.height - (getY(pts[i]) / maxVal) * (size.height - 6) - 3;
        if (i == 0) {
          path.moveTo(x, y);
        } else {
          path.lineTo(x, y);
        }
      }
      canvas.drawPath(
        path,
        Paint()
          ..color = color
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2,
      );
    }

    drawSeries((p) => p.uploadRate, const Color(0xFF10B981));
    drawSeries((p) => p.downloadRate, const Color(0xFF38BDF8));
  }

  @override
  bool shouldRepaint(covariant _SpeedPainter oldDelegate) => true;
}
