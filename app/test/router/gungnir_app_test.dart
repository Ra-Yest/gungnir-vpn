import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';

import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/main.dart';

AppScreenBuilders _stubBuilders({String prefix = 'STUB'}) {
  return AppScreenBuilders(
    home: (_) => Center(child: Text('${prefix}_HOME')),
    servers: (_) => Center(child: Text('${prefix}_SERVERS')),
    rules: (_) => Center(child: Text('${prefix}_RULES')),
    zapret: (_) => Center(child: Text('${prefix}_ZAPRET')),
    diagnostics: (_) => Center(child: Text('${prefix}_DIAGNOSTICS')),
    settings: (_) => Center(child: Text('${prefix}_SETTINGS')),
    onboarding: (_) => Center(child: Text('${prefix}_ONBOARDING')),
  );
}

void main() {
  group('GungnirApp router lifecycle', () {
    testWidgets('preserves navigation state across parent rebuilds', (
      WidgetTester tester,
    ) async {
      tester.view.physicalSize = const Size(1024, 768);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final ValueNotifier<int> tick = ValueNotifier<int>(0);
      addTearDown(tick.dispose);

      await tester.pumpWidget(
        ValueListenableBuilder<int>(
          valueListenable: tick,
          builder: (BuildContext context, int value, Widget? child) {
            return GungnirApp(
              builders: _stubBuilders(),
            );
          },
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('STUB_HOME'), findsOneWidget);

      await tester.tap(find.text('Настройки'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_SETTINGS'), findsOneWidget);

      tick.value = 1;
      await tester.pumpAndSettle();

      expect(find.text('STUB_SETTINGS'), findsOneWidget);
      expect(find.text('STUB_HOME'), findsNothing);
    });

    testWidgets('switches cleanly between owned and external GoRouter', (
      WidgetTester tester,
    ) async {
      tester.view.physicalSize = const Size(1024, 768);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(GungnirApp(builders: _stubBuilders()));
      await tester.pumpAndSettle();
      expect(find.text('STUB_HOME'), findsOneWidget);

      final GoRouter externalRouter = createAppRouter(
        builders: _stubBuilders(prefix: 'EXT'),
        initialLocation: AppRoutes.rules,
      );
      addTearDown(externalRouter.dispose);

      await tester.pumpWidget(
        GungnirApp(
          builders: _stubBuilders(),
          router: externalRouter,
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('EXT_RULES'), findsOneWidget);

      await tester.pumpWidget(GungnirApp(builders: _stubBuilders(prefix: 'OWN2')));
      await tester.pumpAndSettle();
      expect(find.text('OWN2_HOME'), findsOneWidget);
    });

    testWidgets('disposes owned router cleanly on unmount', (
      WidgetTester tester,
    ) async {
      tester.view.physicalSize = const Size(1024, 768);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(GungnirApp(builders: _stubBuilders()));
      await tester.pumpAndSettle();
      expect(find.text('STUB_HOME'), findsOneWidget);

      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  });
}
