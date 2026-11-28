import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/domain/reason_entry.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';
import 'package:gungnir_vpn/l10n/app_localizations_ru.dart';
import 'package:gungnir_vpn/ui/screens/home/home_status_matrix.dart';

File _resolveRepoFile(String relativePath) {
  final File direct = File(relativePath);
  if (direct.existsSync()) {
    return direct;
  }
  return File('../$relativePath');
}

pb.ConnectionState _fixtureStateToProto(String name) {
  switch (name) {
    case 'Idle':
      return pb.ConnectionState.CONNECTION_STATE_IDLE;
    case 'Probing':
      return pb.ConnectionState.CONNECTION_STATE_PROBING;
    case 'Starting':
      return pb.ConnectionState.CONNECTION_STATE_STARTING;
    case 'ConnectedUnverified':
      return pb.ConnectionState.CONNECTION_STATE_CONNECTED_UNVERIFIED;
    case 'ConnectedVerified':
      return pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED;
    case 'Applying':
      return pb.ConnectionState.CONNECTION_STATE_APPLYING;
    case 'Rollback':
      return pb.ConnectionState.CONNECTION_STATE_ROLLBACK;
    case 'Verifying':
      return pb.ConnectionState.CONNECTION_STATE_VERIFYING;
    case 'Degraded':
      return pb.ConnectionState.CONNECTION_STATE_DEGRADED;
    case 'Switching':
      return pb.ConnectionState.CONNECTION_STATE_SWITCHING;
    case 'Quarantine':
      return pb.ConnectionState.CONNECTION_STATE_QUARANTINE;
    case 'Failover':
      return pb.ConnectionState.CONNECTION_STATE_FAILOVER;
    case 'Offline':
      return pb.ConnectionState.CONNECTION_STATE_OFFLINE;
    case 'Suspended':
      return pb.ConnectionState.CONNECTION_STATE_SUSPENDED;
    case 'Attention':
      return pb.ConnectionState.CONNECTION_STATE_ATTENTION;
    case 'Fault':
      return pb.ConnectionState.CONNECTION_STATE_FAULT;
    case 'Stopping':
      return pb.ConnectionState.CONNECTION_STATE_STOPPING;
    default:
      throw ArgumentError('Unknown fixture state: $name');
  }
}

