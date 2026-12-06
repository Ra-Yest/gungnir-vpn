import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../l10n/app_localizations.dart';
import '../../ui/screens/check/check.dart';
import '../../ui/screens/home/home.dart';
import '../../ui/screens/onboarding/onboarding.dart';
import '../../ui/screens/rules/rules.dart';
import '../../ui/screens/servers/servers.dart';
import '../../ui/screens/settings/settings.dart';
import '../../ui/screens/zapret/zapret.dart';
import '../theme/tokens.dart';

Widget _buildHomeScreen(BuildContext context) => const HomeScreen();
Widget _buildServersScreen(BuildContext context) => const ServersScreen();
Widget _buildRulesScreen(BuildContext context) => const RulesScreen();
Widget _buildZapretScreen(BuildContext context) => const ZapretScreen();
Widget _buildCheckScreen(BuildContext context) => const CheckScreen();
Widget _buildSettingsScreen(BuildContext context) => const SettingsScreen();
Widget _buildOnboardingScreen(BuildContext context) => const OnboardingScreen();

/// Signature for injectable screen builders accepted by [createAppRouter].
typedef AppScreenBuilder = Widget Function(BuildContext context);

/// Canonical application route paths.
abstract final class AppRoutes {
  static const String home = '/';
  static const String servers = '/servers';
  static const String rules = '/rules';
  static const String zapret = '/zapret';
  static const String diagnostics = '/diagnostics';
  static const String settings = '/settings';
  static const String onboarding = '/onboarding';
}

/// Injectable screen builders so router layout tests stay decoupled from
/// downstream Riverpod screens.
@immutable
class AppScreenBuilders {
  const AppScreenBuilders({
    this.home,
    this.servers,
    this.rules,
    this.zapret,
    this.diagnostics,
    this.settings,
    this.onboarding,
    this.splitHomeWithServers = false,
  });

  /// Production screen builders wired to all 7 real application screens.
  const AppScreenBuilders.production({
    this.splitHomeWithServers = false,
  })  : home = _buildHomeScreen,
        servers = _buildServersScreen,
        rules = _buildRulesScreen,
        zapret = _buildZapretScreen,
        diagnostics = _buildCheckScreen,
        settings = _buildSettingsScreen,
        onboarding = _buildOnboardingScreen;

  final AppScreenBuilder? home;
  final AppScreenBuilder? servers;
  final AppScreenBuilder? rules;
  final AppScreenBuilder? zapret;
  final AppScreenBuilder? diagnostics;
  final AppScreenBuilder? settings;
  final AppScreenBuilder? onboarding;

  /// When true and viewport width >= 900 px on the Home branch, displays
  /// [servers] in a secondary right-hand column alongside Home.
  final bool splitHomeWithServers;
}

/// Builds the [GoRouter] configured with a responsive desktop shell and
/// injectable screen builders.
GoRouter createAppRouter({
  AppScreenBuilders builders = const AppScreenBuilders(),
  String initialLocation = AppRoutes.home,
  GlobalKey<NavigatorState>? navigatorKey,
}) {
  return GoRouter(
    navigatorKey: navigatorKey,
    initialLocation: initialLocation,
    routes: <RouteBase>[
      GoRoute(
        path: AppRoutes.onboarding,
        builder: (BuildContext context, GoRouterState state) {
          final AppScreenBuilder? builder = builders.onboarding;
          if (builder != null) {
            return builder(context);
          }
          return _PlaceholderScreen(
            routeLabel: AppLocalizations.of(context).appTitle,
          );
        },
      ),
      StatefulShellRoute.indexedStack(
        builder: (
          BuildContext context,
          GoRouterState state,
          StatefulNavigationShell navigationShell,
        ) {
          return AppShell(
            navigationShell: navigationShell,
            serversSidePanelBuilder:
                builders.splitHomeWithServers ? builders.servers : null,
          );
        },
        branches: <StatefulShellBranch>[
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.home,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.home,
                    AppLocalizations.of(context).navHome,
                  );
                },
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.servers,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.servers,
                    AppLocalizations.of(context).navServers,
                  );
                },
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.rules,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.rules,
                    AppLocalizations.of(context).navRules,
                  );
                },
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.zapret,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.zapret,
                    AppLocalizations.of(context).navZapret,
                  );
                },
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.diagnostics,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.diagnostics,
                    AppLocalizations.of(context).navDiagnostics,
                  );
                },
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: AppRoutes.settings,
                builder: (BuildContext context, GoRouterState state) {
                  return _buildOrFallback(
                    context,
                    builders.settings,
                    AppLocalizations.of(context).navSettings,
                  );
                },
              ),
            ],
          ),
        ],
      ),
    ],
  );
}

