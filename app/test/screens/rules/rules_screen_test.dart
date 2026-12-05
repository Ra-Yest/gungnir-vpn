import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/engine_client/engine_client.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/domain/subscription_helpers.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/screens/rules/rules.dart';

import '../../components/test_harness.dart';

class _RulesTestSimClient extends SimEngineClient {
  _RulesTestSimClient({
    this.failTestRoute = false,
    this.failSetSettings = false,
  });

  final bool failTestRoute;
  final bool failSetSettings;
  final List<pb.Settings> savedSettings = <pb.Settings>[];
  final List<pb.TestRouteRequest> testRouteRequests = <pb.TestRouteRequest>[];

  @override
  Future<pb.SetSettingsResponse> setSettings(pb.Settings settings) async {
    savedSettings.add(settings.deepCopy());
    if (failSetSettings) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated setSettings failure',
        requestId: 'req-set-settings',
      );
    }
    return super.setSettings(settings);
  }

  @override
  Future<pb.TestRouteResponse> testRoute(pb.TestRouteRequest request) async {
    testRouteRequests.add(request.deepCopy());
    if (failTestRoute) {
      throw const EngineRpcException(
        code: pb.ErrorCode.ERROR_CODE_INTERNAL,
        message: 'simulated route test failure',
      );
    }
    return super.testRoute(request);
  }
}

Widget _buildRulesHarness({
  required _RulesTestSimClient client,
  WindowsPathPicker? onPickExecutable,
  WindowsPathPicker? onPickDirectory,
  RulesClipboardReader? clipboardReader,
  bool disableAnimations = true,
  Size viewportSize = const Size(480, 820),
  double textScale = 1.0,
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
    child: buildComponentTestApp(
      viewportSize: viewportSize,
      textScale: textScale,
      disableAnimations: disableAnimations,
      child: RulesScreen(
        onPickExecutable: onPickExecutable,
        onPickDirectory: onPickDirectory,
        clipboardReader: clipboardReader,
      ),
    ),
  );
}

