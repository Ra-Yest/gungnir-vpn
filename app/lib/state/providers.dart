import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../core/desktop/backup_file_picker.dart';
import '../core/desktop/window_bounds_store.dart';
import '../data/engine_client/engine_client.dart';
import '../data/engine_client/sim_engine_client.dart';
import '../data/reasons/reasons_repository.dart';
import '../domain/reason_entry.dart';
import 'connection_notifier.dart';
import 'diagnostics_timeline_notifier.dart';
import 'servers_notifier.dart';
import 'settings_rules_notifier.dart';
import 'speed_history.dart';
import 'subscription_notifier.dart';
import 'theme_mode_notifier.dart';
import 'zapret_notifier.dart';

export 'connection_notifier.dart';
export 'diagnostics_timeline_notifier.dart';
export 'servers_notifier.dart';
export 'settings_rules_notifier.dart';
export 'speed_history.dart';
export 'subscription_notifier.dart';
export 'theme_mode_notifier.dart';
export 'zapret_notifier.dart';

/// Wall-clock source used for time-sensitive UI telemetry (e.g. Watchdog TTL
/// and observation staleness). Overridable in tests for deterministic checks.
final Provider<DateTime Function()> clockProvider =
    Provider<DateTime Function()>((Ref ref) => DateTime.now);

/// Active [EngineClient] backing the entire Flutter UI.
///
/// Defaults to an in-memory [SimEngineClient] for widget/unit tests and is
/// overridden in `main.dart` with [PipeEngineClient] on Windows.
final Provider<EngineClient> engineClientProvider = Provider<EngineClient>(
  (Ref ref) {
    final SimEngineClient client = SimEngineClient();
    ref.onDispose(() {
      client.dispose();
    });
    return client;
  },
);

/// Repository loading `packages/gungnir_api/assets/reasons.ru.json`.
final Provider<ReasonsRepository> reasonsRepositoryProvider =
    Provider<ReasonsRepository>(
  (Ref ref) => ReasonsRepository(),
);

/// Asynchronously loads [ReasonsRepository] from the `gungnir_api` asset.
final FutureProvider<ReasonsRepository> reasonsCatalogProvider =
    FutureProvider<ReasonsRepository>((Ref ref) async {
  final ReasonsRepository repo = ref.watch(reasonsRepositoryProvider);
  await repo.load();
  return repo;
});

/// Resolves a [pb.ReasonCode] to its localized [ReasonEntry] with safe
/// fallback before async loading completes or for unknown wire values.
final ProviderFamily<ReasonEntry, pb.ReasonCode> reasonEntryProvider =
    Provider.family<ReasonEntry, pb.ReasonCode>(
  (Ref ref, pb.ReasonCode code) {
    final ReasonsRepository repo = ref.watch(reasonsRepositoryProvider);
    ref.watch(reasonsCatalogProvider);
    return repo.resolve(code);
  },
);

/// Connection FSM status, throughput, announcements, and update check state.
final NotifierProvider<ConnectionNotifier, ConnectionViewState>
    connectionProvider =
    NotifierProvider<ConnectionNotifier, ConnectionViewState>(
  ConnectionNotifier.new,
);

/// Rolling 60-sample speed history for the VPN and Direct sparklines.
final Provider<SpeedHistory> speedHistoryProvider = Provider<SpeedHistory>(
  (Ref ref) => ref.watch(
    connectionProvider.select((ConnectionViewState s) => s.speedHistory),
  ),
);

/// Server list, selection, favorites, search/filter, and batch ping state.
final NotifierProvider<ServersNotifier, ServersState> serversProvider =
    NotifierProvider<ServersNotifier, ServersState>(
  ServersNotifier.new,
);

/// Subscription metadata, quota/expiry state, and HWID controls.
final NotifierProvider<SubscriptionNotifier, SubscriptionState>
    subscriptionProvider =
    NotifierProvider<SubscriptionNotifier, SubscriptionState>(
  SubscriptionNotifier.new,
);

