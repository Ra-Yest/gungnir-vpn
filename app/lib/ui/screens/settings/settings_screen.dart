import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import '../subscription/subscription_manager.dart';

import '../../../core/app_version.dart';
import '../../../core/desktop/backup_file_picker.dart';
import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../domain/settings_backup.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import 'settings_helpers.dart';

/// Settings screen implementing TDD v3.5 section 6.5.7:
/// - **General**: OS boot autoconnect, app launch autoconnect, minimize-to-tray,
///   global hotkey
/// - **Connection**: Watchdog power profile (Auto/Normal/Eco), IPv6 policy,
///   Allow LAN access
/// - **Subscriptions**: Auto-update interval override, HWID view/copy/reset
///   (locked when `alwaysHwidEnabled == true`, otherwise guarded by
///   `ConfirmSheet` warning that reset occupies a new Remnawave device slot)
/// - **Updates**: App update check (GitHub Releases) and Zapret package
///   update/rollback
/// - **Advanced** (collapsed by default): MTU, bootstrap DNS, pin last working IP
/// - **Privacy**: Streamer Mode toggle, crash reports (off by default),
///   always-on secret masking in logs, `locationUrl` note
/// - **About**: App/engine/xray/libXray versions and open-source licenses
class SettingsScreen extends ConsumerStatefulWidget {
  const SettingsScreen({
    super.key,
    this.autoLoadOnInit = true,
    this.launchInstaller,
  });

  static const Key generalSectionKey =
      ValueKey<String>('settings-section-general');
  static const Key connectionSectionKey =
      ValueKey<String>('settings-section-connection');
  static const Key subscriptionsSectionKey =
      ValueKey<String>('settings-section-subscriptions');
  static const Key updatesSectionKey =
      ValueKey<String>('settings-section-updates');
  static const Key advancedExpansionKey =
      ValueKey<String>('settings-advanced-expansion');
  static const Key privacySectionKey =
      ValueKey<String>('settings-section-privacy');
  static const Key backupSectionKey =
      ValueKey<String>('settings-section-backup');
  static const Key aboutSectionKey = ValueKey<String>('settings-section-about');

  static const Key autoconnectBootSwitchKey =
      ValueKey<String>('settings-autoconnect-boot');
  static const Key autoconnectLaunchSwitchKey =
      ValueKey<String>('settings-autoconnect-launch');
  static const Key minimizeToTraySwitchKey =
      ValueKey<String>('settings-minimize-tray');
  static const Key themeSystemChipKey =
      ValueKey<String>('settings-theme-system');
  static const Key themeDarkChipKey = ValueKey<String>('settings-theme-dark');
  static const Key themeLightChipKey = ValueKey<String>('settings-theme-light');
  static const Key globalHotkeyFieldKey =
      ValueKey<String>('settings-global-hotkey-field');
  static const Key globalHotkeySaveKey =
      ValueKey<String>('settings-global-hotkey-save');
  static const Key allowLanSwitchKey = ValueKey<String>('settings-allow-lan');
  static const Key updateIntervalDropdownKey =
      ValueKey<String>('settings-update-interval');
  static const Key addSubscriptionWizardButtonKey =
      ValueKey<String>('settings-add-subscription-wizard-btn');
  static const Key copyHwidButtonKey = ValueKey<String>('settings-copy-hwid');
  static const Key resetHwidButtonKey = ValueKey<String>('settings-reset-hwid');
  static const Key hwidLockedNoticeKey =
      ValueKey<String>('settings-hwid-locked-notice');
  static const Key hwidErrorNoticeKey =
      ValueKey<String>('settings-hwid-error-notice');
  static const Key checkUpdateButtonKey =
      ValueKey<String>('settings-check-update');
  static const Key downloadUpdateButtonKey =
      ValueKey<String>('settings-download-update');
  static const Key updateCardKey = ValueKey<String>('settings-update-card');
  static const Key zapretUpdateButtonKey =
      ValueKey<String>('settings-zapret-update');
  static const Key zapretRollbackButtonKey =
      ValueKey<String>('settings-zapret-rollback');
  static const Key zapretErrorNoticeKey =
      ValueKey<String>('settings-zapret-error-notice');
  static const Key mtuFieldKey = ValueKey<String>('settings-mtu-field');
  static const Key bootstrapDnsFieldKey =
      ValueKey<String>('settings-bootstrap-dns-field');
  static const Key advancedApplyButtonKey =
      ValueKey<String>('settings-advanced-apply');
  static const Key pinLastWorkingIpSwitchKey =
      ValueKey<String>('settings-pin-last-ip');
  static const Key streamerModeSwitchKey =
      ValueKey<String>('settings-streamer-mode');
  static const Key crashReportsSwitchKey =
      ValueKey<String>('settings-crash-reports');
  static const Key backupIncludeSecretsSwitchKey =
      ValueKey<String>('settings-backup-include-secrets');
  static const Key backupExportButtonKey =
      ValueKey<String>('settings-backup-export');
  static const Key backupImportButtonKey =
      ValueKey<String>('settings-backup-import');
  static const Key backupErrorNoticeKey =
      ValueKey<String>('settings-backup-error-notice');
  static const Key backupResultNoticeKey =
      ValueKey<String>('settings-backup-result-notice');
  static const Key licensesButtonKey =
      ValueKey<String>('settings-licenses-btn');

  final bool autoLoadOnInit;
  final Future<void> Function(String installerPath)? launchInstaller;

