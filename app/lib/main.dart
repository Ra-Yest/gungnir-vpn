import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/desktop/desktop.dart';
import 'core/router/app_router.dart';
import 'core/theme/app_theme.dart';
import 'data/engine_client/engine_client.dart';
import 'data/engine_client/pipe_engine_client.dart';
import 'data/engine_client/sim_engine_client.dart';
import 'l10n/app_localizations.dart';
import 'state/providers.dart';

const bool _useSimClient = bool.fromEnvironment('GUNGNIR_USE_SIM');

/// Creates the platform [EngineClient] (`PipeEngineClient` on Windows unless
/// `GUNGNIR_USE_SIM=true` is passed).
EngineClient createDefaultEngineClient() {
  if (_useSimClient || !Platform.isWindows) {
    return SimEngineClient();
  }
  return PipeEngineClient();
}

/// Connects [PipeEngineClient] in the background without blocking startup if
/// the Windows daemon pipe is not yet available.
Future<void> bootstrapEngineClient(EngineClient client) async {
  if (client is PipeEngineClient) {
    try {
      await client.connectPipe();
    } catch (_) {
      // UI screens surface connection errors and allow manual retry.
    }
  }
}

/// Connects the engine client and synchronizes the desktop shell and core
/// providers (`connectionProvider`, `subscriptionProvider`, `serversProvider`,
/// `settingsProvider`, `zapretProvider`, `reasonsCatalogProvider`) once ready.
Future<void> bootstrapDesktopAndEngine(
  EngineClient client, {
  DesktopShellCoordinator? coordinator,
  ProviderContainer? container,
}) async {
  final ProviderContainer? effectiveContainer =
      container ?? coordinator?.container;
  effectiveContainer?.read(reasonsCatalogProvider);
  await bootstrapEngineClient(client);
  if (coordinator != null) {
    await coordinator.onEngineConnected();
    return;
  }
  if (effectiveContainer != null) {
    try {
      await effectiveContainer.read(connectionProvider.notifier).performHello();
    } catch (_) {
      // Optional handshake metadata; snapshot still populates state.
    }
    try {
      await effectiveContainer
          .read(connectionProvider.notifier)
          .refreshSnapshot();
    } catch (_) {
      // UI screens expose snapshot errors and allow manual retry.
    }
  }
}

Future<void> main([List<String> args = const <String>[]]) async {
  WidgetsFlutterBinding.ensureInitialized();

  final bool startMinimized = args.contains('--minimized');
  final EngineClient client = createDefaultEngineClient();
  final ProviderContainer container = ProviderContainer(
    overrides: <Override>[
      engineClientProvider.overrideWithValue(client),
    ],
  );

  DesktopShellCoordinator? desktopShell;
  if (Platform.isWindows) {
    desktopShell = DesktopShellCoordinator(container: container);
    await desktopShell.initialize(startMinimized: startMinimized);
  }

  unawaited(
    bootstrapDesktopAndEngine(
      client,
      coordinator: desktopShell,
      container: container,
    ),
  );

  runApp(
    UncontrolledProviderScope(
      container: container,
      child: const GungnirApp(),
    ),
  );
}

/// Root Flutter widget configured with the v1.0 Dark theme, Russian l10n,
/// and injectable [AppScreenBuilders] router (defaulting to real screens).
class GungnirApp extends StatefulWidget {
  const GungnirApp({
    super.key,
    this.builders = const AppScreenBuilders.production(),
    this.router,
  });

  final AppScreenBuilders builders;
  final GoRouter? router;

  @override
  State<GungnirApp> createState() => _GungnirAppState();
}

class _GungnirAppState extends State<GungnirApp> {
  GoRouter? _ownedRouter;

  @override
  void initState() {
    super.initState();
    if (widget.router == null) {
      _ownedRouter = createAppRouter(builders: widget.builders);
    }
  }

  @override
  void didUpdateWidget(covariant GungnirApp oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.router != null) {
      _ownedRouter?.dispose();
      _ownedRouter = null;
    } else {
      _ownedRouter ??= createAppRouter(builders: widget.builders);
    }
  }

  @override
  void dispose() {
    _ownedRouter?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final GoRouter effectiveRouter = widget.router ?? _ownedRouter!;

    return MaterialApp.router(
      debugShowCheckedModeBanner: false,
      onGenerateTitle: (BuildContext context) =>
          AppLocalizations.of(context).appTitle,
      theme: AppTheme.dark(),
      darkTheme: AppTheme.dark(),
      themeMode: ThemeMode.dark,
      locale: const Locale('ru'),
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      routerConfig: effectiveRouter,
    );
  }
}
