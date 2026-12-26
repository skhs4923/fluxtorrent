import 'package:material_ui/material_ui.dart';

import '../api_client.dart';

class SettingsScreen extends StatefulWidget {
  final FluxApiClient api;
  final VoidCallback onSaved;

  const SettingsScreen({super.key, required this.api, required this.onSaved});

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  late final TextEditingController _urlCtrl;
  late final TextEditingController _tokCtrl;
  Map<String, dynamic>? _cfg;
  bool _busy = false;
  String? _status;

  @override
  void initState() {
    super.initState();
    _urlCtrl = TextEditingController(text: widget.api.baseUrl);
    _tokCtrl = TextEditingController(text: widget.api.apiToken);
    _loadEngine();
  }

  @override
  void dispose() {
    _urlCtrl.dispose();
    _tokCtrl.dispose();
    super.dispose();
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
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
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
