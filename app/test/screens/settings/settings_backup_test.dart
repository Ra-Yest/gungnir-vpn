import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/desktop/backup_file_picker.dart';
import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/data/engine_client/sim_engine_client.dart';
import 'package:gungnir_vpn/domain/settings_backup.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/state/providers.dart';
import 'package:gungnir_vpn/ui/components/confirm_sheet.dart';
import 'package:gungnir_vpn/ui/screens/settings/settings.dart';

class _FakeBackupFilePicker implements BackupFilePicker {
  _FakeBackupFilePicker({
    this.savePathToReturn,
    this.openPathToReturn,
    this.openFileSizeBytes,
    this.openFileBytes = const <int>[],
  });

  String? savePathToReturn;
  String? openPathToReturn;
  int? openFileSizeBytes;
  List<int> openFileBytes;

  int pickSaveCalls = 0;
  int pickOpenCalls = 0;
  String? lastWrittenPath;
  List<int>? lastWrittenBytes;

  @override
  Future<String?> pickSaveJsonPath({
    String suggestedFileName = 'gungnir-settings-backup.json',
    String dialogTitle = 'Сохранить резервную копию настроек',
  }) async {
    pickSaveCalls++;
    return savePathToReturn;
  }

  @override
  Future<String?> pickOpenJsonPath({
    String dialogTitle = 'Выбрать файл резервной копии',
  }) async {
    pickOpenCalls++;
    return openPathToReturn;
  }

  @override
  Future<int> getFileSize(String path) async =>
      openFileSizeBytes ?? openFileBytes.length;

  @override
  Future<List<int>> readFileBytes(String path) async => openFileBytes;

  @override
  Future<void> writeFileBytes(String path, List<int> bytes) async {
    lastWrittenPath = path;
    lastWrittenBytes = List<int>.from(bytes);
  }
}

class _BackupTestSimClient extends SimEngineClient {
  final List<bool> exportIncludeSecretsCalls = <bool>[];
  final List<List<int>> importPayloads = <List<int>>[];

  @override
  Future<pb.ExportSettingsBackupResponse> exportSettingsBackup({
    bool includeSecrets = false,
  }) async {
    exportIncludeSecretsCalls.add(includeSecrets);
    return super.exportSettingsBackup(includeSecrets: includeSecrets);
  }

  @override
  Future<pb.ImportSettingsBackupResponse> importSettingsBackup(
    List<int> payload,
  ) async {
    importPayloads.add(List<int>.from(payload));
    return super.importSettingsBackup(payload);
  }
}

Widget _buildBackupSettingsHarness({
  required _BackupTestSimClient client,
  required _FakeBackupFilePicker picker,
  ThemeData? theme,
  Size viewportSize = const Size(480, 820),
  double textScale = 1.0,
}) {
  return ProviderScope(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
      backupFilePickerProvider.overrideWithValue(picker),
    ],
    child: MediaQuery(
      data: MediaQueryData(
        size: viewportSize,
        textScaler: TextScaler.linear(textScale),
        disableAnimations: true,
      ),
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        theme: theme ?? AppTheme.dark(),
        locale: const Locale('ru'),
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        home: const Scaffold(
          body: SettingsScreen(),
        ),
      ),
    ),
  );
}

