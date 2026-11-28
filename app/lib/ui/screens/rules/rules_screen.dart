import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import 'rules_helpers.dart';

/// Callback signature for selecting a Windows `.exe` file or directory path.
typedef WindowsPathPicker = Future<String?> Function();

/// Callback signature for reading plain text from the system clipboard.
typedef RulesClipboardReader = Future<String?> Function();

/// Routing rules screen implementing TDD v3.5 section 6.5.4:
/// - **Apps**: Windows `.exe` / directory rules (ADR-010), policy selector,
///   search, provider `per-app-proxy-list` preset, Banks / Messengers / RU presets
/// - **Sites**: Russian direct preset toggle, Direct / VPN / Block domain & CIDR
///   rules, and clipboard import
/// - **Mode**: Provider rules vs Custom-only toggle + live "Why?" (`TestRoute`)
///   route inspector
class RulesScreen extends ConsumerStatefulWidget {
  const RulesScreen({
    super.key,
    this.autoLoadOnInit = true,
    this.onPickExecutable,
    this.onPickDirectory,
    this.clipboardReader,
  });

  static const Key tabBarKey = ValueKey<String>('rules-tab-bar');
  static const Key appSearchFieldKey = ValueKey<String>('rules-app-search');
  static const Key appInputFieldKey = ValueKey<String>('rules-app-input');
  static const Key appAddButtonKey = ValueKey<String>('rules-app-add-btn');
  static const Key appPickExeButtonKey =
      ValueKey<String>('rules-app-pick-exe-btn');
  static const Key appPickDirButtonKey =
      ValueKey<String>('rules-app-pick-dir-btn');
  static const Key pathPromptFieldKey =
      ValueKey<String>('rules-path-prompt-field');
  static const Key pathPromptCancelButtonKey =
      ValueKey<String>('rules-path-prompt-cancel-btn');
  static const Key pathPromptSubmitButtonKey =
      ValueKey<String>('rules-path-prompt-submit-btn');
  static const Key presetProviderSwitchKey =
      ValueKey<String>('rules-preset-provider-switch');
  static const Key presetBanksButtonKey =
      ValueKey<String>('rules-preset-banks-btn');
  static const Key presetMessengersButtonKey =
      ValueKey<String>('rules-preset-messengers-btn');
  static const Key presetRuButtonKey = ValueKey<String>('rules-preset-ru-btn');
  static const Key ruDirectPresetSwitchKey =
      ValueKey<String>('rules-ru-direct-switch');
  static const Key domainInputFieldKey = ValueKey<String>('rules-domain-input');
  static const Key domainActionSelectorKey =
      ValueKey<String>('rules-domain-action');
  static const Key domainAddButtonKey =
      ValueKey<String>('rules-domain-add-btn');
  static const Key domainClipboardButtonKey =
      ValueKey<String>('rules-domain-clipboard-btn');
  static const Key rulesModeUseProviderKey =
      ValueKey<String>('rules-mode-use-provider');
  static const Key rulesModeOnlyUserKey =
      ValueKey<String>('rules-mode-only-user');
  static const Key testRouteDomainFieldKey =
      ValueKey<String>('rules-testroute-domain');
  static const Key testRouteIpFieldKey = ValueKey<String>('rules-testroute-ip');
  static const Key testRouteProcessFieldKey =
      ValueKey<String>('rules-testroute-process');
  static const Key testRoutePortFieldKey =
      ValueKey<String>('rules-testroute-port');
  static const Key testRouteProtocolFieldKey =
      ValueKey<String>('rules-testroute-protocol');
  static const Key testRouteSubmitButtonKey =
      ValueKey<String>('rules-testroute-submit');
  static const Key testRouteResultKey =
      ValueKey<String>('rules-testroute-result');

  final bool autoLoadOnInit;
  final WindowsPathPicker? onPickExecutable;
  final WindowsPathPicker? onPickDirectory;
  final RulesClipboardReader? clipboardReader;

  @override
  ConsumerState<RulesScreen> createState() => _RulesScreenState();
}

