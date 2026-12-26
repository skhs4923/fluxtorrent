import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../api_client.dart';
import '../format.dart';
import '../models.dart';

class DetailScreen extends StatefulWidget {
  final FluxApiClient api;
  final String infoHash;
  final String initialName;

  const DetailScreen({
    super.key,
    required this.api,
    required this.infoHash,
    required this.initialName,
  });

  @override
  State<DetailScreen> createState() => _DetailScreenState();
}

class _DetailScreenState extends State<DetailScreen> with SingleTickerProviderStateMixin {
  late final TabController _tabs;
  Timer? _timer;
  TorrentDetail? _detail;
  String? _error;
  final _trackerCtrl = TextEditingController();

  @override
  void initState() {
    super.initState();
    _tabs = TabController(length: 4, vsync: this);
    _load();
    _timer = Timer.periodic(const Duration(seconds: 2), (_) => _load());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _tabs.dispose();
    _trackerCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final d = await widget.api.getDetail(widget.infoHash);
      if (mounted) {
        setState(() {
          _detail = d;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) setState(() => _error = '$e');
    }
  }

  void _toast(String msg) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _confirmDelete() async {
    bool deleteFiles = false;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => AlertDialog(
          title: const Text('Remove Torrent'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('Remove "${_detail?.summary.name ?? widget.initialName}"?'),
              const SizedBox(height: 12),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                value: deleteFiles,
                onChanged: (v) => setS(() => deleteFiles = v ?? false),
                title: const Text('Also delete files from disk'),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(
              style: FilledButton.styleFrom(backgroundColor: const Color(0xFFF43F5E)),
              onPressed: () => Navigator.pop(ctx, true),
              child: const Text('Remove'),
            ),
          ],
        ),
      ),
    );
    if (ok == true) {
      await widget.api.remove(widget.infoHash, deleteFiles: deleteFiles);
      if (mounted) Navigator.pop(context, true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = _detail?.summary;
    return Scaffold(
      appBar: AppBar(
        title: Text(s?.name ?? widget.initialName, maxLines: 1, overflow: TextOverflow.ellipsis),
        bottom: TabBar(
          controller: _tabs,
          isScrollable: true,
          tabs: [
            const Tab(text: 'Overview'),
            Tab(text: 'Files (${_detail?.files.length ?? 0})'),
            Tab(text: 'Peers (${_detail?.peers.length ?? 0})'),
            Tab(text: 'Trackers (${_detail?.trackers.length ?? 0})'),
          ],
        ),
      ),
      body: _error != null && _detail == null
          ? Center(child: Text(_error!, style: const TextStyle(color: Color(0xFFFDA4AF))))
          : _detail == null
              ? const Center(child: CircularProgressIndicator())
              : Column(
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(12, 10, 12, 6),
                      child: Wrap(
                        spacing: 8,
                        runSpacing: 6,
                        children: [
                          if (s!.paused)
                            FilledButton.icon(
                              onPressed: () async {
                                await widget.api.resume(widget.infoHash);
                                _load();
                              },
                              icon: const Icon(Icons.play_arrow, size: 18),
                              label: const Text('Resume'),
                            )
                          else
                            OutlinedButton.icon(
                              onPressed: () async {
                                await widget.api.pause(widget.infoHash);
                                _load();
                              },
                              icon: const Icon(Icons.pause, size: 18),
                              label: const Text('Pause'),
                            ),
                          FilterChip(
                            label: const Text('Sequential'),
                            selected: s.sequential,
                            onSelected: (v) async {
                              await widget.api.setSequential(widget.infoHash, v);
                              _load();
                            },
                          ),
                          OutlinedButton.icon(
                            onPressed: () async {
                              await widget.api.recheck(widget.infoHash);
                              _toast('Hash recheck started');
                            },
                            icon: const Icon(Icons.refresh, size: 16),
                            label: const Text('Recheck'),
                          ),
                          IconButton(
                            tooltip: 'Delete',
                            color: const Color(0xFFF43F5E),
                            onPressed: _confirmDelete,
                            icon: const Icon(Icons.delete_outline),
                          ),
                        ],
                      ),
                    ),
                    Expanded(
                      child: TabBarView(
                        controller: _tabs,
                        children: [
                          _buildOverview(_detail!),
                          _buildFiles(_detail!),
                          _buildPeers(_detail!),
                          _buildTrackers(_detail!),
                        ],
                      ),
                    ),
                  ],
                ),
    );
  }

  Widget _buildOverview(TorrentDetail d) {
    final s = d.summary;
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text('${s.progress.toStringAsFixed(1)}%',
                        style: const TextStyle(fontSize: 22, fontWeight: FontWeight.bold)),
                    Text(s.state.toUpperCase(),
                        style: const TextStyle(color: Color(0xFF38BDF8), fontWeight: FontWeight.w600)),
                  ],
                ),
                const SizedBox(height: 8),
                LinearProgressIndicator(value: (s.progress / 100).clamp(0, 1)),
                const SizedBox(height: 10),
                Text(
                  '${formatBytes(s.downloaded)} / ${formatBytes(s.totalSize)} · ETA ${formatEta(s.eta)}',
                  style: const TextStyle(color: Color(0xFF8EA0C3)),
                ),
                const SizedBox(height: 4),
                Text(
                  '↓ ${formatSpeed(s.downloadRate)}   ↑ ${formatSpeed(s.uploadRate)}   Ratio ${s.ratio.toStringAsFixed(2)}',
                  style: const TextStyle(fontSize: 13),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 10),
        if (d.pieceMap.isNotEmpty) ...[
          const Text('Piece Map', style: TextStyle(fontWeight: FontWeight.w600)),
          const SizedBox(height: 6),
          Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: const Color(0xFF11192D),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: const Color(0xFF1E2A45)),
            ),
            child: Wrap(
              spacing: 3,
              runSpacing: 3,
              children: d.pieceMap
                  .map((p) => Container(
                        width: 10,
                        height: 10,
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(2),
                          color: p == 2
                              ? const Color(0xFF10B981)
                              : p == 1
                                  ? const Color(0xFFF59E0B)
                                  : Colors.white12,
                        ),
                      ))
                  .toList(),
            ),
          ),
          const SizedBox(height: 12),
        ],
        _kv('Info Hash', s.infoHash, copyable: true),
        _kv('Magnet URI', d.magnetUri, copyable: true),
        _kv('Save Path', d.savePath),
        _kv('Pieces', '${s.piecesComplete} / ${s.numPieces} (${formatBytes(d.pieceLength)} each)'),
        _kv('Privacy', d.isPrivate ? 'Private torrent' : 'Public (DHT / PEX enabled)'),
        _kv('Wasted Chunks', '${d.wastedRead}'),
      ],
    );
  }

  Widget _kv(String k, String v, {bool copyable = false}) => Card(
        margin: const EdgeInsets.only(bottom: 8),
        child: ListTile(
          title: Text(k, style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3))),
          subtitle: Text(v, maxLines: 2, overflow: TextOverflow.ellipsis),
          trailing: copyable
              ? IconButton(
                  icon: const Icon(Icons.copy, size: 18),
                  onPressed: () {
                    Clipboard.setData(ClipboardData(text: v));
                    _toast('$k copied');
                  },
                )
              : null,
        ),
      );

  Widget _buildFiles(TorrentDetail d) {
    if (d.files.isEmpty) {
      return const Center(child: Text('Waiting for metadata from peers/DHT…'));
    }
    return ListView.builder(
      padding: const EdgeInsets.all(12),
      itemCount: d.files.length,
      itemBuilder: (_, i) {
        final f = d.files[i];
        return Card(
          margin: const EdgeInsets.only(bottom: 8),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(f.path, style: const TextStyle(fontWeight: FontWeight.w500)),
                const SizedBox(height: 4),
                Text('${formatBytes(f.length)} · ${f.progress.toStringAsFixed(1)}%',
                    style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3))),
                const SizedBox(height: 6),
                LinearProgressIndicator(value: (f.progress / 100).clamp(0, 1)),
                const SizedBox(height: 8),
                Row(
                  children: [
                    DropdownButton<String>(
                      value: ['skip', 'normal', 'high'].contains(f.priority) ? f.priority : 'normal',
                      items: const [
                        DropdownMenuItem(value: 'skip', child: Text('Skip')),
                        DropdownMenuItem(value: 'normal', child: Text('Normal')),
                        DropdownMenuItem(value: 'high', child: Text('High')),
                      ],
                      onChanged: (val) async {
                        if (val != null) {
                          await widget.api.setFilePriority(widget.infoHash, f.index, val);
                          _load();
                        }
                      },
                    ),
                    const Spacer(),
                    TextButton.icon(
                      onPressed: () {
                        final url = widget.api.streamUrl(widget.infoHash, f.index);
                        Clipboard.setData(ClipboardData(text: url));
                        _toast('Stream URL copied (open in VLC / browser)');
                      },
                      icon: const Icon(Icons.play_circle_outline, size: 18),
                      label: const Text('Stream URL'),
                    ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _buildPeers(TorrentDetail d) {
    if (d.peers.isEmpty) {
      return const Center(child: Text('No active peers connected yet.'));
    }
    return ListView.builder(
      padding: const EdgeInsets.all(12),
      itemCount: d.peers.length,
      itemBuilder: (_, i) {
        final p = d.peers[i];
        return Card(
          margin: const EdgeInsets.only(bottom: 8),
          child: ListTile(
            title: Text(p.addr, style: const TextStyle(fontSize: 13)),
            subtitle: Text('${p.network} · ${p.discovery.isEmpty ? 'peer' : p.discovery} · ${p.progress.toStringAsFixed(0)}%'),
            trailing: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text('↓ ${formatSpeed(p.downloadRate)}', style: const TextStyle(fontSize: 12, color: Color(0xFF7DD3FC))),
                Text('↑ ${formatSpeed(p.uploadRate)}', style: const TextStyle(fontSize: 12, color: Color(0xFF6EE7B7))),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _buildTrackers(TorrentDetail d) {
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        Row(
          children: [
            Expanded(
              child: TextField(
                controller: _trackerCtrl,
                decoration: const InputDecoration(
                  hintText: 'udp://tracker.opentrackr.org:1337/announce',
                  border: OutlineInputBorder(),
                  isDense: true,
                ),
              ),
            ),
            const SizedBox(width: 8),
            FilledButton(
              onPressed: () async {
                final tr = _trackerCtrl.text.trim();
                if (tr.isEmpty) return;
                await widget.api.addTracker(widget.infoHash, tr);
                _trackerCtrl.clear();
                _toast('Tracker added');
                _load();
              },
              child: const Text('Add'),
            ),
          ],
        ),
        const SizedBox(height: 12),
        if (d.trackers.isEmpty)
          const Padding(
            padding: EdgeInsets.all(24),
            child: Center(child: Text('No trackers listed (DHT / PEX active).')),
          )
        else
          ...d.trackers.map(
            (t) => Card(
              margin: const EdgeInsets.only(bottom: 6),
              child: ListTile(
                dense: true,
                leading: CircleAvatar(radius: 14, child: Text('${t.tier}', style: const TextStyle(fontSize: 11))),
                title: Text(t.url, style: const TextStyle(fontSize: 13)),
              ),
            ),
          ),
      ],
    );
  }
}
