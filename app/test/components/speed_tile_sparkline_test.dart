import 'dart:async';
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

import 'test_harness.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _StreamingSimClient extends SimEngineClient {
  _StreamingSimClient() : super(scenario: SimScenario.happyPath) {
    _superSub = super.events.listen(_controller.add);
  }

  final StreamController<pb.EngineEvent> _controller =
      StreamController<pb.EngineEvent>.broadcast();
  late final StreamSubscription<pb.EngineEvent> _superSub;

  @override
  Stream<pb.EngineEvent> get events => _controller.stream;

  void emitSpeed(pb.SpeedEvent speed) {
    _controller.add(pb.EngineEvent(speed: speed));
  }

  @override
  Future<void> dispose() async {
    await _superSub.cancel();
    await _controller.close();
    await super.dispose();
  }
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
    reasonsRepo = ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
  });

  group('SpeedTile & SpeedSparkline widget tests', () {
    testWidgets(
      'renders empty, single-point, and all-zero buffers inside RepaintBoundary + CustomPaint',
      (WidgetTester tester) async {
        for (final List<int> samples in <List<int>>[
          const <int>[],
          const <int>[1250000],
          const <int>[0, 0, 0, 0],
        ]) {
          await tester.pumpWidget(
            buildComponentTestApp(
              child: Padding(
                padding: const EdgeInsets.all(AppTokens.space16),
                child: SpeedTile(
                  label: 'VPN',
                  downBytesPerSec: 0,
                  upBytesPerSec: 0,
                  samples: samples,
                ),
              ),
            ),
          );

          final Finder sparklineFinder = find.byType(SpeedSparkline);
          expect(sparklineFinder, findsOneWidget);
          expect(
            find.descendant(
              of: sparklineFinder,
              matching: find.byType(RepaintBoundary),
            ),
            findsOneWidget,
          );
          expect(
            find.descendant(
              of: sparklineFinder,
              matching: find.byType(CustomPaint),
            ),
            findsOneWidget,
          );
          expect(tester.takeException(), isNull);
        }
      },
    );

    testWidgets(
      'renders active peaks/growth with AppTokens colors and settles cleanly',
      (WidgetTester tester) async {
        final List<int> vpn60 = List<int>.generate(
          60,
          (int i) => (i % 10 == 0 ? 18000000 : 2500000 + i * 120000),
        );
        final List<int> direct60 = List<int>.generate(
          60,
          (int i) => 40000 + (i * 5000),
        );

        await tester.pumpWidget(
          buildComponentTestApp(
            child: Padding(
              padding: const EdgeInsets.all(AppTokens.space16),
              child: SpeedTilePair(
                vpnDownBytesPerSec: 15200000,
                vpnUpBytesPerSec: 2800000,
                directDownBytesPerSec: 335000,
                directUpBytesPerSec: 42000,
                vpnActive: true,
                vpnSamples: vpn60,
                directSamples: direct60,
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();

        final List<SpeedSparkline> sparklines = tester
            .widgetList<SpeedSparkline>(find.byType(SpeedSparkline))
            .toList(growable: false);
        expect(sparklines.length, 2);
        expect(sparklines[0].color, AppTokens.accent);
        expect(sparklines[0].samples, vpn60);
        expect(sparklines[1].color, AppTokens.info);
        expect(sparklines[1].samples, direct60);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'suppresses low-byte noise via minScaleBytesPerSec floor and paints peak near top',
      (WidgetTester tester) async {
        Future<bool> hasOpaquePixelsInTopHalf(List<int> samples) async {
          final GlobalKey boundaryKey = GlobalKey();
          await tester.pumpWidget(
            MaterialApp(
              home: Scaffold(
                backgroundColor: Colors.transparent,
                body: Center(
                  child: RepaintBoundary(
                    key: boundaryKey,
                    child: SizedBox(
                      width: 120,
                      height: AppTokens.space24,
                      child: SpeedSparkline(
                        samples: samples,
                        color: AppTokens.accent,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          );
          await tester.pumpAndSettle();

          bool found = false;
          await tester.runAsync(() async {
            final RenderRepaintBoundary boundary = boundaryKey.currentContext!
                .findRenderObject()! as RenderRepaintBoundary;
            final ui.Image image = await boundary.toImage(pixelRatio: 1.0);
            final ByteData? rgba = await image.toByteData(
              format: ui.ImageByteFormat.rawRgba,
            );
            image.dispose();
            final Uint8List bytes = rgba!.buffer.asUint8List();
            // Inspect top half (y in [0, 10]) across all columns.
            for (int y = 0; y < 10 && !found; y++) {
              for (int x = 0; x < 120; x++) {
                final int alpha = bytes[(y * 120 + x) * 4 + 3];
                if (alpha > 0) {
                  found = true;
                  break;
                }
              }
            }
          });
          return found;
        }

        // Tiny background noise (< 1 KiB/s) stays below mid-height thanks to 64 KiB/s floor.
        expect(
          await hasOpaquePixelsInTopHalf(const <int>[128, 512, 256]),
          isFalse,
        );

        // Real traffic spike scales to top of chart.
        expect(
          await hasOpaquePixelsInTopHalf(const <int>[100000, 2000000, 400000]),
          isTrue,
        );
      },
    );

    testWidgets(
      'honors MediaQuery.disableAnimations (reduceMotion) without scheduling animation frames',
      (WidgetTester tester) async {
        await tester.pumpWidget(
          buildComponentTestApp(
            disableAnimations: true,
            child: const SpeedTile(
              label: 'VPN',
              downBytesPerSec: 1024000,
              upBytesPerSec: 256000,
              samples: <int>[100000, 300000, 500000],
            ),
          ),
        );

        await tester.pumpWidget(
          buildComponentTestApp(
            disableAnimations: true,
            child: const SpeedTile(
              label: 'VPN',
              downBytesPerSec: 4096000,
              upBytesPerSec: 512000,
              samples: <int>[300000, 500000, 4096000],
            ),
          ),
        );

        expect(tester.binding.hasScheduledFrame, isFalse);
        expect(tester.takeException(), isNull);
      },
    );

    for (final Size viewport in const <Size>[
      Size(420, 760),
      Size(380, 640),
    ]) {
      testWidgets(
        'SpeedTilePair and HomeScreen render without overflow at ${viewport.width.toInt()}x${viewport.height.toInt()} and 1.3x text scale',
        (WidgetTester tester) async {
          tester.view.physicalSize = viewport;
          tester.view.devicePixelRatio = 1.0;
          addTearDown(tester.view.reset);

          final _StreamingSimClient sim = _StreamingSimClient();
          addTearDown(sim.dispose);

          await tester.pumpWidget(
            ProviderScope(
              overrides: <Override>[
                engineClientProvider.overrideWithValue(sim),
                reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
                reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
              ],
              child: MediaQuery(
                data: MediaQueryData(
                  size: viewport,
                  textScaler: const TextScaler.linear(1.3),
                  disableAnimations: true,
                ),
                child: MaterialApp(
                  debugShowCheckedModeBanner: false,
                  theme: AppTheme.dark(),
                  locale: const Locale('ru'),
                  supportedLocales: AppLocalizations.supportedLocales,
                  localizationsDelegates: AppLocalizations.localizationsDelegates,
                  home: const Scaffold(
                    backgroundColor: AppTokens.bg,
                    body: HomeScreen(autoLoadOnInit: false),
                  ),
                ),
              ),
            ),
          );
          await tester.pumpAndSettle();

          final ProviderContainer container = ProviderScope.containerOf(
            tester.element(find.byType(HomeScreen)),
          );
          await container.read(connectionProvider.notifier).connect();
          await tester.pumpAndSettle();

          for (int i = 0; i < 60; i++) {
            sim.emitSpeed(
              pb.SpeedEvent(
                vpnDownBps: Int64(12500000 + i * 100000),
                vpnUpBps: Int64(3200000 + i * 20000),
                directDownBps: Int64(850000 + i * 5000),
                directUpBps: Int64(120000),
              ),
            );
          }
          await tester.pumpAndSettle();

          expect(find.byType(SpeedTilePair), findsOneWidget);
          expect(find.byType(SpeedSparkline), findsNWidgets(2));
          expect(tester.takeException(), isNull);
        },
      );
    }
  });
}
