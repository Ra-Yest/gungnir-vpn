import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/check/check_screen.dart';

void main() {
  testWidgets(
    'CheckScreen displays daemon log and diagnostics export directory paths before export',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(960, 1400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final SimEngineClient sim = SimEngineClient();
      addTearDown(sim.dispose);

      await tester.pumpWidget(
        ProviderScope(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(sim),
          ],
          child: MaterialApp(
            theme: AppTheme.dark(),
            locale: const Locale('ru'),
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            home: const Scaffold(
              body: CheckScreen(autoLoadOnInit: false),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      final Finder pathsFinder = find.byKey(CheckScreen.exportPathsInfoKey);
      await tester.ensureVisible(pathsFinder);
      await tester.pumpAndSettle();
      expect(pathsFinder, findsOneWidget);
      expect(find.textContaining('gungnir-daemon.log'), findsAtLeastNWidgets(1));
      expect(find.textContaining('diagnostics'), findsAtLeastNWidgets(1));
    },
  );
}
