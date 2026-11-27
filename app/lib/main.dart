import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:window_manager/window_manager.dart';

import 'core/router/app_router.dart';
import 'core/theme/app_theme.dart';
import 'core/theme/tokens.dart';
import 'l10n/app_localizations.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  if (Platform.isWindows) {
    await windowManager.ensureInitialized();
    const WindowOptions windowOptions = WindowOptions(
      size: AppTokens.defaultWindowSize,
      minimumSize: AppTokens.minWindowSize,
      center: true,
    );
    await windowManager.waitUntilReadyToShow(windowOptions, () async {
      await windowManager.show();
      await windowManager.focus();
    });
  }

  runApp(
    const ProviderScope(
      child: GungnirApp(),
    ),
  );
}

/// Root Flutter widget configured with the v1.0 Dark theme, Russian l10n,
/// and injectable [AppScreenBuilders] router.
class GungnirApp extends StatefulWidget {
  const GungnirApp({
    super.key,
    this.builders = const AppScreenBuilders(),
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
