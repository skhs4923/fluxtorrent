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
    ('custom', 'Custom'),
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
  List<Map<String, dynamic>> _indexers = const [];
  int _page = 1;
  bool _hasMore = false;
  bool _busy = false;
  bool _loadingMore = false;
  bool _searched = false;
  String? _error;
  String? _addingKey;

  @override
  void initState() {
    super.initState();
    _loadIndexers();
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  Future<void> _loadIndexers() async {
    try {
      final cfg = await widget.api.getSettings();
      final raw = cfg['searchIndexers'];
      if (raw is List && mounted) {
        setState(() {
          _indexers = raw
              .whereType<Map>()
              .map((e) => Map<String, dynamic>.from(e))
              .toList();
        });
      }
    } catch (_) {}
  }

  Future<void> _saveIndexers(List<Map<String, dynamic>> next) async {
    setState(() => _indexers = next);
    try {
      await widget.api.saveSettings({'searchIndexers': next});
    } catch (e) {
      if (mounted) {
        setState(() => _error = 'Failed to save indexers: $e');
      }
    }
  }

  Future<void> _showIndexersSheet() async {
    final nameCtrl = TextEditingController();
    final urlCtrl = TextEditingController();
    final keyCtrl = TextEditingController();
    String type = 'torznab';

    await showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: const Color(0xFF0E1424),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => Padding(
          padding: EdgeInsets.fromLTRB(
            16,
            16,
            16,
            MediaQuery.of(ctx).viewInsets.bottom + 20,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text(
                  'Custom Torznab / RSS Indexers',
                  style: TextStyle(fontSize: 17, fontWeight: FontWeight.bold),
                ),
                const SizedBox(height: 4),
                const Text(
                  'Add your own Jackett/Prowlarr Torznab endpoint or torrent RSS feed to search alongside public catalogs.',
                  style: TextStyle(fontSize: 12, color: Color(0xFF8EA0C3)),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: nameCtrl,
                  decoration: const InputDecoration(
                    labelText: 'Name',
                    hintText: 'Prowlarr',
                    border: OutlineInputBorder(),
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 8),
                TextField(
                  controller: urlCtrl,
                  decoration: const InputDecoration(
                    labelText: 'API or RSS URL',
                    hintText: 'https://.../api or https://.../rss.xml',
                    border: OutlineInputBorder(),
                    isDense: true,
                  ),
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: keyCtrl,
                        decoration: const InputDecoration(
                          labelText: 'API Key (optional)',
                          border: OutlineInputBorder(),
                          isDense: true,
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    SizedBox(
                      width: 120,
                      child: DropdownButtonFormField<String>(
                        initialValue: type,
                        isDense: true,
                        decoration: const InputDecoration(
                          labelText: 'Type',
                          border: OutlineInputBorder(),
                          isDense: true,
                        ),
                        items: const [
                          DropdownMenuItem(value: 'torznab', child: Text('Torznab')),
                          DropdownMenuItem(value: 'rss', child: Text('RSS')),
                        ],
                        onChanged: (v) => setS(() => type = v ?? 'torznab'),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                FilledButton.icon(
                  onPressed: () async {
                    final u = urlCtrl.text.trim();
                    if (u.isEmpty) return;
                    final next = List<Map<String, dynamic>>.from(_indexers)
                      ..add({
                        'id': 'ix-${DateTime.now().millisecondsSinceEpoch}',
                        'name': nameCtrl.text.trim().isEmpty ? u : nameCtrl.text.trim(),
                        'url': u,
                        'apiKey': keyCtrl.text.trim(),
                        'type': type,
                        'enabled': true,
                      });
                    await _saveIndexers(next);
                    nameCtrl.clear();
                    urlCtrl.clear();
                    keyCtrl.clear();
                    setS(() {});
                  },
                  icon: const Icon(Icons.add),
                  label: const Text('Add Indexer'),
                ),
                if (_indexers.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  const Divider(),
                  ..._indexers.map((ix) {
                    final id = ix['id']?.toString() ?? '';
                    final enabled = ix['enabled'] == true;
                    return ListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      leading: Checkbox(
                        value: enabled,
                        onChanged: (_) async {
                          final next = _indexers.map((x) {
                            if (x['id']?.toString() == id) {
                              return {...x, 'enabled': !enabled};
                            }
                            return x;
                          }).toList();
                          await _saveIndexers(next);
                          setS(() {});
                        },
                      ),
                      title: Text(ix['name']?.toString() ?? 'Indexer', maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: Text(
                        '${(ix['type'] ?? 'torznab').toString().toUpperCase()} · ${ix['url'] ?? ''}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 11),
                      ),
                      trailing: IconButton(
                        icon: const Icon(Icons.delete_outline, size: 18),
                        onPressed: () async {
                          final next = _indexers.where((x) => x['id']?.toString() != id).toList();
                          await _saveIndexers(next);
                          setS(() {});
                        },
                      ),
                    );
                  }),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  String _itemKey(SearchResult item) => item.infoHash.isNotEmpty
      ? item.infoHash.toLowerCase()
      : (item.torrentUrl.isNotEmpty
          ? item.torrentUrl.toLowerCase()
          : (item.magnetUri.isNotEmpty ? item.magnetUri.toLowerCase() : item.title.toLowerCase()));

  Future<void> _search({String? overrideSource, String? overrideCategory, int targetPage = 1}) async {
    final src = overrideSource ?? _source;
    final cat = overrideCategory ?? _category;
    final append = targetPage > 1;
    setState(() {
      if (append) {
        _loadingMore = true;
      } else {
        _busy = true;
        _searched = true;
      }
      _error = null;
    });
    try {
      final items = await widget.api.searchTorrents(
        _ctrl.text.trim(),
        source: src,
        category: cat,
        limit: 50,
        page: targetPage,
      );
      if (mounted) {
        setState(() {
          _page = targetPage;
          _hasMore = items.length >= 10;
          if (append) {
            final seen = _results.map(_itemKey).toSet();
            final extra = items.where((r) => seen.add(_itemKey(r))).toList();
            _results = [..._results, ...extra];
          } else {
            _results = items;
          }
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() => _error = '$e');
      }
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _loadingMore = false;
        });
      }
    }
  }

  Future<void> _download(SearchResult item) async {
    final key = _itemKey(item);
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
      if (item.torrentUrl.isEmpty && item.magnetUri.isEmpty) {
        throw Exception('Result has no downloadable torrent link');
      }
      // Send BOTH url and magnet so the engine tries the fast .torrent file first
      // and automatically falls back to magnet if the HTTP fetch fails.
      await widget.api.addMagnetOrUrl(
        url: item.torrentUrl.isNotEmpty ? item.torrentUrl : null,
        magnet: item.magnetUri.isNotEmpty ? item.magnetUri : null,
        category: category,
        start: true,
      );
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Started downloading: ${item.title}')),
        );
      }
      widget.onAdded();
    } catch (e) {
      final msg = 'Failed to add: $e';
      if (mounted) {
        setState(() => _error = msg);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(msg), backgroundColor: const Color(0xFFB91C1C)),
        );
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
    final activeIndexers = _indexers.where((i) => i['enabled'] == true).length;

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 24),
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    const Icon(Icons.travel_explore_rounded, color: Color(0xFF38BDF8), size: 20),
                    const SizedBox(width: 8),
                    const Expanded(
                      child: Text(
                        'Search Torrents & Indexers',
                        style: TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
                      ),
                    ),
                    TextButton.icon(
                      onPressed: _showIndexersSheet,
                      icon: const Icon(Icons.tune_rounded, size: 16),
                      label: Text('Indexers ($activeIndexers)', style: const TextStyle(fontSize: 12)),
                    ),
                  ],
                ),
                const Text(
                  'Internet Archive, Academic Torrents (3,700+), LinuxTracker & your custom Torznab/RSS indexers.',
                  style: TextStyle(fontSize: 11.5, color: Color(0xFF8EA0C3)),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: _ctrl,
                  textInputAction: TextInputAction.search,
                  onSubmitted: (_) => _search(targetPage: 1),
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
                    hintText: 'ubuntu, blender, python, imagenet…',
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
                          if (_searched) _search(overrideCategory: next, targetPage: 1);
                        },
                      ),
                    ),
                    const SizedBox(width: 8),
                    FilledButton.icon(
                      onPressed: _busy ? null : () => _search(targetPage: 1),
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
                                  if (_searched) _search(overrideSource: s.$1, targetPage: 1);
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
            padding: EdgeInsets.symmetric(vertical: 38, horizontal: 16),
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
                  'Try ubuntu, blender, or python — or tap Indexers above to connect Jackett, Prowlarr, or any RSS torrent feed.',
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
                  'Try a broader keyword, switch to All Sources, or add a custom Torznab/RSS indexer.',
                  textAlign: TextAlign.center,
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
          if (_hasMore)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: OutlinedButton(
                onPressed: _loadingMore ? null : () => _search(targetPage: _page + 1),
                child: Text(_loadingMore ? 'Loading more…' : 'Load more results'),
              ),
            ),
        ],
      ],
    );
  }

  Widget _resultCard(SearchResult item) {
    final key = _itemKey(item);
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
                if (item.seeders > 0)
                  _badge('${item.seeders} seeds', const Color(0x2610B981), const Color(0xFF6EE7B7)),
                if (item.downloads > 0)
                  _badge('${_formatCount(item.downloads)} dl', const Color(0x1FFFFFFF), const Color(0xFFA5B4FC)),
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