  @override
  ConsumerState<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends ConsumerState<SettingsScreen> {
  late final TextEditingController _hotkeyController;
  late final TextEditingController _mtuController;
  late final TextEditingController _bootstrapDnsController;

  String? _mtuError;
  String? _bootstrapDnsError;
  bool _isCheckingUpdate = false;
  bool _isDownloadingUpdate = false;
  String? _updateCheckError;
  String? _hwidResetError;
  String? _zapretActionError;
  String? _dismissedZapretStateError;
  bool _backupIncludeSecrets = false;
  bool _isBackupBusy = false;
  String? _backupError;
  String? _backupResult;

  String? _nonEmptyError(String? value) {
    if (value == null) {
      return null;
    }
    final String trimmed = value.trim();
    return trimmed.isEmpty ? null : trimmed;
  }

  @override
  void initState() {
    super.initState();
    final pb.Settings initial = ref.read(settingsProvider).settings;
    _hotkeyController = TextEditingController(text: initial.globalHotkey);
    _mtuController = TextEditingController(
      text: (initial.mtu > 0 ? initial.mtu : 1420).toString(),
    );
    _bootstrapDnsController = TextEditingController(text: initial.bootstrapDns);

    if (widget.autoLoadOnInit) {
      Future<void>.microtask(_initialLoad);
    }
  }

  @override
  void dispose() {
    _hotkeyController.dispose();
    _mtuController.dispose();
    _bootstrapDnsController.dispose();
    super.dispose();
  }

  Future<void> _initialLoad() async {
    if (!mounted) {
      return;
    }
    try {
      await ref.read(connectionProvider.notifier).refreshSnapshot(
            includeServers: false,
            includeTimeline: false,
          );
      if (mounted) {
        _syncControllersFromSettings(ref.read(settingsProvider).settings);
      }
    } catch (_) {
      try {
        final pb.Settings loaded =
            await ref.read(settingsProvider.notifier).load();
        if (mounted) {
          _syncControllersFromSettings(loaded);
        }
      } catch (_) {
        // SettingsState captures errorMessage.
      }
    }
    if (!mounted) {
      return;
    }
    try {
      await ref.read(connectionProvider.notifier).performHello();
    } catch (_) {
      // Hello metadata is optional until daemon connects.
    }
  }

  void _syncControllersFromSettings(pb.Settings settings) {
    _hotkeyController.text = settings.globalHotkey;
    _mtuController.text = (settings.mtu > 0 ? settings.mtu : 1420).toString();
    _bootstrapDnsController.text = settings.bootstrapDns;
  }

  Future<void> _updateSettings(
    pb.Settings Function(pb.Settings current) transform,
  ) async {
    try {
      await ref.read(settingsProvider.notifier).updateSettings(transform);
    } catch (_) {
      // SettingsState captures errorMessage.
    }
  }

  Future<void> _saveGlobalHotkey() async {
    final String value = _hotkeyController.text.trim();
    await _updateSettings(
      (pb.Settings current) => current..globalHotkey = value,
    );
  }

  Future<void> _saveAdvancedFields() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final int? mtu = parseValidMtu(_mtuController.text);
    final String dns = _bootstrapDnsController.text.trim();
    final bool dnsOk = isValidBootstrapDns(dns);

    if (mtu == null || !dnsOk) {
      setState(() {
        _mtuError = mtu == null ? l10n.settingsMtuInvalid : null;
        _bootstrapDnsError = dnsOk ? null : l10n.settingsBootstrapDnsInvalid;
      });
      return;
    }

    setState(() {
      _mtuError = null;
      _bootstrapDnsError = null;
    });

    await _updateSettings(
      (pb.Settings current) => current
        ..mtu = mtu
        ..bootstrapDns = dns,
    );
  }

  Future<void> _copyHwid(BuildContext context, String maskedHwid) {
    return copyMaskedHwidToClipboard(context, maskedHwid);
  }

  Future<void> _confirmAndResetHwid(
    BuildContext context,
    pb.SubscriptionInfo sub,
  ) async {
    if (sub.alwaysHwidEnabled) {
      return;
    }
    final bool confirmed = await showResetHwidConfirmSheet(context);
    if (!confirmed || !context.mounted) {
      return;
    }
    if (mounted) {
      setState(() {
        _hwidResetError = null;
      });
    }
    try {
      await ref
          .read(subscriptionProvider.notifier)
          .resetHwid(subscriptionId: sub.id, confirmed: true);
    } catch (err) {
      if (mounted) {
        setState(() {
          _hwidResetError = err.toString();
        });
      }
    }
  }

  Future<void> _checkAppUpdates() async {
    setState(() {
      _isCheckingUpdate = true;
      _updateCheckError = null;
    });
    try {
      await ref.read(connectionProvider.notifier).checkUpdate();
    } catch (err) {
      if (mounted) {
        setState(() {
          _updateCheckError = err.toString();
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _isCheckingUpdate = false;
        });
      }
    }
  }

  Future<void> _downloadAndInstallUpdate(AppLocalizations l10n) async {
    setState(() {
      _isDownloadingUpdate = true;
      _updateCheckError = null;
    });
    try {
      final pb.DownloadUpdateResponse resp =
          await ref.read(connectionProvider.notifier).downloadUpdate();
      final Future<void> Function(String) launcher =
          widget.launchInstaller ?? _defaultLaunchInstaller;
      await launcher(resp.installerPath);
    } catch (err) {
      if (mounted) {
        final String raw = err.toString();
        final bool isHashErr = raw.contains('SHA-256') ||
            raw.toLowerCase().contains('sha256') ||
            raw.toLowerCase().contains('verification failed');
        setState(() {
          _updateCheckError =
              isHashErr ? l10n.settingsUpdateIntegrityError : raw;
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _isDownloadingUpdate = false;
        });
      }
    }
  }

  Future<void> _defaultLaunchInstaller(String installerPath) async {
    if (installerPath.trim().isEmpty) {
      throw StateError('Путь к установщику пуст.');
    }
    if (Platform.isWindows) {
      await Process.start(
        installerPath,
        const <String>[],
        mode: ProcessStartMode.detached,
      );
    }
  }

