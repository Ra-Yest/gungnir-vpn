import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../domain/reason_entry.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';

/// Windows Zapret DPI-bypass screen implementing TDD v3.5 section 6.5.5:
/// - Package install/update consent card, Defender WinDivert note, and atomic
///   rollback
/// - Cancellable `StepList` strategy auto-probe
/// - Manifest-driven strategy `id` selector
/// - 3-mode `GameFilter` picker (Off, RTMP-safe, Full with WebRTC IP leak warning)
/// - `ipset` mode toggle (All / List / Off)
/// - `lists/list-general-user.txt` editor
/// - 4-branch `ClearDiscordCache` trigger
class ZapretScreen extends ConsumerStatefulWidget {
  const ZapretScreen({
    super.key,
    this.autoLoadOnInit = true,
  });

  static const Key errorNoticeKey = ValueKey<String>('zapret-error-notice');
  static const Key packageCardKey = ValueKey<String>('zapret-package-card');
  static const Key installButtonKey = ValueKey<String>('zapret-install-btn');
  static const Key updateButtonKey = ValueKey<String>('zapret-update-btn');
  static const Key rollbackButtonKey = ValueKey<String>('zapret-rollback-btn');
  static const Key autoProbeButtonKey =
      ValueKey<String>('zapret-autoprobe-btn');
  static const Key autoProbeStepListKey =
      ValueKey<String>('zapret-autoprobe-steplist');
  static const Key gameFilterOffKey =
      ValueKey<String>('zapret-gamefilter-off');
  static const Key gameFilterRtmpSafeKey =
      ValueKey<String>('zapret-gamefilter-rtmp-safe');
  static const Key gameFilterFullKey =
      ValueKey<String>('zapret-gamefilter-full');
  static const Key gameFilterWebRtcWarningKey =
      ValueKey<String>('zapret-gamefilter-webrtc-warning');
  static const Key ipsetAllKey = ValueKey<String>('zapret-ipset-all');
  static const Key ipsetListKey = ValueKey<String>('zapret-ipset-list');
  static const Key ipsetOffKey = ValueKey<String>('zapret-ipset-off');
  static const Key userListFieldKey = ValueKey<String>('zapret-userlist-field');
  static const Key userListSaveButtonKey =
      ValueKey<String>('zapret-userlist-save-btn');
  static const Key clearDiscordCacheButtonKey =
      ValueKey<String>('zapret-discord-clear-btn');
  static const Key discordClearResultKey =
      ValueKey<String>('zapret-discord-clear-result');

  static Key strategyTileKey(String id) =>
      ValueKey<String>('zapret-strategy-$id');

  final bool autoLoadOnInit;

  @override
  ConsumerState<ZapretScreen> createState() => _ZapretScreenState();
}

class _ZapretScreenState extends ConsumerState<ZapretScreen> {
  late final TextEditingController _userListController;
  bool _userListDirty = false;
  bool _isBusyAction = false;
  String? _actionError;
  pb.ReasonCode _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
  String? _dismissedStateError;

