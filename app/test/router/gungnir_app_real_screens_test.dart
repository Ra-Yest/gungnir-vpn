import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/router/app_router.dart';
import 'package:gungnir_vpn/data/engine_client/ipc_framing.dart';
import 'package:gungnir_vpn/data/engine_client/pipe_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/win32_overlapped_pipe.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/main.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/check/check.dart';
import 'package:gungnir_vpn/ui/screens/home/home.dart';
import 'package:gungnir_vpn/ui/screens/onboarding/onboarding.dart';
import 'package:gungnir_vpn/ui/screens/rules/rules.dart';
import 'package:gungnir_vpn/ui/screens/servers/servers.dart';
import 'package:gungnir_vpn/ui/screens/settings/settings.dart';
import 'package:gungnir_vpn/ui/screens/zapret/zapret.dart';

class _RepoReasonsAssetBundle extends CachingAssetBundle {
  _RepoReasonsAssetBundle(this._reasonsJson);

  final String _reasonsJson;

  @override
  Future<ByteData> load(String key) async {
    final Uint8List bytes = Uint8List.fromList(utf8.encode(_reasonsJson));
    return ByteData.sublistView(bytes);
  }
}

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

class _DelayedFakePipeTransport implements IpcPipeTransport {
  _DelayedFakePipeTransport(this._snapshot);

  final pb.GetSnapshotResponse _snapshot;
  final StreamController<Uint8List> _incoming =
      StreamController<Uint8List>.broadcast();
  bool _closed = false;

  @override
  Stream<Uint8List> get incomingFrames => _incoming.stream;

  @override
  bool get isClosed => _closed;

  @override
  Future<void> sendFrame(Uint8List payload) async {
    if (_closed) {
      throw StateError('closed');
    }
    encodeIpcFrame(payload);
    final pb.EngineEnvelope env = pb.EngineEnvelope.fromBuffer(payload);
    final pb.EngineRequest req = env.request;

    late final pb.EngineResponse resp;
    switch (req.whichMethod()) {
      case pb.EngineRequest_Method.hello:
        resp = pb.EngineResponse(
          hello: pb.HelloResponse(
            protocolVersion: 1,
            compatible: true,
            engineVersion: '1.0.0-test',
            xrayVersion: '26.11.9',
            libxrayVersion: 'v26.11.9',
          ),
        );
        break;
      case pb.EngineRequest_Method.subscribeEvents:
        resp = pb.EngineResponse(
          subscribeEvents: pb.SubscribeEventsResponse(
            currentSeq: _snapshot.currentSeq,
            snapshotRequired: false,
          ),
        );
        break;
      case pb.EngineRequest_Method.getSnapshot:
        resp = pb.EngineResponse(getSnapshot: _snapshot.deepCopy());
        break;
      case pb.EngineRequest_Method.getTimeline:
        resp = pb.EngineResponse(
          getTimeline: pb.GetTimelineResponse(
            entries: _snapshot.recentTimeline,
          ),
        );
        break;
      default:
        resp = pb.EngineResponse(
          error: pb.RpcError(
            code: pb.ErrorCode.ERROR_CODE_UNKNOWN_METHOD,
            message: 'unhandled method in test transport',
          ),
        );
        break;
    }

    final pb.EngineEnvelope reply = pb.EngineEnvelope(
      requestId: env.requestId,
      response: resp,
    );
    scheduleMicrotask(() {
      if (!_closed && !_incoming.isClosed) {
        _incoming.add(Uint8List.fromList(reply.writeToBuffer()));
      }
    });
  }

  @override
  Future<void> close() async {
    _closed = true;
    if (!_incoming.isClosed) {
      await _incoming.close();
    }
  }
}

