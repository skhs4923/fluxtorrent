import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api_client.dart';
import '../app_bridge.dart';
import '../format.dart';

class SettingsScreen extends StatefulWidget {
  final FluxApiClient api;
  final VoidCallback onSaved;

  const SettingsScreen({super.key, required this.api, required this.onSaved});

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  static const _channel = MethodChannel('app.fluxtorrent/intents');
  static const _ghTokenKey = 'flux_github_token';

  late final TextEditingController _urlCtrl;
  late final TextEditingController _tokCtrl;
  final _ghTokCtrl = TextEditingController();

  Map<String, dynamic>? _cfg;
  bool _busy = false;
  String? _status;

  // In-app updater state
  String _appVersion = '1.2.0';
  bool _checkingUpdate = false;
  bool _downloadingUpdate = false;
  int _downloadPct = 0;
  int _downloadedBytes = 0;
  int _totalBytes = 0;
  Map<String, dynamic>? _updateInfo;
  String? _downloadedApkPath;
  String _updateStatus = 'Tap Check for Updates to fetch the latest GitHub Release.';

  @override
  void initState() {
    super.initState();
    _urlCtrl = TextEditingController(text: widget.api.baseUrl);
    _tokCtrl = TextEditingController(text: widget.api.apiToken);
    _loadEngine();
    _initUpdater();
  }

  @override
  void dispose() {
    _urlCtrl.dispose();
    _tokCtrl.dispose();
    _ghTokCtrl.dispose();
    super.dispose();
  }

