import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/router/app_router.dart';
import '../../../core/theme/tokens.dart';
import '../../../data/engine_client/engine_client.dart';
import '../../../domain/reason_entry.dart';
import '../../../domain/subscription_helpers.dart';
import '../../../l10n/app_localizations.dart';
import '../../../state/providers.dart';
import '../../components/components.dart';
import '../home/home.dart';
import 'onboarding_import_parser.dart';

/// Onboarding wizard steps for Windows v1.0 (`TDD §6.5.8`).
enum OnboardingStep {
  importSubscription,
  profileCheck,
  trustCard,
  firstConnect,
}

/// Callback signature for reading clipboard text (injectable in tests).
typedef ClipboardTextReader = Future<String?> Function();

/// Windows v1.0 First-Run Onboarding flow (`TDD §6.5.8`):
/// 1. Subscription import (clipboard auto-detect, URL input, `happ://` &
///    `v2raytun://` deep links, offline `EmptyState`)
/// 2. Profile loading (`SkeletonCard`) with immediate `Attention{SUB_STUB}` /
///    `Attention{HWID_LIMIT}` handling via `ReasonCard` + masked HWID copy
/// 3. Windows Trust Card ("Что с вашими данными")
/// 4. First start with `LeakCard` and Windows tray hint
class OnboardingScreen extends ConsumerStatefulWidget {
  const OnboardingScreen({
    super.key,
    this.autoCheckClipboard = true,
    this.clipboardReader,
    this.onCompleted,
    this.onOpenUrl,
  });

  static const Key urlInputKey = ValueKey<String>('onboarding-url-input');
  static const Key pasteButtonKey = ValueKey<String>('onboarding-paste-btn');
  static const Key submitButtonKey = ValueKey<String>('onboarding-submit-btn');
  static const Key clipboardBannerKey =
      ValueKey<String>('onboarding-clipboard-banner');
  static const Key clipboardUseButtonKey =
      ValueKey<String>('onboarding-clipboard-use-btn');
  static const Key profileContinueKey =
      ValueKey<String>('onboarding-profile-continue-btn');
  static const Key trustContinueKey =
      ValueKey<String>('onboarding-trust-continue-btn');
  static const Key connectButtonKey =
      ValueKey<String>('onboarding-connect-btn');
  static const Key finishButtonKey = ValueKey<String>('onboarding-finish-btn');
  static const Key skipButtonKey = ValueKey<String>('onboarding-skip-btn');
  static const Key offlineEmptyStateKey =
      ValueKey<String>('onboarding-offline-empty-state');

  final bool autoCheckClipboard;
  final ClipboardTextReader? clipboardReader;
  final VoidCallback? onCompleted;
  final ValueChanged<String>? onOpenUrl;