  Future<void> _installOrUpdateZapret() async {
    setState(() {
      _zapretActionError = null;
      _dismissedZapretStateError = null;
    });
    try {
      await ref.read(zapretProvider.notifier).installOrUpdate();
    } catch (err) {
      if (mounted) {
        setState(() {
          _zapretActionError = err.toString();
        });
      }
    }
  }

  Future<void> _rollbackZapret() async {
    setState(() {
      _zapretActionError = null;
      _dismissedZapretStateError = null;
    });
    try {
      await ref.read(zapretProvider.notifier).rollback();
      if (mounted) {
        setState(() {
          _dismissedZapretStateError =
              _nonEmptyError(ref.read(zapretProvider).errorMessage);
        });
      }
    } catch (err) {
      if (mounted) {
        setState(() {
          _zapretActionError = err.toString();
        });
      }
    }
  }

  Future<void> _setStreamerMode(bool enabled) async {
    try {
      await ref.read(streamerModeProvider.notifier).setEnabled(enabled);
    } catch (_) {
      // SettingsState captures errorMessage.
    }
  }

  String _safeBackupErrorDetail(Object err) {
    if (err is EngineRpcException) {
      final String msg = err.message.trim();
      return msg.isNotEmpty ? msg : err.code.name;
    }
    if (err is FileSystemException) {
      return err.message;
    }
    return err.toString();
  }

  String _mapBackupParseError(
    AppLocalizations l10n,
    BackupParseException err,
  ) {
    switch (err.kind) {
      case BackupParseErrorKind.empty:
        return l10n.settingsBackupErrorEmpty;
      case BackupParseErrorKind.tooLarge:
        return l10n.settingsBackupErrorTooLarge;
      case BackupParseErrorKind.invalidUtf8:
      case BackupParseErrorKind.invalidJson:
        return l10n.settingsBackupErrorInvalidJson;
      case BackupParseErrorKind.unsupportedSchema:
        return l10n.settingsBackupErrorUnsupportedSchema;
      case BackupParseErrorKind.invalidFormat:
        return l10n.settingsBackupErrorInvalidFormat;
    }
  }

  String _buildBackupPreviewMessage(
    AppLocalizations l10n,
    SettingsBackupPreview preview,
  ) {
    return <String>[
      l10n.settingsBackupPreviewSchema(preview.schemaVersion),
      l10n.settingsBackupPreviewSettings(
        preview.hasSettings
            ? l10n.settingsBackupPreviewIncluded
            : l10n.settingsBackupPreviewNotIncluded,
      ),
      l10n.settingsBackupPreviewRules(
        preview.hasRules
            ? l10n.settingsBackupPreviewIncluded
            : l10n.settingsBackupPreviewNotIncluded,
      ),
      l10n.settingsBackupPreviewFavorites(preview.favoritesCount),
      l10n.settingsBackupPreviewSubscriptions(preview.subscriptionsCount),
      l10n.settingsBackupPreviewManualServers(preview.manualServersCount),
    ].join('\n');
  }

  Future<void> _exportBackup(AppLocalizations l10n) async {
    if (_isBackupBusy) {
      return;
    }
    setState(() {
      _isBackupBusy = true;
      _backupError = null;
      _backupResult = null;
    });
    try {
      final pb.ExportSettingsBackupResponse resp = await ref
          .read(engineClientProvider)
          .exportSettingsBackup(includeSecrets: _backupIncludeSecrets);
      final BackupFilePicker picker = ref.read(backupFilePickerProvider);
      final String? path = await picker.pickSaveJsonPath();
      if (path == null) {
        return;
      }
      await picker.writeFileBytes(path, resp.payload);
      if (!mounted) {
        return;
      }
      final String msg = l10n.settingsBackupExportSuccess;
      setState(() {
        _backupResult = msg;
      });
      ScaffoldMessenger.maybeOf(context)?.showSnackBar(
        SnackBar(content: Text(msg)),
      );
    } catch (err) {
      if (mounted) {
        setState(() {
          _backupError = l10n.settingsBackupErrorSaveFailed(
            _safeBackupErrorDetail(err),
          );
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _isBackupBusy = false;
        });
      }
    }
  }

