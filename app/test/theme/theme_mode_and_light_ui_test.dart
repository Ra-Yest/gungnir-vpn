import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import 'package:gungnir_vpn/core/desktop/window_bounds_store.dart';
import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/main.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/flyout/flyout.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';
import 'package:gungnir_vpn/ui/screens/settings/settings.dart';

void main() {
  group('FileThemeModeStore & ThemeModeNotifier', () {
    test('persists and restores dark, light, and system modes via JSON file', () async {
      final Directory tempDir =
          await Directory.systemTemp.createTemp('gungnir_theme_test_');
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final File storeFile = File('${tempDir.path}/theme_mode.json');
      final FileThemeModeStore store = FileThemeModeStore(file: storeFile);

      expect(await store.load(), isNull);

      for (final ThemeMode mode in <ThemeMode>[
        ThemeMode.light,
        ThemeMode.system,
        ThemeMode.dark,
      ]) {
        await store.save(mode);
        expect(await storeFile.exists(), isTrue);
        expect(await store.load(), mode);
      }
    });

    test('handles malformed or unknown JSON gracefully', () async {
      final Directory tempDir =
          await Directory.systemTemp.createTemp('gungnir_theme_bad_');
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final File storeFile = File('${tempDir.path}/theme_mode.json');
      final FileThemeModeStore store = FileThemeModeStore(file: storeFile);

      await storeFile.writeAsString('not valid json');
      expect(await store.load(), isNull);

      await storeFile.writeAsString('{"themeMode": "sepia"}');
      expect(await store.load(), isNull);
    });

    test('ThemeModeNotifier defaults to dark and restores persisted choice across containers', () async {
      final Directory tempDir =
          await Directory.systemTemp.createTemp('gungnir_theme_notifier_');
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final File storeFile = File('${tempDir.path}/theme_mode.json');

      final ProviderContainer container1 = ProviderContainer(
        overrides: <Override>[
          themeModeStoreProvider.overrideWithValue(
            FileThemeModeStore(file: storeFile),
          ),
        ],
      );
      addTearDown(container1.dispose);

      expect(container1.read(themeModeProvider), ThemeMode.dark);
      await container1.read(themeModeProvider.notifier).setThemeMode(ThemeMode.light);
      expect(container1.read(themeModeProvider), ThemeMode.light);

      final ProviderContainer container2 = ProviderContainer(
        overrides: <Override>[
          themeModeStoreProvider.overrideWithValue(
            FileThemeModeStore(file: storeFile),
          ),
        ],
      );
      addTearDown(container2.dispose);

      expect(container2.read(themeModeProvider), ThemeMode.dark);
      final ThemeMode loaded =
          await container2.read(themeModeProvider.notifier).load();
      expect(loaded, ThemeMode.light);
      expect(container2.read(themeModeProvider), ThemeMode.light);
    });
  });

  group('Theme switching in SettingsScreen & GungnirApp', () {
    testWidgets('switches Dark -> Light -> System -> Dark and persists selection', (WidgetTester tester) async {
      final InMemoryThemeModeStore store = InMemoryThemeModeStore();
      final SimEngineClient client = SimEngineClient();
      addTearDown(client.dispose);

      await tester.binding.setSurfaceSize(const Size(960, 820));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        ProviderScope(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
            themeModeStoreProvider.overrideWithValue(store),
          ],
          child: Consumer(
            builder: (BuildContext context, WidgetRef ref, Widget? _) {
              final ThemeMode mode = ref.watch(themeModeProvider);
              return MaterialApp(
                locale: const Locale('ru'),
                supportedLocales: AppLocalizations.supportedLocales,
                localizationsDelegates: AppLocalizations.localizationsDelegates,
                theme: AppTheme.light(),
                darkTheme: AppTheme.dark(),
                themeMode: mode,
                home: const Scaffold(
                  body: SettingsScreen(autoLoadOnInit: false),
                ),
              );
            },
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Default is Dark.
      BuildContext ctx = tester.element(find.byType(SettingsScreen));
      expect(AppPalette.of(ctx).brightness, Brightness.dark);
      expect(AppPalette.of(ctx).bg, AppTokens.bg);

      // Switch to Light.
      await tester.tap(find.byKey(SettingsScreen.themeLightChipKey));
      await tester.pumpAndSettle();

      ctx = tester.element(find.byType(SettingsScreen));
      expect(AppPalette.of(ctx).brightness, Brightness.light);
      expect(AppPalette.of(ctx).bg, AppTokens.lightBg);
      expect(store.current, ThemeMode.light);

      // Switch to System with light platform brightness.
      tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
      addTearDown(() => tester.platformDispatcher.clearPlatformBrightnessTestValue());
      await tester.tap(find.byKey(SettingsScreen.themeSystemChipKey));
      await tester.pumpAndSettle();

      ctx = tester.element(find.byType(SettingsScreen));
      expect(AppPalette.of(ctx).brightness, Brightness.light);
      expect(store.current, ThemeMode.system);

      // System flips to dark platform brightness -> UI follows automatically.
      tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
      await tester.pumpAndSettle();

      ctx = tester.element(find.byType(SettingsScreen));
      expect(AppPalette.of(ctx).brightness, Brightness.dark);

      // Switch explicitly back to Dark.
      await tester.tap(find.byKey(SettingsScreen.themeDarkChipKey));
      await tester.pumpAndSettle();

      ctx = tester.element(find.byType(SettingsScreen));
      expect(AppPalette.of(ctx).brightness, Brightness.dark);
      expect(store.current, ThemeMode.dark);
    });

    testWidgets('GungnirApp renders main HomeScreen and TrayFlyoutView in Light theme without errors', (WidgetTester tester) async {
      final SimEngineClient client = SimEngineClient();
      addTearDown(client.dispose);

      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[
          engineClientProvider.overrideWithValue(client),
          themeModeStoreProvider.overrideWithValue(
            InMemoryThemeModeStore(ThemeMode.light),
          ),
        ],
      );
      addTearDown(container.dispose);

      await container.read(themeModeProvider.notifier).load();
      expect(container.read(themeModeProvider), ThemeMode.light);

      await tester.binding.setSurfaceSize(const Size(420, 760));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: GungnirApp(
            builders: AppScreenBuilders(
              home: (BuildContext _) => const HomeScreen(),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Main window HomeScreen renders in Light theme.
      expect(find.byType(HomeScreen), findsOneWidget);
      expect(find.byType(ConnectOrb), findsOneWidget);
      final BuildContext homeCtx = tester.element(find.byType(HomeScreen));
      expect(AppPalette.of(homeCtx).brightness, Brightness.light);
      expect(AppPalette.of(homeCtx).bg, AppTokens.lightBg);
      expect(AppPalette.of(homeCtx).surface, AppTokens.lightSurface);

      // Switch to TrayFlyoutView and verify Light theme applies there too.
      await tester.binding.setSurfaceSize(AppTokens.flyoutWindowSize);
      container.read(windowModeProvider.notifier).setMode(WindowMode.flyout);
      await tester.pumpAndSettle();

      expect(find.byType(TrayFlyoutView), findsOneWidget);
      final BuildContext flyoutCtx =
          tester.element(find.byType(TrayFlyoutView));
      expect(AppPalette.of(flyoutCtx).brightness, Brightness.light);
      expect(AppPalette.of(flyoutCtx).bg, AppTokens.lightBg);
      expect(AppPalette.of(flyoutCtx).surface, AppTokens.lightSurface);
      expect(tester.takeException(), isNull);
    });

    testWidgets('key components render cleanly in Light theme', (WidgetTester tester) async {
      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('ru'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          theme: AppTheme.light(),
          darkTheme: AppTheme.dark(),
          themeMode: ThemeMode.light,
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(AppTokens.space16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  const Center(
                    child: ConnectOrb(
                      state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
                      size: 160,
                    ),
                  ),
                  const SizedBox(height: AppTokens.space12),
                  const SpeedTilePair(
                    vpnDownBytesPerSec: 2 * 1024 * 1024,
                    vpnUpBytesPerSec: 512 * 1024,
                    directDownBytesPerSec: 128 * 1024,
                    directUpBytesPerSec: 64 * 1024,
                    vpnSamples: <int>[100000, 400000, 900000, 2000000],
                    directSamples: <int>[32000, 64000, 128000],
                  ),
                  const SizedBox(height: AppTokens.space12),
                  const Row(
                    children: <Widget>[
                      CountryFlag(countryCode: 'DE'),
                      SizedBox(width: AppTokens.space8),
                      CountryFlag(countryCode: 'ZZ'),
                      SizedBox(width: AppTokens.space8),
                      CountryFlag(),
                    ],
                  ),
                  const SizedBox(height: AppTokens.space12),
                  ReasonCard(
                    title: 'Достигнут лимит устройств',
                    hint: 'Освободите слот в панели управления.',
                    actionLabel: 'Обновить',
                    onAction: () {},
                    onDetails: () {},
                    deviceModel: 'Desktop PC',
                    deviceOs: 'Windows 11',
                    maskedHwid: 'a1b2…9f0e',
                  ),
                ],
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      final BuildContext orbCtx = tester.element(find.byType(ConnectOrb));
      expect(AppPalette.of(orbCtx).brightness, Brightness.light);
      expect(find.byType(SpeedSparkline), findsNWidgets(2));
      expect(find.byType(CountryFlag), findsNWidgets(3));
      expect(find.byType(ReasonCard), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}
