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
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/subscription/subscription.dart';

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

class _NonThrowingSubFetchFailSimClient extends SimEngineClient {
  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    return pb.RefreshSubscriptionResponse(
      subscription: (await getSnapshot()).subscription,
      servers: const <pb.ServerSummary>[],
      reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
    );
  }
}

Future<void> _pumpSubscriptionSheet(
  WidgetTester tester, {
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: <Override>[
        engineClientProvider.overrideWithValue(sim),
        reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
        reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
      ],
      child: MediaQuery(
        data: const MediaQueryData(
          size: Size(480, 900),
          disableAnimations: true,
        ),
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: AppTheme.dark(),
          locale: const Locale('ru'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          home: Scaffold(
            backgroundColor: AppTokens.bg,
            body: Builder(
              builder: (BuildContext context) {
                return Center(
                  child: FilledButton(
                    onPressed: () {
                      SubscriptionSheet.show(context);
                    },
                    child: const Text('OPEN_SHEET'),
                  ),
                );
              },
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();

  final ProviderContainer container = ProviderScope.containerOf(
    tester.element(find.text('OPEN_SHEET')),
  );
  await container.read(connectionProvider.notifier).refreshSnapshot();

  await tester.tap(find.text('OPEN_SHEET'));
  await tester.pumpAndSettle();
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('SubscriptionSheet T-16 fixes', () {
    testWidgets(
      'does not render false < 1 дн. when expireUnix > 0 and serverNowUnix == 0',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        sim.setSubscriptionForTest(
          pb.SubscriptionInfo(
            id: 'sub-no-server-clock',
            title: 'No Server Clock Plan',
            uploadBytes: Int64(1073741824),
            downloadBytes: Int64(2147483648),
            totalBytes: Int64(10737418240),
            expireUnix: Int64(1798200000),
            serverNowUnix: Int64.ZERO,
            isExpired: false,
            daysRemaining: 0,
            hoursRemaining: 0,
          ),
        );

        await _pumpSubscriptionSheet(
          tester,
          sim: sim,
          reasonsRepo: reasonsRepo,
        );

        expect(find.textContaining('< 1 дн.'), findsNothing);
        expect(find.text('Подписка закончилась'), findsNothing);
      },
    );

    testWidgets(
      'renders dismissible InlineNotice on non-throwing RefreshSubscriptionResponse(SUB_FETCH_FAIL)',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _NonThrowingSubFetchFailSimClient sim =
            _NonThrowingSubFetchFailSimClient();
        addTearDown(sim.dispose);

        await _pumpSubscriptionSheet(
          tester,
          sim: sim,
          reasonsRepo: reasonsRepo,
        );

        await tester.tap(find.byKey(SubscriptionSheet.refreshButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.text('Используется сохранённая копия'), findsOneWidget);

        await tester.tap(find.byTooltip('Скрыть уведомление'));
        await tester.pumpAndSettle();
        expect(find.byType(InlineNotice), findsNothing);
      },
    );
  });
}
