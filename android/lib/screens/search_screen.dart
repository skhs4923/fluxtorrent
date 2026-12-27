import 'package:material_ui/material_ui.dart';

import '../api_client.dart';
import '../format.dart';
import '../models.dart';

class SearchScreen extends StatefulWidget {
  final FluxApiClient api;
  final VoidCallback onAdded;

  const SearchScreen({
    super.key,
    required this.api,
    required this.onAdded,
  });

  @override
  State<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends State<SearchScreen> {
  static const _sources = <(String, String)>[
    ('all', 'All Sources'),
    ('archive', 'Archive'),
    ('academic', 'Academic'),
    ('linuxtracker', 'LinuxTracker'),
  ];

  static const _categories = <(String, String)>[
    ('all', 'All Categories'),
    ('software', 'Software & ISOs'),
    ('movies', 'Movies / Video'),
    ('audio', 'Audio'),
    ('books', 'Books & Texts'),
    ('datasets', 'Datasets & Courses'),
  ];

  final _ctrl = TextEditingController();
  String _source = 'all';
  String _category = 'all';
  List<SearchResult> _results = const [];
  bool _busy = false;
  bool _searched = false;
  String? _error;
  String? _addingKey;

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  Future<void> _search({String? overrideSource, String? overrideCategory}) async {
    final src = overrideSource ?? _source;
    final cat = overrideCategory ?? _category;
    setState(() {
      _busy = true;
      _searched = true;
      _error = null;
    });
    try {
      final items = await widget.api.searchTorrents(
        _ctrl.text.trim(),
        source: src,
        category: cat,
        limit: 40,
      );
      if (mounted) {
        setState(() => _results = items);
      }
    } catch (e) {
      if (mounted) {
        setState(() => _error = '$e');
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _download(SearchResult item) async {
    final key = item.infoHash.isNotEmpty
        ? item.infoHash
        : (item.torrentUrl.isNotEmpty ? item.torrentUrl : item.title);
    setState(() {
      _addingKey = key;
      _error = null;
    });
    final category = item.source == 'LinuxTracker'
        ? 'Linux & OS'
        : item.source == 'Academic Torrents'
            ? 'Datasets'
            : 'General';
    try {
      if (item.magnetUri.isNotEmpty) {
        await widget.api.addMagnetOrUrl(
          magnet: item.magnetUri,
          category: category,
          start: true,
        );
      } else if (item.torrentUrl.isNotEmpty) {
        await widget.api.addMagnetOrUrl(
          url: item.torrentUrl,
          category: category,
          start: true,
        );
      } else {
        throw Exception('Result has no downloadable torrent link');
      }
      widget.onAdded();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Started downloading: ${item.title}')),
        );
      }
    } catch (e) {
      if (mounted) {
        setState(() => _error = 'Failed to add: $e');
      }
    } finally {
      if (mounted) {
        setState(() => _addingKey = null);
      }
    }
  }

  String _formatCount(int n) {
    if (n >= 1000000) return '${(n / 1000000).toStringAsFixed(1)}M';
    if (n >= 1000) return '${(n / 1000).toStringAsFixed(1)}k';
    return '$n';
  }

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Row(
                  children: [
                    Icon(Icons.travel_explore_rounded, color: Color(0xFF38BDF8), size: 20),
                    SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'Search Public Torrents Only',
                        style: TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                const Text(
                  'Internet Archive BitTorrent, Academic Torrents & LinuxTracker.',
                  style: TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: _ctrl,
                  textInputAction: TextInputAction.search,
                  onSubmitted: (_) => _search(),
                  decoration: InputDecoration(
                    prefixIcon: const Icon(Icons.search, size: 18),
                    suffixIcon: _ctrl.text.isNotEmpty
                        ? IconButton(
                            icon: const Icon(Icons.clear, size: 18),
                            onPressed: () {
                              _ctrl.clear();
                              setState(() {});
                            },
                          )
                        : null,
                    hintText: 'ubuntu, blender, probability…',
                    isDense: true,
                    border: const OutlineInputBorder(),
                  ),
                  onChanged: (_) => setState(() {}),
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    Expanded(
                      child: DropdownButtonFormField<String>(
                        initialValue: _category,
                        isDense: true,
                        decoration: const InputDecoration(
                          labelText: 'Category',
                          border: OutlineInputBorder(),
                          isDense: true,
                        ),
                        items: _categories
                            .map((c) => DropdownMenuItem(value: c.$1, child: Text(c.$2, style: const TextStyle(fontSize: 13))))
                            .toList(),
                        onChanged: (v) {
                          final next = v ?? 'all';
                          setState(() => _category = next);
                          if (_searched) _search(overrideCategory: next);
                        },
                      ),
                    ),
                    const SizedBox(width: 8),
                    FilledButton.icon(
                      onPressed: _busy ? null : () => _search(),
                      icon: _busy
                          ? const SizedBox(
                              width: 14,
                              height: 14,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.search, size: 18),
                      label: Text(_busy ? 'Searching' : 'Search'),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: Row(
                    children: _sources
                        .map((s) => Padding(
                              padding: const EdgeInsets.only(right: 6),
                              child: ChoiceChip(
                                label: Text(s.$2, style: const TextStyle(fontSize: 11)),
                                selected: _source == s.$1,
                                onSelected: (_) {
                                  setState(() => _source = s.$1);
                                  if (_searched) _search(overrideSource: s.$1);
                                },
                              ),
                            ))
                        .toList(),
                  ),
                ),
                if (_error != null) ...[
                  const SizedBox(height: 8),
                  Container(
                    padding: const EdgeInsets.all(8),
                    decoration: BoxDecoration(
                      color: const Color(0x26F43F5E),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text(
                      _error!,
                      style: const TextStyle(fontSize: 12, color: Color(0xFFFDA4AF)),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
        const SizedBox(height: 10),
        if (!_searched)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: 42, horizontal: 16),
            child: Column(
              children: [
                Icon(Icons.travel_explore_rounded, size: 42, color: Color(0xFF38BDF8)),
                SizedBox(height: 10),
                Text(
                  'Search torrent-only catalogs',
                  style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
                ),
                SizedBox(height: 4),
                Text(
                  'Type a keyword or leave blank and tap Search to browse popular verified torrents.',
                  textAlign: TextAlign.center,
                  style: TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
                ),
              ],
            ),
          )
        else if (_busy)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: 48),
            child: Center(
              child: Column(
                children: [
                  CircularProgressIndicator(),
                  SizedBox(height: 12),
                  Text('Searching torrent catalogs…', style: TextStyle(color: Color(0xFF8EA0C3))),
                ],
              ),
            ),
          )
        else if (_results.isEmpty)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: 42),
            child: Column(
              children: [
                Icon(Icons.search_off_rounded, size: 38, color: Color(0xFF8EA0C3)),
                SizedBox(height: 8),
                Text('No matching torrents found', style: TextStyle(fontWeight: FontWeight.w600)),
                SizedBox(height: 4),
                Text(
                  'Try a broader keyword or switch to All Sources.',
                  style: TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
                ),
              ],
            ),
          )
        else ...[
          Padding(
            padding: const EdgeInsets.only(left: 4, bottom: 6),
            child: Text(
              '${_results.length} torrent${_results.length == 1 ? '' : 's'} found',
              style: const TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
            ),
          ),
          ..._results.map((item) => _resultCard(item)),
        ],
      ],
    );
  }