void main() {
  late ReasonsRepository reasonsRepo;
  late List<String> fixtureStateNames;
  final AppLocalizations l10n = AppLocalizationsRu();
  const AppPalette palette = AppPalette.dark;

  setUpAll(() {
    final File fsmFile = _resolveRepoFile(
      '.contracts/fixtures/fsm_transitions_v3_5.json',
    );
    final Map<String, dynamic> fsmJson =
        jsonDecode(fsmFile.readAsStringSync()) as Map<String, dynamic>;
    fixtureStateNames = (fsmJson['states'] as List<dynamic>).cast<String>();

    final File reasonsFile = _resolveRepoFile(
      'api/gen/dart/assets/reasons.ru.json',
    );
    reasonsRepo = ReasonsRepository()
      ..loadFromJsonString(reasonsFile.readAsStringSync());
  });

  group('C-FSM-V35 & HomeStatusPresentation matrix', () {
    test('covers every one of the 17 canonical FSM states from fixture', () {
      expect(fixtureStateNames.length, 17);
      final List<pb.ConnectionState> fixtureProtoStates =
          fixtureStateNames.map(_fixtureStateToProto).toList();
      expect(kCanonicalFsmStates, equals(fixtureProtoStates));

      final pb.ServerSummary activeServer = pb.ServerSummary(
        entryId: 'entry-fi-01',
        remarks: 'Helsinki',
        countryCode: 'FI',
        latencyMs: 42,
      );
      final pb.ServerSummary lastServer = pb.ServerSummary(
        entryId: 'entry-de-01',
        remarks: 'Frankfurt',
        countryCode: 'DE',
        isLastUsed: true,
        latencyMs: 38,
      );

      for (final pb.ConnectionState state in fixtureProtoStates) {
        final pb.ReasonCode reason =
            state == pb.ConnectionState.CONNECTION_STATE_ATTENTION
                ? pb.ReasonCode.REASON_CODE_HWID_LIMIT
                : (state == pb.ConnectionState.CONNECTION_STATE_FAULT
                    ? pb.ReasonCode.REASON_CODE_CORE_CRASH
                    : pb.ReasonCode.REASON_CODE_UNSPECIFIED);

        final HomeStatusPresentation pres = resolveHomeStatusPresentation(
          status: pb.EngineStatus(
            state: state,
            reasonCode: reason,
            activeEntryId: activeServer.entryId,
            activeOutboundTag: 'proxy-fi-1',
            previousExitIp: 'Helsinki',
            exitIp: '95.142.33.12',
            exitCountryCode: 'FI',
            activeLatencyMs: 42,
            probeCompleted: 2,
            probeTotal: 5,
          ),
          l10n: l10n,
          palette: palette,
          reasonEntry: reasonsRepo.resolve(reason),
          activeServer: activeServer,
          lastServer: lastServer,
        );

        expect(pres.state, state);
        expect(pres.title, isNotEmpty, reason: 'Missing title for $state');

        if (state == pb.ConnectionState.CONNECTION_STATE_ATTENTION ||
            state == pb.ConnectionState.CONNECTION_STATE_FAULT) {
          expect(pres.hasRedFlash, isTrue);
          expect(pres.showReasonCard, isTrue);
          expect(pres.titleColor, palette.danger);
        } else {
          expect(
            pres.hasRedFlash,
            isFalse,
            reason: 'Unexpected red flash in $state',
          );
          expect(pres.showReasonCard, isFalse);
          expect(pres.titleColor, isNot(palette.danger));
        }

        if (state == pb.ConnectionState.CONNECTION_STATE_SUSPENDED ||
            state == pb.ConnectionState.CONNECTION_STATE_STOPPING) {
          expect(pres.primaryButtonEnabled, isFalse);
          expect(pres.primaryButtonLabel, isNull);
          expect(pres.primaryButtonAction, HomePrimaryActionKind.none);
        } else {
          expect(pres.primaryButtonEnabled, isTrue);
          expect(pres.primaryButtonLabel, isNotEmpty);
        }
      }
    });

    test('explicitly verifies Probing, Rollback, Verifying, Switching, and Applying', () {
      final HomeStatusPresentation probing = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_PROBING,
          probeCompleted: 1,
          probeTotal: 3,
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
      );
      expect(probing.title, l10n.statusProbing);
      expect(probing.subtitle, l10n.failoverProgress(1, 3));
      expect(probing.orbVisual, HomeOrbVisualKind.probing);
      expect(probing.primaryButtonLabel, l10n.actionCancel);
      expect(probing.primaryButtonAction, HomePrimaryActionKind.cancel);
      expect(probing.hasRedFlash, isFalse);

      final HomeStatusPresentation rollback = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_ROLLBACK,
          reasonCode: pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED,
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry:
            reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED),
      );
      expect(rollback.title, l10n.statusRollback);
      expect(rollback.subtitle, l10n.statusRollbackSubtitle);
      expect(rollback.orbVisual, HomeOrbVisualKind.rollback);
      expect(rollback.primaryButtonLabel, l10n.actionDisconnect);
      expect(rollback.hasRedFlash, isFalse);

      final HomeStatusPresentation verifying = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_VERIFYING,
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
      );
      expect(verifying.title, l10n.statusVerifying);
      expect(verifying.subtitle, l10n.statusCheckingChannel);
      expect(verifying.orbVisual, HomeOrbVisualKind.verifying);
      expect(verifying.primaryButtonLabel, l10n.actionDisconnect);
      expect(verifying.hasRedFlash, isFalse);

      final HomeStatusPresentation switching = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_SWITCHING,
          previousExitIp: 'Helsinki',
          activeOutboundTag: 'Frankfurt',
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
        activeServer: pb.ServerSummary(entryId: 'de', remarks: 'Frankfurt'),
      );
      expect(switching.title, l10n.statusSwitching);
      expect(switching.subtitle, 'Был Helsinki, будет Frankfurt');
      expect(switching.orbVisual, HomeOrbVisualKind.switching);
      expect(switching.hasRedFlash, isFalse);

      final HomeStatusPresentation applying = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_APPLYING,
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
      );
      expect(applying.title, l10n.statusApplying);
      expect(applying.orbVisual, HomeOrbVisualKind.applying);
      expect(applying.hasRedFlash, isFalse);
    });

    test('verifies every reason severity in reasons.ru.json', () {
      expect(reasonsRepo.hasAllCanonicalCodes, isTrue);
      for (final pb.ReasonCode code in pb.ReasonCode.values) {
        if (code == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
          continue;
        }
        final ReasonEntry entry = reasonsRepo.resolve(code);
        expect(entry.isFallback, isFalse);
        if (code == pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL ||
            code == pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED) {
          expect(entry.severity, ReasonSeverity.inlineNotice);
        } else {
          expect(entry.severity, ReasonSeverity.reasonCard);
        }
      }
    });

    test('negative: unknown state & unknown reason degrade safely, helpers clamp/validate', () {
      final HomeStatusPresentation fallback = resolveHomeStatusPresentation(
        status: pb.EngineStatus(
          state: pb.ConnectionState.CONNECTION_STATE_UNSPECIFIED,
          reasonCode: pb.ReasonCode.REASON_CODE_UNSPECIFIED,
        ),
        l10n: l10n,
        palette: palette,
        reasonEntry: reasonsRepo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED),
        hasSubscription: false,
      );
      expect(fallback.state, pb.ConnectionState.CONNECTION_STATE_IDLE);
      expect(fallback.title, l10n.statusVpnOff);
      expect(fallback.subtitle, l10n.homeNoSubscription);
      expect(fallback.primaryButtonAction, HomePrimaryActionKind.connect);

      expect(
        clampProfileTitle(
          'Очень длинное название провайдера более 25 символов',
          fallback: l10n.homeDefaultProfile,
        ).characters.length,
        lessThanOrEqualTo(25),
      );
      expect(
        clampProfileTitle('   ', fallback: l10n.homeDefaultProfile),
        l10n.homeDefaultProfile,
      );
      expect(countryCodeToFlag('DE'), '🇩🇪');
      expect(countryCodeToFlag('invalid'), '');
      expect(countryCodeToFlag(null), '');
    });
  });
}
