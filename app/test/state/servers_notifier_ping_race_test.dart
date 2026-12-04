import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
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
import 'package:gungnir_vpn/ui/screens/servers/servers.dart';

import '../components/test_harness.dart';

class _RacePingSimClient extends SimEngineClient {
  _RacePingSimClient() : super(scenario: SimScenario.happyPath) {
    _superSub = super.events.listen(_events.add);
  }

  final StreamController<pb.EngineEvent> _events =
      StreamController<pb.EngineEvent>.broadcast();
  late final StreamSubscription<pb.EngineEvent> _superSub;

  bool emitCancelledBeforeResponse = false;
  bool failPingWithRunningCore = false;

  @override
  Stream<pb.EngineEvent> get events => _events.stream;

  void pushEvent(pb.EngineEvent event) {
    _events.add(event);
  }

  @override
  Future<pb.PingServersResponse> pingServers(
    pb.PingServersRequest request,
  ) async {
    if (failPingWithRunningCore) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_LIFECYCLE_LOCKED,
        message: 'libxray: xray is already running',
      );
    }
    if (emitCancelledBeforeResponse) {
      const String opId = 'ping-early-cancel';
      _events.add(
        pb.EngineEvent(
          seq: Int64(99),
          pingProgress: pb.PingProgressEvent(
            operationId: opId,
            completed: 0,
            total: 3,
            finished: true,
            cancelled: true,
          ),
        ),
      );
      await Future<void>.delayed(const Duration(milliseconds: 10));
      return pb.PingServersResponse(operationId: opId, total: 3);
    }
    return super.pingServers(request);
  }

  @override
  Future<void> dispose() async {
    await _superSub.cancel();
    await _events.close();
    await super.dispose();
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('ServersNotifier PingProgress race and error handling', () {
    test(
      'connect-probe-* updates latency without locking ServersNotifier.isPinging',
      () async {
        final _RacePingSimClient client = _RacePingSimClient();
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        await container.read(serversProvider.notifier).load();
        final String targetId = container.read(serversProvider).servers.first.entryId;

        client.pushEvent(
          pb.EngineEvent(
            seq: Int64(1),
            pingProgress: pb.PingProgressEvent(
              operationId: 'connect-probe-42',
              entryId: targetId,
              latencyMs: 77,
              success: true,
              completed: 1,
              total: 3,
              finished: false,
            ),
          ),
        );
        await Future<void>.delayed(Duration.zero);

        final ServersState state = container.read(serversProvider);
        expect(state.isPinging, isFalse);
        expect(
          state.servers.firstWhere((pb.ServerSummary s) => s.entryId == targetId).latencyMs,
          77,
        );
      },
    );

    test(
      'early terminal PingProgressEvent before RPC response does not leave isPinging stuck',
      () async {
        final _RacePingSimClient client = _RacePingSimClient()
          ..emitCancelledBeforeResponse = true;
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(client),
          ],
        );
        addTearDown(() async {
          container.dispose();
          await client.dispose();
        });

        await container.read(serversProvider.notifier).load();
        await container.read(serversProvider.notifier).pingServers(allServers: true);

        final ServersState state = container.read(serversProvider);
        expect(state.isPinging, isFalse);
        expect(state.activePingOperationId, isNull);
      },
    );

    testWidgets(
      'ServersScreen surfaces pingServers RPC error cleanly and resets isPinging',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(600, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final _RacePingSimClient client = _RacePingSimClient()
          ..failPingWithRunningCore = true;
        addTearDown(client.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(client),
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
          ),
        );
        await tester.pumpAndSettle();

        await tester.tap(find.byKey(ServersScreen.pingButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(InlineNotice), findsOneWidget);
        expect(find.textContaining('libxray: xray is already running'), findsOneWidget);
        expect(find.byKey(ServersScreen.pingButtonKey), findsOneWidget);
        expect(find.byKey(ServersScreen.cancelPingButtonKey), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