Future<void> _scrollToBackupSection(WidgetTester tester) async {
  final Finder backupSection = find.byKey(SettingsScreen.backupSectionKey);
  await tester.scrollUntilVisible(
    backupSection,
    300,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.pumpAndSettle();
}

List<int> _makeValidBackupPayload({
  int schemaVersion = 1,
  int mtu = 1480,
  String hotkey = 'Ctrl+Shift+B',
  bool includeRules = true,
  List<String> favorites = const <String>['srv-1', 'srv-2'],
  List<Map<String, String>>? subscriptions,
  List<Map<String, String>>? manualServers,
}) {
  final pb.Settings settings = pb.Settings(
    defaultMode: pb.ConnectionMode.CONNECTION_MODE_VPN,
    minimizeToTray: true,
    globalHotkey: hotkey,
    mtu: mtu,
    rules: includeRules
        ? pb.RulesConfig(
            mode: pb.RulesMode.RULES_MODE_USE_PROVIDER,
            appPolicy: pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
            directRuPresetEnabled: true,
          )
        : null,
  );
  final Map<String, Object?> settingsJson =
      Map<String, Object?>.from(settings.toProto3Json() as Map<dynamic, dynamic>);
  if (!includeRules) {
    settingsJson.remove('rules');
  }
  final Map<String, Object?> doc = <String, Object?>{
    'schema_version': schemaVersion,
    'settings': settingsJson,
    'favorites': favorites,
    'zapret': <String, Object?>{
      'strategy_id': 'general_alt',
      'game_filter_mode': 1,
      'ipset_mode': 1,
    },
  };
  if (subscriptions != null) {
    doc['subscriptions'] = subscriptions;
  }
  if (manualServers != null) {
    doc['manual_servers'] = manualServers;
  }
  return utf8.encode(jsonEncode(doc));
}

void main() {
  group('parseSettingsBackupPreview', () {
    test('parses valid backup with rules, favorites, subscriptions, and manual servers', () {
      final List<int> payload = _makeValidBackupPayload(
        favorites: const <String>['srv-de-1', 'srv-nl-2'],
        subscriptions: const <Map<String, String>>[
          <String, String>{
            'title': 'Main Sub',
            'url': 'https://example.invalid/sub/MASKED',
          },
        ],
        manualServers: const <Map<String, String>>[
          <String, String>{
            'name': 'Manual Edge',
            'uri':
                'vless://00000000-0000-0000-0000-000000000000@example.invalid:443?security=tls',
          },
        ],
      );

      final SettingsBackupPreview preview = parseSettingsBackupPreview(payload);
      expect(preview.schemaVersion, 1);
      expect(preview.hasSettings, isTrue);
      expect(preview.hasRules, isTrue);
      expect(preview.favoritesCount, 2);
      expect(preview.hasFavorites, isTrue);
      expect(preview.hasZapret, isTrue);
      expect(preview.subscriptionsCount, 1);
      expect(preview.manualServersCount, 1);
    });

    test('rejects empty, oversized, corrupted JSON, and unsupported schema', () {
      expect(
        () => parseSettingsBackupPreview(const <int>[]),
        throwsA(
          isA<BackupParseException>().having(
            (BackupParseException e) => e.kind,
            'kind',
            BackupParseErrorKind.empty,
          ),
        ),
      );
      expect(
        () => parseSettingsBackupPreview(
          const <int>[123],
          reportedSizeBytes: kMaxSettingsBackupBytes + 1,
        ),
        throwsA(
          isA<BackupParseException>().having(
            (BackupParseException e) => e.kind,
            'kind',
            BackupParseErrorKind.tooLarge,
          ),
        ),
      );
      expect(
        () => parseSettingsBackupPreview(utf8.encode('{broken')),
        throwsA(
          isA<BackupParseException>().having(
            (BackupParseException e) => e.kind,
            'kind',
            BackupParseErrorKind.invalidJson,
          ),
        ),
      );
      expect(
        () => parseSettingsBackupPreview(_makeValidBackupPayload(schemaVersion: 2)),
        throwsA(
          isA<BackupParseException>().having(
            (BackupParseException e) => e.kind,
            'kind',
            BackupParseErrorKind.unsupportedSchema,
          ),
        ),
      );
    });
  });

  group('SettingsScreen Backup section', () {
    testWidgets(
      'secrets toggle is off by default; export sends includeSecrets false then true and writes JSON',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker(
          savePathToReturn: r'C:\temp\gungnir-backup.json',
        );

        await tester.pumpWidget(
          _buildBackupSettingsHarness(client: client, picker: picker),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        final SwitchListTile secretsSwitch = tester.widget<SwitchListTile>(
          find.byKey(SettingsScreen.backupIncludeSecretsSwitchKey),
        );
        expect(secretsSwitch.value, isFalse);

        // Export with default (includeSecrets: false).
        final Finder exportBtn =
            find.byKey(SettingsScreen.backupExportButtonKey);
        await tester.ensureVisible(exportBtn);
        await tester.pumpAndSettle();
        await tester.tap(exportBtn);
        await tester.pumpAndSettle();

        expect(client.exportIncludeSecretsCalls, <bool>[false]);
        expect(picker.pickSaveCalls, 1);
        expect(picker.lastWrittenPath, r'C:\temp\gungnir-backup.json');
        expect(picker.lastWrittenBytes, isNotEmpty);
        expect(
          find.byKey(SettingsScreen.backupResultNoticeKey),
          findsOneWidget,
        );
        expect(find.byKey(SettingsScreen.backupErrorNoticeKey), findsNothing);

        // Enable secrets toggle and export again (includeSecrets: true).
        await tester.tap(find.byKey(SettingsScreen.backupIncludeSecretsSwitchKey));
        await tester.pumpAndSettle();
        await tester.tap(exportBtn);
        await tester.pumpAndSettle();

        expect(client.exportIncludeSecretsCalls, <bool>[false, true]);
        expect(picker.pickSaveCalls, 2);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'cancelling export save dialog is not treated as an error',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker(
          savePathToReturn: null,
        );

        await tester.pumpWidget(
          _buildBackupSettingsHarness(client: client, picker: picker),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        final Finder exportBtn =
            find.byKey(SettingsScreen.backupExportButtonKey);
        await tester.ensureVisible(exportBtn);
        await tester.pumpAndSettle();
        await tester.tap(exportBtn);
        await tester.pumpAndSettle();

        expect(client.exportIncludeSecretsCalls, <bool>[false]);
        expect(picker.lastWrittenBytes, isNull);
        expect(find.byKey(SettingsScreen.backupErrorNoticeKey), findsNothing);
        expect(find.byKey(SettingsScreen.backupResultNoticeKey), findsNothing);
      },
    );

    testWidgets(
      'valid backup import shows preview in ConfirmSheet and calls ImportSettingsBackup only after confirmation',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final List<int> payload = _makeValidBackupPayload(
          mtu: 1380,
          hotkey: 'Ctrl+Alt+K',
          favorites: const <String>['de-fra-01'],
          subscriptions: const <Map<String, String>>[
            <String, String>{
              'title': 'Imported Sub',
              'url': 'https://example.invalid/sub/MASKED',
            },
          ],
          manualServers: const <Map<String, String>>[
            <String, String>{
              'name': 'Manual Node',
              'uri':
                  'vless://00000000-0000-0000-0000-000000000000@example.invalid:443?security=tls',
            },
          ],
        );
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker(
          openPathToReturn: r'C:\temp\valid-backup.json',
          openFileBytes: payload,
        );

        await tester.pumpWidget(
          _buildBackupSettingsHarness(client: client, picker: picker),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        final Finder importBtn =
            find.byKey(SettingsScreen.backupImportButtonKey);
        await tester.ensureVisible(importBtn);
        await tester.pumpAndSettle();

        // First tap opens ConfirmSheet with preview; cancel must not call IPC.
        await tester.tap(importBtn);
        await tester.pumpAndSettle();

        expect(find.byType(ConfirmSheet), findsOneWidget);
        expect(find.textContaining('Версия схемы: 1'), findsOneWidget);
        expect(find.textContaining('Настройки: включены'), findsOneWidget);
        expect(
          find.textContaining('Правила маршрутизации: включены'),
          findsOneWidget,
        );
        expect(find.textContaining('Избранных серверов: 1'), findsOneWidget);
        expect(find.textContaining('Подписок: 1'), findsOneWidget);
        expect(find.textContaining('Ручных серверов: 1'), findsOneWidget);
        expect(client.importPayloads, isEmpty);

        await tester.tap(find.text('Отмена'));
        await tester.pumpAndSettle();
        expect(client.importPayloads, isEmpty);

        // Second tap and confirm triggers ImportSettingsBackup and refreshes UI.
        await tester.tap(importBtn);
        await tester.pumpAndSettle();
        await tester.tap(
          find.descendant(
            of: find.byType(ConfirmSheet),
            matching: find.byType(FilledButton),
          ),
        );
        await tester.pumpAndSettle();

        expect(client.importPayloads, hasLength(1));
        expect(client.importPayloads.single, payload);
        expect(
          find.byKey(SettingsScreen.backupResultNoticeKey),
          findsOneWidget,
        );
        expect(
          find.textContaining('подписок: 1, ручных серверов: 1'),
          findsWidgets,
        );

        final ProviderContainer container = ProviderScope.containerOf(
          tester.element(find.byType(SettingsScreen)),
        );
        expect(container.read(settingsProvider).settings.mtu, 1380);
        expect(
          container.read(settingsProvider).settings.globalHotkey,
          'Ctrl+Alt+K',
        );
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'corrupted JSON shows error and does not call ImportSettingsBackup',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker(
          openPathToReturn: r'C:\temp\broken.json',
          openFileBytes: utf8.encode('{not-valid-json'),
        );

        await tester.pumpWidget(
          _buildBackupSettingsHarness(client: client, picker: picker),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        final Finder importBtn =
            find.byKey(SettingsScreen.backupImportButtonKey);
        await tester.ensureVisible(importBtn);
        await tester.pumpAndSettle();
        await tester.tap(importBtn);
        await tester.pumpAndSettle();

        expect(find.byType(ConfirmSheet), findsNothing);
        expect(client.importPayloads, isEmpty);
        expect(find.byKey(SettingsScreen.backupErrorNoticeKey), findsOneWidget);
        expect(find.textContaining('не является корректным JSON'), findsOneWidget);
      },
    );

    testWidgets(
      'file larger than 256 KiB shows error and does not call ImportSettingsBackup',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker(
          openPathToReturn: r'C:\temp\huge.json',
          openFileSizeBytes: kMaxSettingsBackupBytes + 1,
          openFileBytes: _makeValidBackupPayload(),
        );

        await tester.pumpWidget(
          _buildBackupSettingsHarness(client: client, picker: picker),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        final Finder importBtn =
            find.byKey(SettingsScreen.backupImportButtonKey);
        await tester.ensureVisible(importBtn);
        await tester.pumpAndSettle();
        await tester.tap(importBtn);
        await tester.pumpAndSettle();

        expect(find.byType(ConfirmSheet), findsNothing);
        expect(client.importPayloads, isEmpty);
        expect(find.byKey(SettingsScreen.backupErrorNoticeKey), findsOneWidget);
        expect(find.textContaining('256 КиБ'), findsOneWidget);
      },
    );

    testWidgets(
      'renders cleanly in Light theme at narrow 380x640 viewport and 1.3x text scale',
      (WidgetTester tester) async {
        final _BackupTestSimClient client = _BackupTestSimClient();
        addTearDown(client.dispose);
        final _FakeBackupFilePicker picker = _FakeBackupFilePicker();

        await tester.pumpWidget(
          _buildBackupSettingsHarness(
            client: client,
            picker: picker,
            theme: AppTheme.light(),
            viewportSize: const Size(380, 640),
            textScale: 1.3,
          ),
        );
        await tester.pumpAndSettle();
        await _scrollToBackupSection(tester);

        expect(find.byKey(SettingsScreen.backupSectionKey), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
