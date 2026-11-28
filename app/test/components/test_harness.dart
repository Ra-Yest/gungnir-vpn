import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';

bool _fontsLoaded = false;

File _resolveFontFile(String filename) {
  final File local = File('test/fonts/$filename');
  if (local.existsSync()) {
    return local;
  }
  return File('app/test/fonts/$filename');
}

Future<void> _loadFontFamily(String family, List<String> filenames) async {
  final FontLoader loader = FontLoader(family);
  for (final String name in filenames) {
    final File file = _resolveFontFile(name);
    final Uint8List bytes = await file.readAsBytes();
    loader.addFont(Future<ByteData>.value(ByteData.sublistView(bytes)));
  }
  await loader.load();
}

/// Loads deterministic fonts from `app/test/fonts/` once per test process so
/// Cyrillic copy, tabular glyphs, and Material icons render identically across
/// golden runs.
Future<void> loadDeterministicTestFonts() async {
  if (_fontsLoaded) {
    return;
  }
  await _loadFontFamily(
    'Segoe UI Variable',
    <String>['segoeui.ttf', 'segoeuib.ttf'],
  );
  await _loadFontFamily(
    'Segoe UI',
    <String>['segoeui.ttf', 'segoeuib.ttf'],
  );
  await _loadFontFamily(
    'Roboto',
    <String>['segoeui.ttf', 'segoeuib.ttf'],
  );
  await _loadFontFamily(
    'MaterialIcons',
    <String>['materialicons-regular.otf'],
  );
  _fontsLoaded = true;
}

/// Wraps [child] in Dark v1.0 [AppTheme], Russian l10n, and configurable
/// [textScale] and [disableAnimations] settings.
Widget buildComponentTestApp({
  required Widget child,
  double textScale = 1.0,
  bool disableAnimations = false,
  Size viewportSize = const Size(420, 760),
}) {
  return MediaQuery(
    data: MediaQueryData(
      size: viewportSize,
      textScaler: TextScaler.linear(textScale),
      disableAnimations: disableAnimations,
    ),
    child: MaterialApp(
      debugShowCheckedModeBanner: false,
      theme: AppTheme.dark(),
      locale: const Locale('ru'),
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      home: Scaffold(
        backgroundColor: AppTokens.bg,
        body: child,
      ),
    ),
  );
}

/// Asserts that every matched widget meets the >= 48x48 hit target guideline.
void expectMinTouchTarget(WidgetTester tester, Finder finder) {
  final Size size = tester.getSize(finder);
  expect(
    size.width,
    greaterThanOrEqualTo(AppTokens.minTouchTarget),
    reason: 'Expected width >= ${AppTokens.minTouchTarget}, got ${size.width}',
  );
  expect(
    size.height,
    greaterThanOrEqualTo(AppTokens.minTouchTarget),
    reason:
        'Expected height >= ${AppTokens.minTouchTarget}, got ${size.height}',
  );
}
