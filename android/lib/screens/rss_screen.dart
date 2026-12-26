import 'package:material_ui/material_ui.dart';

import '../api_client.dart';
import '../models.dart';

class RssScreen extends StatefulWidget {
  final FluxApiClient api;
  final List<RSSFeed> feeds;
  final VoidCallback onChanged;

  const RssScreen({
    super.key,
    required this.api,
    required this.feeds,
    required this.onChanged,
  });

  @override
  State<RssScreen> createState() => _RssScreenState();
}

class _RssScreenState extends State<RssScreen> {
  final _nameCtrl = TextEditingController();
  final _urlCtrl = TextEditingController();
  final _incCtrl = TextEditingController();
  final _excCtrl = TextEditingController();

  @override
  void dispose() {
    _nameCtrl.dispose();
    _urlCtrl.dispose();
    _incCtrl.dispose();
    _excCtrl.dispose();
    super.dispose();
  }

  void _toast(String msg) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }

  Future<void> _add() async {
    if (_urlCtrl.text.trim().isEmpty) {
      _toast('Enter an RSS feed URL');
      return;
    }
    try {
      await widget.api.addRss(
        name: _nameCtrl.text.trim().isEmpty ? _urlCtrl.text.trim() : _nameCtrl.text.trim(),
        url: _urlCtrl.text.trim(),
        includeRegex: _incCtrl.text.trim(),
        excludeRegex: _excCtrl.text.trim(),
      );
      _nameCtrl.clear();
      _urlCtrl.clear();
      _incCtrl.clear();
      _excCtrl.clear();
      widget.onChanged();
      _toast('RSS feed added');
    } catch (e) {
      _toast('Error: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('Add RSS Auto-Download Feed', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
                const SizedBox(height: 10),
                TextField(controller: _nameCtrl, decoration: const InputDecoration(labelText: 'Name', border: OutlineInputBorder(), isDense: true)),
                const SizedBox(height: 8),
                TextField(controller: _urlCtrl, decoration: const InputDecoration(labelText: 'RSS / Atom URL', border: OutlineInputBorder(), isDense: true)),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Expanded(
                      child: TextField(controller: _incCtrl, decoration: const InputDecoration(labelText: 'Include regex', border: OutlineInputBorder(), isDense: true)),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: TextField(controller: _excCtrl, decoration: const InputDecoration(labelText: 'Exclude regex', border: OutlineInputBorder(), isDense: true)),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                FilledButton.icon(onPressed: _add, icon: const Icon(Icons.add), label: const Text('Add Rule')),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        if (widget.feeds.isEmpty)
          const Padding(
            padding: EdgeInsets.all(32),
            child: Center(child: Text('No RSS feeds configured yet.')),
          )
        else
          ...widget.feeds.map(
            (f) => Card(
              margin: const EdgeInsets.only(bottom: 8),
              child: ListTile(
                leading: const Icon(Icons.rss_feed, color: Color(0xFF38BDF8)),
                title: Text(f.name),
                subtitle: Text('${f.url}\nEvery ${f.intervalMin}m · ${f.category}${f.lastError != null ? '\nError: ${f.lastError}' : ''}'),
                isThreeLine: true,
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    IconButton(
                      tooltip: 'Run now',
                      icon: const Icon(Icons.play_arrow, color: Color(0xFF10B981)),
                      onPressed: () async {
                        try {
                          final n = await widget.api.runRss(f.id);
                          _toast('Checked $n items');
                          widget.onChanged();
                        } catch (e) {
                          _toast('Error: $e');
                        }
                      },
                    ),
                    IconButton(
                      tooltip: 'Delete',
                      icon: const Icon(Icons.delete_outline, color: Color(0xFFF43F5E)),
                      onPressed: () async {
                        await widget.api.deleteRss(f.id);
                        widget.onChanged();
                      },
                    ),
                  ],
                ),
              ),
            ),
          ),
      ],
    );
  }
}
