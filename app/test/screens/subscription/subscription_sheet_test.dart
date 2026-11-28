import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/subscription/subscription.dart';

import '../../components/test_harness.dart';

class _FailingRefreshSimClient extends SimEngineClient {
  @override
  Future<pb.RefreshSubscriptionResponse> refreshSubscription(
    pb.RefreshSubscriptionRequest request,
  ) async {
    throw const EngineRpcException(
      code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
      message: 'panel unreachable',
      reasonCode: pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL,
    );
  }
}

Future<void> _pumpSubscriptionSheet(
  WidgetTester tester, {
  required SimEngineClient sim,
  ValueChanged<String>? onOpenUrl,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: <Override>[
        engineClientProvider.overrideWithValue(sim),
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
                      SubscriptionSheet.show(context, onOpenUrl: onOpenUrl);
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
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('SubscriptionSheet', () {
    testWidgets(
      'renders circular usage and UsageBar with infinity for total=0 and hides Renew when >3 days',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        sim.setSubscriptionForTest(
          pb.SubscriptionInfo(
            id: 'sub-unlimited',
            title: 'Unlimited Plan',
            uploadBytes: Int64(5368709120),
            downloadBytes: Int64(21474836480),
            totalBytes: Int64.ZERO,
            expireUnix: Int64(1798200000),
            serverNowUnix: Int64(1795608000),
            expireButtonLink: 'https://panel.example.invalid/renew',
            profileWebPageUrl: 'https://panel.example.invalid/cabinet',
            supportUrl: 'https://panel.example.invalid/support',
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-9a8b****EF90',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidActive: true,
              hwidLimit: 5,
            ),
          ),
        );

        await _pumpSubscriptionSheet(tester, sim: sim);

        expect(find.byKey(SubscriptionSheet.circularUsageKey), findsOneWidget);
        expect(find.byType(UsageBar), findsOneWidget);
        expect(find.text('∞'), findsWidgets);
        expect(find.text('Продлить'), findsNothing);
      },
    );

    testWidgets(
      'never mislabels <24h remaining as expired and shows Renew button invoking expireButtonLink',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient();
        addTearDown(sim.dispose);

        // Matches sub_expiry_and_persistence.json case:
        // serverNowUnix = 1795608000, expireUnix = 1795647600 (11 hours left).
        sim.setSubscriptionForTest(
          pb.SubscriptionInfo(
            id: 'sub-24h',
            title: 'Expiring Soon',
            uploadBytes: Int64(1073741824),
            downloadBytes: Int64(4294967296),
            totalBytes: Int64(10737418240),
            expireUnix: Int64(1795647600),
            serverNowUnix: Int64(1795608000),
            isExpired: true, // Intentionally wrong raw flag; normalizer must fix via serverNowUnix!
            expireButtonLink: 'https://panel.example.invalid/renew',
          ),
        );

        final List<String> openedUrls = <String>[];
        await _pumpSubscriptionSheet(
          tester,
          sim: sim,
          onOpenUrl: openedUrls.add,
        );

        expect(find.text('Подписка закончилась'), findsNothing);
        expect(find.text('< 1 дн. (11 ч)'), findsWidgets);
        expect(find.text('Продлить'), findsOneWidget);

        await tester.tap(find.text('Продлить'));
        await tester.pumpAndSettle();
        expect(openedUrls, <String>['https://panel.example.invalid/renew']);
      },
    );

    testWidgets(
      'shows Renew button when expired and supports ConfirmSheet deletion and HWID copy',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        String? copiedClipboard;
        tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          SystemChannels.platform,
          (MethodCall call) async {
            if (call.method == 'Clipboard.setData') {
              copiedClipboard =
                  (call.arguments as Map<dynamic, dynamic>)['text'] as String?;
            }
            return null;
          },
        );
        addTearDown(() {
          tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
            SystemChannels.platform,
            null,
          );
        });

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.expired,
        );
        addTearDown(sim.dispose);

        await _pumpSubscriptionSheet(tester, sim: sim);

        expect(find.text('Подписка закончилась'), findsWidgets);
        expect(find.text('Продлить'), findsOneWidget);

        // Copy masked HWID
        await tester.ensureVisible(find.byKey(SubscriptionSheet.copyHwidButtonKey));
        await tester.tap(find.byKey(SubscriptionSheet.copyHwidButtonKey));
        await tester.pumpAndSettle();
        expect(copiedClipboard, 'WIN-9a8b****EF90');

        // Delete -> ConfirmSheet cancel keeps subscription
        await tester.ensureVisible(find.byKey(SubscriptionSheet.deleteButtonKey));
        await tester.tap(find.byKey(SubscriptionSheet.deleteButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(ConfirmSheet), findsOneWidget);

        await tester.tap(find.text('Отмена'));
        await tester.pumpAndSettle();
        expect(find.byType(SubscriptionSheet), findsOneWidget);

        // Delete -> ConfirmSheet confirm deletes subscription and closes sheet
        await tester.ensureVisible(find.byKey(SubscriptionSheet.deleteButtonKey));
        await tester.tap(find.byKey(SubscriptionSheet.deleteButtonKey));
        await tester.pumpAndSettle();

        await tester.tap(
          find.descendant(
            of: find.byType(ConfirmSheet),
            matching: find.text('Удалить'),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.byType(SubscriptionSheet), findsNothing);
      },
    );

    testWidgets(
      'surfaces refresh error cleanly without crashing (negative test)',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(480, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _FailingRefreshSimClient sim = _FailingRefreshSimClient();
        addTearDown(sim.dispose);

        await _pumpSubscriptionSheet(tester, sim: sim);

        await tester.ensureVisible(find.byKey(SubscriptionSheet.refreshButtonKey));
        await tester.tap(find.byKey(SubscriptionSheet.refreshButtonKey));
        await tester.pumpAndSettle();

        expect(find.textContaining('Ошибка:'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