  @override
  ConsumerState<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends ConsumerState<OnboardingScreen> {
  late final TextEditingController _urlController;
  OnboardingStep _step = OnboardingStep.importSubscription;
  String? _detectedClipboardUrl;
  String? _inputValidationError;
  String? _importErrorMessage;
  bool _isOfflineError = false;

  @override
  void initState() {
    super.initState();
    _urlController = TextEditingController();
    Future<void>.microtask(() {
      ref.read(reasonsCatalogProvider);
      if (widget.autoCheckClipboard) {
        unawaited(_detectClipboardLink());
      }
    });
  }

  @override
  void dispose() {
    _urlController.dispose();
    super.dispose();
  }

  Future<String?> _readClipboardText() async {
    if (widget.clipboardReader != null) {
      return widget.clipboardReader!();
    }
    final ClipboardData? data = await Clipboard.getData(Clipboard.kTextPlain);
    return data?.text;
  }

  Future<void> _detectClipboardLink() async {
    try {
      final String? raw = await _readClipboardText();
      if (!mounted || raw == null) {
        return;
      }
      final SubscriptionImportInput? parsed = parseSubscriptionImportInput(raw);
      if (parsed != null) {
        setState(() {
          _detectedClipboardUrl = parsed.originalInput;
        });
      }
    } catch (_) {
      // Clipboard access may fail silently on headless/locked desktop sessions.
    }
  }

  Future<void> _pasteFromClipboard() async {
    try {
      final String? raw = await _readClipboardText();
      if (!mounted || raw == null || raw.trim().isEmpty) {
        return;
      }
      setState(() {
        _urlController.text = raw.trim();
        _inputValidationError = null;
      });
    } catch (_) {
      // Ignore clipboard failures.
    }
  }

  void _applyDetectedClipboard() {
    final String? detected = _detectedClipboardUrl;
    if (detected == null || detected.isEmpty) {
      return;
    }
    setState(() {
      _urlController.text = detected;
      _inputValidationError = null;
      _detectedClipboardUrl = null;
    });
  }

  Future<void> _submitImport() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final SubscriptionImportInput? parsed = parseSubscriptionImportInput(
      _urlController.text,
    );
    if (parsed == null) {
      setState(() {
        _inputValidationError = l10n.onboardingInvalidUrlError;
      });
      return;
    }

    final pb.ConnectionState initialConnState =
        ref.read(connectionProvider).status.state;
    setState(() {
      _inputValidationError = null;
      _importErrorMessage = null;
      _isOfflineError = false;
      _step = OnboardingStep.profileCheck;
    });
    ref.read(subscriptionProvider.notifier).dismissInlineNotice();

    if (initialConnState == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        initialConnState == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      try {
        await ref.read(connectionProvider.notifier).resetError();
      } catch (_) {
        // Best-effort terminal reset before starting a fresh import.
      }
      if (!mounted) {
        return;
      }
    }

    try {
      final pb.AddSubscriptionResponse resp = await ref
          .read(subscriptionProvider.notifier)
          .addSubscription(parsed.resolvedUrl);
      if (!mounted) {
        return;
      }
      final pb.ReasonCode respReason = safeReasonCode(resp.reasonCode);
      final pb.SubscriptionInfo? sub = resp.hasSubscription()
          ? resp.subscription
          : ref.read(subscriptionProvider).subscription;
      final bool isAttentionImport =
          respReason == pb.ReasonCode.REASON_CODE_SUB_STUB ||
              respReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT ||
              respReason == pb.ReasonCode.REASON_CODE_SUB_EXPIRED ||
              respReason == pb.ReasonCode.REASON_CODE_SUB_QUOTA ||
              respReason == pb.ReasonCode.REASON_CODE_PERM_VPN_DENIED ||
              respReason == pb.ReasonCode.REASON_CODE_REVOKED_BY_SYSTEM ||
              respReason == pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL ||
              (sub != null &&
                  (sub.isStub ||
                      sub.hwid.hwidNotSupported ||
                      sub.hwid.hwidMaxDevicesReached ||
                      isSubscriptionExpired(sub) ||
                      isSubscriptionQuotaExceeded(sub)));
      final pb.ConnectionState currentConnState =
          ref.read(connectionProvider).status.state;
      final bool isCurrentAttention =
          currentConnState == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
              currentConnState == pb.ConnectionState.CONNECTION_STATE_FAULT;
      if (sub != null && !isAttentionImport && isCurrentAttention) {
        try {
          await ref.read(connectionProvider.notifier).resetError();
        } catch (_) {
          // Best-effort terminal reset before snapshot sync.
        }
      }
      if (!mounted) {
        return;
      }
      try {
        await ref.read(connectionProvider.notifier).refreshSnapshot();
      } catch (_) {
        // Snapshot sync is best-effort after import.
      }
    } on EngineRpcException catch (err) {
      if (!mounted) {
        return;
      }
      final bool isOffline = err.reasonCode == pb.ReasonCode.REASON_CODE_NET_DOWN ||
          err.code == pb.ErrorCode.ERROR_CODE_UNAVAILABLE;
      setState(() {
        _isOfflineError = isOffline;
        _importErrorMessage =
            err.message.trim().isNotEmpty ? err.message.trim() : err.toString();
      });
      if (!isOffline) {
        try {
          await ref.read(connectionProvider.notifier).refreshSnapshot();
        } catch (_) {
          // Snapshot sync is best-effort after failed import.
        }
      }
    } catch (err) {
      if (!mounted) {
        return;
      }
      setState(() {
        _importErrorMessage = err.toString();
      });
      try {
        await ref.read(connectionProvider.notifier).refreshSnapshot();
      } catch (_) {
        // Snapshot sync is best-effort after failed import.
      }
    }
  }

