import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/components.dart';
import 'package:gungnir_vpn/ui/screens/zapret/zapret.dart';

import '../../components/test_harness.dart';

class _ZapretTestSimClient extends SimEngineClient {
  _ZapretTestSimClient({
    super.stepDelay,
    bool initiallyInstalled = true,
    bool rollbackAvailable = true,
    String previousVersion = 'v1.10.3',
  })  : _initiallyInstalled = initiallyInstalled,
        _rollbackAvailable = rollbackAvailable,
        _previousVersion = previousVersion;

  final bool _initiallyInstalled;
  final bool _rollbackAvailable;
  final String _previousVersion;
  bool _initializedStatus = false;

  int installCalls = 0;
  int rollbackCalls = 0;
  int autoProbeCalls = 0;
  int clearDiscordCacheCalls = 0;
  final List<String> cancelledOperations = <String>[];
  final List<pb.SetZapretConfigRequest> configRequests =
      <pb.SetZapretConfigRequest>[];
  final List<List<String>> writtenUserLists = <List<String>>[];

  Future<pb.ZapretStatus> _ensureCustomStatus(pb.ZapretStatus base) async {
    if (!_initializedStatus) {
      _initializedStatus = true;
      if (!_initiallyInstalled) {
        base.installed = false;
        base.version = '';
        base.running = false;
      }
      base.rollbackAvailable = _rollbackAvailable;
      base.previousVersion = _previousVersion;
    }
    return base;
  }

  @override
  Future<pb.GetZapretStatusResponse> getZapretStatus() async {
    final pb.GetZapretStatusResponse resp = await super.getZapretStatus();
    await _ensureCustomStatus(resp.status);
    return resp;
  }

  @override
  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  }) async {
    installCalls++;
    return super.installOrUpdateZapret(force: force);
  }

  @override
  Future<pb.SetZapretConfigResponse> setZapretConfig(
    pb.SetZapretConfigRequest request,
  ) async {
    configRequests.add(request.deepCopy());
    return super.setZapretConfig(request);
  }

  @override
  Future<pb.RollbackZapretResponse> rollbackZapret() async {
    rollbackCalls++;
    final pb.GetZapretStatusResponse statusResp = await super.getZapretStatus();
    statusResp.status.rollbackAvailable = _rollbackAvailable;
    statusResp.status.previousVersion = _previousVersion;
    return pb.RollbackZapretResponse(
      status: pb.ZapretStatus(
        installed: true,
        version: _previousVersion,
        previousVersion: 'v1.10.4',
        rollbackAvailable: false,
        running: statusResp.status.running,
        activeStrategyId: statusResp.status.activeStrategyId,
        strategies: statusResp.status.strategies,
        gameFilterMode: statusResp.status.gameFilterMode,
        ipsetMode: statusResp.status.ipsetMode,
      ),
    );
  }

  @override
  Future<pb.WriteZapretUserListResponse> writeZapretUserList(
    List<String> lines,
  ) async {
    writtenUserLists.add(List<String>.from(lines));
    return super.writeZapretUserList(lines);
  }

  @override
  Future<pb.StartZapretAutoProbeResponse> startZapretAutoProbe() async {
    autoProbeCalls++;
    return super.startZapretAutoProbe();
  }

  @override
  Future<pb.CancelStepOperationResponse> cancelStepOperation(
    String operationId,
  ) async {
    cancelledOperations.add(operationId);
    return super.cancelStepOperation(operationId);
  }

  @override
  Future<pb.ClearDiscordCacheResponse> clearDiscordCache() async {
    clearDiscordCacheCalls++;
    return super.clearDiscordCache();
  }
}

Widget _buildZapretTestApp(_ZapretTestSimClient client) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
    child: buildComponentTestApp(
      viewportSize: const Size(960, 1200),
      child: const ZapretScreen(),
    ),
  );
}