  Future<void> _initUpdater() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final savedGh = prefs.getString(_ghTokenKey) ?? '';
      if (mounted) _ghTokCtrl.text = savedGh;
      final v = await _channel.invokeMethod<String>('getAppVersion');
      if (mounted && v != null && v.isNotEmpty) {
        setState(() {
          _appVersion = v;
          _updateStatus = 'Installed v$v · Tap Check for Updates';
        });
      }
    } catch (_) {}
  }

  Future<void> _checkUpdates() async {
    setState(() {
      _checkingUpdate = true;
      _updateStatus = 'Checking GitHub Releases…';
    });
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_ghTokenKey, _ghTokCtrl.text.trim());
      final res = await _channel.invokeMethod<Map<dynamic, dynamic>>(
        'checkForUpdate',
        {'token': _ghTokCtrl.text.trim()},
      );
      final map = res != null ? Map<String, dynamic>.from(res) : <String, dynamic>{};
      if (mounted) {
        setState(() {
          _updateInfo = map;
          _updateStatus = '${map['status'] ?? 'Checked.'}';
        });
      }
    } catch (e) {
      if (mounted) setState(() => _updateStatus = 'Update check failed: $e');
    } finally {
      if (mounted) setState(() => _checkingUpdate = false);
    }
  }

  Future<void> _downloadAndInstall() async {
    final url = _updateInfo?['apkUrl']?.toString() ?? '';
    final name = _updateInfo?['apkName']?.toString() ?? 'FluxTorrent-update.apk';
    if (url.isEmpty) return;

    setState(() {
      _downloadingUpdate = true;
      _downloadPct = 0;
      _downloadedBytes = 0;
      _totalBytes = (_updateInfo?['apkSize'] as num?)?.toInt() ?? 0;
      _updateStatus = 'Downloading $name…';
    });

    void listener() {
      final m = AppBridge.updateProgress.value;
      if (m != null && mounted) {
        setState(() {
          _downloadPct = (m['progress'] as num?)?.toInt() ?? 0;
          _downloadedBytes = (m['downloaded'] as num?)?.toInt() ?? 0;
          _totalBytes = (m['total'] as num?)?.toInt() ?? 0;
        });
      }
    }
    AppBridge.updateProgress.addListener(listener);

    try {
      final res = await _channel.invokeMethod<Map<dynamic, dynamic>>(
        'downloadAndInstallUpdate',
        {
          'url': url,
          'fileName': name,
          'token': _ghTokCtrl.text.trim(),
        },
      );
      final map = res != null ? Map<String, dynamic>.from(res) : <String, dynamic>{};
      final path = map['path']?.toString();
      final installStatus = map['installStatus']?.toString() ?? '';
      if (mounted) {
        setState(() {
          _downloadedApkPath = path;
          _updateStatus = installStatus == 'permission_required'
              ? 'Allow "Install unknown apps", then tap Install Now below.'
              : installStatus == 'launched'
                  ? 'Installer launched! Tap Install to update.'
                  : 'Downloaded ($installStatus). Tap Install Now.';
        });
      }
    } catch (e) {
      if (mounted) setState(() => _updateStatus = 'Download failed: $e');
    } finally {
      AppBridge.updateProgress.removeListener(listener);
      if (mounted) setState(() => _downloadingUpdate = false);
    }
  }

  Future<void> _installDownloaded() async {
    try {
      final st = await _channel.invokeMethod<String>(
        'installDownloadedApk',
        {'path': _downloadedApkPath},
      );
      if (mounted) {
        setState(() {
          _updateStatus = st == 'permission_required'
              ? 'Please enable "Install unknown apps" for FluxTorrent, then tap Install Now.'
              : 'Installer launched.';
        });
      }
    } catch (e) {
      if (mounted) setState(() => _updateStatus = 'Install error: $e');
    }
  }

  Future<void> _loadEngine() async {
    try {
      final cfg = await widget.api.getSettings();
      if (mounted) setState(() => _cfg = cfg);
    } catch (_) {
      // ignore if disconnected
    }
  }

  Future<void> _saveConnection() async {
    setState(() {
      _busy = true;
      _status = null;
    });
    await widget.api.save(_urlCtrl.text, _tokCtrl.text);
    try {
      final h = await widget.api.health();
      setState(() => _status = 'Connected to FluxTorrent v${h['version']}');
      await _loadEngine();
      widget.onSaved();
    } catch (e) {
      setState(() => _status = 'Connection failed: $e');
    } finally {
      setState(() => _busy = false);
    }
  }

  Future<void> _saveEngine() async {
    if (_cfg == null) return;
    setState(() => _busy = true);
    try {
      final updated = await widget.api.saveSettings(_cfg!);
      setState(() {
        _cfg = updated;
        _status = 'Engine settings saved.';
      });
      widget.onSaved();
    } catch (e) {
      setState(() => _status = 'Failed: $e');
    } finally {
      setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = _cfg;
    final updateAvail = _updateInfo?['isUpdateAvailable'] == true;
    final releaseUrl = _updateInfo?['releaseUrl']?.toString() ?? 'https://github.com/skhs4923/fluxtorrent/releases';
    final latestTag = _updateInfo?['latestTag']?.toString() ?? '';
    final apkSize = (_updateInfo?['apkSize'] as num?)?.toInt() ?? 0;

    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        // In-App Updater Card
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    const Icon(Icons.system_update_rounded, color: Color(0xFF38BDF8)),
                    const SizedBox(width: 8),
                    const Expanded(
                      child: Text('App Updates', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
                    ),
                    Text('v$_appVersion', style: const TextStyle(color: Color(0xFF7DD3FC), fontWeight: FontWeight.w600)),
                  ],
                ),
                const SizedBox(height: 8),
                Text(_updateStatus, style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3))),
                if (updateAvail && _updateInfo?['releaseNotes'] != null) ...[
                  const SizedBox(height: 8),
                  Container(
                    padding: const EdgeInsets.all(10),
                    decoration: BoxDecoration(
                      color: const Color(0xFF0E1424),
                      borderRadius: BorderRadius.circular(10),
                      border: Border.all(color: const Color(0xFF1E2A45)),
                    ),
                    child: Text(
                      '${_updateInfo!['releaseName'] ?? latestTag}${apkSize > 0 ? ' · ${formatBytes(apkSize)}' : ''}\n${_updateInfo!['releaseNotes']}',
                      maxLines: 6,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 12, color: Color(0xFFE8EEFC)),
                    ),
                  ),
                ],
                if (_downloadingUpdate) ...[
                  const SizedBox(height: 10),
                  LinearProgressIndicator(value: _downloadPct >= 0 ? (_downloadPct / 100.0).clamp(0, 1) : null),
                  const SizedBox(height: 4),
                  Text(
                    _totalBytes > 0
                        ? '${_downloadPct.clamp(0, 100)}% · ${formatBytes(_downloadedBytes)} / ${formatBytes(_totalBytes)}'
                        : formatBytes(_downloadedBytes),
                    style: const TextStyle(fontSize: 11, color: Color(0xFF7DD3FC)),
                  ),
                ],
                const SizedBox(height: 10),
                TextField(
                  controller: _ghTokCtrl,
                  obscureText: true,
                  decoration: const InputDecoration(
                    labelText: 'GitHub Token (only needed if repo is private)',
                    border: OutlineInputBorder(),
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 10),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    OutlinedButton.icon(
                      onPressed: _checkingUpdate || _downloadingUpdate ? null : _checkUpdates,
                      icon: const Icon(Icons.refresh, size: 18),
                      label: Text(_checkingUpdate ? 'Checking…' : 'Check for Updates'),
                    ),
                    if (updateAvail && !_downloadingUpdate)
                      FilledButton.icon(
                        onPressed: _downloadAndInstall,
                        icon: const Icon(Icons.download_rounded, size: 18),
                        label: Text('Download & Install $latestTag'),
                      ),
                    if (_downloadedApkPath != null && !_downloadingUpdate)
                      FilledButton.icon(
                        style: FilledButton.styleFrom(backgroundColor: const Color(0xFF10B981)),
                        onPressed: _installDownloaded,
                        icon: const Icon(Icons.install_mobile_rounded, size: 18),
                        label: const Text('Install Now'),
                      ),
                    TextButton.icon(
                      onPressed: () => _channel.invokeMethod('openUrl', {'url': releaseUrl}),
                      icon: const Icon(Icons.open_in_new, size: 16),
                      label: const Text('Releases Page'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),

        // Engine Mode Card
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('Engine Mode', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  children: [
                    ChoiceChip(
                      label: const Text('On-Device (Standalone)'),
                      selected: _urlCtrl.text.trim() == FluxApiClient.defaultStandaloneUrl,
                      onSelected: (_) {
                        _urlCtrl.text = FluxApiClient.defaultStandaloneUrl;
                        _tokCtrl.clear();
                        _saveConnection();
                      },
                    ),
                    ChoiceChip(
                      label: const Text('Remote PC / Server'),
                      selected: _urlCtrl.text.trim() != FluxApiClient.defaultStandaloneUrl,
                      onSelected: (_) {
                        if (_urlCtrl.text.trim() == FluxApiClient.defaultStandaloneUrl) {
                          setState(() => _urlCtrl.text = 'http://192.168.1.50:8080');
                        }
                      },
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Text(
                  _urlCtrl.text.trim() == FluxApiClient.defaultStandaloneUrl
                      ? 'Using built-in libtorrent4j 2.1.0 engine on your phone — no PC or Termux required.'
                      : 'Connect to a FluxTorrent Go engine running on your LAN, VPN/Tailscale, or server.',
                  style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
                ),
                if (c != null && c['dataDir'] != null && '${c['dataDir']}'.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text('Downloads folder: ${c['dataDir']}',
                      style: const TextStyle(fontSize: 11, color: Color(0xFF7DD3FC))),
                ],
                const SizedBox(height: 12),
                TextField(
                  controller: _urlCtrl,
                  decoration: const InputDecoration(
                    labelText: 'Server URL',
                    hintText: 'http://127.0.0.1:18080',
                    border: OutlineInputBorder(),
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 10),
                if (_urlCtrl.text.trim() != FluxApiClient.defaultStandaloneUrl) ...[
                  TextField(
                    controller: _tokCtrl,
                    obscureText: true,
                    decoration: const InputDecoration(
                      labelText: 'API Token (optional)',
                      border: OutlineInputBorder(),
                      isDense: true,
                    ),
                  ),
                  const SizedBox(height: 12),
                ],
                FilledButton(
                  onPressed: _busy ? null : _saveConnection,
                  child: const Text('Save & Test Connection'),
                ),
                if (_status != null) ...[
                  const SizedBox(height: 10),
                  Text(_status!, style: const TextStyle(fontSize: 13, color: Color(0xFF7DD3FC))),
                ],
              ],
            ),
          ),
        ),
        if (c != null) ...[
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  const Text('Protocols & Behavior', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
                  const SizedBox(height: 6),
                  for (final entry in const [
                    ['dhtEnabled', 'DHT (BEP-5)'],
                    ['pexEnabled', 'PEX (Peer Exchange)'],
                    ['utpEnabled', 'uTP (UDP transport)'],
                    ['tcpEnabled', 'TCP connections'],
                    ['webSeedsEnabled', 'WebSeeds (BEP-19)'],
                    ['webTorrentEnabled', 'WebTorrent Hybrid Peers'],
                    ['ipv6Enabled', 'IPv6'],
                    ['seedEnabled', 'Allow Seeding'],
                    ['altSpeedEnabled', 'Alt-Speed Mode'],
                  ])
                    SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(entry[1]),
                      value: (c[entry[0]] as bool?) ?? false,
                      onChanged: (v) => setState(() => c[entry[0]] = v),
                    ),
                  const SizedBox(height: 8),
                  FilledButton(
                    onPressed: _busy ? null : _saveEngine,
                    child: const Text('Apply Engine Settings'),
                  ),
                ],
              ),
            ),
          ),
        ],
      ],
    );
  }
}