  Future<void> _retryFromOffline() async {
    setState(() {
      _isOfflineError = false;
    });
    try {
      await ref.read(connectionProvider.notifier).refreshSnapshot();
    } catch (_) {
      // Keep user in UI if daemon/network is still unavailable.
    }
    if (!mounted) {
      return;
    }
    if (_urlController.text.trim().isNotEmpty) {
      await _submitImport();
    }
  }

  Future<void> _openUrl(BuildContext context, String url) {
    return openUrlOrCopy(context, url, onOpenUrl: widget.onOpenUrl);
  }

  void _finishOnboarding(BuildContext context) {
    ref.read(onboardingDismissedProvider.notifier).markDismissed();
    if (widget.onCompleted != null) {
      widget.onCompleted!();
      return;
    }
    if (GoRouter.maybeOf(context) != null) {
      context.go(AppRoutes.home);
    }
  }

  pb.ReasonCode? _resolveAttentionReason(
    ConnectionViewState connState,
    SubscriptionState subState,
  ) {
    final pb.EngineStatus status = connState.status;
    if (status.state == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
        status.state == pb.ConnectionState.CONNECTION_STATE_FAULT) {
      final pb.ReasonCode statusReason = safeReasonCode(status.reasonCode);
      if (statusReason != pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
        return statusReason;
      }
    }
    final pb.ReasonCode subReason = safeReasonCode(subState.lastReasonCode);
    if (subReason == pb.ReasonCode.REASON_CODE_SUB_STUB ||
        subReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT ||
        subReason == pb.ReasonCode.REASON_CODE_SUB_EXPIRED ||
        subReason == pb.ReasonCode.REASON_CODE_SUB_QUOTA) {
      return subReason;
    }
    final pb.SubscriptionInfo? sub = subState.subscription;
    if (sub != null) {
      if (sub.hwid.hwidMaxDevicesReached) {
        return pb.ReasonCode.REASON_CODE_HWID_LIMIT;
      }
      if (sub.isStub || sub.hwid.hwidNotSupported) {
        return pb.ReasonCode.REASON_CODE_SUB_STUB;
      }
      if (isSubscriptionExpired(sub)) {
        return pb.ReasonCode.REASON_CODE_SUB_EXPIRED;
      }
      if (isSubscriptionQuotaExceeded(sub)) {
        return pb.ReasonCode.REASON_CODE_SUB_QUOTA;
      }
    }
    return null;
  }

  Future<void> _handleAttentionAction(
    BuildContext context,
    pb.ReasonCode code,
    pb.SubscriptionInfo? sub,
  ) async {
    switch (code) {
      case pb.ReasonCode.REASON_CODE_SUB_STUB:
        final String support = sub?.supportUrl.trim() ?? '';
        if (support.isNotEmpty) {
          await _openUrl(context, support);
        }
        break;
      case pb.ReasonCode.REASON_CODE_HWID_LIMIT:
      case pb.ReasonCode.REASON_CODE_SUB_QUOTA:
        final String cabinet = sub?.profileWebPageUrl.trim() ?? '';
        if (cabinet.isNotEmpty) {
          await _openUrl(context, cabinet);
        }
        break;
      case pb.ReasonCode.REASON_CODE_SUB_EXPIRED:
        final String renew = sub?.expireButtonLink.trim().isNotEmpty == true
            ? sub!.expireButtonLink.trim()
            : (sub?.profileWebPageUrl.trim() ?? '');
        if (renew.isNotEmpty) {
          await _openUrl(context, renew);
        }
        break;
      default:
        try {
          await ref.read(connectionProvider.notifier).resetError();
        } catch (_) {
          // Non-fatal.
        }
        break;
    }
  }

