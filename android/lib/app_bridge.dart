import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// Shared singleton bridge for the `app.fluxtorrent/intents` MethodChannel so
/// incoming Android intents and in-app updater progress callbacks never overwrite each other.
class AppBridge {
  static const channel = MethodChannel('app.fluxtorrent/intents');

  static final ValueNotifier<Map<String, dynamic>?> updateProgress = ValueNotifier(null);
  static final ValueNotifier<Map<String, dynamic>?> availableUpdate = ValueNotifier(null);

  static Future<void> Function(Map<dynamic, dynamic>)? onIncomingIntent;
  static bool _initialized = false;

  static void init() {
    if (_initialized) return;
    _initialized = true;
    channel.setMethodCallHandler((call) async {
      if (call.method == 'onIntent' && call.arguments is Map) {
        final handler = onIncomingIntent;
        if (handler != null) {
          await handler(Map<dynamic, dynamic>.from(call.arguments as Map));
        }
      } else if (call.method == 'onUpdateProgress' && call.arguments is Map) {
        updateProgress.value = Map<String, dynamic>.from(call.arguments as Map);
      }
    });
  }
}