  @override
  void initState() {
    super.initState();
    final List<String> initialLines = ref.read(zapretProvider).userListLines;
    _userListController = TextEditingController(text: initialLines.join('\n'));
    if (widget.autoLoadOnInit) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) {
          return;
        }
        unawaited(_loadInitial());
      });
    }
  }

  @override
  void dispose() {
    _userListController.dispose();
    super.dispose();
  }

  Future<void> _loadInitial() async {
    final ZapretNotifier notifier = ref.read(zapretProvider.notifier);
    try {
      await notifier.load();
      await notifier.readUserList();
    } catch (err) {
      _recordCaughtError(err);
    }
  }

  String? _nonEmptyError(String? value) {
    if (value == null) {
      return null;
    }
    final String trimmed = value.trim();
    return trimmed.isEmpty ? null : trimmed;
  }

  String? _cleanExceptionMessage(Object err) {
    if (err is EngineRpcException) {
      final String msg = err.message.trim();
      if (msg.isNotEmpty) {
        return msg;
      }
      final String detail = err.detail.trim();
      if (detail.isNotEmpty) {
        return detail;
      }
      final pb.ReasonCode reason = safeReasonCode(err.reasonCode);
      if (reason == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        return err.code.name.isNotEmpty
            ? err.code.name
            : 'RPC_${err.code.value}';
      }
      return null;
    }
    return _nonEmptyError(err.toString());
  }

  void _recordCaughtError(Object err) {
    if (!mounted) {
      return;
    }
    final ZapretState latest = ref.read(zapretProvider);
    final bool alreadyRecorded = _nonEmptyError(latest.errorMessage) != null ||
        safeReasonCode(latest.lastReasonCode) !=
            pb.ReasonCode.REASON_CODE_UNSPECIFIED;
    setState(() {
      if (alreadyRecorded) {
        _actionError = null;
        _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      } else {
        _actionError = _cleanExceptionMessage(err);
        _actionReasonCode = err is EngineRpcException
            ? safeReasonCode(err.reasonCode)
            : pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      }
    });
  }

  Future<void> _runGuarded(Future<void> Function() action) async {
    if (_isBusyAction) {
      return;
    }
    setState(() {
      _isBusyAction = true;
      _actionError = null;
      _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
      _dismissedStateError = null;
    });
    try {
      await action();
    } catch (err) {
      _recordCaughtError(err);
    } finally {
      if (mounted) {
        setState(() {
          _isBusyAction = false;
        });
      }
    }
  }

  Future<void> _showErrorDetailsDialog(
    BuildContext context,
    ReasonEntry entry,
    String detail,
  ) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return showDialog<void>(
      context: context,
      builder: (BuildContext dialogContext) {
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
            entry.title,
            style: textTheme.titleLarge?.copyWith(color: palette.text),
          ),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (entry.hint.isNotEmpty)
                Text(
                  entry.hint,
                  style: textTheme.bodyMedium?.copyWith(color: palette.text),
                ),
              if (detail.isNotEmpty && detail != entry.hint) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                Text(
                  detail,
                  style: textTheme.bodySmall?.copyWith(color: palette.textDim),
                ),
              ],
            ],
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(),
              child: Text(l10n.actionClose),
            ),
          ],
        );
      },
    );
  }

  String _resolveStrategyId(pb.ZapretStatus status, String? overrideId) {
    if (overrideId != null && overrideId.trim().isNotEmpty) {
      return overrideId.trim();
    }
    if (status.activeStrategyId.trim().isNotEmpty) {
      return status.activeStrategyId.trim();
    }
    if (status.strategies.isNotEmpty) {
      return status.strategies.first.id.trim();
    }
    return '';
  }

  bool _canConfigure(pb.ZapretStatus status) =>
      status.installed && _resolveStrategyId(status, null).isNotEmpty;

  Future<void> _applyConfig({
    String? strategyId,
    pb.ZapretGameFilterMode? gameFilterMode,
    pb.ZapretIpsetMode? ipsetMode,
  }) async {
    final pb.ZapretStatus current = ref.read(zapretProvider).status;
    final String nextStrategyId = _resolveStrategyId(current, strategyId);
    if (!current.installed || nextStrategyId.isEmpty) {
      return;
    }
    final pb.ZapretGameFilterMode nextGameFilter = gameFilterMode ??
        (current.gameFilterMode !=
                pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_UNSPECIFIED
            ? current.gameFilterMode
            : pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF);
    final pb.ZapretIpsetMode nextIpset = ipsetMode ??
        (current.ipsetMode != pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_UNSPECIFIED
            ? current.ipsetMode
            : pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST);

    await _runGuarded(() async {
      await ref.read(zapretProvider.notifier).setConfig(
            strategyId: nextStrategyId,
            gameFilterMode: nextGameFilter,
            ipsetMode: nextIpset,
          );
    });
  }

  Future<void> _handleRollback(pb.ZapretStatus status) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool? confirmed = await ConfirmSheet.show(
      context,
      title: l10n.zapretRollbackConfirmTitle,
      message: l10n.zapretRollbackConfirmMessage(
        status.previousVersion.isNotEmpty
            ? status.previousVersion
            : l10n.settingsVersionUnknown,
      ),
      confirmLabel: l10n.zapretRollbackButton,
      cancelLabel: l10n.actionCancel,
      isDestructive: false,
    );
    if (confirmed != true || !mounted) {
      return;
    }
    await _runGuarded(() async {
      await ref.read(zapretProvider.notifier).rollback();
    });
  }

  Future<void> _handleSaveUserList() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> lines = _userListController.text.split(RegExp(r'\r?\n'));
    await _runGuarded(() async {
      final int count =
          await ref.read(zapretProvider.notifier).writeUserList(lines);
      if (!mounted) {
        return;
      }
      setState(() {
        _userListDirty = false;
      });
      ScaffoldMessenger.maybeOf(context)?.showSnackBar(
        SnackBar(content: Text(l10n.zapretUserListSavedNotice(count))),
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    // Watch catalog so ReasonEntry values refresh once reasons.ru.json loads.
    ref.watch(reasonsCatalogProvider);

    final ZapretState zapretState = ref.watch(zapretProvider);
    final pb.ZapretStatus status = zapretState.status;

    ref.listen<List<String>>(
      zapretProvider.select((ZapretState s) => s.userListLines),
      (List<String>? previous, List<String> next) {
        if (!_userListDirty) {
          final String nextText = next.join('\n');
          if (_userListController.text != nextText) {
            _userListController.text = nextText;
          }
        }
      },
    );

    ref.listen<String?>(
      zapretProvider.select(
        (ZapretState s) =>
            _nonEmptyError(s.errorMessage) ?? _nonEmptyError(s.status.lastError),
      ),
      (String? previous, String? next) {
        if (next == null && _dismissedStateError != null) {
          setState(() {
            _dismissedStateError = null;
          });
        }
      },
    );

    final pb.ReasonCode stateReason = safeReasonCode(zapretState.lastReasonCode);
    final pb.ReasonCode effectiveReasonCode =
        _actionReasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED
            ? _actionReasonCode
            : stateReason;
    final bool hasReasonCode =
        effectiveReasonCode != pb.ReasonCode.REASON_CODE_UNSPECIFIED;
    final ReasonEntry? reasonEntry = hasReasonCode
        ? ref.watch(reasonEntryProvider(effectiveReasonCode))
        : null;

    final String? stateError = _nonEmptyError(zapretState.errorMessage) ??
        _nonEmptyError(status.lastError);
    final String? visibleError = _nonEmptyError(_actionError) ??
        (stateError != null && stateError != _dismissedStateError
            ? stateError
            : null);
    final bool showErrorNotice = hasReasonCode || visibleError != null;

    return Scaffold(
      backgroundColor: palette.bg,
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppTokens.space16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                l10n.zapretScreenTitle,
                style: textTheme.headlineSmall?.copyWith(color: palette.text),
              ),
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.zapretScreenSubtitle,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
              if (showErrorNotice) ...<Widget>[
                const SizedBox(height: AppTokens.space12),
                InlineNotice(
                  key: ZapretScreen.errorNoticeKey,
                  title: reasonEntry != null
                      ? reasonEntry.title
                      : l10n.zapretErrorTitle,
                  hint: reasonEntry != null
                      ? (reasonEntry.hint.isNotEmpty
                          ? reasonEntry.hint
                          : visibleError)
                      : visibleError,
                  actionLabel:
                      reasonEntry != null && reasonEntry.action.isNotEmpty
                          ? reasonEntry.action
                          : null,
                  onAction: reasonEntry != null && reasonEntry.action.isNotEmpty
                      ? () => unawaited(
                            _showErrorDetailsDialog(
                              context,
                              reasonEntry,
                              visibleError ?? '',
                            ),
                          )
                      : null,
                  onDismiss: () {
                    ref.read(zapretProvider.notifier).dismissInlineNotice();
                    setState(() {
                      _actionError = null;
                      _actionReasonCode = pb.ReasonCode.REASON_CODE_UNSPECIFIED;
                      _dismissedStateError = _nonEmptyError(status.lastError);
                    });
                  },
                ),
              ],
              const SizedBox(height: AppTokens.space16),
              _buildPackageCard(context, l10n, palette, textTheme, zapretState),
              const SizedBox(height: AppTokens.space16),
              _buildAutoProbeCard(
                context,
                l10n,
                palette,
                textTheme,
                zapretState,
              ),
              const SizedBox(height: AppTokens.space16),
              _buildStrategyCard(context, l10n, palette, textTheme, status),
              const SizedBox(height: AppTokens.space16),
              _buildGameFilterCard(context, l10n, palette, textTheme, status),
              const SizedBox(height: AppTokens.space16),
              _buildIpsetCard(context, l10n, palette, textTheme, status),
              const SizedBox(height: AppTokens.space16),
              _buildUserListCard(context, l10n, palette, textTheme),
              const SizedBox(height: AppTokens.space16),
              _buildDiscordCard(context, l10n, palette, textTheme, zapretState),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildPackageCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ZapretState state,
  ) {
    final pb.ZapretStatus status = state.status;
    final bool isBusy = _isBusyAction || state.isLoading;

    return SectionCard(
      key: ZapretScreen.packageCardKey,
      title: status.installed
          ? l10n.settingsZapretPackageTitle
          : l10n.zapretConsentTitle,
      subtitle: status.installed
          ? l10n.settingsZapretVersion(
              status.version.isNotEmpty
                  ? status.version
                  : l10n.settingsVersionUnknown,
            )
          : l10n.settingsZapretNotInstalled,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (!status.installed) ...<Widget>[
            Text(
              l10n.zapretConsentBody,
              style: textTheme.bodyMedium?.copyWith(color: palette.text),
            ),
            const SizedBox(height: AppTokens.space12),
          ] else ...<Widget>[
            Row(
              children: <Widget>[
                Icon(
                  status.running
                      ? Icons.check_circle_outline
                      : Icons.pause_circle_outline,
                  size: 18,
                  color: status.running ? palette.accent : palette.textDim,
                ),
                const SizedBox(width: AppTokens.space8),
                Expanded(
                  child: Text(
                    status.running
                        ? l10n.zapretStatusRunning
                        : l10n.zapretStatusStopped,
                    style: textTheme.bodyMedium?.copyWith(
                      color:
                          status.running ? palette.accentText : palette.textDim,
                    ),
                  ),
                ),
              ],
            ),
            if (status.previousVersion.isNotEmpty) ...<Widget>[
              const SizedBox(height: AppTokens.space4),
              Text(
                l10n.zapretPreviousVersion(status.previousVersion),
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            ],
            const SizedBox(height: AppTokens.space12),
          ],
          DecoratedBox(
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
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Icon(
                    Icons.security_outlined,
                    size: 18,
                    color: palette.info,
                  ),
                  const SizedBox(width: AppTokens.space8),
                  Expanded(
                    child: Text(
                      l10n.zapretDefenderNote,
                      style:
                          textTheme.bodySmall?.copyWith(color: palette.textDim),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          Wrap(
            spacing: AppTokens.space8,
            runSpacing: AppTokens.space8,
            children: <Widget>[
              if (!status.installed)
                FilledButton.icon(
                  key: ZapretScreen.installButtonKey,
                  onPressed: isBusy
                      ? null
                      : () => _runGuarded(
                            () => ref
                                .read(zapretProvider.notifier)
                                .installOrUpdate(),
                          ),
                  icon: const Icon(Icons.download_outlined, size: 18),
                  label: Text(l10n.zapretInstallButton),
                )
              else
                OutlinedButton.icon(
                  key: ZapretScreen.updateButtonKey,
                  onPressed: isBusy
                      ? null
                      : () => _runGuarded(
                            () => ref
                                .read(zapretProvider.notifier)
                                .installOrUpdate(),
                          ),
                  icon: const Icon(Icons.system_update_alt, size: 18),
                  label: Text(l10n.zapretUpdateButton),
                ),
              if (status.installed)
                OutlinedButton.icon(
                  key: ZapretScreen.rollbackButtonKey,
                  onPressed: !isBusy && status.rollbackAvailable
                      ? () => _handleRollback(status)
                      : null,
                  icon: const Icon(Icons.history, size: 18),
                  label: Text(l10n.zapretRollbackButton),
                ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildAutoProbeCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ZapretState state,
  ) {
    final List<StepListItem> items = state.autoProbeSteps.map(
      (pb.StepProgressEvent step) {
        final pb.ReasonCode stepReason = safeReasonCode(step.reasonCode);
        final ReasonEntry? stepReasonEntry =
            stepReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED
                ? ref.watch(reasonEntryProvider(stepReason))
                : null;
        final String title =
            stepReasonEntry != null && !stepReasonEntry.isFallback
                ? stepReasonEntry.title
                : (step.title.isNotEmpty
                    ? step.title
                    : (stepReasonEntry?.title ?? step.stepId));
        final String? detail = stepReasonEntry != null &&
                !stepReasonEntry.isFallback &&
                stepReasonEntry.hint.isNotEmpty
            ? stepReasonEntry.hint
            : (step.detail.isNotEmpty
                ? step.detail
                : (stepReasonEntry != null && stepReasonEntry.hint.isNotEmpty
                    ? stepReasonEntry.hint
                    : null));
        return StepListItem(
          id: step.stepId,
          title: title,
          status: step.status,
          detail: detail,
          elapsed: step.elapsedMs > 0
              ? Duration(milliseconds: step.elapsedMs.toInt())
              : null,
        );
      },
    ).toList();

    final bool canAutoProbe =
        state.status.installed && state.status.strategies.isNotEmpty;

    return SectionCard(
      title: l10n.zapretAutoProbeTitle,
      subtitle: l10n.zapretAutoProbeSubtitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Align(
            alignment: Alignment.centerLeft,
            child: FilledButton.icon(
              key: ZapretScreen.autoProbeButtonKey,
              onPressed: !canAutoProbe || state.isProbing || _isBusyAction
                  ? null
                  : () => _runGuarded(
                        () => ref.read(zapretProvider.notifier).startAutoProbe(),
                      ),
              icon: const Icon(Icons.auto_fix_high_outlined, size: 18),
              label: Text(
                state.isProbing
                    ? l10n.zapretAutoProbeRunning
                    : l10n.zapretAutoProbeButton,
              ),
            ),
          ),
          if (items.isNotEmpty || state.isProbing) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            StepList(
              key: ZapretScreen.autoProbeStepListKey,
              items: items,
              isRunning: state.isProbing,
              onCancel: state.isProbing
                  ? () => _runGuarded(
                        () =>
                            ref.read(zapretProvider.notifier).cancelAutoProbe(),
                      )
                  : null,
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildStrategyCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.ZapretStatus status,
  ) {
    final bool canSelect = status.installed && !_isBusyAction;
    return SectionCard(
      title: l10n.zapretStrategyTitle,
      subtitle: l10n.zapretStrategySubtitle,
      child: status.strategies.isEmpty
          ? Text(
              l10n.zapretStrategyEmpty,
              style: textTheme.bodySmall?.copyWith(color: palette.textDim),
            )
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: status.strategies.map((pb.ZapretStrategy strategy) {
                final bool selected = strategy.id == status.activeStrategyId;
                final String title = strategy.displayName.isNotEmpty
                    ? strategy.displayName
                    : strategy.id;
                return Padding(
                  padding: const EdgeInsets.only(bottom: AppTokens.space8),
                  child: _SelectionTile(
                    tileKey: ZapretScreen.strategyTileKey(strategy.id),
                    title: title,
                    subtitle: strategy.description.isNotEmpty
                        ? strategy.description
                        : null,
                    badgeLabel: strategy.recommended
                        ? l10n.zapretStrategyRecommended
                        : null,
                    selected: selected,
                    onTap: canSelect
                        ? () => _applyConfig(strategyId: strategy.id)
                        : null,
                  ),
                );
              }).toList(),
            ),
    );
  }

  Widget _buildGameFilterCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.ZapretStatus status,
  ) {
    final pb.ZapretGameFilterMode mode = status.gameFilterMode;
    final bool canConfigure = _canConfigure(status) && !_isBusyAction;

    final List<({pb.ZapretGameFilterMode value, String label, Key key})>
        options = <({pb.ZapretGameFilterMode value, String label, Key key})>[
      (
        value: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_OFF,
        label: l10n.zapretGameFilterOff,
        key: ZapretScreen.gameFilterOffKey,
      ),
      (
        value: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
        label: l10n.zapretGameFilterRtmpSafe,
        key: ZapretScreen.gameFilterRtmpSafeKey,
      ),
      (
        value: pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_FULL,
        label: l10n.zapretGameFilterFull,
        key: ZapretScreen.gameFilterFullKey,
      ),
    ];

    return SectionCard(
      title: l10n.zapretGameFilterTitle,
      subtitle: l10n.zapretGameFilterSubtitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          ...options.map((option) {
            final bool selected = mode == option.value;
            return Padding(
              padding: const EdgeInsets.only(bottom: AppTokens.space8),
              child: _SelectionTile(
                tileKey: option.key,
                title: option.label,
                selected: selected,
                onTap: canConfigure
                    ? () => _applyConfig(gameFilterMode: option.value)
                    : null,
              ),
            );
          }),
          if (mode ==
              pb.ZapretGameFilterMode.ZAPRET_GAME_FILTER_MODE_FULL) ...<Widget>[
            const SizedBox(height: AppTokens.space4),
            DecoratedBox(
              key: ZapretScreen.gameFilterWebRtcWarningKey,
              decoration: BoxDecoration(
                color: palette.surfaceHi,
                borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                border: Border.all(
                  color: palette.warn,
                  width: AppTokens.outlineWidth,
                ),
              ),
              child: Padding(
                padding: const EdgeInsets.all(AppTokens.space12),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Icon(
                      Icons.warning_amber_rounded,
                      size: 18,
                      color: palette.warn,
                    ),
                    const SizedBox(width: AppTokens.space8),
                    Expanded(
                      child: Text(
                        l10n.zapretGameFilterWebRtcWarning,
                        style: textTheme.bodySmall?.copyWith(
                          color: palette.warnText,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _buildIpsetCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    pb.ZapretStatus status,
  ) {
    final pb.ZapretIpsetMode mode = status.ipsetMode;
    final bool canConfigure = _canConfigure(status) && !_isBusyAction;

    final List<({pb.ZapretIpsetMode value, String label, Key key})> options =
        <({pb.ZapretIpsetMode value, String label, Key key})>[
      (
        value: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_ALL,
        label: l10n.zapretIpsetAll,
        key: ZapretScreen.ipsetAllKey,
      ),
      (
        value: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_LIST,
        label: l10n.zapretIpsetList,
        key: ZapretScreen.ipsetListKey,
      ),
      (
        value: pb.ZapretIpsetMode.ZAPRET_IPSET_MODE_OFF,
        label: l10n.zapretIpsetOff,
        key: ZapretScreen.ipsetOffKey,
      ),
    ];

    return SectionCard(
      title: l10n.zapretIpsetTitle,
      subtitle: l10n.zapretIpsetSubtitle,
      child: Wrap(
        spacing: AppTokens.space8,
        runSpacing: AppTokens.space8,
        children: options.map((option) {
          final bool selected = mode == option.value;
          return ChoiceChip(
            key: option.key,
            label: Text(option.label),
            selected: selected,
            onSelected: !canConfigure
                ? null
                : (bool isSelected) {
                    if (isSelected) {
                      unawaited(_applyConfig(ipsetMode: option.value));
                    }
                  },
          );
        }).toList(),
      ),
    );
  }

  Widget _buildUserListCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
  ) {
    return SectionCard(
      title: l10n.zapretUserListTitle,
      subtitle: l10n.zapretUserListSubtitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          TextField(
            key: ZapretScreen.userListFieldKey,
            controller: _userListController,
            minLines: 4,
            maxLines: 8,
            onChanged: (_) {
              if (!_userListDirty) {
                setState(() {
                  _userListDirty = true;
                });
              }
            },
            decoration: InputDecoration(
              hintText: l10n.zapretUserListHint,
              border: const OutlineInputBorder(),
            ),
          ),
          const SizedBox(height: AppTokens.space12),
          Align(
            alignment: Alignment.centerRight,
            child: FilledButton.icon(
              key: ZapretScreen.userListSaveButtonKey,
              onPressed: _isBusyAction ? null : _handleSaveUserList,
              icon: const Icon(Icons.save_outlined, size: 18),
              label: Text(l10n.zapretUserListSaveButton),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildDiscordCard(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ZapretState state,
  ) {
    final pb.ClearDiscordCacheResponse? lastClear = state.lastDiscordClear;
    final String? clearedSummary = lastClear == null
        ? null
        : l10n.zapretDiscordClearedResult(
            lastClear.clearedBranches.isEmpty
                ? l10n.zapretDiscordBranchNone
                : lastClear.clearedBranches.join(', '),
            formatBytes(lastClear.freedBytes.toInt(), l10n),
          );

    return SectionCard(
      title: l10n.zapretDiscordTitle,
      subtitle: l10n.zapretDiscordSubtitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Align(
            alignment: Alignment.centerLeft,
            child: OutlinedButton.icon(
              key: ZapretScreen.clearDiscordCacheButtonKey,
              onPressed: _isBusyAction
                  ? null
                  : () => _runGuarded(
                        () => ref
                            .read(zapretProvider.notifier)
                            .clearDiscordCache(),
                      ),
              icon: const Icon(Icons.cleaning_services_outlined, size: 18),
              label: Text(l10n.zapretDiscordClearButton),
            ),
          ),
          if (clearedSummary != null) ...<Widget>[
            const SizedBox(height: AppTokens.space12),
            Text(
              clearedSummary,
              key: ZapretScreen.discordClearResultKey,
              style: textTheme.bodySmall?.copyWith(color: palette.accentText),
            ),
          ],
        ],
      ),
    );
  }
}

class _SelectionTile extends StatelessWidget {
  const _SelectionTile({
    this.tileKey,
    required this.title,
    this.subtitle,
    this.badgeLabel,
    required this.selected,
    this.onTap,
  });

  final Key? tileKey;
  final String title;
  final String? subtitle;
  final String? badgeLabel;
  final bool selected;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Material(
      color: selected ? palette.surfaceHi : palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: selected ? palette.accent : palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        key: tileKey,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(AppTokens.space12),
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
                  children: <Widget>[
                    Row(
                      children: <Widget>[
                        Flexible(
                          child: Text(
                            title,
                            style: textTheme.bodyMedium?.copyWith(
                              color: palette.text,
                              fontWeight:
                                  selected ? FontWeight.w600 : FontWeight.w400,
                            ),
                          ),
                        ),
                        if (badgeLabel != null) ...<Widget>[
                          const SizedBox(width: AppTokens.space8),
                          DecoratedBox(
                            decoration: BoxDecoration(
                              color: palette.surfaceHi,
                              borderRadius:
                                  BorderRadius.circular(AppTokens.radiusFull),
                              border: Border.all(
                                color: palette.accent,
                                width: AppTokens.outlineWidth,
                              ),
                            ),
                            child: Padding(
                              padding: const EdgeInsets.symmetric(
                                horizontal: AppTokens.space8,
                                vertical: AppTokens.space4,
                              ),
                              child: Text(
                                badgeLabel!,
                                style: textTheme.labelSmall?.copyWith(
                                  color: palette.accentText,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                    if (subtitle != null) ...<Widget>[
                      const SizedBox(height: AppTokens.space4),
                      Text(
                        subtitle!,
                        style: textTheme.bodySmall?.copyWith(
                          color: palette.textDim,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