  Future<void> _startFirstConnection() async {
    try {
      await ref.read(connectionProvider.notifier).connect();
    } catch (_) {
      // ConnectionViewState captures errors or transitions to Attention/Fault.
    }
  }

  Future<void> _toggleStreamerModeSafely() async {
    try {
      await ref.read(streamerModeProvider.notifier).toggle();
    } catch (_) {
      // Error surfaced via SettingsState.errorMessage.
    }
  }

  Widget _buildAttentionReasonCard({
    required BuildContext context,
    required AppLocalizations l10n,
    required pb.ConnectionState connState,
    required pb.ReasonCode attentionReason,
    required pb.SubscriptionInfo? sub,
  }) {
    final ReasonEntry entry = ref.watch(reasonEntryProvider(attentionReason));
    final bool isHwidLimit =
        attentionReason == pb.ReasonCode.REASON_CODE_HWID_LIMIT;
    return ReasonCard(
      title: entry.title,
      hint: entry.hint,
      actionLabel: entry.action.isNotEmpty ? entry.action : null,
      isFault: connState == pb.ConnectionState.CONNECTION_STATE_FAULT,
      deviceModel: isHwidLimit ? sub?.hwid.deviceModel : null,
      deviceOs: isHwidLimit ? sub?.hwid.deviceOs : null,
      maskedHwid: isHwidLimit ? sub?.hwid.maskedHwid : null,
      onCopyHwid: () {
        ScaffoldMessenger.maybeOf(context)?.showSnackBar(
          SnackBar(content: Text(l10n.hwidCopiedNotice)),
        );
      },
      onAction: entry.action.isNotEmpty
          ? () => unawaited(
                _handleAttentionAction(context, attentionReason, sub),
              )
          : null,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    ref.watch(reasonsCatalogProvider);
    final ConnectionViewState connState = ref.watch(connectionProvider);
    final SubscriptionState subState = ref.watch(subscriptionProvider);
    final ServersState serversState = ref.watch(serversProvider);
    final bool streamerMode = ref.watch(streamerModeProvider);

    final bool isOffline = _isOfflineError ||
        connState.status.state == pb.ConnectionState.CONNECTION_STATE_OFFLINE;

    return Scaffold(
      backgroundColor: palette.bg,
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppTokens.space24),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 520),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(
                          l10n.onboardingTitle,
                          style: textTheme.headlineSmall
                              ?.copyWith(color: palette.text),
                        ),
                      ),
                      TextButton(
                        key: OnboardingScreen.skipButtonKey,
                        onPressed: () => _finishOnboarding(context),
                        child: Text(l10n.onboardingSkipToHome),
                      ),
                    ],
                  ),
                  const SizedBox(height: AppTokens.space12),
                  _StepProgressHeader(currentStep: _step),
                  const SizedBox(height: AppTokens.space24),
                  if (isOffline)
                    EmptyState(
                      key: OnboardingScreen.offlineEmptyStateKey,
                      icon: Icons.wifi_off_outlined,
                      title: l10n.statusOffline,
                      subtitle: l10n.statusOfflineSubtitle,
                      actionLabel: l10n.onboardingRetryOffline,
                      onAction: () => unawaited(_retryFromOffline()),
                      secondaryActionLabel: l10n.onboardingBack,
                      onSecondaryAction: () {
                        setState(() {
                          _isOfflineError = false;
                          _step = OnboardingStep.importSubscription;
                        });
                      },
                    )
                  else
                    _buildStepContent(
                      context: context,
                      l10n: l10n,
                      palette: palette,
                      textTheme: textTheme,
                      connState: connState,
                      subState: subState,
                      serversState: serversState,
                      streamerMode: streamerMode,
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildStepContent({
    required BuildContext context,
    required AppLocalizations l10n,
    required AppPalette palette,
    required TextTheme textTheme,
    required ConnectionViewState connState,
    required SubscriptionState subState,
    required ServersState serversState,
    required bool streamerMode,
  }) {
    switch (_step) {
      case OnboardingStep.importSubscription:
        return _buildImportStep(context, l10n, palette, textTheme);
      case OnboardingStep.profileCheck:
        return _buildProfileCheckStep(
          context,
          l10n,
          palette,
          textTheme,
          connState,
          subState,
          serversState,
        );
      case OnboardingStep.trustCard:
        return _buildTrustStep(context, l10n, palette, textTheme);
      case OnboardingStep.firstConnect:
        return _buildFirstConnectStep(
          context,
          l10n,
          palette,
          textTheme,
          connState,
          subState,
          streamerMode,
        );
    }
  }

  Widget _buildImportStep(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
  ) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              l10n.onboardingImportHeading,
              style: textTheme.titleLarge?.copyWith(color: palette.text),
            ),
            const SizedBox(height: AppTokens.space8),
            Text(
              l10n.onboardingImportSubtitle,
              style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
            ),
            if (_detectedClipboardUrl != null) ...<Widget>[
              const SizedBox(height: AppTokens.space16),
              DecoratedBox(
                key: OnboardingScreen.clipboardBannerKey,
                decoration: BoxDecoration(
                  color: palette.surfaceHi,
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  border: Border.all(
                    color: palette.accent,
                    width: AppTokens.outlineWidth,
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(AppTokens.space12),
                  child: Row(
                    children: <Widget>[
                      Icon(Icons.content_paste, size: 20, color: palette.accent),
                      const SizedBox(width: AppTokens.space12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisSize: MainAxisSize.min,
                          children: <Widget>[
                            Text(
                              l10n.onboardingClipboardDetected,
                              style: textTheme.labelLarge
                                  ?.copyWith(color: palette.text),
                            ),
                            const SizedBox(height: AppTokens.space4),
                            Text(
                              _detectedClipboardUrl!,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: textTheme.bodySmall
                                  ?.copyWith(color: palette.textDim),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(width: AppTokens.space8),
                      FilledButton(
                        key: OnboardingScreen.clipboardUseButtonKey,
                        onPressed: _applyDetectedClipboard,
                        child: Text(l10n.onboardingClipboardUse),
                      ),
                    ],
                  ),
                ),
              ),
            ],
            const SizedBox(height: AppTokens.space16),
            TextField(
              key: OnboardingScreen.urlInputKey,
              controller: _urlController,
              onChanged: (_) {
                if (_inputValidationError != null) {
                  setState(() {
                    _inputValidationError = null;
                  });
                }
              },
              style: textTheme.bodyMedium?.copyWith(color: palette.text),
              decoration: InputDecoration(
                labelText: l10n.onboardingUrlLabel,
                hintText: l10n.onboardingUrlHint,
                errorText: _inputValidationError,
                labelStyle:
                    textTheme.bodyMedium?.copyWith(color: palette.textDim),
                hintStyle:
                    textTheme.bodySmall?.copyWith(color: palette.textDim),
                filled: true,
                fillColor: palette.bg,
                suffixIcon: TextButton.icon(
                  key: OnboardingScreen.pasteButtonKey,
                  onPressed: () => unawaited(_pasteFromClipboard()),
                  icon: const Icon(Icons.paste, size: 16),
                  label: Text(l10n.onboardingPasteClipboard),
                ),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  borderSide: BorderSide(
                    color: palette.outline,
                    width: AppTokens.outlineWidth,
                  ),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  borderSide: BorderSide(
                    color: palette.outline,
                    width: AppTokens.outlineWidth,
                  ),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(AppTokens.radiusCard),
                  borderSide: BorderSide(
                    color: palette.accent,
                    width: AppTokens.outlineWidth,
                  ),
                ),
              ),
            ),
            const SizedBox(height: AppTokens.space16),
            FilledButton(
              key: OnboardingScreen.submitButtonKey,
              onPressed: () => unawaited(_submitImport()),
              child: Text(l10n.onboardingSubmitUrl),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildFetchErrorNotice({
    required AppLocalizations l10n,
    String? errorMessage,
  }) {
    final ReasonEntry fetchFailEntry = ref.watch(
      reasonEntryProvider(pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL),
    );
    final String hint = (errorMessage != null && errorMessage.isNotEmpty)
        ? errorMessage
        : fetchFailEntry.hint;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        InlineNotice(
          title: fetchFailEntry.title,
          hint: hint,
          actionLabel: fetchFailEntry.action.isNotEmpty
              ? fetchFailEntry.action
              : l10n.actionRetry,
          onAction: () => unawaited(_submitImport()),
        ),
        const SizedBox(height: AppTokens.space16),
        Align(
          alignment: Alignment.centerLeft,
          child: OutlinedButton(
            onPressed: () {
              setState(() {
                _importErrorMessage = null;
                _step = OnboardingStep.importSubscription;
              });
            },
            child: Text(l10n.onboardingBack),
          ),
        ),
      ],
    );
  }

  Widget _buildProfileCheckStep(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ConnectionViewState connState,
    SubscriptionState subState,
    ServersState serversState,
  ) {
    if (subState.isLoading) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(
            l10n.onboardingLoadingProfile,
            style: textTheme.titleMedium?.copyWith(color: palette.text),
          ),
          const SizedBox(height: AppTokens.space12),
          const SkeletonCard(lines: 3),
          const SizedBox(height: AppTokens.space12),
          const SkeletonCard(lines: 2),
        ],
      );
    }

    final pb.ReasonCode subReason = safeReasonCode(subState.lastReasonCode);
    final String? effectiveErrorMessage =
        (_importErrorMessage != null && _importErrorMessage!.isNotEmpty)
            ? _importErrorMessage
            : (subState.errorMessage != null &&
                    subState.errorMessage!.isNotEmpty)
                ? subState.errorMessage
                : null;
    if (effectiveErrorMessage != null ||
        subReason == pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL) {
      return _buildFetchErrorNotice(
        l10n: l10n,
        errorMessage: effectiveErrorMessage,
      );
    }

    final pb.ReasonCode? attentionReason =
        _resolveAttentionReason(connState, subState);
    if (attentionReason != null) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          _buildAttentionReasonCard(
            context: context,
            l10n: l10n,
            connState: connState.status.state,
            attentionReason: attentionReason,
            sub: subState.subscription,
          ),
          const SizedBox(height: AppTokens.space16),
          Row(
            children: <Widget>[
              OutlinedButton(
                onPressed: () {
                  setState(() {
                    _importErrorMessage = null;
                    _step = OnboardingStep.importSubscription;
                  });
                },
                child: Text(l10n.onboardingBack),
              ),
              const Spacer(),
              FilledButton(
                onPressed: () => unawaited(_submitImport()),
                child: Text(l10n.actionRetry),
              ),
            ],
          ),
        ],
      );
    }

    final pb.SubscriptionInfo? sub = subState.subscription;
    if (sub == null) {
      return _buildFetchErrorNotice(l10n: l10n);
    }
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(Icons.check_circle_outline, color: palette.accent),
                const SizedBox(width: AppTokens.space12),
                Expanded(
                  child: Text(
                    l10n.onboardingProfileReadyTitle,
                    style: textTheme.titleLarge?.copyWith(color: palette.text),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space12),
            Text(
              clampProfileTitle(
                sub.title,
                fallback: l10n.homeDefaultProfile,
              ),
              style: textTheme.titleMedium?.copyWith(color: palette.accentText),
            ),
            const SizedBox(height: AppTokens.space4),
            Text(
              l10n.serversCount(serversState.servers.length),
              style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
            ),
            const SizedBox(height: AppTokens.space24),
            Row(
              children: <Widget>[
                OutlinedButton(
                  onPressed: () {
                    setState(() {
                      _step = OnboardingStep.importSubscription;
                    });
                  },
                  child: Text(l10n.onboardingBack),
                ),
                const Spacer(),
                FilledButton(
                  key: OnboardingScreen.profileContinueKey,
                  onPressed: () {
                    setState(() {
                      _step = OnboardingStep.trustCard;
                    });
                  },
                  child: Text(l10n.onboardingContinue),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildTrustStep(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
  ) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(Icons.verified_user_outlined, color: palette.accent),
                const SizedBox(width: AppTokens.space12),
                Expanded(
                  child: Text(
                    l10n.onboardingTrustTitle,
                    style: textTheme.titleLarge?.copyWith(color: palette.text),
                  ),
                ),
              ],
            ),
            const SizedBox(height: AppTokens.space16),
            _TrustBullet(
              icon: Icons.lock_outline,
              title: l10n.onboardingTrustLocalTitle,
              body: l10n.onboardingTrustLocalBody,
            ),
            const SizedBox(height: AppTokens.space12),
            _TrustBullet(
              icon: Icons.public,
              title: l10n.onboardingTrustGeoTitle,
              body: l10n.onboardingTrustGeoBody,
            ),
            const SizedBox(height: AppTokens.space12),
            _TrustBullet(
              icon: Icons.visibility_off_outlined,
              title: l10n.onboardingTrustLogsTitle,
              body: l10n.onboardingTrustLogsBody,
            ),
            const SizedBox(height: AppTokens.space12),
            _TrustBullet(
              icon: Icons.desktop_windows_outlined,
              title: l10n.onboardingTrustServiceTitle,
              body: l10n.onboardingTrustServiceBody,
            ),
            const SizedBox(height: AppTokens.space24),
            Row(
              children: <Widget>[
                OutlinedButton(
                  onPressed: () {
                    setState(() {
                      _step = OnboardingStep.profileCheck;
                    });
                  },
                  child: Text(l10n.onboardingBack),
                ),
                const Spacer(),
                FilledButton(
                  key: OnboardingScreen.trustContinueKey,
                  onPressed: () {
                    setState(() {
                      _step = OnboardingStep.firstConnect;
                    });
                  },
                  child: Text(l10n.onboardingContinue),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildFirstConnectStep(
    BuildContext context,
    AppLocalizations l10n,
    AppPalette palette,
    TextTheme textTheme,
    ConnectionViewState connState,
    SubscriptionState subState,
    bool streamerMode,
  ) {
    final pb.EngineStatus status = connState.status;
    final bool isVerified =
        status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;
    final bool isConnected = isVerified ||
        status.state == pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED;
    final pb.ReasonCode? attentionReason =
        _resolveAttentionReason(connState, subState);

    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(AppTokens.space24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              l10n.onboardingFirstConnectTitle,
              style: textTheme.titleLarge?.copyWith(color: palette.text),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: AppTokens.space4),
            Text(
              l10n.onboardingFirstConnectSubtitle,
              style: textTheme.bodyMedium?.copyWith(color: palette.textDim),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: AppTokens.space16),
            Center(
              child: ConnectOrb(
                state: status.state,
                size: 180,
                probeCompleted: status.probeCompleted,
                probeTotal: status.probeTotal,
                onTap: status.state == pb.ConnectionState.CONNECTION_STATE_IDLE
                    ? () => unawaited(_startFirstConnection())
                    : null,
              ),
            ),
            const SizedBox(height: AppTokens.space16),
            if (attentionReason != null) ...<Widget>[
              _buildAttentionReasonCard(
                context: context,
                l10n: l10n,
                connState: status.state,
                attentionReason: attentionReason,
                sub: subState.subscription,
              ),
              const SizedBox(height: AppTokens.space16),
            ],
            if (isConnected) ...<Widget>[
              LeakCard(
                exitIp: status.exitIp,
                countryCode: status.exitCountryCode,
                countryFlag: countryCodeToFlag(status.exitCountryCode),
                countryName: status.exitCountryCode,
                previousExitIp: status.previousExitIp,
                streamerMode: streamerMode,
                isVerified: isVerified,
                onToggleStreamerMode: () {
                  unawaited(_toggleStreamerModeSafely());
                },
              ),
              const SizedBox(height: AppTokens.space12),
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
                    children: <Widget>[
                      Icon(
                        Icons.notifications_none,
                        size: 20,
                        color: palette.info,
                      ),
                      const SizedBox(width: AppTokens.space12),
                      Expanded(
                        child: Text(
                          l10n.onboardingTrayHint,
                          style: textTheme.bodySmall
                              ?.copyWith(color: palette.text),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: AppTokens.space16),
            ],
            Row(
              children: <Widget>[
                OutlinedButton(
                  onPressed: () {
                    setState(() {
                      _step = OnboardingStep.trustCard;
                    });
                  },
                  child: Text(l10n.onboardingBack),
                ),
                const Spacer(),
                if (!isConnected)
                  FilledButton(
                    key: OnboardingScreen.connectButtonKey,
                    onPressed: connState.isLoading ||
                            status.state !=
                                pb.ConnectionState.CONNECTION_STATE_IDLE
                        ? null
                        : () => unawaited(_startFirstConnection()),
                    child: Text(l10n.actionConnect),
                  )
                else
                  FilledButton(
                    key: OnboardingScreen.finishButtonKey,
                    onPressed: () => _finishOnboarding(context),
                    child: Text(l10n.onboardingFinishButton),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _StepProgressHeader extends StatelessWidget {
  const _StepProgressHeader({required this.currentStep});

  final OnboardingStep currentStep;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final List<String> labels = <String>[
      l10n.onboardingStepImport,
      l10n.onboardingStepProfile,
      l10n.onboardingStepTrust,
      l10n.onboardingStepConnect,
    ];

    return Wrap(
      spacing: AppTokens.space8,
      runSpacing: AppTokens.space8,
      children: List<Widget>.generate(labels.length, (int index) {
        final bool isActive = index == currentStep.index;
        final bool isDone = index < currentStep.index;
        final Color borderColor = isActive
            ? palette.accent
            : (isDone ? palette.info : palette.outline);
        final Color fgColor = isActive
            ? palette.accentText
            : (isDone ? palette.text : palette.textDim);
        return DecoratedBox(
          decoration: BoxDecoration(
            color: isActive ? palette.surfaceHi : palette.surface,
            borderRadius: BorderRadius.circular(AppTokens.radiusFull),
            border: Border.all(
              color: borderColor,
              width: AppTokens.outlineWidth,
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space12,
              vertical: AppTokens.space4,
            ),
            child: Text(
              labels[index],
              style: textTheme.labelMedium?.copyWith(color: fgColor),
            ),
          ),
        );
      }),
    );
  }
}

class _TrustBullet extends StatelessWidget {
  const _TrustBullet({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Icon(icon, size: 20, color: palette.info),
        const SizedBox(width: AppTokens.space12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                title,
                style: textTheme.titleMedium?.copyWith(color: palette.text),
              ),
              const SizedBox(height: AppTokens.space4),
              Text(
                body,
                style: textTheme.bodySmall?.copyWith(color: palette.textDim),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