class _RulesScreenState extends ConsumerState<RulesScreen>
    with SingleTickerProviderStateMixin {
  late final TabController _tabController;
  late final TextEditingController _appSearchController;
  late final TextEditingController _appInputController;
  late final TextEditingController _domainInputController;
  late final TextEditingController _routeDomainController;
  late final TextEditingController _routeIpController;
  late final TextEditingController _routeProcessController;
  late final TextEditingController _routePortController;
  late final TextEditingController _routeProtocolController;

  String _appSearchQuery = '';
  String? _appInputError;
  String? _domainInputError;
  String? _testRouteValidationError;
  pb.DomainRuleAction _selectedDomainAction =
      pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
    _appSearchController = TextEditingController();
    _appInputController = TextEditingController();
    _domainInputController = TextEditingController();
    _routeDomainController = TextEditingController();
    _routeIpController = TextEditingController();
    _routeProcessController = TextEditingController();
    _routePortController = TextEditingController();
    _routeProtocolController = TextEditingController();

    if (widget.autoLoadOnInit) {
      Future<void>.microtask(_initialLoad);
    }
  }

  @override
  void dispose() {
    _tabController.dispose();
    _appSearchController.dispose();
    _appInputController.dispose();
    _domainInputController.dispose();
    _routeDomainController.dispose();
    _routeIpController.dispose();
    _routeProcessController.dispose();
    _routePortController.dispose();
    _routeProtocolController.dispose();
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
    } catch (_) {
      // Fall back to loading settings directly if snapshot fails.
      try {
        await ref.read(settingsProvider.notifier).load();
      } catch (_) {
        // SettingsState captures errors for non-blocking display.
      }
    }
  }

  Future<bool> _runRulesMutation(Future<bool> Function() action) async {
    try {
      final bool hotApplied = await action();
      if (!mounted) {
        return false;
      }
      if (hotApplied) {
        final AppLocalizations l10n = AppLocalizations.of(context);
        ScaffoldMessenger.maybeOf(context)?.showSnackBar(
          SnackBar(content: Text(l10n.rulesHotAppliedNotice)),
        );
      }
      return true;
    } catch (_) {
      // RulesState / SettingsState captures errorMessage for inline surfacing.
      return false;
    }
  }

  Future<void> _setAppPolicy(pb.AppRoutingPolicy policy) async {
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setAppPolicy(policy),
    );
  }

  Future<void> _addAppRule(String rawPath) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String trimmed = rawPath.trim();
    if (!isValidWindowsAppRule(trimmed)) {
      setState(() {
        _appInputError = l10n.rulesAppInvalidPath;
      });
      return;
    }
    setState(() {
      _appInputError = null;
      _appInputController.clear();
    });
    final List<String> current = ref.read(rulesProvider).rules.appRules;
    final List<String> next = mergeUniqueAppRules(current, <String>[trimmed]);
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setAppRules(next),
    );
  }

  Future<void> _pickPath({required bool isDirectory}) async {
    final WindowsPathPicker? customPicker =
        isDirectory ? widget.onPickDirectory : widget.onPickExecutable;
    String? picked;
    if (customPicker != null) {
      picked = await customPicker();
    } else {
      picked = await _promptPathDialog(isDirectory: isDirectory);
    }
    if (!mounted || picked == null || picked.trim().isEmpty) {
      return;
    }
    await _addAppRule(picked);
  }

  Future<String?> _promptPathDialog({required bool isDirectory}) {
    return showDialog<String>(
      context: context,
      builder: (BuildContext dialogContext) {
        return _PathPromptDialog(
          isDirectory: isDirectory,
          initialText: _appInputController.text.trim(),
        );
      },
    );
  }

  Future<void> _removeAppRule(String value) async {
    final List<String> current = ref.read(rulesProvider).rules.appRules;
    final List<String> next = current
        .where((String item) => item != value)
        .toList(growable: false);
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setAppRules(next),
    );
  }

  Future<void> _applyAppPreset(List<String> presetItems) async {
    final List<String> current = ref.read(rulesProvider).rules.appRules;
    final List<String> next = mergeUniqueAppRules(current, presetItems);
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setAppRules(next),
    );
  }

  Future<void> _toggleProviderPreset(
    bool enabled,
    pb.SubscriptionInfo? sub,
  ) async {
    final pb.RulesConfig current = ref.read(rulesProvider).rules.deepCopy()
      ..useProviderAppPreset = enabled;
    if (enabled && sub != null) {
      if (sub.providerAppList.isNotEmpty) {
        final List<String> merged = mergeUniqueAppRules(
          current.appRules,
          sub.providerAppList,
        );
        current.appRules
          ..clear()
          ..addAll(merged);
      }
      if (sub.providerAppMode !=
          pb.AppRoutingPolicy.APP_ROUTING_POLICY_UNSPECIFIED) {
        current.appPolicy = sub.providerAppMode;
      }
    }
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setRules(current),
    );
  }

  Future<void> _addDomainRule() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String trimmed = _domainInputController.text.trim();
    if (!isValidDomainOrCidrRule(trimmed)) {
      setState(() {
        _domainInputError = l10n.rulesDomainInvalid;
      });
      return;
    }
    setState(() {
      _domainInputError = null;
      _domainInputController.clear();
    });
    final List<pb.DomainRule> current =
        ref.read(rulesProvider).rules.domainRules;
    final List<pb.DomainRule> next = mergeUniqueDomainRules(
      current,
      <pb.DomainRule>[
        pb.DomainRule(pattern: trimmed, action: _selectedDomainAction),
      ],
    );
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setDomainRules(next),
    );
  }

  Future<void> _importDomainsFromClipboard() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    String? rawText;
    try {
      if (widget.clipboardReader != null) {
        rawText = await widget.clipboardReader!();
      } else {
        final ClipboardData? data =
            await Clipboard.getData(Clipboard.kTextPlain);
        rawText = data?.text;
      }
    } catch (_) {
      rawText = null;
    }
    if (!mounted) {
      return;
    }
    final List<pb.DomainRule> parsed = parseClipboardDomainRules(
      rawText ?? '',
      action: _selectedDomainAction,
    );
    if (parsed.isEmpty) {
      setState(() {
        _domainInputError = l10n.rulesDomainClipboardEmpty;
      });
      return;
    }
    setState(() {
      _domainInputError = null;
    });
    final List<pb.DomainRule> current =
        ref.read(rulesProvider).rules.domainRules;
    final List<pb.DomainRule> merged = mergeUniqueDomainRules(current, parsed);
    final int addedCount =
        (merged.length - current.length).clamp(0, parsed.length);
    final bool saved = await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setDomainRules(merged),
    );
    if (!mounted || !saved) {
      return;
    }
    ScaffoldMessenger.maybeOf(context)?.showSnackBar(
      SnackBar(
        content: Text(
          l10n.rulesDomainImportedCount(addedCount),
        ),
      ),
    );
  }

  Future<void> _updateDomainRuleAction(
    pb.DomainRule target,
    pb.DomainRuleAction nextAction,
  ) async {
    final List<pb.DomainRule> next = ref
        .read(rulesProvider)
        .rules
        .domainRules
        .map((pb.DomainRule item) {
      if (item.pattern == target.pattern) {
        return pb.DomainRule(pattern: item.pattern, action: nextAction);
      }
      return item.deepCopy();
    }).toList(growable: false);
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setDomainRules(next),
    );
  }

  Future<void> _removeDomainRule(pb.DomainRule target) async {
    final List<pb.DomainRule> next = ref
        .read(rulesProvider)
        .rules
        .domainRules
        .where((pb.DomainRule item) => item.pattern != target.pattern)
        .toList(growable: false);
    await _runRulesMutation(
      () => ref.read(rulesProvider.notifier).setDomainRules(next),
    );
  }

  Future<void> _runTestRoute() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String domain = _routeDomainController.text.trim();
    final String ip = _routeIpController.text.trim();
    final String processName = _routeProcessController.text.trim();
    final String portText = _routePortController.text.trim();
    final String protocol = _routeProtocolController.text.trim();

    int port = 0;
    if (portText.isNotEmpty) {
      final int? parsedPort = int.tryParse(portText);
      if (parsedPort == null || parsedPort < 1 || parsedPort > 65535) {
        setState(() {
          _testRouteValidationError = l10n.rulesTestRouteInvalidPort;
        });
        return;
      }
      port = parsedPort;
    }

    if (domain.isEmpty &&
        ip.isEmpty &&
        processName.isEmpty &&
        port == 0 &&
        protocol.isEmpty) {
      setState(() {
        _testRouteValidationError = l10n.rulesTestRouteInputRequired;
      });
      return;
    }

    setState(() {
      _testRouteValidationError = null;
    });

    try {
      await ref.read(rulesProvider.notifier).testRoute(
            pb.TestRouteRequest(
              domain: domain,
              ip: ip,
              processName: processName,
              port: port,
              protocol: protocol,
            ),
          );
    } catch (_) {
      // RulesState captures errorMessage for inline rendering.
    }
  }

  String _domainActionLabel(AppLocalizations l10n, pb.DomainRuleAction action) {
    switch (action) {
      case pb.DomainRuleAction.DOMAIN_RULE_ACTION_PROXY:
        return l10n.rulesDomainActionProxy;
      case pb.DomainRuleAction.DOMAIN_RULE_ACTION_BLOCK:
        return l10n.rulesDomainActionBlock;
      case pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT:
      case pb.DomainRuleAction.DOMAIN_RULE_ACTION_UNSPECIFIED:
        return l10n.rulesDomainActionDirect;
    }
    return l10n.rulesDomainActionDirect;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final RulesState rulesState = ref.watch(rulesProvider);
    final SettingsState settingsState = ref.watch(settingsProvider);
    final pb.SubscriptionInfo? sub = ref.watch(
      subscriptionProvider.select((SubscriptionState s) => s.subscription),
    );
    final String? combinedError =
        rulesState.errorMessage ?? settingsState.errorMessage;

    return Material(
      color: palette.bg,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppTokens.space16,
              AppTokens.space16,
              AppTokens.space16,
              AppTokens.space8,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(
                  l10n.navRules,
                  style: textTheme.headlineSmall?.copyWith(color: palette.text),
                ),
                const SizedBox(height: AppTokens.space12),
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: palette.surface,
                    borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                    border: Border.all(
                      color: palette.outline,
                      width: AppTokens.outlineWidth,
                    ),
                  ),
                  child: TabBar(
                    key: RulesScreen.tabBarKey,
                    controller: _tabController,
                    indicatorColor: palette.accent,
                    labelColor: palette.text,
                    unselectedLabelColor: palette.textDim,
                    dividerColor: Colors.transparent,
                    tabs: <Tab>[
                      Tab(text: l10n.rulesTabApps),
                      Tab(text: l10n.rulesTabSites),
                      Tab(text: l10n.rulesTabMode),
                    ],
                  ),
                ),
                if (combinedError != null &&
                    combinedError.isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  InlineNotice(
                    title: l10n.homeErrorPrefix(combinedError),
                  ),
                ],
              ],
            ),
          ),
          Expanded(
            child: TabBarView(
              controller: _tabController,
              children: <Widget>[
                _buildAppsTab(context, l10n, palette, textTheme, rulesState, sub),
                _buildSitesTab(context, l10n, palette, textTheme, rulesState),
                _buildModeTab(context, l10n, palette, textTheme, rulesState),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAppsTab(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    RulesState rulesState,
    pb.SubscriptionInfo? sub,
  ) {
    final pb.RulesConfig rules = rulesState.rules;
    final pb.AppRoutingPolicy activePolicy =
        rules.appPolicy == pb.AppRoutingPolicy.APP_ROUTING_POLICY_UNSPECIFIED
            ? pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN
            : rules.appPolicy;

    final String query = _appSearchQuery.trim().toLowerCase();
    final List<String> filteredApps = rules.appRules.where((String app) {
      if (query.isEmpty) {
        return true;
      }
      return app.toLowerCase().contains(query);
    }).toList(growable: false);

    final int providerCount = sub?.providerAppList.length ?? 0;

    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppTokens.space16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          _SectionCard(
            title: l10n.rulesAppPolicyTitle,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                _SelectableOptionTile(
                  label: l10n.rulesAppPolicyAllViaVpn,
                  selected: activePolicy ==
                      pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
                  onTap: () => unawaited(
                    _setAppPolicy(
                      pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN,
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                _SelectableOptionTile(
                  label: l10n.rulesAppPolicyAllExceptSelected,
                  selected: activePolicy ==
                      pb.AppRoutingPolicy
                          .APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
                  onTap: () => unawaited(
                    _setAppPolicy(
                      pb.AppRoutingPolicy
                          .APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                _SelectableOptionTile(
                  label: l10n.rulesAppPolicyOnlySelected,
                  selected: activePolicy ==
                      pb.AppRoutingPolicy.APP_ROUTING_POLICY_ONLY_SELECTED,
                  onTap: () => unawaited(
                    _setAppPolicy(
                      pb.AppRoutingPolicy.APP_ROUTING_POLICY_ONLY_SELECTED,
                    ),
                  ),
                ),
                if (activePolicy ==
                        pb.AppRoutingPolicy.APP_ROUTING_POLICY_ALL_VIA_VPN &&
                    rules.appRules.isNotEmpty) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  Text(
                    l10n.rulesAppAllViaVpnHint,
                    style: textTheme.bodySmall?.copyWith(color: palette.warnText),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          TextField(
            key: RulesScreen.appSearchFieldKey,
            controller: _appSearchController,
            onChanged: (String value) {
              setState(() {
                _appSearchQuery = value;
              });
            },
            decoration: InputDecoration(
              hintText: l10n.rulesAppSearchHint,
              prefixIcon: const Icon(Icons.search),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesAppInputLabel,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                TextField(
                  key: RulesScreen.appInputFieldKey,
                  controller: _appInputController,
                  onSubmitted: (String value) => unawaited(_addAppRule(value)),
                  decoration: InputDecoration(
                    hintText: l10n.rulesAppInputHint,
                    errorText: _appInputError,
                  ),
                ),
                const SizedBox(height: AppTokens.space12),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    FilledButton.icon(
                      key: RulesScreen.appAddButtonKey,
                      onPressed: () =>
                          unawaited(_addAppRule(_appInputController.text)),
                      icon: const Icon(Icons.add, size: 18),
                      label: Text(l10n.rulesAppAddButton),
                    ),
                    OutlinedButton.icon(
                      key: RulesScreen.appPickExeButtonKey,
                      onPressed: () => unawaited(_pickPath(isDirectory: false)),
                      icon: const Icon(Icons.apps_outlined, size: 18),
                      label: Text(l10n.rulesAppPickExe),
                    ),
                    OutlinedButton.icon(
                      key: RulesScreen.appPickDirButtonKey,
                      onPressed: () => unawaited(_pickPath(isDirectory: true)),
                      icon: const Icon(Icons.folder_open_outlined, size: 18),
                      label: Text(l10n.rulesAppPickDirectory),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesPresetsTitle,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                SwitchListTile(
                  key: RulesScreen.presetProviderSwitchKey,
                  contentPadding: EdgeInsets.zero,
                  value: rules.useProviderAppPreset,
                  onChanged: (bool value) =>
                      unawaited(_toggleProviderPreset(value, sub)),
                  title: Text(
                    l10n.rulesPresetProvider,
                    style: textTheme.bodyLarge?.copyWith(color: palette.text),
                  ),
                  subtitle: Text(
                    providerCount > 0
                        ? l10n.rulesPresetProviderSubtitle(providerCount)
                        : l10n.rulesPresetProviderEmpty,
                    style:
                        textTheme.bodySmall?.copyWith(color: palette.textDim),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    OutlinedButton(
                      key: RulesScreen.presetBanksButtonKey,
                      onPressed: () =>
                          unawaited(_applyAppPreset(kPresetBankApps)),
                      child: Text(l10n.rulesPresetBanks),
                    ),
                    OutlinedButton(
                      key: RulesScreen.presetMessengersButtonKey,
                      onPressed: () =>
                          unawaited(_applyAppPreset(kPresetMessengerApps)),
                      child: Text(l10n.rulesPresetMessengers),
                    ),
                    OutlinedButton(
                      key: RulesScreen.presetRuButtonKey,
                      onPressed: () =>
                          unawaited(_applyAppPreset(kPresetRuApps)),
                      child: Text(l10n.rulesPresetRu),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesAppListTitle(filteredApps.length),
            child: filteredApps.isEmpty
                ? EmptyState(
                    icon: Icons.rule_folder_outlined,
                    title: l10n.rulesAppEmptyTitle,
                    subtitle: l10n.rulesAppEmptySubtitle,
                  )
                : Column(
                    children: filteredApps.map((String app) {
                      return Padding(
                        padding: const EdgeInsets.only(bottom: AppTokens.space8),
                        child: Material(
                          color: palette.surfaceHi,
                          shape: RoundedRectangleBorder(
                            borderRadius:
                                BorderRadius.circular(AppTokens.radiusCard),
                            side: BorderSide(
                              color: palette.outline,
                              width: AppTokens.outlineWidth,
                            ),
                          ),
                          clipBehavior: Clip.antiAlias,
                          child: ListTile(
                            title: Text(
                              app,
                              style: textTheme.bodyMedium
                                  ?.copyWith(color: palette.text),
                            ),
                            trailing: IconButton(
                              tooltip: l10n.rulesRemoveTooltip,
                              constraints: const BoxConstraints(
                                minWidth: AppTokens.minTouchTarget,
                                minHeight: AppTokens.minTouchTarget,
                              ),
                              onPressed: () => unawaited(_removeAppRule(app)),
                              icon: Icon(
                                Icons.delete_outline,
                                color: palette.danger,
                              ),
                            ),
                          ),
                        ),
                      );
                    }).toList(growable: false),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildSitesTab(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    RulesState rulesState,
  ) {
    final pb.RulesConfig rules = rulesState.rules;
    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppTokens.space16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          _SectionCard(
            child: SwitchListTile(
              key: RulesScreen.ruDirectPresetSwitchKey,
              contentPadding: EdgeInsets.zero,
              value: rules.directRuPresetEnabled,
              onChanged: (bool value) => unawaited(
                _runRulesMutation(
                  () => ref.read(rulesProvider.notifier).setDirectRuPreset(value),
                ),
              ),
              title: Text(
                l10n.rulesRuPresetTitle,
                style: textTheme.titleMedium?.copyWith(color: palette.text),
              ),
              subtitle: Text(
                l10n.rulesRuPresetSubtitle,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesDomainInputLabel,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                TextField(
                  key: RulesScreen.domainInputFieldKey,
                  controller: _domainInputController,
                  onSubmitted: (_) => unawaited(_addDomainRule()),
                  decoration: InputDecoration(
                    hintText: l10n.rulesDomainInputHint,
                    errorText: _domainInputError,
                  ),
                ),
                const SizedBox(height: AppTokens.space12),
                DropdownButtonFormField<pb.DomainRuleAction>(
                  key: RulesScreen.domainActionSelectorKey,
                  initialValue: _selectedDomainAction,
                  dropdownColor: palette.surface,
                  onChanged: (pb.DomainRuleAction? next) {
                    if (next != null) {
                      setState(() {
                        _selectedDomainAction = next;
                      });
                    }
                  },
                  items: <pb.DomainRuleAction>[
                    pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT,
                    pb.DomainRuleAction.DOMAIN_RULE_ACTION_PROXY,
                    pb.DomainRuleAction.DOMAIN_RULE_ACTION_BLOCK,
                  ]
                      .map(
                        (pb.DomainRuleAction action) =>
                            DropdownMenuItem<pb.DomainRuleAction>(
                          value: action,
                          child: Text(_domainActionLabel(l10n, action)),
                        ),
                      )
                      .toList(growable: false),
                ),
                const SizedBox(height: AppTokens.space12),
                Wrap(
                  spacing: AppTokens.space8,
                  runSpacing: AppTokens.space8,
                  children: <Widget>[
                    FilledButton.icon(
                      key: RulesScreen.domainAddButtonKey,
                      onPressed: () => unawaited(_addDomainRule()),
                      icon: const Icon(Icons.add, size: 18),
                      label: Text(l10n.rulesDomainAddButton),
                    ),
                    OutlinedButton.icon(
                      key: RulesScreen.domainClipboardButtonKey,
                      onPressed: () => unawaited(_importDomainsFromClipboard()),
                      icon: const Icon(Icons.content_paste_go_outlined, size: 18),
                      label: Text(l10n.rulesDomainPasteClipboard),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesDomainListTitle(rules.domainRules.length),
            child: rules.domainRules.isEmpty
                ? EmptyState(
                    icon: Icons.language_outlined,
                    title: l10n.rulesDomainEmptyTitle,
                    subtitle: l10n.rulesDomainEmptySubtitle,
                  )
                : Column(
                    children: rules.domainRules.map((pb.DomainRule rule) {
                      final pb.DomainRuleAction action = rule.action ==
                              pb.DomainRuleAction.DOMAIN_RULE_ACTION_UNSPECIFIED
                          ? pb.DomainRuleAction.DOMAIN_RULE_ACTION_DIRECT
                          : rule.action;
                      return Padding(
                        padding: const EdgeInsets.only(bottom: AppTokens.space8),
                        child: DecoratedBox(
                          decoration: BoxDecoration(
                            color: palette.surfaceHi,
                            borderRadius:
                                BorderRadius.circular(AppTokens.radiusCard),
                            border: Border.all(
                              color: palette.outline,
                              width: AppTokens.outlineWidth,
                            ),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                              horizontal: AppTokens.space12,
                              vertical: AppTokens.space8,
                            ),
                            child: Row(
                              children: <Widget>[
                                Expanded(
                                  child: Text(
                                    rule.pattern,
                                    style: textTheme.bodyMedium
                                        ?.copyWith(color: palette.text),
                                  ),
                                ),
                                const SizedBox(width: AppTokens.space8),
                                DropdownButton<pb.DomainRuleAction>(
                                  value: action,
                                  underline: const SizedBox.shrink(),
                                  dropdownColor: palette.surface,
                                  onChanged: (pb.DomainRuleAction? next) {
                                    if (next != null) {
                                      unawaited(
                                        _updateDomainRuleAction(rule, next),
                                      );
                                    }
                                  },
                                  items: <pb.DomainRuleAction>[
                                    pb.DomainRuleAction
                                        .DOMAIN_RULE_ACTION_DIRECT,
                                    pb.DomainRuleAction.DOMAIN_RULE_ACTION_PROXY,
                                    pb.DomainRuleAction.DOMAIN_RULE_ACTION_BLOCK,
                                  ]
                                      .map(
                                        (pb.DomainRuleAction act) =>
                                            DropdownMenuItem<
                                                pb.DomainRuleAction>(
                                          value: act,
                                          child: Text(
                                            _domainActionLabel(l10n, act),
                                          ),
                                        ),
                                      )
                                      .toList(growable: false),
                                ),
                                IconButton(
                                  tooltip: l10n.rulesRemoveTooltip,
                                  constraints: const BoxConstraints(
                                    minWidth: AppTokens.minTouchTarget,
                                    minHeight: AppTokens.minTouchTarget,
                                  ),
                                  onPressed: () =>
                                      unawaited(_removeDomainRule(rule)),
                                  icon: Icon(
                                    Icons.delete_outline,
                                    color: palette.danger,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      );
                    }).toList(growable: false),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildModeTab(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    RulesState rulesState,
  ) {
    final pb.RulesMode activeMode =
        rulesState.rules.mode == pb.RulesMode.RULES_MODE_UNSPECIFIED
            ? pb.RulesMode.RULES_MODE_USE_PROVIDER
            : rulesState.rules.mode;
    final pb.TestRouteResponse? routeResult = rulesState.lastRouteTest;

    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppTokens.space16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          _SectionCard(
            title: l10n.rulesModeTitle,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                _SelectableOptionTile(
                  key: RulesScreen.rulesModeUseProviderKey,
                  label: l10n.rulesModeUseProvider,
                  subtitle: l10n.rulesModeUseProviderSubtitle,
                  selected:
                      activeMode == pb.RulesMode.RULES_MODE_USE_PROVIDER,
                  onTap: () => unawaited(
                    _runRulesMutation(
                      () => ref
                          .read(rulesProvider.notifier)
                          .setRulesMode(pb.RulesMode.RULES_MODE_USE_PROVIDER),
                    ),
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                _SelectableOptionTile(
                  key: RulesScreen.rulesModeOnlyUserKey,
                  label: l10n.rulesModeOnlyUser,
                  subtitle: l10n.rulesModeOnlyUserSubtitle,
                  selected: activeMode == pb.RulesMode.RULES_MODE_ONLY_USER,
                  onTap: () => unawaited(
                    _runRulesMutation(
                      () => ref
                          .read(rulesProvider.notifier)
                          .setRulesMode(pb.RulesMode.RULES_MODE_ONLY_USER),
                    ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          _SectionCard(
            title: l10n.rulesTestRouteTitle,
            subtitle: l10n.rulesTestRouteSubtitle,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                TextField(
                  key: RulesScreen.testRouteDomainFieldKey,
                  controller: _routeDomainController,
                  decoration: InputDecoration(
                    labelText: l10n.rulesTestRouteDomainLabel,
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                TextField(
                  key: RulesScreen.testRouteIpFieldKey,
                  controller: _routeIpController,
                  decoration: InputDecoration(
                    labelText: l10n.rulesTestRouteIpLabel,
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                TextField(
                  key: RulesScreen.testRouteProcessFieldKey,
                  controller: _routeProcessController,
                  decoration: InputDecoration(
                    labelText: l10n.rulesTestRouteProcessLabel,
                  ),
                ),
                const SizedBox(height: AppTokens.space8),
                Row(
                  children: <Widget>[
                    Expanded(
                      child: TextField(
                        key: RulesScreen.testRoutePortFieldKey,
                        controller: _routePortController,
                        keyboardType: TextInputType.number,
                        decoration: InputDecoration(
                          labelText: l10n.rulesTestRoutePortLabel,
                        ),
                      ),
                    ),
                    const SizedBox(width: AppTokens.space8),
                    Expanded(
                      child: TextField(
                        key: RulesScreen.testRouteProtocolFieldKey,
                        controller: _routeProtocolController,
                        decoration: InputDecoration(
                          labelText: l10n.rulesTestRouteProtocolLabel,
                        ),
                      ),
                    ),
                  ],
                ),
                if (_testRouteValidationError != null) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  Text(
                    _testRouteValidationError!,
                    style: textTheme.bodySmall?.copyWith(color: palette.danger),
                  ),
                ],
                const SizedBox(height: AppTokens.space12),
                FilledButton.icon(
                  key: RulesScreen.testRouteSubmitButtonKey,
                  onPressed:
                      rulesState.isTestingRoute ? null : _runTestRoute,
                  icon: const Icon(Icons.alt_route, size: 18),
                  label: Text(l10n.rulesTestRouteButton),
                ),
                if (routeResult != null) ...<Widget>[
                  const SizedBox(height: AppTokens.space12),
                  _TestRouteResultBox(
                    key: RulesScreen.testRouteResultKey,
                    result: routeResult,
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _TestRouteResultBox extends StatelessWidget {
  const _TestRouteResultBox({
    super.key,
    required this.result,
  });

  final pb.TestRouteResponse result;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final bool isBlocked = result.outboundTag.toLowerCase() == 'block';
    final String verdictText = isBlocked
        ? l10n.rulesTestRouteBlocked
        : (result.viaVpn ? l10n.rulesTestRouteViaVpn : l10n.rulesTestRouteDirect);
    final Color verdictColor = isBlocked
        ? palette.danger
        : (result.viaVpn ? palette.accentText : palette.info);

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surfaceHi,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: verdictColor,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              verdictText,
              style: textTheme.titleMedium?.copyWith(color: verdictColor),
            ),
            const SizedBox(height: AppTokens.space4),
            if (result.outboundTag.isNotEmpty)
              Text(
                l10n.rulesTestRouteOutboundLabel(result.outboundTag),
                style: textTheme.bodySmall?.copyWith(color: palette.text),
              ),
            if (result.matchedRule.isNotEmpty)
              Text(
                l10n.rulesTestRouteMatchedLabel(result.matchedRule),
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            if (result.explanation.isNotEmpty) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                result.explanation,
                style: textTheme.bodyMedium?.copyWith(color: palette.text),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _SectionCard extends StatelessWidget {
  const _SectionCard({
    this.title,
    this.subtitle,
    required this.child,
  });

  final String? title;
  final String? subtitle;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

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
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            if (title != null) ...<Widget>[
              Text(
                title!,
                style: textTheme.titleMedium?.copyWith(color: palette.text),
              ),
              if (subtitle != null) ...<Widget>[
                const SizedBox(height: AppTokens.space4),
                Text(
                  subtitle!,
                  style: textTheme.bodySmall?.copyWith(color: palette.textDim),
                ),
              ],
              const SizedBox(height: AppTokens.space12),
            ],
            child,
          ],
        ),
      ),
    );
  }
}

class _SelectableOptionTile extends StatelessWidget {
  const _SelectableOptionTile({
    super.key,
    required this.label,
    this.subtitle,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final String? subtitle;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Material(
      color: selected ? palette.surfaceHi : palette.bg,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: selected ? palette.accent : palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: AppTokens.minTouchTarget,
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space12,
              vertical: AppTokens.space8,
            ),
            child: Row(
              children: <Widget>[
                Icon(
                  selected
                      ? Icons.radio_button_checked
                      : Icons.radio_button_unchecked,
                  size: 20,
                  color: selected ? palette.accent : palette.textDim,
                ),
                const SizedBox(width: AppTokens.space12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      Text(
                        label,
                        style:
                            textTheme.bodyMedium?.copyWith(color: palette.text),
                      ),
                      if (subtitle != null && subtitle!.isNotEmpty) ...<Widget>[
                        const SizedBox(height: AppTokens.space4),
                        Text(
                          subtitle!,
                          style: textTheme.bodySmall
                              ?.copyWith(color: palette.textDim),
                        ),
                      ],
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Modal dialog prompting for a Windows `.exe` or directory path while owning
/// its [TextEditingController] lifecycle across route exit animations.
class _PathPromptDialog extends StatefulWidget {
  const _PathPromptDialog({
    required this.isDirectory,
    required this.initialText,
  });

  final bool isDirectory;
  final String initialText;

  @override
  State<_PathPromptDialog> createState() => _PathPromptDialogState();
}

class _PathPromptDialogState extends State<_PathPromptDialog> {
  late final TextEditingController _controller;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.initialText);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);

    return AlertDialog(
      backgroundColor: palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      title: Text(
        widget.isDirectory
            ? l10n.rulesPickDialogTitleDir
            : l10n.rulesPickDialogTitleExe,
      ),
      content: TextField(
        key: RulesScreen.pathPromptFieldKey,
        controller: _controller,
        autofocus: true,
        decoration: InputDecoration(
          labelText: l10n.rulesAppInputLabel,
          hintText: l10n.rulesAppInputHint,
        ),
        onSubmitted: (String value) => Navigator.of(context).pop(value),
      ),
      actions: <Widget>[
        TextButton(
          key: RulesScreen.pathPromptCancelButtonKey,
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          key: RulesScreen.pathPromptSubmitButtonKey,
          onPressed: () => Navigator.of(context).pop(_controller.text),
          child: Text(l10n.rulesAppAddButton),
        ),
      ],
    );
  }
}