  Future<void> _importBackup(AppLocalizations l10n) async {
    if (_isBackupBusy) {
      return;
    }
    setState(() {
      _isBackupBusy = true;
      _backupError = null;
      _backupResult = null;
    });
    try {
      final BackupFilePicker picker = ref.read(backupFilePickerProvider);
      final String? path = await picker.pickOpenJsonPath();
      if (path == null) {
        return;
      }
      final int sizeBytes = await picker.getFileSize(path);
      if (sizeBytes > kMaxSettingsBackupBytes) {
        if (mounted) {
          setState(() {
            _backupError = l10n.settingsBackupErrorTooLarge;
          });
        }
        return;
      }
      final List<int> bytes = await picker.readFileBytes(path);
      final SettingsBackupPreview preview = parseSettingsBackupPreview(
        bytes,
        reportedSizeBytes: sizeBytes,
      );
      if (!mounted) {
        return;
      }
      final bool? confirmed = await ConfirmSheet.show(
        context,
        title: l10n.settingsBackupImportConfirmTitle,
        message: _buildBackupPreviewMessage(l10n, preview),
        warningText: l10n.settingsBackupImportConfirmWarning,
        confirmLabel: l10n.settingsBackupImportConfirmButton,
        cancelLabel: l10n.actionCancel,
        isDestructive: false,
      );
      if (confirmed != true || !mounted) {
        return;
      }
      final pb.ImportSettingsBackupResponse resp =
          await ref.read(engineClientProvider).importSettingsBackup(bytes);
      try {
        await ref.read(connectionProvider.notifier).refreshSnapshot(
              includeServers: true,
              includeTimeline: false,
            );
      } catch (_) {
        // Snapshot refresh failure does not undo the completed import.
      }
      if (!mounted) {
        return;
      }
      _syncControllersFromSettings(ref.read(settingsProvider).settings);
      final String msg = l10n.settingsBackupImportSuccess(
        resp.subscriptionsImported,
        resp.manualServersImported,
      );
      setState(() {
        _backupResult = msg;
      });
      ScaffoldMessenger.maybeOf(context)?.showSnackBar(
        SnackBar(content: Text(msg)),
      );
    } on BackupParseException catch (err) {
      if (mounted) {
        setState(() {
          _backupError = _mapBackupParseError(l10n, err);
        });
      }
    } catch (err) {
      if (mounted) {
        setState(() {
          _backupError = l10n.settingsBackupErrorImportFailed(
            _safeBackupErrorDetail(err),
          );
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _isBackupBusy = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.listen<pb.Settings>(
      settingsProvider.select((SettingsState s) => s.settings),
      (pb.Settings? prev, pb.Settings next) {
        if (prev?.globalHotkey != next.globalHotkey) {
          _hotkeyController.text = next.globalHotkey;
        }
        if (prev?.mtu != next.mtu) {
          _mtuController.text = (next.mtu > 0 ? next.mtu : 1420).toString();
        }
        if (prev?.bootstrapDns != next.bootstrapDns) {
          _bootstrapDnsController.text = next.bootstrapDns;
        }
      },
    );

    final SettingsState settingsState = ref.watch(settingsProvider);
    final pb.Settings settings = settingsState.settings;
    final SubscriptionState subscriptionState = ref.watch(subscriptionProvider);
    final pb.SubscriptionInfo? sub = subscriptionState.subscription;
    final ConnectionViewState connState = ref.watch(connectionProvider);
    final ZapretState zapretState = ref.watch(zapretProvider);
    final bool streamerMode = ref.watch(streamerModeProvider);

    final String? hwidError = _nonEmptyError(_hwidResetError) ??
        _nonEmptyError(subscriptionState.errorMessage);
    final String? stateZapretError = _nonEmptyError(zapretState.errorMessage);
    final String? effectiveStateZapretError = stateZapretError != null &&
            stateZapretError == _dismissedZapretStateError
        ? null
        : stateZapretError;
    final String? zapretError =
        _nonEmptyError(_zapretActionError) ?? effectiveStateZapretError;

    final pb.WatchdogPowerProfile watchdogProfile = settings.watchdogProfile ==
            pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_UNSPECIFIED
        ? pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_AUTO
        : settings.watchdogProfile;

    final pb.Ipv6Policy ipv6Policy =
        settings.ipv6Policy == pb.Ipv6Policy.IPV6_POLICY_UNSPECIFIED
            ? pb.Ipv6Policy.IPV6_POLICY_BLOCK
            : settings.ipv6Policy;

    final int intervalHours = settings.autoUpdateIntervalHours > 0
        ? settings.autoUpdateIntervalHours
        : 12;
    final List<int> intervalChoices = <int>{
      ...kAutoUpdateIntervalChoices,
      intervalHours,
    }.toList(growable: false)
      ..sort();

    return Material(
      color: palette.bg,
      child: ListView(
        padding: const EdgeInsets.all(AppTokens.space16),
        children: <Widget>[
          Text(
            l10n.navSettings,
            style: textTheme.headlineSmall?.copyWith(color: palette.text),
          ),
          if (settingsState.errorMessage != null &&
              settingsState.errorMessage!.isNotEmpty) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            InlineNotice(
              title: l10n.homeErrorPrefix(settingsState.errorMessage!),
            ),
          ],
          const SizedBox(height: AppTokens.space12),
          _buildGeneralSection(l10n, palette, textTheme, settings),
          const SizedBox(height: AppTokens.space12),
          _buildConnectionSection(
            l10n,
            palette,
            textTheme,
            settings,
            watchdogProfile,
            ipv6Policy,
          ),
          const SizedBox(height: AppTokens.space12),
          _buildSubscriptionsSection(
            context,
            l10n,
            palette,
            textTheme,
            sub,
            intervalHours,
            intervalChoices,
            hwidError,
          ),
          const SizedBox(height: AppTokens.space12),
          _buildUpdatesSection(
            context,
            l10n,
            palette,
            textTheme,
            connState,
            zapretState,
            zapretError,
          ),
          const SizedBox(height: AppTokens.space12),
          _buildAdvancedSection(context, l10n, palette, textTheme, settings),
          const SizedBox(height: AppTokens.space12),
          _buildPrivacySection(
            l10n,
            palette,
            textTheme,
            settings,
            streamerMode,
          ),
          const SizedBox(height: AppTokens.space12),
          _buildBackupSection(l10n, palette, textTheme),
          const SizedBox(height: AppTokens.space12),
          _buildAboutSection(context, l10n, palette, textTheme, connState),
        ],
      ),
    );
  }

  Widget _buildGeneralSection(
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.Settings settings,
  ) {
    final ThemeMode activeThemeMode = ref.watch(themeModeProvider);
    final List<(Key, String, ThemeMode)> themeChoices =
        <(Key, String, ThemeMode)>[
      (
        SettingsScreen.themeSystemChipKey,
        l10n.settingsThemeSystem,
        ThemeMode.system,
      ),
      (
        SettingsScreen.themeDarkChipKey,
        l10n.settingsThemeDark,
        ThemeMode.dark,
      ),
      (
        SettingsScreen.themeLightChipKey,
        l10n.settingsThemeLight,
        ThemeMode.light,
      ),
    ];

    return SectionCard(
      key: SettingsScreen.generalSectionKey,
      title: l10n.settingsSectionGeneral,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(
            l10n.settingsThemeTitle,
            style: textTheme.labelLarge?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space8),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              for (final (Key chipKey, String label, ThemeMode mode)
                  in themeChoices)
                ChoiceChip(
                  key: chipKey,
                  label: Text(label),
                  selected: activeThemeMode == mode,
                  onSelected: (_) => unawaited(
                    ref.read(themeModeProvider.notifier).setThemeMode(mode),
                  ),
                ),
            ],
          ),
          const SizedBox(height: AppTokens.space12),
          SwitchListTile(
            key: SettingsScreen.autoconnectBootSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: settings.autoconnectOnOsBoot,
            onChanged: (bool value) => unawaited(
              _updateSettings(
                (pb.Settings c) => c..autoconnectOnOsBoot = value,
              ),
            ),
            title: Text(l10n.settingsAutoconnectBoot),
          ),
          SwitchListTile(
            key: SettingsScreen.autoconnectLaunchSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: settings.autoconnectOnAppLaunch,
            onChanged: (bool value) => unawaited(
              _updateSettings(
                (pb.Settings c) => c..autoconnectOnAppLaunch = value,
              ),
            ),
            title: Text(l10n.settingsAutoconnectLaunch),
          ),
          SwitchListTile(
            key: SettingsScreen.minimizeToTraySwitchKey,
            contentPadding: EdgeInsets.zero,
            value: settings.minimizeToTray,
            onChanged: (bool value) => unawaited(
              _updateSettings(
                (pb.Settings c) => c..minimizeToTray = value,
              ),
            ),
            title: Text(l10n.settingsMinimizeToTray),
          ),
          const SizedBox(height: AppTokens.space8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Expanded(
                child: TextField(
                  key: SettingsScreen.globalHotkeyFieldKey,
                  controller: _hotkeyController,
                  onSubmitted: (_) => unawaited(_saveGlobalHotkey()),
                  decoration: InputDecoration(
                    labelText: l10n.settingsGlobalHotkey,
                    hintText: l10n.settingsGlobalHotkeyHint,
                  ),
                ),
              ),
              const SizedBox(width: AppTokens.space8),
              OutlinedButton(
                key: SettingsScreen.globalHotkeySaveKey,
                onPressed: () => unawaited(_saveGlobalHotkey()),
                child: Text(l10n.settingsApplyButton),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildConnectionSection(
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.Settings settings,
    pb.WatchdogPowerProfile watchdogProfile,
    pb.Ipv6Policy ipv6Policy,
  ) {
    final List<(String, pb.WatchdogPowerProfile)> watchdogChoices =
        <(String, pb.WatchdogPowerProfile)>[
      (
        l10n.settingsWatchdogAuto,
        pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_AUTO,
      ),
      (
        l10n.settingsWatchdogNormal,
        pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_NORMAL,
      ),
      (
        l10n.settingsWatchdogEco,
        pb.WatchdogPowerProfile.WATCHDOG_POWER_PROFILE_ECO,
      ),
    ];

    final List<(String, pb.Ipv6Policy)> ipv6Choices = <(String, pb.Ipv6Policy)>[
      (l10n.settingsIpv6Block, pb.Ipv6Policy.IPV6_POLICY_BLOCK),
      (l10n.settingsIpv6RouteViaTun, pb.Ipv6Policy.IPV6_POLICY_ROUTE_VIA_TUN),
      (l10n.settingsIpv6Direct, pb.Ipv6Policy.IPV6_POLICY_DIRECT),
    ];

    return SectionCard(
      key: SettingsScreen.connectionSectionKey,
      title: l10n.settingsSectionConnection,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(
            l10n.settingsTransport,
            style: textTheme.labelLarge?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space8),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: [
              for (final (label, mode) in [
                (l10n.transportTun, pb.TransportMode.TRANSPORT_MODE_TUN),
                (l10n.transportProxy, pb.TransportMode.TRANSPORT_MODE_SYSTEM_PROXY),
              ])
                ChoiceChip(
                  label: Text(label),
                  selected: settings.transportMode == mode ||
                      (mode == pb.TransportMode.TRANSPORT_MODE_TUN &&
                          settings.transportMode == pb.TransportMode.TRANSPORT_MODE_UNSPECIFIED),
                  onSelected: (selected) {
                    if (selected) {
                      unawaited(_updateSettings((c) => c..transportMode = mode));
                    }
                  },
                ),
            ],
          ),
          const SizedBox(height: AppTokens.space8),
          Text(
            l10n.settingsTransportHint,
            style: textTheme.bodySmall?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space12),
          Text(
            l10n.settingsWatchdogProfile,
            style: textTheme.labelLarge?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space8),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              for (final (String label, pb.WatchdogPowerProfile profile)
                  in watchdogChoices)
                ChoiceChip(
                  label: Text(label),
                  selected: watchdogProfile == profile,
                  onSelected: (_) => unawaited(
                    _updateSettings(
                      (pb.Settings c) => c..watchdogProfile = profile,
                    ),
                  ),
                ),
            ],
          ),
          const SizedBox(height: AppTokens.space12),
          Text(
            l10n.settingsIpv6Policy,
            style: textTheme.labelLarge?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space8),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              for (final (String label, pb.Ipv6Policy policy) in ipv6Choices)
                ChoiceChip(
                  label: Text(label),
                  selected: ipv6Policy == policy,
                  onSelected: (_) => unawaited(
                    _updateSettings(
                      (pb.Settings c) => c..ipv6Policy = policy,
                    ),
                  ),
                ),
            ],
          ),
          const SizedBox(height: AppTokens.space8),
          SwitchListTile(
            key: SettingsScreen.allowLanSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: settings.allowLanAccess,
            onChanged: (bool value) => unawaited(
              _updateSettings(
                (pb.Settings c) => c..allowLanAccess = value,
              ),
            ),
            title: Text(l10n.settingsAllowLan),
          ),
        ],
      ),
    );
  }

  Widget _buildSubscriptionsSection(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.SubscriptionInfo? sub,
    int intervalHours,
    List<int> intervalChoices,
    String? hwidError,
  ) {
    return SectionCard(
      key: SettingsScreen.subscriptionsSectionKey,
      title: l10n.settingsSectionSubscriptions,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          const SubscriptionManager(),
          const SizedBox(height: AppTokens.space12),
          Align(
            alignment: Alignment.centerLeft,
            child: OutlinedButton(
              key: SettingsScreen.addSubscriptionWizardButtonKey,
              onPressed: () =>
                  GoRouter.maybeOf(context)?.go(AppRoutes.onboarding),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  const Icon(Icons.add_link, size: 18),
                  const SizedBox(width: AppTokens.space8),
                  Flexible(
                    child: Text(l10n.settingsAddSubscriptionWizard),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          DropdownButtonFormField<int>(
            key: SettingsScreen.updateIntervalDropdownKey,
            initialValue: intervalHours,
            dropdownColor: palette.surface,
            decoration: InputDecoration(
              labelText: l10n.settingsUpdateInterval,
            ),
            onChanged: (int? nextHours) {
              if (nextHours != null) {
                unawaited(
                  _updateSettings(
                    (pb.Settings c) => c..autoUpdateIntervalHours = nextHours,
                  ),
                );
              }
            },
            items: intervalChoices
                .map(
                  (int hours) => DropdownMenuItem<int>(
                    value: hours,
                    child: Text(l10n.settingsUpdateIntervalHours(hours)),
                  ),
                )
                .toList(growable: false),
          ),
          const SizedBox(height: AppTokens.space16),
          _buildHwidBlock(context, l10n, palette, textTheme, sub),
          if (hwidError != null) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            InlineNotice(
              key: SettingsScreen.hwidErrorNoticeKey,
              title: l10n.homeErrorPrefix(hwidError),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildUpdatesSection(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ConnectionViewState connState,
    ZapretState zapretState,
    String? zapretError,
  ) {
    return SectionCard(
      key: SettingsScreen.updatesSectionKey,
      title: l10n.settingsSectionUpdates,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              FilledButton.icon(
                key: SettingsScreen.checkUpdateButtonKey,
                onPressed: (_isCheckingUpdate || _isDownloadingUpdate)
                    ? null
                    : _checkAppUpdates,
                icon: const Icon(Icons.system_update_alt, size: 18),
                label: Text(l10n.settingsCheckAppUpdates),
              ),
            ],
          ),
          if (connState.updateInfo != null) ...<Widget>[
            const SizedBox(height: AppTokens.space8),
            _buildUpdateSummary(
              l10n,
              palette,
              textTheme,
              connState.updateInfo!,
            ),
          ],
          if (_updateCheckError != null) ...<Widget>[
            const SizedBox(height: AppTokens.space8),
            Text(
              l10n.homeErrorPrefix(_updateCheckError!),
              style: textTheme.bodySmall?.copyWith(color: palette.danger),
            ),
          ],
          const SizedBox(height: AppTokens.space16),
          Divider(color: palette.outline, height: AppTokens.outlineWidth),
          const SizedBox(height: AppTokens.space12),
          Text(
            l10n.settingsZapretPackageTitle,
            style: textTheme.titleMedium?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space4),
          Text(
            zapretState.status.installed
                ? l10n.settingsZapretVersion(zapretState.status.version)
                : l10n.settingsZapretNotInstalled,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
          const SizedBox(height: AppTokens.space8),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              OutlinedButton(
                key: SettingsScreen.zapretUpdateButtonKey,
                onPressed: zapretState.isLoading
                    ? null
                    : () => unawaited(_installOrUpdateZapret()),
                child: Text(l10n.settingsZapretUpdateButton),
              ),
              if (zapretState.status.rollbackAvailable)
                OutlinedButton(
                  key: SettingsScreen.zapretRollbackButtonKey,
                  onPressed: zapretState.isLoading
                      ? null
                      : () => unawaited(_rollbackZapret()),
                  child: Text(l10n.settingsZapretRollbackButton),
                ),
              if (GoRouter.maybeOf(context) != null)
                TextButton(
                  onPressed: () => context.go(AppRoutes.zapret),
                  child: Text(l10n.navZapret),
                ),
            ],
          ),
          if (zapretError != null) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            InlineNotice(
              key: SettingsScreen.zapretErrorNoticeKey,
              title: l10n.homeErrorPrefix(zapretError),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildAdvancedSection(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.Settings settings,
  ) {
    return Material(
      color: palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: Theme(
        data: Theme.of(context).copyWith(
          dividerColor: Colors.transparent,
        ),
        child: ExpansionTile(
          key: SettingsScreen.advancedExpansionKey,
          initiallyExpanded: false,
          title: Text(
            l10n.settingsSectionAdvanced,
            style: textTheme.titleMedium?.copyWith(color: palette.text),
          ),
          subtitle: Text(
            l10n.settingsAdvancedSubtitle,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
          childrenPadding: const EdgeInsets.fromLTRB(
            AppTokens.space16,
            0,
            AppTokens.space16,
            AppTokens.space16,
          ),
          children: <Widget>[
            TextField(
              key: SettingsScreen.mtuFieldKey,
              controller: _mtuController,
              keyboardType: TextInputType.number,
              onChanged: (_) {
                if (_mtuError != null) {
                  setState(() {
                    _mtuError = null;
                  });
                }
              },
              decoration: InputDecoration(
                labelText: l10n.settingsMtuLabel,
                errorText: _mtuError,
              ),
            ),
            const SizedBox(height: AppTokens.space12),
            TextField(
              key: SettingsScreen.bootstrapDnsFieldKey,
              controller: _bootstrapDnsController,
              onChanged: (_) {
                if (_bootstrapDnsError != null) {
                  setState(() {
                    _bootstrapDnsError = null;
                  });
                }
              },
              decoration: InputDecoration(
                labelText: l10n.settingsBootstrapDnsLabel,
                hintText: l10n.settingsBootstrapDnsHint,
                errorText: _bootstrapDnsError,
              ),
            ),
            const SizedBox(height: AppTokens.space12),
            SwitchListTile(
              key: SettingsScreen.pinLastWorkingIpSwitchKey,
              contentPadding: EdgeInsets.zero,
              value: settings.pinLastWorkingIp,
              onChanged: (bool value) => unawaited(
                _updateSettings(
                  (pb.Settings c) => c..pinLastWorkingIp = value,
                ),
              ),
              title: Text(l10n.settingsPinLastWorkingIp),
              subtitle: Text(
                l10n.settingsPinLastWorkingIpSubtitle,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            ),
            const SizedBox(height: AppTokens.space8),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton(
                key: SettingsScreen.advancedApplyButtonKey,
                onPressed: () => unawaited(_saveAdvancedFields()),
                child: Text(l10n.settingsApplyButton),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildPrivacySection(
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.Settings settings,
    bool streamerMode,
  ) {
    return SectionCard(
      key: SettingsScreen.privacySectionKey,
      title: l10n.settingsSectionPrivacy,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          SwitchListTile(
            key: SettingsScreen.streamerModeSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: streamerMode,
            onChanged: (bool value) => unawaited(_setStreamerMode(value)),
            title: Text(l10n.settingsStreamerMode),
            subtitle: Text(
              l10n.settingsStreamerModeSubtitle,
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
            ),
          ),
          SwitchListTile(
            key: SettingsScreen.crashReportsSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: settings.crashReportsEnabled,
            onChanged: (bool value) => unawaited(
              _updateSettings(
                (pb.Settings c) => c..crashReportsEnabled = value,
              ),
            ),
            title: Text(l10n.settingsCrashReports),
            subtitle: Text(
              l10n.settingsCrashReportsSubtitle,
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
            ),
          ),
          const SizedBox(height: AppTokens.space8),
          Row(
            children: <Widget>[
              Icon(
                Icons.verified_user_outlined,
                size: 18,
                color: palette.accent,
              ),
              const SizedBox(width: AppTokens.space8),
              Expanded(
                child: Text(
                  l10n.settingsLogMaskingTitle,
                  style: textTheme.bodyMedium?.copyWith(color: palette.text),
                ),
              ),
              Text(
                l10n.settingsLogMaskingAlwaysOn,
                style:
                    textTheme.labelMedium?.copyWith(color: palette.accentText),
              ),
            ],
          ),
          const SizedBox(height: AppTokens.space8),
          Text(
            l10n.settingsLocationUrlNote,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
        ],
      ),
    );
  }

  Widget _buildBackupSection(
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
  ) {
    return SectionCard(
      key: SettingsScreen.backupSectionKey,
      title: l10n.settingsSectionBackup,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          SwitchListTile(
            key: SettingsScreen.backupIncludeSecretsSwitchKey,
            contentPadding: EdgeInsets.zero,
            value: _backupIncludeSecrets,
            onChanged: _isBackupBusy
                ? null
                : (bool value) {
                    setState(() {
                      _backupIncludeSecrets = value;
                    });
                  },
            title: Text(l10n.settingsBackupIncludeSecretsTitle),
            subtitle: Text(
              l10n.settingsBackupIncludeSecretsWarning,
              style: textTheme.bodySmall?.copyWith(
                color: _backupIncludeSecrets ? palette.warnText : palette.textDim,
              ),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              OutlinedButton.icon(
                key: SettingsScreen.backupExportButtonKey,
                onPressed: _isBackupBusy ? null : () => unawaited(_exportBackup(l10n)),
                icon: const Icon(Icons.upload_file_outlined, size: 18),
                label: Text(l10n.settingsBackupExportButton),
              ),
              OutlinedButton.icon(
                key: SettingsScreen.backupImportButtonKey,
                onPressed: _isBackupBusy ? null : () => unawaited(_importBackup(l10n)),
                icon: const Icon(Icons.download_outlined, size: 18),
                label: Text(l10n.settingsBackupImportButton),
              ),
            ],
          ),
          if (_backupResult != null) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            DecoratedBox(
              key: SettingsScreen.backupResultNoticeKey,
              decoration: BoxDecoration(
                color: palette.surfaceHi,
                borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                border: Border.all(
                  color: palette.outline,
                  width: AppTokens.outlineWidth,
                ),
              ),
              child: Padding(
                padding: const EdgeInsets.all(AppTokens.space12),
                child: Row(
                  children: <Widget>[
                    Icon(
                      Icons.check_circle_outline,
                      size: 18,
                      color: palette.accent,
                    ),
                    const SizedBox(width: AppTokens.space8),
                    Expanded(
                      child: Text(
                        _backupResult!,
                        style: textTheme.bodySmall?.copyWith(
                          color: palette.accentText,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
          if (_backupError != null) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            InlineNotice(
              key: SettingsScreen.backupErrorNoticeKey,
              title: _backupError!,
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildAboutSection(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ConnectionViewState connState,
  ) {
    final pb.HelloResponse? hello = connState.helloInfo;
    String resolveVersion(String? raw) {
      final String trimmed = raw?.trim() ?? '';
      return trimmed.isNotEmpty ? trimmed : l10n.settingsVersionUnknown;
    }

    Widget buildSubVersion(String label) {
      return Text(
        label,
        style: AppTokens.tabularFigures(
          (textTheme.bodySmall ?? const TextStyle())
              .copyWith(color: palette.textDim),
        ),
      );
    }

    return SectionCard(
      key: SettingsScreen.aboutSectionKey,
      title: l10n.settingsSectionAbout,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(
            l10n.settingsAppVersionLabel(kAppVersion),
            style: AppTokens.tabularFigures(
              (textTheme.bodyMedium ?? const TextStyle())
                  .copyWith(color: palette.text),
            ),
          ),
          const SizedBox(height: AppTokens.space4),
          buildSubVersion(
            l10n.settingsEngineVersionLabel(
                resolveVersion(hello?.engineVersion)),
          ),
          const SizedBox(height: AppTokens.space4),
          buildSubVersion(
            l10n.settingsXrayVersionLabel(resolveVersion(hello?.xrayVersion)),
          ),
          const SizedBox(height: AppTokens.space4),
          buildSubVersion(
            l10n.settingsLibxrayVersionLabel(
              resolveVersion(hello?.libxrayVersion),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          Align(
            alignment: Alignment.centerLeft,
            child: OutlinedButton(
              key: SettingsScreen.licensesButtonKey,
              onPressed: () {
                showLicensePage(
                  context: context,
                  applicationName: l10n.appTitle,
                  applicationVersion: kAppVersion,
                );
              },
              child: Text(l10n.settingsLicensesButton),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildHwidBlock(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.SubscriptionInfo? sub,
  ) {
    if (sub == null) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(
            l10n.settingsNoSubscriptionHwid,
            style: textTheme.bodySmall?.copyWith(color: palette.textDim),
          ),
          const SizedBox(height: AppTokens.space8),
          Align(
            alignment: Alignment.centerLeft,
            child: OutlinedButton(
              key: SettingsScreen.resetHwidButtonKey,
              onPressed: null,
              child: Text(l10n.subscriptionResetHwidButton),
            ),
          ),
        ],
      );
    }

    final pb.HwidInfo hwid = sub.hwid;
    final bool resetLocked = sub.alwaysHwidEnabled;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surfaceHi,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(
              l10n.subscriptionDeviceSectionTitle,
              style: textTheme.titleMedium?.copyWith(color: palette.text),
            ),
            const SizedBox(height: AppTokens.space8),
            if (hwid.deviceModel.isNotEmpty)
              Text(
                '${l10n.deviceModelLabel}: ${hwid.deviceModel}',
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            if (hwid.deviceOs.isNotEmpty)
              Text(
                '${l10n.deviceOsLabel}: ${hwid.deviceOs}',
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            if (hwid.maskedHwid.isNotEmpty)
              Text(
                '${l10n.deviceHwidLabel}: ${hwid.maskedHwid}',
                style: AppTokens.tabularFigures(
                  (textTheme.bodyMedium ?? const TextStyle())
                      .copyWith(color: palette.text),
                ),
              ),
            if (resetLocked) ...<Widget>[
              const SizedBox(height: AppTokens.space8),
              Row(
                key: SettingsScreen.hwidLockedNoticeKey,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Icon(
                    Icons.lock_outline,
                    size: 16,
                    color: palette.warn,
                  ),
                  const SizedBox(width: AppTokens.space8),
                  Expanded(
                    child: Text(
                      l10n.settingsHwidLockedNote,
                      style: textTheme.bodySmall
                          ?.copyWith(color: palette.warnText),
                    ),
                  ),
                ],
              ),
            ],
            const SizedBox(height: AppTokens.space12),
            Wrap(
              spacing: AppTokens.space8,
              runSpacing: AppTokens.space8,
              children: <Widget>[
                if (hwid.maskedHwid.isNotEmpty)
                  OutlinedButton.icon(
                    key: SettingsScreen.copyHwidButtonKey,
                    onPressed: () =>
                        unawaited(_copyHwid(context, hwid.maskedHwid)),
                    icon: const Icon(Icons.copy_outlined, size: 16),
                    label: Text(l10n.copyHwidLabel),
                  ),
                OutlinedButton(
                  key: SettingsScreen.resetHwidButtonKey,
                  onPressed: resetLocked
                      ? null
                      : () => unawaited(_confirmAndResetHwid(context, sub)),
                  child: Text(l10n.subscriptionResetHwidButton),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildUpdateSummary(
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.CheckUpdateResponse info,
  ) {
    if (!info.updateAvailable) {
      return Text(
        l10n.settingsAppUpToDate(
          info.currentVersion.isNotEmpty ? info.currentVersion : kAppVersion,
        ),
        style: textTheme.bodySmall?.copyWith(color: palette.accentText),
      );
    }
    return Container(
      key: SettingsScreen.updateCardKey,
      padding: const EdgeInsets.all(AppTokens.space12),
      decoration: BoxDecoration(
        color: palette.surfaceHi,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.settingsAppUpdateAvailable(info.latestVersion),
            style: textTheme.bodyMedium?.copyWith(color: palette.info),
          ),
          if (info.changelog.trim().isNotEmpty) ...<Widget>[
            const SizedBox(height: AppTokens.space4),
            Text(
              info.changelog.trim(),
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
            ),
          ],
          const SizedBox(height: AppTokens.space12),
          FilledButton.icon(
            key: SettingsScreen.downloadUpdateButtonKey,
            onPressed: (_isDownloadingUpdate || _isCheckingUpdate)
                ? null
                : () => _downloadAndInstallUpdate(l10n),
            icon: const Icon(Icons.download_for_offline_outlined, size: 18),
            label: Text(
              _isDownloadingUpdate
                  ? l10n.settingsDownloadingUpdate
                  : l10n.settingsDownloadAndInstallUpdate,
            ),
          ),
        ],
      ),
    );
  }
}