Widget _buildOrFallback(
  BuildContext context,
  AppScreenBuilder? builder,
  String routeLabel,
) {
  if (builder != null) {
    return builder(context);
  }
  return _PlaceholderScreen(routeLabel: routeLabel);
}

class _PlaceholderScreen extends StatelessWidget {
  const _PlaceholderScreen({required this.routeLabel});

  final String routeLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Text(
          l10n.routePlaceholder(routeLabel),
          style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                color: palette.textDim,
              ),
          textAlign: TextAlign.center,
        ),
      ),
    );
  }
}

/// Responsive desktop navigation shell:
/// - Width >= 900 px: left [NavigationRail] + content area (and optional
///   two-column Servers panel when [serversSidePanelBuilder] is supplied).
/// - Width < 900 px: top navigation bar + content area.
class AppShell extends StatelessWidget {
  const AppShell({
    super.key,
    required this.navigationShell,
    this.serversSidePanelBuilder,
  });

  static const Key wideRailKey = ValueKey<String>('app-nav-rail');
  static const Key compactTopNavKey = ValueKey<String>('app-top-nav');

  final StatefulNavigationShell navigationShell;
  final AppScreenBuilder? serversSidePanelBuilder;

  void _selectBranch(int index) {
    navigationShell.goBranch(
      index,
      initialLocation: index == navigationShell.currentIndex,
    );
  }

  List<_NavItem> _destinations(AppLocalizations l10n) {
    return <_NavItem>[
      _NavItem(
        label: l10n.navHome,
        icon: Icons.shield_outlined,
        selectedIcon: Icons.shield,
      ),
      _NavItem(
        label: l10n.navServers,
        icon: Icons.dns_outlined,
        selectedIcon: Icons.dns,
      ),
      _NavItem(
        label: l10n.navRules,
        icon: Icons.rule_outlined,
        selectedIcon: Icons.rule,
      ),
      _NavItem(
        label: l10n.navZapret,
        icon: Icons.bolt_outlined,
        selectedIcon: Icons.bolt,
      ),
      _NavItem(
        label: l10n.navDiagnostics,
        icon: Icons.monitor_heart_outlined,
        selectedIcon: Icons.monitor_heart,
      ),
      _NavItem(
        label: l10n.navSettings,
        icon: Icons.settings_outlined,
        selectedIcon: Icons.settings,
      ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final List<_NavItem> items = _destinations(l10n);

    return Scaffold(
      backgroundColor: palette.bg,
      body: LayoutBuilder(
        builder: (BuildContext context, BoxConstraints constraints) {
          final bool isWide = constraints.maxWidth >= AppTokens.wideBreakpoint;
          if (isWide) {
            final bool showSplitServers = navigationShell.currentIndex == 0 &&
                serversSidePanelBuilder != null;
            return AppShellScope(
              hasSplitServersPanel: showSplitServers,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  _WideNavRail(
                    key: wideRailKey,
                    items: items,
                    selectedIndex: navigationShell.currentIndex,
                    onSelected: _selectBranch,
                  ),
                  VerticalDivider(
                    width: AppTokens.outlineWidth,
                    thickness: AppTokens.outlineWidth,
                    color: palette.outline,
                  ),
                  Expanded(child: navigationShell),
                  if (showSplitServers) ...<Widget>[
                    VerticalDivider(
                      width: AppTokens.outlineWidth,
                      thickness: AppTokens.outlineWidth,
                      color: palette.outline,
                    ),
                    SizedBox(
                      width: AppTokens.wideSplitPanelWidth,
                      child: serversSidePanelBuilder!(context),
                    ),
                  ],
                ],
              ),
            );
          }

          return AppShellScope(
            hasSplitServersPanel: false,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                _CompactTopNav(
                  key: compactTopNavKey,
                  items: items,
                  selectedIndex: navigationShell.currentIndex,
                  onSelected: _selectBranch,
                ),
                Expanded(child: navigationShell),
              ],
            ),
          );
        },
      ),
    );
  }
}

