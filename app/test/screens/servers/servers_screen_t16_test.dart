import 'dart:io';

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
import 'package:gungnir_vpn/ui/screens/servers/servers.dart';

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
  final List<pb.ListServersRequest> listRequests = <pb.ListServersRequest>[];
  bool returnSubFetchFailOnRefresh = true;

  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    if (returnSubFetchFailOnRefresh) {
      return pb.RefreshSubscriptionResponse(
        subscription: (await getSnapshot()).subscription,
        servers: const <pb.ServerSummary>[],
        reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
      );
    }
    return super.refreshSubscription(request);
  }

  @override
  Future<pb.ListServersResponse> listServers(
    pb.ListServersRequest request,
  ) async {
    listRequests.add(request);
    return super.listServers(request);
  }
}

Widget _buildServersHarness({
  required SimEngineClient sim,
  required ReasonsRepository reasonsRepo,
}) {
  return ProviderScope(
    key: UniqueKey(),
    overrides: <Override>[
      engineClientProvider.overrideWithValue(sim),
      reasonsRepositoryProvider.overrideWithValue(reasonsRepo),
      reasonsCatalogProvider.overrideWith((Ref ref) async => reasonsRepo),
    ],
    child: MediaQuery(
      data: const MediaQueryData(
        size: Size(600, 900),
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
          body: ServersScreen(autoLoadOnInit: true),
        ),
      ),
    ),
  );
}

void main() {
  late ReasonsRepository reasonsRepo;

  setUpAll(() async {
    await loadDeterministicTestFonts();
    reasonsRepo = _loadSyncReasonsRepo();
  });

  group('ServersScreen T-16 fixes', () {
    testWidgets(
      'refresh fallback loads unfiltered servers while preserving client filters and displays dismissible SUB_FETCH_FAIL InlineNotice',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _NonThrowingSubFetchFailSimClient sim =
            _NonThrowingSubFetchFailSimClient();
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          _buildServersHarness(sim: sim, reasonsRepo: reasonsRepo),
        );
        await tester.pumpAndSettle();

        // Filter to favorites + search query 'Frankfurt' before refreshing.
        await tester.tap(find.byKey(ServersScreen.filterFavoritesKey));
        await tester.pumpAndSettle();
        await tester.enterText(
          find.byKey(ServersScreen.searchFieldKey),
          'Frankfurt',
        );
        await tester.pumpAndSettle();

        expect(find.textContaining('DE Frankfurt #1'), findsWidgets);
        expect(find.textContaining('FI Helsinki #2'), findsNothing);
        expect(find.textContaining('NL Amsterdam #3'), findsNothing);

        // Refresh returns non-throwing SUB_FETCH_FAIL with empty servers -> falls back to load().
        await tester.tap(find.byKey(ServersScreen.refreshButtonKey));
        await tester.pumpAndSettle();

        // Fallback ListServersRequest must be unfiltered!
        expect(sim.listRequests.last.favoritesOnly, isFalse);
        expect(sim.listRequests.last.query, isEmpty);

        // Client filters remain preserved while filtered view still shows only Frankfurt.
        expect(find.textContaining('DE Frankfurt #1'), findsWidgets);
        expect(find.textContaining('FI Helsinki #2'), findsNothing);

        // InlineNotice for SUB_FETCH_FAIL from reasons.ru.json is rendered.
        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.text('Не удалось обновить подписку'), findsOneWidget);
        expect(find.text('Используется сохранённая копия'), findsOneWidget);

        // Dismiss InlineNotice via close button -> subscriptionProvider.dismissInlineNotice().
        await tester.tap(find.byTooltip('Скрыть уведомление'));
        await tester.pumpAndSettle();
        expect(find.byType(InlineNotice), findsNothing);

        // Clearing filters restores all 3 servers without losing non-matching ones.
        await tester.enterText(find.byKey(ServersScreen.searchFieldKey), '');
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(ServersScreen.filterAllKey));
        await tester.pumpAndSettle();

        expect(find.textContaining('DE Frankfurt #1'), findsWidgets);
        expect(find.textContaining('FI Helsinki #2'), findsWidgets);
        expect(find.textContaining('NL Amsterdam #3'), findsWidgets);
      },
    );
  });
}