void main() {
  group('isValidDomainOrCidrRule', () {
    test('allows Punycode domains and rejects raw CLI flags', () {
      expect(isValidDomainOrCidrRule('xn--e1afmkfd.xn--p1ai'), isTrue);
      expect(isValidDomainOrCidrRule('sub.xn--b1agh1afp.com'), isTrue);
      expect(isValidDomainOrCidrRule('-flag'), isFalse);
      expect(isValidDomainOrCidrRule('--bad-flag'), isFalse);
      expect(isValidDomainOrCidrRule('example.com --flag'), isFalse);
    });
  });

  group('RulesScreen', () {
    testWidgets('Apps tab adds Windows .exe and directory paths, supports pickers, presets, search, and rejects invalid paths', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient();
      client.setSubscriptionForTest(
        normalizeSubscriptionInfo(
          pb.SubscriptionInfo(
            id: 'sub-rules',
            title: 'Test Sub',
            providerAppMode:
                pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
            providerAppList: <String>['steam.exe', r'C:\Games\Launcher'],
          ),
        ),
      );

      await tester.pumpWidget(
        _buildRulesHarness(
          client: client,
          onPickExecutable: () async => r'C:\Program Files\Custom\tool.exe',
          onPickDirectory: () async => r'C:\Users\User\AppData\Local\MyApp',
        ),
      );
      await tester.pumpAndSettle();

      // Switch policy to All except selected.
      await tester.tap(find.text('Все, кроме выбранных'));
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.appPolicy,
        pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
      );

      // Negative test: reject path traversal / CLI flag without calling setSettings.
      final int saveCountBeforeInvalid = client.savedSettings.length;
      await tester.enterText(
        find.byKey(RulesScreen.appInputFieldKey),
        '../bad.exe',
      );
      await tester.tap(find.byKey(RulesScreen.appAddButtonKey));
      await tester.pumpAndSettle();
      expect(client.savedSettings.length, saveCountBeforeInvalid);
      expect(
        find.text(
          'Укажите имя .exe или путь к папке без управляющих символов и ..',
        ),
        findsOneWidget,
      );

      // Valid manual .exe entry.
      await tester.enterText(
        find.byKey(RulesScreen.appInputFieldKey),
        'discord.exe',
      );
      await tester.tap(find.byKey(RulesScreen.appAddButtonKey));
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.appRules,
        contains('discord.exe'),
      );

      // Picker buttons for .exe and directory.
      await tester.tap(find.byKey(RulesScreen.appPickExeButtonKey));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(RulesScreen.appPickDirButtonKey));
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.appRules,
        containsAll(<String>[
          'discord.exe',
          r'C:\Program Files\Custom\tool.exe',
          r'C:\Users\User\AppData\Local\MyApp',
        ]),
      );

      // Provider per-app-proxy-list preset toggle.
      final Finder providerSwitch =
          find.byKey(RulesScreen.presetProviderSwitchKey);
      await tester.ensureVisible(providerSwitch);
      await tester.tap(providerSwitch);
      await tester.pumpAndSettle();
      expect(client.savedSettings.last.rules.useProviderAppPreset, isTrue);
      expect(
        client.savedSettings.last.rules.appRules,
        containsAll(<String>['steam.exe', r'C:\Games\Launcher']),
      );

      // Banks preset + idempotent repeat tap (no duplicates).
      final Finder banksBtn = find.byKey(RulesScreen.presetBanksButtonKey);
      await tester.ensureVisible(banksBtn);
      await tester.tap(banksBtn);
      await tester.pumpAndSettle();
      final int countAfterFirstBanks =
          client.savedSettings.last.rules.appRules.length;
      await tester.tap(banksBtn);
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.appRules.length,
        countAfterFirstBanks,
      );

      // Search filter narrows visible app rules list.
      await tester.enterText(
        find.byKey(RulesScreen.appSearchFieldKey),
        'steam',
      );
      await tester.pumpAndSettle();
      expect(find.text('steam.exe'), findsOneWidget);
      expect(find.text('discord.exe'), findsNothing);
    });

    testWidgets('Sites tab manages RU preset, domain/CIDR rules, validation, and idempotent clipboard import', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient();
      await tester.pumpWidget(
        _buildRulesHarness(
          client: client,
          clipboardReader: () async =>
              '# comment\nexample.org\n192.168.0.0/16\n../invalid\nexample.org',
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Сайты'));
      await tester.pumpAndSettle();

      // Toggle RU direct preset.
      await tester.tap(find.byKey(RulesScreen.ruDirectPresetSwitchKey));
      await tester.pumpAndSettle();
      expect(client.savedSettings.last.rules.directRuPresetEnabled, isFalse);

      // Negative domain rule check.
      final int beforeInvalid = client.savedSettings.length;
      await tester.enterText(
        find.byKey(RulesScreen.domainInputFieldKey),
        'bad domain',
      );
      await tester.tap(find.byKey(RulesScreen.domainAddButtonKey));
      await tester.pumpAndSettle();
      expect(client.savedSettings.length, beforeInvalid);
      expect(
        find.text('Введите корректный домен или IPv4/IPv6 CIDR'),
        findsOneWidget,
      );

      // Valid domain rule.
      await tester.enterText(
        find.byKey(RulesScreen.domainInputFieldKey),
        'blocked.test',
      );
      await tester.tap(find.byKey(RulesScreen.domainActionSelectorKey));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Блок').last);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(RulesScreen.domainAddButtonKey));
      await tester.pumpAndSettle();

      expect(
        client.savedSettings.last.rules.domainRules,
        contains(
          pb.DomainRule(
            pattern: 'blocked.test',
            action: pb.DomainRuleAction.DOMAIN_RULE_ACTION_BLOCK,
          ),
        ),
      );

      // Clipboard import (first + repeat idempotent call).
      await tester.tap(find.byKey(RulesScreen.domainClipboardButtonKey));
      await tester.pumpAndSettle();
      final int rulesAfterImport =
          client.savedSettings.last.rules.domainRules.length;
      expect(
        client.savedSettings.last.rules.domainRules
            .map((pb.DomainRule r) => r.pattern),
        containsAll(<String>['blocked.test', 'example.org', '192.168.0.0/16']),
      );
      expect(find.text('Импортировано правил: 2'), findsOneWidget);

      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(RulesScreen.domainClipboardButtonKey));
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.domainRules.length,
        rulesAfterImport,
      );
      expect(find.text('Импортировано правил: 0'), findsOneWidget);
    });

    testWidgets('does not show imported-count SnackBar when setSettings fails during clipboard import', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient(
        failSetSettings: true,
      );
      await tester.pumpWidget(
        _buildRulesHarness(
          client: client,
          clipboardReader: () async => 'example.org\n192.168.0.0/16',
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Сайты'));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(RulesScreen.domainClipboardButtonKey));
      await tester.pumpAndSettle();

      expect(find.textContaining('simulated setSettings failure'), findsOneWidget);
      expect(find.textContaining('Импортировано правил:'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('Mode tab switches provider/user mode and displays live TestRoute explanation', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient();
      await tester.pumpWidget(_buildRulesHarness(client: client));
      await tester.pumpAndSettle();

      await tester.tap(find.text('Режим'));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(RulesScreen.rulesModeOnlyUserKey));
      await tester.pumpAndSettle();
      expect(
        client.savedSettings.last.rules.mode,
        pb.RulesMode.RULES_MODE_ONLY_USER,
      );

      // Negative test: empty TestRoute form shows validation error.
      await tester.ensureVisible(
        find.byKey(RulesScreen.testRouteSubmitButtonKey),
      );
      await tester.tap(find.byKey(RulesScreen.testRouteSubmitButtonKey));
      await tester.pumpAndSettle();
      expect(client.testRouteRequests, isEmpty);
      expect(
        find.text('Укажите домен, IP, процесс, порт или протокол для проверки'),
        findsOneWidget,
      );

      // Live TestRoute query for .ru domain.
      await tester.enterText(
        find.byKey(RulesScreen.testRouteDomainFieldKey),
        'gosuslugi.ru',
      );
      await tester.enterText(
        find.byKey(RulesScreen.testRouteProcessFieldKey),
        'browser.exe',
      );
      await tester.tap(find.byKey(RulesScreen.testRouteSubmitButtonKey));
      await tester.pumpAndSettle();

      expect(client.testRouteRequests.length, 1);
      expect(client.testRouteRequests.first.domain, 'gosuslugi.ru');
      expect(client.testRouteRequests.first.processName, 'browser.exe');
      expect(find.byKey(RulesScreen.testRouteResultKey), findsOneWidget);
      expect(find.text('Напрямую'), findsOneWidget);
      expect(find.text('Matched Russian direct preset'), findsOneWidget);
    });

    testWidgets('handles TestRoute RPC errors and narrow 380x640 1.3x scale without overflow', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient(failTestRoute: true);
      await tester.pumpWidget(
        _buildRulesHarness(
          client: client,
          viewportSize: const Size(380, 640),
          textScale: 1.3,
        ),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);

      await tester.tap(find.text('Режим'));
      await tester.pumpAndSettle();

      await tester.enterText(
        find.byKey(RulesScreen.testRouteDomainFieldKey),
        'example.com',
      );
      await tester.ensureVisible(
        find.byKey(RulesScreen.testRouteSubmitButtonKey),
      );
      await tester.tap(find.byKey(RulesScreen.testRouteSubmitButtonKey));
      await tester.pumpAndSettle();

      expect(find.textContaining('simulated route test failure'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('default path picker dialog handles cancel and submit with animations enabled without controller disposal error', (
      WidgetTester tester,
    ) async {
      final _RulesTestSimClient client = _RulesTestSimClient();
      await tester.pumpWidget(
        _buildRulesHarness(
          client: client,
          disableAnimations: false,
        ),
      );
      await tester.pumpAndSettle();

      final int initialSaves = client.savedSettings.length;

      // Cancel default executable picker dialog during animated route exit.
      await tester.tap(find.byKey(RulesScreen.appPickExeButtonKey));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsOneWidget);
      await tester.tap(find.byKey(RulesScreen.pathPromptCancelButtonKey));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(client.savedSettings.length, initialSaves);
      expect(find.byType(AlertDialog), findsNothing);

      // Submit default directory picker dialog and verify rule persistence.
      await tester.tap(find.byKey(RulesScreen.appPickDirButtonKey));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsOneWidget);
      await tester.enterText(
        find.byKey(RulesScreen.pathPromptFieldKey),
        r'C:\Users\User\AppData\Local\Discord',
      );
      await tester.tap(find.byKey(RulesScreen.pathPromptSubmitButtonKey));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(find.byType(AlertDialog), findsNothing);
      expect(client.savedSettings.length, initialSaves + 1);
      expect(
        client.savedSettings.last.rules.appRules,
        contains(r'C:\Users\User\AppData\Local\Discord'),
      );
      expect(find.text(r'C:\Users\User\AppData\Local\Discord'), findsOneWidget);
    });
  });
}