void main() {
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('ZapretScreen', () {
    testWidgets('renders install consent card and installs Zapret', (
      WidgetTester tester,
    ) async {
      final _ZapretTestSimClient client = _ZapretTestSimClient(
        initiallyInstalled: false,
        rollbackAvailable: false,
        previousVersion: '',
      );
      addTearDown(client.dispose);

      await tester.pumpWidget(_buildZapretTestApp(client));
      await tester.pumpAndSettle();

      expect(find.byKey(ZapretScreen.installButtonKey), findsOneWidget);
      expect(
        find.textContaining('Flowseal/zapret-discord-youtube'),
        findsOneWidget,
      );

      await tester.tap(find.byKey(ZapretScreen.installButtonKey));
      await tester.pumpAndSettle();

      expect(client.installCalls, 1);
      expect(find.byKey(ZapretScreen.updateButtonKey), findsOneWidget);
    });

    testWidgets('starts and cancels auto-probe StepList over SimEngineClient', (
      WidgetTester tester,
    ) async {
      final _ZapretTestSimClient client = _ZapretTestSimClient(
        stepDelay: const Duration(milliseconds: 50),
      );
      addTearDown(client.dispose);

      await tester.pumpWidget(_buildZapretTestApp(client));
      await tester.pumpAndSettle();

      await tester.ensureVisible(find.byKey(ZapretScreen.autoProbeButtonKey));
      await tester.tap(find.byKey(ZapretScreen.autoProbeButtonKey));
      await tester.pump(const Duration(milliseconds: 10));

      expect(client.autoProbeCalls, 1);
      expect(find.byKey(ZapretScreen.autoProbeStepListKey), findsOneWidget);

      final Finder cancelBtn = find.descendant(
        of: find.byType(StepList),
        matching: find.text('Отмена'),
      );
      expect(cancelBtn, findsOneWidget);

      await tester.ensureVisible(cancelBtn);
      await tester.tap(cancelBtn);
      await tester.pumpAndSettle();

      expect(client.cancelledOperations, hasLength(1));
      expect(client.cancelledOperations.first, isNotEmpty);
    });

    testWidgets(
      'switches 3 GameFilter modes with WebRTC warning on Full, strategy id, and ipset',
      (WidgetTester tester) async {
        final _ZapretTestSimClient client = _ZapretTestSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildZapretTestApp(client));
        await tester.pumpAndSettle();

        expect(
          find.byKey(ZapretScreen.gameFilterWebRtcWarningKey),
          findsNothing,
        );

        await tester.ensureVisible(find.byKey(ZapretScreen.gameFilterFullKey));
        await tester.tap(find.byKey(ZapretScreen.gameFilterFullKey));
        await tester.pumpAndSettle();

        expect(
          find.byKey(ZapretScreen.gameFilterWebRtcWarningKey),
          findsOneWidget,
        );
        expect(
          client.configRequests.last.gameFilterMode,
          pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_FULL,
        );

        await tester.ensureVisible(find.byKey(ZapretScreen.gameFilterOffKey));
        await tester.tap(find.byKey(ZapretScreen.gameFilterOffKey));
        await tester.pumpAndSettle();

        expect(
          find.byKey(ZapretScreen.gameFilterWebRtcWarningKey),
          findsNothing,
        );
        expect(
          client.configRequests.last.gameFilterMode,
          pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
        );

        await tester.ensureVisible(
          find.byKey(ZapretScreen.strategyTileKey('general_mgts')),
        );
        await tester.tap(
          find.byKey(ZapretScreen.strategyTileKey('general_mgts')),
        );
        await tester.pumpAndSettle();
        expect(client.configRequests.last.strategyId, 'general_mgts');

        await tester.ensureVisible(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.tap(find.byKey(ZapretScreen.ipsetAllKey));
        await tester.pumpAndSettle();
        expect(
          client.configRequests.last.ipsetMode,
          pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_ALL,
        );
      },
    );

    testWidgets(
      'edits and saves list-general-user.txt and rejects invalid lines',
      (WidgetTester tester) async {
        final _ZapretTestSimClient client = _ZapretTestSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildZapretTestApp(client));
        await tester.pumpAndSettle();

        final Finder field = find.byKey(ZapretScreen.userListFieldKey);
        await tester.ensureVisible(field);
        await tester.enterText(field, 'youtube.com\ntwitch.tv\n');

        await tester.ensureVisible(
          find.byKey(ZapretScreen.userListSaveButtonKey),
        );
        await tester.tap(find.byKey(ZapretScreen.userListSaveButtonKey));
        await tester.pumpAndSettle();

        expect(client.writtenUserLists.last, contains('twitch.tv'));
        expect(find.byKey(ZapretScreen.errorNoticeKey), findsNothing);

        // Negative test: invalid CLI-like flag triggers InlineNotice error.
        await tester.enterText(field, '--bad-flag');
        await tester.tap(find.byKey(ZapretScreen.userListSaveButtonKey));
        await tester.pumpAndSettle();

        expect(find.byKey(ZapretScreen.errorNoticeKey), findsOneWidget);
      },
    );

    testWidgets(
      'invokes ClearDiscordCache and supports atomic rollback confirmation',
      (WidgetTester tester) async {
        final _ZapretTestSimClient client = _ZapretTestSimClient();
        addTearDown(client.dispose);

        await tester.pumpWidget(_buildZapretTestApp(client));
        await tester.pumpAndSettle();

        await tester.ensureVisible(
          find.byKey(ZapretScreen.clearDiscordCacheButtonKey),
        );
        await tester.tap(find.byKey(ZapretScreen.clearDiscordCacheButtonKey));
        await tester.pumpAndSettle();

        expect(client.clearDiscordCacheCalls, 1);
        expect(find.byKey(ZapretScreen.discordClearResultKey), findsOneWidget);
        expect(find.textContaining('discordptb'), findsOneWidget);

        await tester.ensureVisible(find.byKey(ZapretScreen.rollbackButtonKey));
        await tester.tap(find.byKey(ZapretScreen.rollbackButtonKey));
        await tester.pumpAndSettle();

        expect(find.byType(ConfirmSheet), findsOneWidget);
        await tester.tap(
          find.descendant(
            of: find.byType(ConfirmSheet),
            matching: find.text('Откатить версию'),
          ),
        );
        await tester.pumpAndSettle();

        expect(client.rollbackCalls, 1);
      },
    );
  });
}