/// Exposes [AppShell] layout metadata to descendant screens so wide-screen
/// split panels do not duplicate when [AppShell] already renders one.
class AppShellScope extends InheritedWidget {
  const AppShellScope({
    super.key,
    required this.hasSplitServersPanel,
    required super.child,
  });

  final bool hasSplitServersPanel;

  static bool hasSplitServersOf(BuildContext context) {
    return context
            .dependOnInheritedWidgetOfExactType<AppShellScope>()
            ?.hasSplitServersPanel ??
        false;
  }

  @override
  bool updateShouldNotify(covariant AppShellScope oldWidget) {
    return oldWidget.hasSplitServersPanel != hasSplitServersPanel;
  }
}

class _NavItem {
  const _NavItem({
    required this.label,
    required this.icon,
    required this.selectedIcon,
  });

  final String label;
  final IconData icon;
  final IconData selectedIcon;
}

class _WideNavRail extends StatelessWidget {
  const _WideNavRail({
    super.key,
    required this.items,
    required this.selectedIndex,
    required this.onSelected,
  });

  final List<_NavItem> items;
  final int selectedIndex;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        return SingleChildScrollView(
          child: ConstrainedBox(
            constraints: BoxConstraints(
              minHeight: constraints.maxHeight,
            ),
            child: IntrinsicHeight(
              child: NavigationRail(
                minWidth: AppTokens.navRailWidth,
                backgroundColor: palette.surface,
                selectedIndex: selectedIndex,
                onDestinationSelected: onSelected,
                labelType: NavigationRailLabelType.all,
                destinations: items
                    .map(
                      (_NavItem item) => NavigationRailDestination(
                        icon: Icon(item.icon),
                        selectedIcon: Icon(item.selectedIcon),
                        label: Text(item.label),
                      ),
                    )
                    .toList(growable: false),
              ),
            ),
          ),
        );
      },
    );
  }
}

class _CompactTopNav extends StatelessWidget {
  const _CompactTopNav({
    super.key,
    required this.items,
    required this.selectedIndex,
    required this.onSelected,
  });

  final List<_NavItem> items;
  final int selectedIndex;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        border: Border(
          bottom: BorderSide(
            color: palette.outline,
            width: AppTokens.outlineWidth,
          ),
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppTokens.space4,
          vertical: AppTokens.space4,
        ),
        child: Row(
          children: List<Widget>.generate(items.length, (int index) {
            final _NavItem item = items[index];
            final bool isSelected = index == selectedIndex;
            final Color fg = isSelected ? palette.accentText : palette.textDim;
            return Expanded(
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 2),
                child: Tooltip(
                  message: item.label,
                  child: Semantics(
                    button: true,
                    selected: isSelected,
                    label: item.label,
                    child: InkWell(
                      onTap: () => onSelected(index),
                      borderRadius: BorderRadius.circular(AppTokens.space12),
                      child: AnimatedContainer(
                        duration: AppTokens.resolveMotionDuration(
                          context,
                          AppTokens.durationFast,
                        ),
                        curve: AppTokens.curveDefault,
                        constraints: const BoxConstraints(
                          minWidth: AppTokens.minTouchTarget,
                          minHeight: AppTokens.minTouchTarget,
                        ),
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppTokens.space4,
                          vertical: AppTokens.space4,
                        ),
                        decoration: BoxDecoration(
                          color: isSelected
                              ? palette.surfaceHi
                              : Colors.transparent,
                          borderRadius:
                              BorderRadius.circular(AppTokens.space12),
                          border: isSelected
                              ? Border.all(
                                  color: palette.outline,
                                  width: AppTokens.outlineWidth,
                                )
                              : null,
                        ),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: <Widget>[
                            Icon(
                              isSelected ? item.selectedIcon : item.icon,
                              size: 18,
                              color: fg,
                            ),
                            const SizedBox(height: 2),
                            FittedBox(
                              fit: BoxFit.scaleDown,
                              child: Text(
                                item.label,
                                maxLines: 1,
                                softWrap: false,
                                style: Theme.of(context)
                                    .textTheme
                                    .labelSmall
                                    ?.copyWith(
                                      fontSize: 11,
                                      height: 1.1,
                                      color: isSelected
                                          ? palette.text
                                          : palette.textDim,
                                    ),
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            );
          }),
        ),
      ),
    );
  }
}
