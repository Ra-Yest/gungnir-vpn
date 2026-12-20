import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/app_version.dart';
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/domain/subscription_helpers.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/settings/settings.dart';

import '../../components/test_harness.dart';

class _SettingsTestSimClient extends SimEngineClient {
  _SettingsTestSimClient({
    this.failResetHwid = false,
    this.failZapretUpdate = false,
    this.failZapretRollback = false,
    this.failDownloadUpdateSha = false,
    this.failHello = false,
    this.engineVersionOverride,
    this.zapretRollbackAvailableOverride,
  });

  final bool failResetHwid;
  final bool failZapretUpdate;
  final bool failZapretRollback;
  final bool failDownloadUpdateSha;
  final bool failHello;
  final String? engineVersionOverride;
  final bool? zapretRollbackAvailableOverride;
  final List<pb.Settings> savedSettings = <pb.Settings>[];
  final List<pb.ResetHwidRequest> resetHwidRequests = <pb.ResetHwidRequest>[];
  int checkUpdateCalls = 0;
  int downloadUpdateCalls = 0;
  int zapretUpdateCalls = 0;
  int zapretRollbackCalls = 0;

  @override
  Future<pb.HelloResponse> hello(pb.HelloRequest request) async {
    if (failHello) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_UNAVAILABLE,
        message: 'daemon unavailable',
        requestId: 'req-hello',
      );
    }
    final pb.HelloResponse base = await super.hello(request);
    if (engineVersionOverride != null) {
      return base.deepCopy()..engineVersion = engineVersionOverride!;
    }
    return base;
  }

  @override
  Future<pb.GetSnapshotResponse> getSnapshot({
    bool includeServers = true,
    bool includeTimeline = true,
  }) async {
    final pb.GetSnapshotResponse snap = await super.getSnapshot(
      includeServers: includeServers,
      includeTimeline: includeTimeline,
    );
    if (zapretRollbackAvailableOverride != null) {
      snap.zapret = snap.zapret.deepCopy()
        ..installed = true
        ..version = 'v1.10.4'
        ..rollbackAvailable = zapretRollbackAvailableOverride!;
    }
    return snap;
  }

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    savedSettings.add(settings.deepCopy());
    return super.setSettings(settings);
  }

  @override
  Future<pb.ResetHwidResponse> resetHwid(pb.ResetHwidRequest request) async {
    resetHwidRequests.add(request.deepCopy());
    if (failResetHwid) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated reset hwid failure',
        requestId: 'req-reset-hwid',
      );
    }
    return super.resetHwid(request);
  }

  @override
  Future<pb.InstallOrUpdateZapretResponse> installOrUpdateZapret({
    bool force = false,
  }) async {
    zapretUpdateCalls++;
    if (failZapretUpdate) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated zapret update failure',
        requestId: 'req-zapret-update',
      );
    }
    return super.installOrUpdateZapret(force: force);
  }

  @override
  Future<pb.RollbackZapretResponse> rollbackZapret() async {
    zapretRollbackCalls++;
    if (failZapretRollback) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated zapret rollback failure',
        requestId: 'req-zapret-rollback',
      );
    }
    return super.rollbackZapret();
  }

  @override
  Future<pb.CheckUpdateResponse> checkUpdate({
    bool includePrerelease = false,
  }) async {
    checkUpdateCalls++;
    return pb.CheckUpdateResponse(
      updateAvailable: true,
      currentVersion: '1.0.0',
      latestVersion: '1.0.1',
      changelog: 'Bugfixes',
    );
  }

  @override
  Future<pb.DownloadUpdateResponse> downloadUpdate({
    bool includePrerelease = false,
  }) async {
    downloadUpdateCalls++;
    if (failDownloadUpdateSha) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'update: SHA-256 verification failed: got dead, want beef',
        requestId: 'req-download-update',
      );
    }
    return pb.DownloadUpdateResponse(
      installerPath: r'C:\ProgramData\Gungnir VPN\updates\GungnirVPN-Setup-1.0.1.exe',
      version: '1.0.1',
      sha256: 'a' * 64,
    );
  }
}

Widget _buildSettingsHarness({
  required _SettingsTestSimClient client,
  Size viewportSize = const Size(480, 820),
  double textScale = 1.0,
  Future<void> Function(String installerPath)? launchInstaller,
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
    child: buildComponentTestApp(
      viewportSize: viewportSize,
      textScale: textScale,
      disableAnimations: true,
      child: SettingsScreen(launchInstaller: launchInstaller),
    ),
  );
}

