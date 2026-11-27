import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';

import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';

Widget _buildRouterHarness({
  required Size viewportSize,
  AppScreenBuilders? builders,
  String initialLocation = AppRoutes.home,
  double textScale = 1.0,
}) {
  final AppScreenBuilders effectiveBuilders = builders ??
      AppScreenBuilders(
        home: (_) => const Center(child: Text('STUB_HOME')),
        servers: (_) => const Center(child: Text('STUB_SERVERS')),
        rules: (_) => const Center(child: Text('STUB_RULES')),
        zapret: (_) => const Center(child: Text('STUB_ZAPRET')),
        diagnostics: (_) => const Center(child: Text('STUB_DIAGNOSTICS')),
        settings: (_) => const Center(child: Text('STUB_SETTINGS')),
        onboarding: (_) => const Center(child: Text('STUB_ONBOARDING')),
      );

  final GoRouter router = createAppRouter(
    builders: effectiveBuilders,
    initialLocation: initialLocation,
  );

  return MediaQuery(
    data: MediaQueryData(
      size: viewportSize,
      textScaler: TextScaler.linear(textScale),
    ),
    child: MaterialApp.router(
      theme: AppTheme.dark(),
      locale: const Locale('ru'),
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      routerConfig: router,
    ),
  );
}

void main() {
  group('Responsive AppShell & GoRouter with injectable stub builders', () {
    testWidgets('uses left NavigationRail when width >= 900px and switches branches', (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1024, 768);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _buildRouterHarness(viewportSize: const Size(1024, 768)),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(AppShell.wideRailKey), findsOneWidget);
      expect(find.byKey(AppShell.compactTopNavKey), findsNothing);
      expect(find.text('STUB_HOME'), findsOneWidget);

      await tester.tap(find.text('Серверы'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_SERVERS'), findsOneWidget);

      await tester.tap(find.text('Правила'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_RULES'), findsOneWidget);

      await tester.tap(find.text('Zapret'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_ZAPRET'), findsOneWidget);

      await tester.tap(find.text('Проверка'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_DIAGNOSTICS'), findsOneWidget);

      await tester.tap(find.text('Настройки'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_SETTINGS'), findsOneWidget);
    });

    testWidgets('uses top navigation bar when width < 900px without overflow at 380px and 1.3x scale', (WidgetTester tester) async {
      tester.view.physicalSize = const Size(380, 640);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _buildRouterHarness(
          viewportSize: const Size(380, 640),
          textScale: 1.3,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(AppShell.compactTopNavKey), findsOneWidget);
      expect(find.byKey(AppShell.wideRailKey), findsNothing);
      expect(find.text('STUB_HOME'), findsOneWidget);
      expect(tester.takeException(), isNull);

      await tester.tap(find.text('Настройки'));
      await tester.pumpAndSettle();
      expect(find.text('STUB_SETTINGS'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('switches dynamically between top nav (<900px) and left rail (>=900px)', (WidgetTester tester) async {
      tester.view.physicalSize = const Size(899, 760);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _buildRouterHarness(viewportSize: const Size(899, 760)),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(AppShell.compactTopNavKey), findsOneWidget);
      expect(find.byKey(AppShell.wideRailKey), findsNothing);

      tester.view.physicalSize = const Size(900, 760);
      await tester.pumpWidget(
        _buildRouterHarness(viewportSize: const Size(900, 760)),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(AppShell.wideRailKey), findsOneWidget);
      expect(find.byKey(AppShell.compactTopNavKey), findsNothing);
    });

    testWidgets('renders optional split Servers column on Home when width >= 900px', (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1100, 760);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _buildRouterHarness(
          viewportSize: const Size(1100, 760),
          builders: AppScreenBuilders(
            home: (_) => const Center(child: Text('SPLIT_HOME')),
            servers: (_) => const Center(child: Text('SPLIT_SERVERS')),
            splitHomeWithServers: true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('SPLIT_HOME'), findsOneWidget);
      expect(find.text('SPLIT_SERVERS'), findsOneWidget);
    });

    testWidgets('supports onboarding standalone route and localized fallback for omitted builders', (WidgetTester tester) async {
      tester.view.physicalSize = const Size(420, 760);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _buildRouterHarness(
          viewportSize: const Size(420, 760),
          initialLocation: AppRoutes.onboarding,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('STUB_ONBOARDING'), findsOneWidget);
      expect(find.byKey(AppShell.wideRailKey), findsNothing);
      expect(find.byKey(AppShell.compactTopNavKey), findsNothing);

      await tester.pumpWidget(
        _buildRouterHarness(
          viewportSize: const Size(420, 760),
          builders: const AppScreenBuilders(),
          initialLocation: AppRoutes.home,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Раздел «Главная» скоро появится'), findsOneWidget);
    });
  });
}