void main() {
  group('GungnirApp real production screen wiring', () {
    testWidgets(
      'const GungnirApp with SimEngineClient renders real screens across all tabs',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 5),
        );
        addTearDown(sim.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
            ],
            child: const GungnirApp(),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.byType(HomeScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        final Finder navRail = find.byKey(AppShell.wideRailKey);
        expect(navRail, findsOneWidget);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Серверы')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(ServersScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Правила')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(RulesScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Zapret')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(ZapretScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Проверка')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(CheckScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Настройки')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(SettingsScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        await tester.tap(
          find.descendant(of: navRail, matching: find.text('Главная')),
        );
        await tester.pumpAndSettle();
        expect(find.byType(HomeScreen), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'supports OnboardingScreen standalone route and cross-screen AppRoutes transitions',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final SimEngineClient sim = SimEngineClient(
          scenario: SimScenario.happyPath,
          stepDelay: const Duration(milliseconds: 5),
        );
        addTearDown(sim.dispose);

        final GoRouter router = createAppRouter(
          builders: const AppScreenBuilders.production(),
          initialLocation: AppRoutes.onboarding,
        );
        addTearDown(router.dispose);

        await tester.pumpWidget(
          ProviderScope(
            overrides: <Override>[
              engineClientProvider.overrideWithValue(sim),
            ],
            child: GungnirApp(router: router),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.byType(OnboardingScreen), findsOneWidget);
        expect(find.textContaining('скоро появится'), findsNothing);

        router.go(AppRoutes.home);
        await tester.pumpAndSettle();
        expect(find.byType(HomeScreen), findsOneWidget);

        await tester.tap(find.byKey(HomeScreen.settingsButtonKey));
        await tester.pumpAndSettle();
        expect(find.byType(SettingsScreen), findsOneWidget);

        router.go(AppRoutes.home);
        await tester.pumpAndSettle();
        await tester.ensureVisible(find.byKey(HomeScreen.rulesShortcutKey));
        await tester.tap(find.byKey(HomeScreen.rulesShortcutKey));
        await tester.pumpAndSettle();
        expect(find.byType(RulesScreen), findsOneWidget);

        router.go(AppRoutes.home);
        await tester.pumpAndSettle();
        await tester.ensureVisible(find.byKey(HomeScreen.checkShortcutKey));
        await tester.tap(find.byKey(HomeScreen.checkShortcutKey));
        await tester.pumpAndSettle();
        expect(find.byType(CheckScreen), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'bootstrapDesktopAndEngine populates all core providers when connectPipe finishes after runApp',
      (WidgetTester tester) async {
        tester.view.physicalSize = const Size(1280, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        final Completer<IpcPipeTransport> transportGate =
            Completer<IpcPipeTransport>();
        final pb.GetSnapshotResponse snap = pb.GetSnapshotResponse(
          currentSeq: Int64(7),
          status: pb.EngineStatus(
            state: pb.ConnectionState.CONNECTION_STATE_IDLE,
            mode: pb.ConnectionMode.CONNECTION_MODE_VPN,
            activeEntryId: 'srv-nl-1',
          ),
          subscription: pb.SubscriptionInfo(
            id: 'sub-main',
            title: 'Gungnir Pipe Profile',
            totalBytes: Int64(107374182400),
            downloadBytes: Int64(1073741824),
          ),
          servers: <pb.ServerSummary>[
            pb.ServerSummary(
              entryId: 'srv-nl-1',
              remarks: 'NL Amsterdam #1',
              countryCode: 'NL',
              latencyMs: 38,
              serverClass: pb.ServerClass.SERVER_CLASS_SINGLE,
            ),
          ],
          settings: pb.Settings(
            defaultMode: pb.ConnectionMode.CONNECTION_MODE_HYBRID,
            mtu: 1380,
          ),
          zapret: pb.ZapretStatus(
            installed: true,
            activeStrategyId: 'general_alt2',
          ),
        );

        final String reasonsJson =
            _resolveRepoFile('api/gen/dart/assets/reasons.ru.json')
                .readAsStringSync();
        final PipeEngineClient pipeClient = PipeEngineClient(
          transportFactory: (String _) => transportGate.future,
        );
        final ProviderContainer container = ProviderContainer(
          overrides: <Override>[
            engineClientProvider.overrideWithValue(pipeClient),
            reasonsRepositoryProvider.overrideWithValue(
              ReasonsRepository(
                assetBundle: _RepoReasonsAssetBundle(reasonsJson),
              ),
            ),
          ],
        );
        addTearDown(() async {
          await pipeClient.dispose();
          container.dispose();
        });

        final Future<void> bootstrapFuture = bootstrapDesktopAndEngine(
          pipeClient,
          container: container,
        );

        await tester.pumpWidget(
          UncontrolledProviderScope(
            container: container,
            child: const GungnirApp(),
          ),
        );
        // Pump initial frame while connectPipe() is still pending.
        await tester.pump();
        expect(find.byType(HomeScreen), findsOneWidget);

        // Complete PipeEngineClient.connectPipe() after widget mount.
        transportGate.complete(_DelayedFakePipeTransport(snap));
        await bootstrapFuture.timeout(const Duration(seconds: 5));
        await tester.pumpAndSettle();

        final ConnectionViewState connState = container.read(connectionProvider);
        final SubscriptionState subState = container.read(subscriptionProvider);
        final ServersState serversState = container.read(serversProvider);
        final SettingsState settingsState = container.read(settingsProvider);
        final ZapretState zapretState = container.read(zapretProvider);
        final AsyncValue<ReasonsRepository> reasonsState =
            container.read(reasonsCatalogProvider);

        expect(connState.errorMessage, isNull);
        expect(connState.isLoading, isFalse);
        expect(connState.helloInfo?.engineVersion, '1.0.0-test');
        expect(connState.status.activeEntryId, 'srv-nl-1');

        expect(subState.subscription?.title, 'Gungnir Pipe Profile');
        expect(subState.errorMessage, isNull);

        expect(serversState.servers.length, 1);
        expect(serversState.servers.first.remarks, 'NL Amsterdam #1');
        expect(serversState.errorMessage, isNull);

        expect(
          settingsState.settings.defaultMode,
          pb.ConnectionMode.CONNECTION_MODE_HYBRID,
        );
        expect(settingsState.settings.mtu, 1380);
        expect(settingsState.errorMessage, isNull);

        expect(zapretState.status.installed, isTrue);
        expect(zapretState.status.activeStrategyId, 'general_alt2');
        expect(zapretState.errorMessage, isNull);

        expect(
          reasonsState.hasValue,
          isTrue,
          reason: 'reasonsState=$reasonsState',
        );
        expect(find.text('Gungnir Pipe Profile'), findsOneWidget);
        expect(find.textContaining('NL Amsterdam #1'), findsWidgets);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
