import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import 'models.dart';

class FluxApiClient {
  static const _urlKey = 'flux_server_url';
  static const _tokKey = 'flux_api_token';
  static const defaultStandaloneUrl = 'http://127.0.0.1:18080';

  String baseUrl;
  String apiToken;

  FluxApiClient({this.baseUrl = defaultStandaloneUrl, this.apiToken = ''});

  bool get isStandalone => baseUrl == defaultStandaloneUrl;

  static Future<FluxApiClient> load() async {
    final prefs = await SharedPreferences.getInstance();
    var saved = prefs.getString(_urlKey) ?? defaultStandaloneUrl;
    if (saved == 'http://10.0.2.2:8080' || saved.trim().isEmpty) {
      saved = defaultStandaloneUrl;
      await prefs.setString(_urlKey, saved);
    }
    return FluxApiClient(
      baseUrl: saved,
      apiToken: prefs.getString(_tokKey) ?? '',
    );
  }

  Future<void> save(String url, String token) async {
    baseUrl = url.trim().replaceAll(RegExp(r'/+$'), '');
    apiToken = token.trim();
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_urlKey, baseUrl);
    await prefs.setString(_tokKey, apiToken);
  }

  Map<String, String> _headers({bool jsonBody = false}) => {
        if (jsonBody) 'Content-Type': 'application/json',
        if (apiToken.isNotEmpty) 'X-API-Key': apiToken,
      };

  Uri _uri(String path) => Uri.parse('$baseUrl$path');

  String streamUrl(String hash, int index, {bool download = false}) {
    final params = <String, String>{};
    if (download) params['download'] = 'true';
    if (apiToken.isNotEmpty) params['token'] = apiToken;
    final qs = params.entries.map((e) => '${e.key}=${Uri.encodeComponent(e.value)}').join('&');
    return '$baseUrl/api/torrents/$hash/files/$index/stream${qs.isNotEmpty ? '?$qs' : ''}';
  }

  Future<Map<String, dynamic>> _decode(http.Response res) async {
    final body = res.body.isEmpty ? '{}' : res.body;
    final data = jsonDecode(body);
    if (res.statusCode >= 400) {
      final msg = data is Map && data['error'] != null ? '${data['error']}' : 'HTTP ${res.statusCode}';
      throw Exception(msg);
    }
    return data is Map<String, dynamic> ? data : <String, dynamic>{};
  }

  Future<Map<String, dynamic>> health() async {
    final res = await http.get(_uri('/api/health')).timeout(const Duration(seconds: 6));
    return _decode(res);
  }

  Future<StateSnapshot> getState() async {
    final res = await http.get(_uri('/api/state'), headers: _headers()).timeout(const Duration(seconds: 8));
    return StateSnapshot.fromJson(await _decode(res));
  }

  Future<TorrentDetail> getDetail(String hash) async {
    final res = await http.get(_uri('/api/torrents/$hash'), headers: _headers()).timeout(const Duration(seconds: 8));
    return TorrentDetail.fromJson(await _decode(res));
  }

  Future<void> addMagnetOrUrl({
    String? magnet,
    String? url,
    String category = 'General',
    List<String> tags = const [],
    bool sequential = false,
    bool start = true,
  }) async {
    final res = await http.post(
      _uri('/api/torrents'),
      headers: _headers(jsonBody: true),
      body: jsonEncode({
        if (magnet != null && magnet.isNotEmpty) 'magnet': magnet,
        if (url != null && url.isNotEmpty) 'url': url,
        'category': category,
        'tags': tags,
        'sequential': sequential,
        'start': start,
      }),
    );
    await _decode(res);
  }

  Future<void> uploadTorrentBytes(Uint8List bytes, String filename, {String category = 'General'}) async {
    final req = http.MultipartRequest('POST', _uri('/api/torrents/upload'));
    if (apiToken.isNotEmpty) req.headers['X-API-Key'] = apiToken;
    req.fields['category'] = category;
    req.fields['start'] = 'true';
    req.files.add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    final streamed = await req.send();
    final res = await http.Response.fromStream(streamed);
    await _decode(res);
  }

  Future<void> pause(String hash) async =>
      _decode(await http.post(_uri('/api/torrents/$hash/pause'), headers: _headers()));

  Future<void> resume(String hash) async =>
      _decode(await http.post(_uri('/api/torrents/$hash/resume'), headers: _headers()));

  Future<void> pauseAll() async =>
      _decode(await http.post(_uri('/api/torrents/pause-all'), headers: _headers()));

  Future<void> resumeAll() async =>
      _decode(await http.post(_uri('/api/torrents/resume-all'), headers: _headers()));

  Future<void> recheck(String hash) async =>
      _decode(await http.post(_uri('/api/torrents/$hash/recheck'), headers: _headers()));

  Future<void> setSequential(String hash, bool enabled) async => _decode(await http.post(
        _uri('/api/torrents/$hash/sequential'),
        headers: _headers(jsonBody: true),
        body: jsonEncode({'enabled': enabled}),
      ));

  Future<void> setFilePriority(String hash, int index, String priority) async => _decode(await http.put(
        _uri('/api/torrents/$hash/files/$index/priority'),
        headers: _headers(jsonBody: true),
        body: jsonEncode({'priority': priority}),
      ));

  Future<void> addTracker(String hash, String tracker) async => _decode(await http.post(
        _uri('/api/torrents/$hash/trackers'),
        headers: _headers(jsonBody: true),
        body: jsonEncode({
          'trackers': [tracker]
        }),
      ));

  Future<void> remove(String hash, {bool deleteFiles = false}) async =>
      _decode(await http.delete(_uri('/api/torrents/$hash?deleteFiles=$deleteFiles'), headers: _headers()));

  Future<void> setAltSpeed(bool enabled) async => _decode(await http.post(
        _uri('/api/settings/alt-speed'),
        headers: _headers(jsonBody: true),
        body: jsonEncode({'enabled': enabled}),
      ));

  Future<Map<String, dynamic>> getSettings() async =>
      _decode(await http.get(_uri('/api/settings'), headers: _headers()));

  Future<Map<String, dynamic>> saveSettings(Map<String, dynamic> settings) async => _decode(await http.put(
        _uri('/api/settings'),
        headers: _headers(jsonBody: true),
        body: jsonEncode(settings),
      ));

  Future<void> addRss({
    required String name,
    required String url,
    String includeRegex = '',
    String excludeRegex = '',
    String category = 'General',
  }) async =>
      _decode(await http.post(
        _uri('/api/rss'),
        headers: _headers(jsonBody: true),
        body: jsonEncode({
          'name': name,
          'url': url,
          'enabled': true,
          'intervalMin': 15,
          'includeRegex': includeRegex,
          'excludeRegex': excludeRegex,
          'category': category,
          'autoStart': true,
        }),
      ));

  Future<void> deleteRss(String id) async =>
      _decode(await http.delete(_uri('/api/rss/$id'), headers: _headers()));

  Future<int> runRss(String id) async {
    final res = await http.post(_uri('/api/rss/$id/check?autoAdd=true'), headers: _headers());
    if (res.statusCode >= 400) throw Exception('RSS check failed: HTTP ${res.statusCode}');
    final list = jsonDecode(res.body);
    return list is List ? list.length : 0;
  }

  Future<List<SearchResult>> searchTorrents(
    String query, {
    String source = 'all',
    String category = 'all',
    int limit = 50,
    int page = 1,
  }) async {
    final qs = Uri(queryParameters: {
      'q': query,
      'source': source,
      'category': category,
      'limit': '$limit',
      'page': '$page',
    }).query;
    final res = await http
        .get(_uri('/api/search?$qs'), headers: _headers())
        .timeout(const Duration(seconds: 24));
    if (res.statusCode >= 400) {
      throw Exception('Search failed: HTTP ${res.statusCode}');
    }
    final decoded = jsonDecode(res.body.isEmpty ? '[]' : res.body);
    if (decoded is! List) return const [];
    return decoded
        .whereType<Map>()
        .map((e) => SearchResult.fromJson(Map<String, dynamic>.from(e)))
        .toList();
  }
}