  Widget _resultCard(SearchResult item) {
    final key = item.infoHash.isNotEmpty
        ? item.infoHash
        : (item.torrentUrl.isNotEmpty ? item.torrentUrl : item.title);
    final isAdding = _addingKey == key;

    return Card(
      margin: const EdgeInsets.only(bottom: 8),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              item.title,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14),
            ),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 4,
              children: [
                _badge(item.source, const Color(0x2E38BDF8), const Color(0xFF7DD3FC)),
                if (item.category.isNotEmpty)
                  _badge(item.category, const Color(0x1FFFFFFF), const Color(0xFFCBD5E1)),
                if (item.size > 0)
                  _badge(formatBytes(item.size), const Color(0x1FFFFFFF), const Color(0xFFFCD34D)),
                if (item.downloads > 0)
                  _badge('${_formatCount(item.downloads)} dl', const Color(0x2610B981), const Color(0xFF6EE7B7)),
              ],
            ),
            const SizedBox(height: 8),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                FilledButton.icon(
                  onPressed: isAdding ? null : () => _download(item),
                  icon: isAdding
                      ? const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.download_rounded, size: 18),
                  label: Text(isAdding ? 'Adding…' : 'Download'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _badge(String label, Color bg, Color fg) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
        decoration: BoxDecoration(
          color: bg,
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text(
          label,
          style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w600, color: fg),
        ),
      );
}
