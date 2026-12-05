import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/windows_service_restarter.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/check/check.dart';

import '../../components/test_harness.dart';

Future<void> _pumpCheckScreen(
  WidgetTester tester, {
  required SimEngineClient client,
}) async {
  tester.view.physicalSize = const Size(960, 1200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
  );
  addTearDown(client.dispose);
  addTearDown(container.dispose);

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: buildComponentTestApp(
        viewportSize: const Size(960, 1200),
        child: const Scaffold(
          body: CheckScreen(autoLoadOnInit: false),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
    'Restart service button requires ConfirmSheet confirmation and shows success InlineNotice',
    (WidgetTester tester) async {
      final SimEngineClient client = SimEngineClient()
        ..restartDelay = const Duration(milliseconds: 50);
      await _pumpCheckScreen(tester, client: client);

      final Finder restartBtn = find.byKey(CheckScreen.restartServiceButtonKey);
      await tester.ensureVisible(restartBtn);
      await tester.tap(restartBtn);
      await tester.pumpAndSettle();

      // ConfirmSheet warns about brief VPN interruption.
      expect(find.text('Перезапустить службу?'), findsOneWidget);
      expect(
        find.text('Активное VPN-соединение кратковременно прервётся.'),
        findsOneWidget,
      );

      // Cancel does not trigger restartDaemon.
      await tester.tap(find.text('Отмена'));
      await tester.pumpAndSettle();
      expect(client.restartCount, 0);

      // Confirm triggers restartDaemon with loading state and InlineNotice.
      await tester.tap(restartBtn);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Перезапустить службу'));
      await tester.pump();

      expect(find.text('Перезапускаем службу…'), findsOneWidget);
      await tester.pumpAndSettle();

      expect(client.restartCount, 1);
      expect(find.byKey(CheckScreen.restartServiceResultKey), findsOneWidget);
      expect(find.text('Служба перезапущена'), findsOneWidget);
    },
  );

  testWidgets(
    'Restart service failure (notInstalled) shows localized error InlineNotice',
    (WidgetTester tester) async {
      final SimEngineClient client = SimEngineClient()
        ..restartError = const ServiceRestartException(
          kind: ServiceRestartFailureKind.notInstalled,
          message: 'not installed',
        );
      await _pumpCheckScreen(tester, client: client);

      final Finder restartBtn = find.byKey(CheckScreen.restartServiceButtonKey);
      await tester.ensureVisible(restartBtn);
      await tester.tap(restartBtn);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Перезапустить службу'));
      await tester.pumpAndSettle();

      expect(client.restartCount, 1);
      expect(find.byKey(CheckScreen.restartServiceResultKey), findsOneWidget);
      expect(find.text('Не удалось перезапустить службу'), findsOneWidget);
      expect(find.textContaining('--console'), findsOneWidget);
    },
  );
}