/// Application settings backed by `GetSettings` / `SetSettings`.
final NotifierProvider<SettingsNotifier, SettingsState> settingsProvider =
    NotifierProvider<SettingsNotifier, SettingsState>(
  SettingsNotifier.new,
);

/// Routing rules & `TestRoute` ("Почему так?") state.
final NotifierProvider<RulesNotifier, RulesState> rulesProvider =
    NotifierProvider<RulesNotifier, RulesState>(
  RulesNotifier.new,
);

/// Windows Zapret status, user exclusion list, auto-probe, and Discord cleaner.
final NotifierProvider<ZapretNotifier, ZapretState> zapretProvider =
    NotifierProvider<ZapretNotifier, ZapretState>(
  ZapretNotifier.new,
);

/// 6-step Diagnostics, Network Reset, and masked Diagnostics export state.
final NotifierProvider<DiagnosticsNotifier, DiagnosticsState>
    diagnosticsProvider =
    NotifierProvider<DiagnosticsNotifier, DiagnosticsState>(
  DiagnosticsNotifier.new,
);

/// FSM transition and Watchdog timeline journal state.
final NotifierProvider<TimelineNotifier, TimelineState> timelineProvider =
    NotifierProvider<TimelineNotifier, TimelineState>(
  TimelineNotifier.new,
);

/// Global Streamer Mode flag synced with [settingsProvider].
final NotifierProvider<StreamerModeNotifier, bool> streamerModeProvider =
    NotifierProvider<StreamerModeNotifier, bool>(
  StreamerModeNotifier.new,
);

/// Tracks whether first-run onboarding was already completed, skipped, or
/// auto-opened in this session so returning to Home never re-triggers redirect.
class OnboardingDismissedNotifier extends Notifier<bool> {
  @override
  bool build() => false;

  /// Marks onboarding as dismissed/handled for the current app session.
  void markDismissed() {
    state = true;
  }
}

/// Session-level gate preventing repeated auto-redirects to onboarding.
final NotifierProvider<OnboardingDismissedNotifier, bool>
    onboardingDismissedProvider =
    NotifierProvider<OnboardingDismissedNotifier, bool>(
  OnboardingDismissedNotifier.new,
);

/// Single-window display mode (`main` ↔ `flyout`) for the Windows desktop UI.
class WindowModeNotifier extends Notifier<WindowMode> {
  @override
  WindowMode build() => WindowMode.main;

  /// Updates the active [WindowMode].
  void setMode(WindowMode mode) {
    if (state != mode) {
      state = mode;
    }
  }
}

/// Active desktop window mode (`main` vs `flyout`).
final NotifierProvider<WindowModeNotifier, WindowMode> windowModeProvider =
    NotifierProvider<WindowModeNotifier, WindowMode>(
  WindowModeNotifier.new,
);

/// Action invoked by the flyout UI to expand back to the full `main` window.
///
/// Overridden in `main.dart` on Windows to call [DesktopShellCoordinator.showMainWindow].
final Provider<Future<void> Function()> openMainWindowProvider =
    Provider<Future<void> Function()>(
  (Ref ref) => () async {
    ref.read(windowModeProvider.notifier).setMode(WindowMode.main);
  },
);

/// Local storage backing [themeModeProvider].
///
/// Defaults to an in-memory store for widget/unit tests and is overridden in
/// `main.dart` with [FileThemeModeStore] to persist under `%LOCALAPPDATA%\GungnirVPN`.
final Provider<ThemeModeStore> themeModeStoreProvider =
    Provider<ThemeModeStore>(
  (Ref ref) => InMemoryThemeModeStore(),
);

/// Active Flutter UI [ThemeMode] (`ThemeMode.dark` by default).
final NotifierProvider<ThemeModeNotifier, ThemeMode> themeModeProvider =
    NotifierProvider<ThemeModeNotifier, ThemeMode>(
  ThemeModeNotifier.new,
);

/// Injectable file picker/I/O service for settings backup export and import.
final Provider<BackupFilePicker> backupFilePickerProvider =
    Provider<BackupFilePicker>(
  (Ref ref) => const Win32BackupFilePicker(),
);
