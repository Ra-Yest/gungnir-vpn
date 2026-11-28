import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/l10n/app_localizations_ru.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';

import '../../components/test_harness.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

ReasonsRepository _loadSyncReasonsRepo() {
  final File file = _resolveRepoFile('api/gen/dart/assets/reasons.ru.json');
  return ReasonsRepository()..loadFromJsonString(file.readAsStringSync());
}

Widget _buildHomeHarness({
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(sim),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: MediaQuery(
      data: const MediaQueryData(
        size: Size(420, 760),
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
          body: HomeScreen(),
        ),
      ),
    ),
  );
}

void main() {
  late ReasonsRepository reasonsRepo;
  final AppLocalizations l10n = AppLocalizationsRu();
  const AppPalette palette = AppPalette.dark;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('C-REASONS-ART HomeScreen & HomeStatusPresentation regressions', () {
    test('empty action (NET_DOWN, NODE_TIMEOUT, UNSPECIFIED) suppresses Attention CTA', () {
      for (final pb.ReasonCode code in <pb.ReasonCode>[
        pb.ReasonCode.REASON_CODE_NET_DOWN,
        pb.ReasonCode.REASON_CODE_NODE_TIMEOUT,
        pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      ]) {
        final HomeStatusPresentation pres = resolveHomeStatusPresentation(
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
            reasonCode: code,
          ),
          l10n: l10n,
          palette: palette,
          reasonEntry: reasonsRepo.resolve(code),
        );
        expect(pres.primaryButtonLabel, isNull, reason: 'Expected null CTA for $code');
        expect(pres.primaryButtonAction, HomePrimaryActionKind.none);
        expect(pres.primaryButtonEnabled, isFalse);
        expect(pres.showReasonCard, isTrue);
      }
    });

    testWidgets(
      'ReasonCard hides action FilledButton for NET_DOWN, NODE_TIMEOUT, and UNSPECIFIED',
      (WidgetTester tester) async {
        const Size size = Size(420, 760);
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          _buildHomeHarness(sim: sim, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );

        for (final pb.ReasonCode code in <pb.ReasonCode>[
          pb.ReasonCode.REASON_CODE_NET_DOWN,
          pb.ReasonCode.REASON_CODE_NODE_TIMEOUT,
          pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        ]) {
          container.read(connectionProvider.notifier).applySnapshot(
                pb.GetSnapshotResponse(
                  currentSeq: Int64(100),
                  status: pb.EngineStatus(
                    state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
                    reasonCode: code,
                  ),
                ),
              );
          await tester.pumpAndSettle();

          expect(find.byType(ReasonCard), findsOneWidget);
          expect(
            find.descendant(
              of: find.byType(ReasonCard),
              matching: find.byType(FilledButton),
            ),
            findsNothing,
            reason: 'ReasonCard must hide action button when action == "" ($code)',
          );
          expect(
            find.descendant(
              of: find.byType(ReasonCard),
              matching: find.text('Повторить'),
            ),
            findsNothing,
          );
          // Details button remains visible.
          expect(
            find.descendant(
              of: find.byType(ReasonCard),
              matching: find.byType(OutlinedButton),
            ),
            findsOneWidget,
          );
        }
      },
    );

    testWidgets(
      'InlineNotice reason severity is not suppressed by Attention/Fault state',
      (WidgetTester tester) async {
        const Size size = Size(420, 760);
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          _buildHomeHarness(sim: sim, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(HomeScreen)),
        );

        container.read(connectionProvider.notifier).applySnapshot(
              pb.GetSnapshotResponse(
                currentSeq: Int64(101),
                status: pb.EngineStatus(
                  state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
                  reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
                ),
              ),
            );
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.byType(ReasonCard), findsNothing);
      },
    );
  });
}
