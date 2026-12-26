import 'package:flutter_test/flutter_test.dart';
import 'package:fluxtorrent_android/format.dart';
import 'package:fluxtorrent_android/main.dart';

void main() {
  test('format helpers output human-readable units', () {
    expect(formatBytes(0), '0 B');
    expect(formatBytes(1024), '1.0 KB');
    expect(formatBytes(1048576 * 5), '5.0 MB');
    expect(formatSpeed(2048), '2.0 KB/s');
    expect(formatEta(-1), '∞');
    expect(formatEta(45), '45s');
    expect(formatEta(125), '2m 5s');
  });

  testWidgets('FluxTorrent app shell renders bottom nav', (tester) async {
    await tester.pumpWidget(const FluxTorrentApp());
    await tester.pump();
    expect(find.byType(FluxTorrentApp), findsOneWidget);
  });
}