void main() {
  group('isValidBootstrapDns', () {
    test('allows Punycode DoH/DoT URLs and rejects raw CLI flags', () {
      expect(
        isValidBootstrapDns('https://xn--e1afmkfd.xn--p1ai/dns-query'),
        isTrue,
      );
      expect(isValidBootstrapDns('tls://xn--e1afmkfd.xn--p1ai'), isTrue);
      expect(isValidBootstrapDns('-flag'), isFalse);
      expect(isValidBootstrapDns('--bad-flag'), isFalse);
      expect(isValidBootstrapDns('https://dns.google --flag'), isFalse);
    });
  });

  group('SettingsScreen', () {
    testWidgets('transport selection saves both modes', (tester) async {
      final client = _SettingsTestSimClient();
      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();
      expect(find.textContaining('UDP'), findsWidgets);
      for (final (label, mode) in [
        ('Системный прокси', pb.TransportMode.TRANSPORT_MODE_SYSTEM_PROXY),
        ('TUN', pb.TransportMode.TRANSPORT_MODE_TUN),
      ]) {
        final chip = find.widgetWithText(ChoiceChip, label);
        await tester.ensureVisible(chip);
        await tester.pumpAndSettle();
        await tester.tap(chip);
        await tester.pumpAndSettle();
        expect(client.savedSettings.last.transportMode, mode);
        expect(tester.widget<ChoiceChip>(chip).selected, isTrue);
      }
    });

    testWidgets('locks HWID reset when alwaysHwidEnabled is true', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient();
      client.setSubscriptionForTest(
        normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-locked',
            title: 'Locked HWID Sub',
            alwaysHwidEnabled: true,
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-AAAA****ZZZZ',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidActive: true,
              hwidLimit: 3,
            ),
          ),
        ),
      );

      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();

      final Finder resetBtn = find.byKey(SettingsScreen.resetHwidButtonKey);
      await tester.scrollUntilVisible(
        resetBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      expect(
        find.byKey(SettingsScreen.hwidLockedNoticeKey),
        findsOneWidget,
      );
      expect(
        find.textContaining('subscription-always-hwid-enable'),
        findsOneWidget,
      );
      final OutlinedButton button = tester.widget<OutlinedButton>(resetBtn);
      expect(button.onPressed, isNull);
    });

    testWidgets('shows ConfirmSheet Remnawave slot warning on HWID reset and executes on confirm', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient();
      client.setSubscriptionForTest(
        normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-unlocked',
            title: 'Unlocked HWID Sub',
            alwaysHwidEnabled: false,
            expireUnix: Int64(1798200000),
            serverNowUnix: Int64(1795608000),
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-1234****ABCD',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidActive: true,
              hwidLimit: 5,
            ),
          ),
        ),
      );

      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();

      final Finder resetBtn = find.byKey(SettingsScreen.resetHwidButtonKey);
      await tester.scrollUntilVisible(
        resetBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      // Cancel in ConfirmSheet must not invoke resetHwid RPC.
      await tester.tap(resetBtn);
      await tester.pumpAndSettle();
      expect(
        find.textContaining('займёт новый слот устройства'),
        findsOneWidget,
      );
      await tester.tap(find.text('Отмена'));
      await tester.pumpAndSettle();
      expect(client.resetHwidRequests, isEmpty);

      // Confirm invokes resetHwid RPC and updates masked HWID.
      await tester.tap(resetBtn);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Сбросить HWID'));
      await tester.pumpAndSettle();

      expect(client.resetHwidRequests.length, 1);
      expect(client.resetHwidRequests.first.subscriptionId, 'sub-unlocked');
      expect(client.resetHwidRequests.first.confirmed, isTrue);
      expect(find.textContaining('WIN-1111****9999'), findsOneWidget);
    });

    testWidgets('Advanced section starts collapsed, validates MTU & bootstrap DNS, and persists valid settings', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient();
      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();

      final Finder advTile = find.byKey(SettingsScreen.advancedExpansionKey);
      await tester.scrollUntilVisible(
        advTile,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      // Collapsed by default: MTU and Bootstrap DNS fields are hidden.
      expect(find.byKey(SettingsScreen.mtuFieldKey), findsNothing);
      expect(find.byKey(SettingsScreen.bootstrapDnsFieldKey), findsNothing);

      // Expand Advanced section.
      await tester.tap(advTile);
      await tester.pumpAndSettle();
      expect(find.byKey(SettingsScreen.mtuFieldKey), findsOneWidget);
      expect(find.byKey(SettingsScreen.bootstrapDnsFieldKey), findsOneWidget);

      // Negative validation test for invalid MTU & bootstrap DNS.
      final int saveCountBeforeInvalid = client.savedSettings.length;
      await tester.enterText(find.byKey(SettingsScreen.mtuFieldKey), '100');
      await tester.enterText(
        find.byKey(SettingsScreen.bootstrapDnsFieldKey),
        '--bad-flag',
      );
      final Finder applyAdvBtn =
          find.byKey(SettingsScreen.advancedApplyButtonKey);
      await tester.ensureVisible(applyAdvBtn);
      await tester.tap(applyAdvBtn);
      await tester.pumpAndSettle();

      expect(client.savedSettings.length, saveCountBeforeInvalid);
      expect(
        find.text('MTU должен быть целым числом от 576 до 9000'),
        findsOneWidget,
      );
      expect(
        find.text('Укажите IP-адрес или https:// / tls:// URL'),
        findsOneWidget,
      );

      // Valid MTU + DoH bootstrap DNS + pinLastWorkingIp toggle.
      await tester.enterText(find.byKey(SettingsScreen.mtuFieldKey), '1400');
      await tester.enterText(
        find.byKey(SettingsScreen.bootstrapDnsFieldKey),
        'https://1.1.1.1/dns-query',
      );
      await tester.ensureVisible(applyAdvBtn);
      await tester.pumpAndSettle();
      await tester.tap(applyAdvBtn);
      await tester.pumpAndSettle();

      expect(client.savedSettings.last.mtu, 1400);
      expect(
        client.savedSettings.last.bootstrapDns,
        'https://1.1.1.1/dns-query',
      );

      final Finder pinSwitch =
          find.byKey(SettingsScreen.pinLastWorkingIpSwitchKey);
      await tester.ensureVisible(pinSwitch);
      await tester.pumpAndSettle();
      await tester.tap(pinSwitch);
      await tester.pumpAndSettle();
      expect(client.savedSettings.last.pinLastWorkingIp, isTrue);
    });

    testWidgets('toggles Streamer Mode, checks updates, and displays About versions without overflow at 380x640 1.3x', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient();
      final List<String> clipboardWrites = <String>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(SystemChannels.platform, (
        MethodCall call,
      ) async {
        if (call.method == 'Clipboard.setData') {
          final Map<dynamic, dynamic> args =
              call.arguments as Map<dynamic, dynamic>;
          clipboardWrites.add(args['text'] as String);
        }
        return null;
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(SystemChannels.platform, null);
      });

      await tester.pumpWidget(
        _buildSettingsHarness(
          client: client,
          viewportSize: const Size(380, 640),
          textScale: 1.3,
        ),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);

      // Updates section.
      final Finder updateBtn = find.byKey(SettingsScreen.checkUpdateButtonKey);
      await tester.scrollUntilVisible(
        updateBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(updateBtn);
      await tester.pumpAndSettle();
      expect(client.checkUpdateCalls, 1);
      expect(find.textContaining('1.0.1'), findsOneWidget);

      // Streamer Mode toggle + crash reports off by default.
      final Finder streamerSwitch =
          find.byKey(SettingsScreen.streamerModeSwitchKey);
      await tester.scrollUntilVisible(
        streamerSwitch,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(streamerSwitch);
      await tester.pumpAndSettle();
      expect(client.savedSettings.last.streamerMode, isTrue);

      final SwitchListTile crashTile = tester.widget<SwitchListTile>(
        find.byKey(SettingsScreen.crashReportsSwitchKey),
      );
      expect(crashTile.value, isFalse);

      // About section displays app/engine/xray/libXray versions.
      final Finder aboutCard = find.byKey(SettingsScreen.aboutSectionKey);
      await tester.scrollUntilVisible(
        aboutCard,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      expect(find.text('Приложение: $kAppVersion'), findsOneWidget);
      expect(find.text('Engine: $kAppVersion-sim'), findsOneWidget);
      expect(find.textContaining('26.11.9-sim'), findsOneWidget);
      expect(find.textContaining('v26.11.9'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'About section displays Hello engineVersion and falls back to em-dash when unavailable',
        (WidgetTester tester) async {
      final _SettingsTestSimClient offlineClient =
          _SettingsTestSimClient(failHello: true);
      await tester.pumpWidget(_buildSettingsHarness(client: offlineClient));
      await tester.pumpAndSettle();

      final Finder aboutCard = find.byKey(SettingsScreen.aboutSectionKey);
      await tester.scrollUntilVisible(
        aboutCard,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      expect(find.text('Приложение: $kAppVersion'), findsOneWidget);
      expect(find.text('Engine: —'), findsOneWidget);
      expect(find.textContaining('1.0.0'), findsNothing);

      final _SettingsTestSimClient liveClient = _SettingsTestSimClient(
        engineVersionOverride: '2.4.0-daemon',
      );
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pumpWidget(_buildSettingsHarness(client: liveClient));
      await tester.pumpAndSettle();

      await tester.scrollUntilVisible(
        aboutCard,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      expect(find.text('Engine: 2.4.0-daemon'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('surfaces HWID reset RPC error via InlineNotice', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient(
        failResetHwid: true,
      );
      client.setSubscriptionForTest(
        normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-hwid-err',
            title: 'HWID Error Sub',
            alwaysHwidEnabled: false,
            hwid: pb.HwidInfo(
              maskedHwid: 'WIN-1234****ABCD',
              deviceModel: 'Desktop',
              deviceOs: 'Windows 11',
              hwidActive: true,
              hwidLimit: 5,
            ),
          ),
        ),
      );

      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();

      final Finder resetBtn = find.byKey(SettingsScreen.resetHwidButtonKey);
      await tester.scrollUntilVisible(
        resetBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      await tester.tap(resetBtn);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Сбросить HWID'));
      await tester.pumpAndSettle();

      expect(client.resetHwidRequests.length, 1);
      expect(find.byKey(SettingsScreen.hwidErrorNoticeKey), findsOneWidget);
      expect(find.textContaining('simulated reset hwid failure'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('surfaces Zapret update and rollback RPC errors via InlineNotice', (
      WidgetTester tester,
    ) async {
      final _SettingsTestSimClient client = _SettingsTestSimClient(
        failZapretUpdate: true,
        failZapretRollback: true,
        zapretRollbackAvailableOverride: true,
      );

      await tester.pumpWidget(_buildSettingsHarness(client: client));
      await tester.pumpAndSettle();

      final Finder zapretUpdateBtn =
          find.byKey(SettingsScreen.zapretUpdateButtonKey);
      await tester.scrollUntilVisible(
        zapretUpdateBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();

      await tester.tap(zapretUpdateBtn);
      await tester.pumpAndSettle();
      expect(client.zapretUpdateCalls, 1);
      expect(find.byKey(SettingsScreen.zapretErrorNoticeKey), findsOneWidget);
      expect(
        find.textContaining('simulated zapret update failure'),
        findsOneWidget,
      );

      final Finder zapretRollbackBtn =
          find.byKey(SettingsScreen.zapretRollbackButtonKey);
      await tester.ensureVisible(zapretRollbackBtn);
      await tester.pumpAndSettle();
      await tester.tap(zapretRollbackBtn);
      await tester.pumpAndSettle();

      expect(client.zapretRollbackCalls, 1);
      expect(find.byKey(SettingsScreen.zapretErrorNoticeKey), findsOneWidget);
      expect(
        find.textContaining('simulated zapret rollback failure'),
        findsOneWidget,
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('downloads, verifies, and launches update installer or shows SHA-256 error',
        (WidgetTester tester) async {
      final _SettingsTestSimClient okClient = _SettingsTestSimClient();
      String? launchedPath;
      await tester.pumpWidget(
        _buildSettingsHarness(
          client: okClient,
          launchInstaller: (String path) async {
            launchedPath = path;
          },
        ),
      );
      await tester.pumpAndSettle();

      final Finder checkBtn = find.byKey(SettingsScreen.checkUpdateButtonKey);
      await tester.scrollUntilVisible(
        checkBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(checkBtn);
      await tester.pumpAndSettle();

      expect(find.byKey(SettingsScreen.updateCardKey), findsOneWidget);
      expect(find.textContaining('Bugfixes'), findsOneWidget);

      final Finder downloadBtn =
          find.byKey(SettingsScreen.downloadUpdateButtonKey);
      await tester.ensureVisible(downloadBtn);
      await tester.pumpAndSettle();
      await tester.tap(downloadBtn);
      await tester.pumpAndSettle();

      expect(okClient.downloadUpdateCalls, 1);
      expect(
        launchedPath,
        r'C:\ProgramData\Gungnir VPN\updates\GungnirVPN-Setup-1.0.1.exe',
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('shows SHA-256 integrity error when update download fails verification',
        (WidgetTester tester) async {
      final _SettingsTestSimClient badClient =
          _SettingsTestSimClient(failDownloadUpdateSha: true);
      await tester.pumpWidget(
        _buildSettingsHarness(
          client: badClient,
          launchInstaller: (String _) async {},
        ),
      );
      await tester.pumpAndSettle();

      final Finder checkBtn = find.byKey(SettingsScreen.checkUpdateButtonKey);
      await tester.scrollUntilVisible(
        checkBtn,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(checkBtn);
      await tester.pumpAndSettle();

      final Finder badDownloadBtn =
          find.byKey(SettingsScreen.downloadUpdateButtonKey);
      await tester.ensureVisible(badDownloadBtn);
      await tester.pumpAndSettle();
      await tester.tap(badDownloadBtn);
      await tester.pumpAndSettle();

      expect(badClient.downloadUpdateCalls, 1);
      expect(find.textContaining('SHA-256'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}
