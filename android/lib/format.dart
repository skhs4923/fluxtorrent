import 'dart:math' as math;

String formatBytes(int bytes) {
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  final i = math.min((math.log(bytes) / math.log(1024)).floor(), units.length - 1);
  final v = bytes / math.pow(1024, i);
  return '${v >= 100 || i == 0 ? v.toStringAsFixed(0) : v.toStringAsFixed(1)} ${units[i]}';
}

String formatSpeed(double bps) {
  if (bps <= 0) return '0 B/s';
  return '${formatBytes(bps.round())}/s';
}

String formatEta(int seconds) {
  if (seconds < 0) return '∞';
  if (seconds < 60) return '${seconds}s';
  final m = seconds ~/ 60;
  if (m < 60) return '${m}m ${seconds % 60}s';
  final h = m ~/ 60;
  if (h < 48) return '${h}h ${m % 60}m';
  return '${h ~/ 24}d ${h % 24}h';
}
