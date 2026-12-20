// This is a generated file - do not edit.
//
// Generated from engine.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

class ErrorCode extends $pb.ProtobufEnum {
  static const ErrorCode ERROR_CODE_UNSPECIFIED =
      ErrorCode._(0, _omitEnumNames ? '' : 'ERROR_CODE_UNSPECIFIED');
  static const ErrorCode ERROR_CODE_INVALID_ARGUMENT =
      ErrorCode._(1, _omitEnumNames ? '' : 'ERROR_CODE_INVALID_ARGUMENT');
  static const ErrorCode ERROR_CODE_FRAME_TOO_LARGE =
      ErrorCode._(2, _omitEnumNames ? '' : 'ERROR_CODE_FRAME_TOO_LARGE');
  static const ErrorCode ERROR_CODE_EMPTY_FRAME =
      ErrorCode._(3, _omitEnumNames ? '' : 'ERROR_CODE_EMPTY_FRAME');
  static const ErrorCode ERROR_CODE_UNKNOWN_METHOD =
      ErrorCode._(4, _omitEnumNames ? '' : 'ERROR_CODE_UNKNOWN_METHOD');
  static const ErrorCode ERROR_CODE_NOT_FOUND =
      ErrorCode._(5, _omitEnumNames ? '' : 'ERROR_CODE_NOT_FOUND');
  static const ErrorCode ERROR_CODE_PERMISSION_DENIED =
      ErrorCode._(6, _omitEnumNames ? '' : 'ERROR_CODE_PERMISSION_DENIED');
  static const ErrorCode ERROR_CODE_LIFECYCLE_LOCKED =
      ErrorCode._(7, _omitEnumNames ? '' : 'ERROR_CODE_LIFECYCLE_LOCKED');
  static const ErrorCode ERROR_CODE_INTERNAL =
      ErrorCode._(8, _omitEnumNames ? '' : 'ERROR_CODE_INTERNAL');
  static const ErrorCode ERROR_CODE_UNAVAILABLE =
      ErrorCode._(9, _omitEnumNames ? '' : 'ERROR_CODE_UNAVAILABLE');
  static const ErrorCode ERROR_CODE_CANCELLED =
      ErrorCode._(10, _omitEnumNames ? '' : 'ERROR_CODE_CANCELLED');
  static const ErrorCode ERROR_CODE_TIMEOUT =
      ErrorCode._(11, _omitEnumNames ? '' : 'ERROR_CODE_TIMEOUT');

  static const $core.List<ErrorCode> values = <ErrorCode>[
    ERROR_CODE_UNSPECIFIED,
    ERROR_CODE_INVALID_ARGUMENT,
    ERROR_CODE_FRAME_TOO_LARGE,
    ERROR_CODE_EMPTY_FRAME,
    ERROR_CODE_UNKNOWN_METHOD,
    ERROR_CODE_NOT_FOUND,
    ERROR_CODE_PERMISSION_DENIED,
    ERROR_CODE_LIFECYCLE_LOCKED,
    ERROR_CODE_INTERNAL,
    ERROR_CODE_UNAVAILABLE,
    ERROR_CODE_CANCELLED,
    ERROR_CODE_TIMEOUT,
  ];

  static final $core.List<ErrorCode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 11);
  static ErrorCode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ErrorCode._(super.value, super.name);
}

class ConnectionState extends $pb.ProtobufEnum {
  static const ConnectionState CONNECTION_STATE_UNSPECIFIED = ConnectionState._(
      0, _omitEnumNames ? '' : 'CONNECTION_STATE_UNSPECIFIED');
  static const ConnectionState CONNECTION_STATE_IDLE =
      ConnectionState._(1, _omitEnumNames ? '' : 'CONNECTION_STATE_IDLE');
  static const ConnectionState CONNECTION_STATE_PROBING =
      ConnectionState._(2, _omitEnumNames ? '' : 'CONNECTION_STATE_PROBING');
  static const ConnectionState CONNECTION_STATE_STARTING =
      ConnectionState._(3, _omitEnumNames ? '' : 'CONNECTION_STATE_STARTING');
  static const ConnectionState CONNECTION_STATE_CONNECTED_UNVERIFIED =
      ConnectionState._(
          4, _omitEnumNames ? '' : 'CONNECTION_STATE_CONNECTED_UNVERIFIED');
  static const ConnectionState CONNECTION_STATE_CONNECTED_VERIFIED =
      ConnectionState._(
          5, _omitEnumNames ? '' : 'CONNECTION_STATE_CONNECTED_VERIFIED');
  static const ConnectionState CONNECTION_STATE_APPLYING =
      ConnectionState._(6, _omitEnumNames ? '' : 'CONNECTION_STATE_APPLYING');
  static const ConnectionState CONNECTION_STATE_ROLLBACK =
      ConnectionState._(7, _omitEnumNames ? '' : 'CONNECTION_STATE_ROLLBACK');
  static const ConnectionState CONNECTION_STATE_VERIFYING =
      ConnectionState._(8, _omitEnumNames ? '' : 'CONNECTION_STATE_VERIFYING');
  static const ConnectionState CONNECTION_STATE_DEGRADED =
      ConnectionState._(9, _omitEnumNames ? '' : 'CONNECTION_STATE_DEGRADED');
  static const ConnectionState CONNECTION_STATE_SWITCHING =
      ConnectionState._(10, _omitEnumNames ? '' : 'CONNECTION_STATE_SWITCHING');
  static const ConnectionState CONNECTION_STATE_QUARANTINE = ConnectionState._(
      11, _omitEnumNames ? '' : 'CONNECTION_STATE_QUARANTINE');
  static const ConnectionState CONNECTION_STATE_FAILOVER =
      ConnectionState._(12, _omitEnumNames ? '' : 'CONNECTION_STATE_FAILOVER');
  static const ConnectionState CONNECTION_STATE_OFFLINE =
      ConnectionState._(13, _omitEnumNames ? '' : 'CONNECTION_STATE_OFFLINE');
  static const ConnectionState CONNECTION_STATE_SUSPENDED =
      ConnectionState._(14, _omitEnumNames ? '' : 'CONNECTION_STATE_SUSPENDED');
  static const ConnectionState CONNECTION_STATE_ATTENTION =
      ConnectionState._(15, _omitEnumNames ? '' : 'CONNECTION_STATE_ATTENTION');
  static const ConnectionState CONNECTION_STATE_FAULT =
      ConnectionState._(16, _omitEnumNames ? '' : 'CONNECTION_STATE_FAULT');
  static const ConnectionState CONNECTION_STATE_STOPPING =
      ConnectionState._(17, _omitEnumNames ? '' : 'CONNECTION_STATE_STOPPING');

  static const $core.List<ConnectionState> values = <ConnectionState>[
    CONNECTION_STATE_UNSPECIFIED,
    CONNECTION_STATE_IDLE,
    CONNECTION_STATE_PROBING,
    CONNECTION_STATE_STARTING,
    CONNECTION_STATE_CONNECTED_UNVERIFIED,
    CONNECTION_STATE_CONNECTED_VERIFIED,
    CONNECTION_STATE_APPLYING,
    CONNECTION_STATE_ROLLBACK,
    CONNECTION_STATE_VERIFYING,
    CONNECTION_STATE_DEGRADED,
    CONNECTION_STATE_SWITCHING,
    CONNECTION_STATE_QUARANTINE,
    CONNECTION_STATE_FAILOVER,
    CONNECTION_STATE_OFFLINE,
    CONNECTION_STATE_SUSPENDED,
    CONNECTION_STATE_ATTENTION,
    CONNECTION_STATE_FAULT,
    CONNECTION_STATE_STOPPING,
  ];

  static final $core.List<ConnectionState?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 17);
  static ConnectionState? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ConnectionState._(super.value, super.name);
}

class ReasonCode extends $pb.ProtobufEnum {
  static const ReasonCode REASON_CODE_UNSPECIFIED =
      ReasonCode._(0, _omitEnumNames ? '' : 'REASON_CODE_UNSPECIFIED');
  static const ReasonCode REASON_CODE_NET_DOWN =
      ReasonCode._(1, _omitEnumNames ? '' : 'REASON_CODE_NET_DOWN');
  static const ReasonCode REASON_CODE_NODE_STALL_16KB =
      ReasonCode._(2, _omitEnumNames ? '' : 'REASON_CODE_NODE_STALL_16KB');
  static const ReasonCode REASON_CODE_DEAD_PIPE =
      ReasonCode._(3, _omitEnumNames ? '' : 'REASON_CODE_DEAD_PIPE');
  static const ReasonCode REASON_CODE_NODE_TIMEOUT =
      ReasonCode._(4, _omitEnumNames ? '' : 'REASON_CODE_NODE_TIMEOUT');
  static const ReasonCode REASON_CODE_DNS_FAIL =
      ReasonCode._(5, _omitEnumNames ? '' : 'REASON_CODE_DNS_FAIL');
  static const ReasonCode REASON_CODE_SUB_FETCH_FAIL =
      ReasonCode._(6, _omitEnumNames ? '' : 'REASON_CODE_SUB_FETCH_FAIL');
  static const ReasonCode REASON_CODE_SUB_EXPIRED =
      ReasonCode._(7, _omitEnumNames ? '' : 'REASON_CODE_SUB_EXPIRED');
  static const ReasonCode REASON_CODE_SUB_QUOTA =
      ReasonCode._(8, _omitEnumNames ? '' : 'REASON_CODE_SUB_QUOTA');
  static const ReasonCode REASON_CODE_SUB_STUB =
      ReasonCode._(9, _omitEnumNames ? '' : 'REASON_CODE_SUB_STUB');
  static const ReasonCode REASON_CODE_HWID_LIMIT =
      ReasonCode._(10, _omitEnumNames ? '' : 'REASON_CODE_HWID_LIMIT');
  static const ReasonCode REASON_CODE_CONFIG_INVALID =
      ReasonCode._(11, _omitEnumNames ? '' : 'REASON_CODE_CONFIG_INVALID');
  static const ReasonCode REASON_CODE_CORE_CRASH =
      ReasonCode._(12, _omitEnumNames ? '' : 'REASON_CODE_CORE_CRASH');
  static const ReasonCode REASON_CODE_TUN_FAIL =
      ReasonCode._(13, _omitEnumNames ? '' : 'REASON_CODE_TUN_FAIL');
  static const ReasonCode REASON_CODE_WINTUN_MISSING =
      ReasonCode._(14, _omitEnumNames ? '' : 'REASON_CODE_WINTUN_MISSING');
  static const ReasonCode REASON_CODE_PERM_VPN_DENIED =
      ReasonCode._(15, _omitEnumNames ? '' : 'REASON_CODE_PERM_VPN_DENIED');
  static const ReasonCode REASON_CODE_REVOKED_BY_SYSTEM =
      ReasonCode._(16, _omitEnumNames ? '' : 'REASON_CODE_REVOKED_BY_SYSTEM');
  static const ReasonCode REASON_CODE_KILLSWITCH_ACTIVE =
      ReasonCode._(17, _omitEnumNames ? '' : 'REASON_CODE_KILLSWITCH_ACTIVE');
  static const ReasonCode REASON_CODE_ROLLBACK_APPLIED =
      ReasonCode._(18, _omitEnumNames ? '' : 'REASON_CODE_ROLLBACK_APPLIED');

  static const $core.List<ReasonCode> values = <ReasonCode>[
    REASON_CODE_UNSPECIFIED,
    REASON_CODE_NET_DOWN,
    REASON_CODE_NODE_STALL_16KB,
    REASON_CODE_DEAD_PIPE,
    REASON_CODE_NODE_TIMEOUT,
    REASON_CODE_DNS_FAIL,
    REASON_CODE_SUB_FETCH_FAIL,
    REASON_CODE_SUB_EXPIRED,
    REASON_CODE_SUB_QUOTA,
    REASON_CODE_SUB_STUB,
    REASON_CODE_HWID_LIMIT,
    REASON_CODE_CONFIG_INVALID,
    REASON_CODE_CORE_CRASH,
    REASON_CODE_TUN_FAIL,
    REASON_CODE_WINTUN_MISSING,
    REASON_CODE_PERM_VPN_DENIED,
    REASON_CODE_REVOKED_BY_SYSTEM,
    REASON_CODE_KILLSWITCH_ACTIVE,
    REASON_CODE_ROLLBACK_APPLIED,
  ];

  static final $core.List<ReasonCode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 18);
  static ReasonCode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ReasonCode._(super.value, super.name);
}

class ConnectionMode extends $pb.ProtobufEnum {
  static const ConnectionMode CONNECTION_MODE_UNSPECIFIED =
      ConnectionMode._(0, _omitEnumNames ? '' : 'CONNECTION_MODE_UNSPECIFIED');
  static const ConnectionMode CONNECTION_MODE_VPN =
      ConnectionMode._(1, _omitEnumNames ? '' : 'CONNECTION_MODE_VPN');
  static const ConnectionMode CONNECTION_MODE_ZAPRET =
      ConnectionMode._(2, _omitEnumNames ? '' : 'CONNECTION_MODE_ZAPRET');
  static const ConnectionMode CONNECTION_MODE_HYBRID =
      ConnectionMode._(3, _omitEnumNames ? '' : 'CONNECTION_MODE_HYBRID');

  static const $core.List<ConnectionMode> values = <ConnectionMode>[
    CONNECTION_MODE_UNSPECIFIED,
    CONNECTION_MODE_VPN,
    CONNECTION_MODE_ZAPRET,
    CONNECTION_MODE_HYBRID,
  ];

  static final $core.List<ConnectionMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static ConnectionMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ConnectionMode._(super.value, super.name);
}

class ServerClass extends $pb.ProtobufEnum {
  static const ServerClass SERVER_CLASS_UNSPECIFIED =
      ServerClass._(0, _omitEnumNames ? '' : 'SERVER_CLASS_UNSPECIFIED');
  static const ServerClass SERVER_CLASS_SINGLE =
      ServerClass._(1, _omitEnumNames ? '' : 'SERVER_CLASS_SINGLE');
  static const ServerClass SERVER_CLASS_POOL =
      ServerClass._(2, _omitEnumNames ? '' : 'SERVER_CLASS_POOL');
  static const ServerClass SERVER_CLASS_STUB =
      ServerClass._(3, _omitEnumNames ? '' : 'SERVER_CLASS_STUB');

  static const $core.List<ServerClass> values = <ServerClass>[
    SERVER_CLASS_UNSPECIFIED,
    SERVER_CLASS_SINGLE,
    SERVER_CLASS_POOL,
    SERVER_CLASS_STUB,
  ];

  static final $core.List<ServerClass?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static ServerClass? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ServerClass._(super.value, super.name);
}

class NetworkTransportType extends $pb.ProtobufEnum {
  static const NetworkTransportType NETWORK_TRANSPORT_TYPE_UNSPECIFIED =
      NetworkTransportType._(
          0, _omitEnumNames ? '' : 'NETWORK_TRANSPORT_TYPE_UNSPECIFIED');
  static const NetworkTransportType NETWORK_TRANSPORT_TYPE_WIFI =
      NetworkTransportType._(
          1, _omitEnumNames ? '' : 'NETWORK_TRANSPORT_TYPE_WIFI');
  static const NetworkTransportType NETWORK_TRANSPORT_TYPE_CELLULAR =
      NetworkTransportType._(
          2, _omitEnumNames ? '' : 'NETWORK_TRANSPORT_TYPE_CELLULAR');
  static const NetworkTransportType NETWORK_TRANSPORT_TYPE_ETHERNET =
      NetworkTransportType._(
          3, _omitEnumNames ? '' : 'NETWORK_TRANSPORT_TYPE_ETHERNET');
  static const NetworkTransportType NETWORK_TRANSPORT_TYPE_OTHER =
      NetworkTransportType._(
          4, _omitEnumNames ? '' : 'NETWORK_TRANSPORT_TYPE_OTHER');

  static const $core.List<NetworkTransportType> values = <NetworkTransportType>[
    NETWORK_TRANSPORT_TYPE_UNSPECIFIED,
    NETWORK_TRANSPORT_TYPE_WIFI,
    NETWORK_TRANSPORT_TYPE_CELLULAR,
    NETWORK_TRANSPORT_TYPE_ETHERNET,
    NETWORK_TRANSPORT_TYPE_OTHER,
  ];

  static final $core.List<NetworkTransportType?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static NetworkTransportType? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const NetworkTransportType._(super.value, super.name);
}

class WatchdogPowerProfile extends $pb.ProtobufEnum {
  static const WatchdogPowerProfile WATCHDOG_POWER_PROFILE_UNSPECIFIED =
      WatchdogPowerProfile._(
          0, _omitEnumNames ? '' : 'WATCHDOG_POWER_PROFILE_UNSPECIFIED');
  static const WatchdogPowerProfile WATCHDOG_POWER_PROFILE_AUTO =
      WatchdogPowerProfile._(
          1, _omitEnumNames ? '' : 'WATCHDOG_POWER_PROFILE_AUTO');
  static const WatchdogPowerProfile WATCHDOG_POWER_PROFILE_NORMAL =
      WatchdogPowerProfile._(
          2, _omitEnumNames ? '' : 'WATCHDOG_POWER_PROFILE_NORMAL');
  static const WatchdogPowerProfile WATCHDOG_POWER_PROFILE_ECO =
      WatchdogPowerProfile._(
          3, _omitEnumNames ? '' : 'WATCHDOG_POWER_PROFILE_ECO');

  static const $core.List<WatchdogPowerProfile> values = <WatchdogPowerProfile>[
    WATCHDOG_POWER_PROFILE_UNSPECIFIED,
    WATCHDOG_POWER_PROFILE_AUTO,
    WATCHDOG_POWER_PROFILE_NORMAL,
    WATCHDOG_POWER_PROFILE_ECO,
  ];

  static final $core.List<WatchdogPowerProfile?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static WatchdogPowerProfile? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const WatchdogPowerProfile._(super.value, super.name);
}

class WatchdogThresholdsSource extends $pb.ProtobufEnum {
  static const WatchdogThresholdsSource WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED =
      WatchdogThresholdsSource._(
          0, _omitEnumNames ? '' : 'WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED');
  static const WatchdogThresholdsSource WATCHDOG_THRESHOLDS_SOURCE_BUILTIN =
      WatchdogThresholdsSource._(
          1, _omitEnumNames ? '' : 'WATCHDOG_THRESHOLDS_SOURCE_BUILTIN');
  static const WatchdogThresholdsSource
      WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE = WatchdogThresholdsSource._(2,
          _omitEnumNames ? '' : 'WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE');
  static const WatchdogThresholdsSource WATCHDOG_THRESHOLDS_SOURCE_ERROR =
      WatchdogThresholdsSource._(
          3, _omitEnumNames ? '' : 'WATCHDOG_THRESHOLDS_SOURCE_ERROR');

  static const $core.List<WatchdogThresholdsSource> values =
      <WatchdogThresholdsSource>[
    WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED,
    WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
    WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE,
    WATCHDOG_THRESHOLDS_SOURCE_ERROR,
  ];

  static final $core.List<WatchdogThresholdsSource?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static WatchdogThresholdsSource? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const WatchdogThresholdsSource._(super.value, super.name);
}

class WatchdogStandbyUnavailableReason extends $pb.ProtobufEnum {
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED =
      WatchdogStandbyUnavailableReason._(
          0,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE =
      WatchdogStandbyUnavailableReason._(1,
          _omitEnumNames ? '' : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE =
      WatchdogStandbyUnavailableReason._(
          2,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL =
      WatchdogStandbyUnavailableReason._(3,
          _omitEnumNames ? '' : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY =
      WatchdogStandbyUnavailableReason._(
          4,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE =
      WatchdogStandbyUnavailableReason._(
          5,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY =
      WatchdogStandbyUnavailableReason._(
          6,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED =
      WatchdogStandbyUnavailableReason._(7,
          _omitEnumNames ? '' : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING =
      WatchdogStandbyUnavailableReason._(
          8,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED =
      WatchdogStandbyUnavailableReason._(
          9,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED');
  static const WatchdogStandbyUnavailableReason
      WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET =
      WatchdogStandbyUnavailableReason._(
          10,
          _omitEnumNames
              ? ''
              : 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET');

  static const $core.List<WatchdogStandbyUnavailableReason> values =
      <WatchdogStandbyUnavailableReason>[
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED,
    WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET,
  ];

  static final $core.List<WatchdogStandbyUnavailableReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 10);
  static WatchdogStandbyUnavailableReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const WatchdogStandbyUnavailableReason._(super.value, super.name);
}

class WatchdogAutoSwitchKind extends $pb.ProtobufEnum {
  static const WatchdogAutoSwitchKind WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED =
      WatchdogAutoSwitchKind._(
          0, _omitEnumNames ? '' : 'WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED');
  static const WatchdogAutoSwitchKind WATCHDOG_AUTO_SWITCH_KIND_NODE =
      WatchdogAutoSwitchKind._(
          1, _omitEnumNames ? '' : 'WATCHDOG_AUTO_SWITCH_KIND_NODE');
  static const WatchdogAutoSwitchKind WATCHDOG_AUTO_SWITCH_KIND_ENTRY =
      WatchdogAutoSwitchKind._(
          2, _omitEnumNames ? '' : 'WATCHDOG_AUTO_SWITCH_KIND_ENTRY');

  static const $core.List<WatchdogAutoSwitchKind> values =
      <WatchdogAutoSwitchKind>[
    WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED,
    WATCHDOG_AUTO_SWITCH_KIND_NODE,
    WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
  ];

  static final $core.List<WatchdogAutoSwitchKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static WatchdogAutoSwitchKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const WatchdogAutoSwitchKind._(super.value, super.name);
}

class AppRoutingPolicy extends $pb.ProtobufEnum {
  static const AppRoutingPolicy APP_ROUTING_POLICY_UNSPECIFIED =
      AppRoutingPolicy._(
          0, _omitEnumNames ? '' : 'APP_ROUTING_POLICY_UNSPECIFIED');
  static const AppRoutingPolicy APP_ROUTING_POLICY_ALL_VIA_VPN =
      AppRoutingPolicy._(
          1, _omitEnumNames ? '' : 'APP_ROUTING_POLICY_ALL_VIA_VPN');
  static const AppRoutingPolicy APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED =
      AppRoutingPolicy._(
          2, _omitEnumNames ? '' : 'APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED');
  static const AppRoutingPolicy APP_ROUTING_POLICY_ONLY_SELECTED =
      AppRoutingPolicy._(
          3, _omitEnumNames ? '' : 'APP_ROUTING_POLICY_ONLY_SELECTED');

  static const $core.List<AppRoutingPolicy> values = <AppRoutingPolicy>[
    APP_ROUTING_POLICY_UNSPECIFIED,
    APP_ROUTING_POLICY_ALL_VIA_VPN,
    APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED,
    APP_ROUTING_POLICY_ONLY_SELECTED,
  ];

  static final $core.List<AppRoutingPolicy?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static AppRoutingPolicy? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AppRoutingPolicy._(super.value, super.name);
}

class DomainRuleAction extends $pb.ProtobufEnum {
  static const DomainRuleAction DOMAIN_RULE_ACTION_UNSPECIFIED =
      DomainRuleAction._(
          0, _omitEnumNames ? '' : 'DOMAIN_RULE_ACTION_UNSPECIFIED');
  static const DomainRuleAction DOMAIN_RULE_ACTION_DIRECT =
      DomainRuleAction._(1, _omitEnumNames ? '' : 'DOMAIN_RULE_ACTION_DIRECT');
  static const DomainRuleAction DOMAIN_RULE_ACTION_PROXY =
      DomainRuleAction._(2, _omitEnumNames ? '' : 'DOMAIN_RULE_ACTION_PROXY');
  static const DomainRuleAction DOMAIN_RULE_ACTION_BLOCK =
      DomainRuleAction._(3, _omitEnumNames ? '' : 'DOMAIN_RULE_ACTION_BLOCK');

  static const $core.List<DomainRuleAction> values = <DomainRuleAction>[
    DOMAIN_RULE_ACTION_UNSPECIFIED,
    DOMAIN_RULE_ACTION_DIRECT,
    DOMAIN_RULE_ACTION_PROXY,
    DOMAIN_RULE_ACTION_BLOCK,
  ];

  static final $core.List<DomainRuleAction?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static DomainRuleAction? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const DomainRuleAction._(super.value, super.name);
}

class RulesMode extends $pb.ProtobufEnum {
  static const RulesMode RULES_MODE_UNSPECIFIED =
      RulesMode._(0, _omitEnumNames ? '' : 'RULES_MODE_UNSPECIFIED');
  static const RulesMode RULES_MODE_USE_PROVIDER =
      RulesMode._(1, _omitEnumNames ? '' : 'RULES_MODE_USE_PROVIDER');
  static const RulesMode RULES_MODE_ONLY_USER =
      RulesMode._(2, _omitEnumNames ? '' : 'RULES_MODE_ONLY_USER');

  static const $core.List<RulesMode> values = <RulesMode>[
    RULES_MODE_UNSPECIFIED,
    RULES_MODE_USE_PROVIDER,
    RULES_MODE_ONLY_USER,
  ];

  static final $core.List<RulesMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static RulesMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const RulesMode._(super.value, super.name);
}

class Ipv6Policy extends $pb.ProtobufEnum {
  static const Ipv6Policy IPV6_POLICY_UNSPECIFIED =
      Ipv6Policy._(0, _omitEnumNames ? '' : 'IPV6_POLICY_UNSPECIFIED');
  static const Ipv6Policy IPV6_POLICY_BLOCK =
      Ipv6Policy._(1, _omitEnumNames ? '' : 'IPV6_POLICY_BLOCK');
  static const Ipv6Policy IPV6_POLICY_ROUTE_VIA_TUN =
      Ipv6Policy._(2, _omitEnumNames ? '' : 'IPV6_POLICY_ROUTE_VIA_TUN');
  static const Ipv6Policy IPV6_POLICY_DIRECT =
      Ipv6Policy._(3, _omitEnumNames ? '' : 'IPV6_POLICY_DIRECT');

  static const $core.List<Ipv6Policy> values = <Ipv6Policy>[
    IPV6_POLICY_UNSPECIFIED,
    IPV6_POLICY_BLOCK,
    IPV6_POLICY_ROUTE_VIA_TUN,
    IPV6_POLICY_DIRECT,
  ];

  static final $core.List<Ipv6Policy?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static Ipv6Policy? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const Ipv6Policy._(super.value, super.name);
}

class ZapretGameFilterMode extends $pb.ProtobufEnum {
  static const ZapretGameFilterMode ZAPRET_GAME_FILTER_MODE_UNSPECIFIED =
      ZapretGameFilterMode._(
          0, _omitEnumNames ? '' : 'ZAPRET_GAME_FILTER_MODE_UNSPECIFIED');
  static const ZapretGameFilterMode ZAPRET_GAME_FILTER_MODE_OFF =
      ZapretGameFilterMode._(
          1, _omitEnumNames ? '' : 'ZAPRET_GAME_FILTER_MODE_OFF');
  static const ZapretGameFilterMode ZAPRET_GAME_FILTER_MODE_RTMP_SAFE =
      ZapretGameFilterMode._(
          2, _omitEnumNames ? '' : 'ZAPRET_GAME_FILTER_MODE_RTMP_SAFE');
  static const ZapretGameFilterMode ZAPRET_GAME_FILTER_MODE_FULL =
      ZapretGameFilterMode._(
          3, _omitEnumNames ? '' : 'ZAPRET_GAME_FILTER_MODE_FULL');

  static const $core.List<ZapretGameFilterMode> values = <ZapretGameFilterMode>[
    ZAPRET_GAME_FILTER_MODE_UNSPECIFIED,
    ZAPRET_GAME_FILTER_MODE_OFF,
    ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
    ZAPRET_GAME_FILTER_MODE_FULL,
  ];

  static final $core.List<ZapretGameFilterMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static ZapretGameFilterMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ZapretGameFilterMode._(super.value, super.name);
}

class ZapretIpsetMode extends $pb.ProtobufEnum {
  static const ZapretIpsetMode ZAPRET_IPSET_MODE_UNSPECIFIED =
      ZapretIpsetMode._(
          0, _omitEnumNames ? '' : 'ZAPRET_IPSET_MODE_UNSPECIFIED');
  static const ZapretIpsetMode ZAPRET_IPSET_MODE_ALL =
      ZapretIpsetMode._(1, _omitEnumNames ? '' : 'ZAPRET_IPSET_MODE_ALL');
  static const ZapretIpsetMode ZAPRET_IPSET_MODE_LIST =
      ZapretIpsetMode._(2, _omitEnumNames ? '' : 'ZAPRET_IPSET_MODE_LIST');
  static const ZapretIpsetMode ZAPRET_IPSET_MODE_OFF =
      ZapretIpsetMode._(3, _omitEnumNames ? '' : 'ZAPRET_IPSET_MODE_OFF');

  static const $core.List<ZapretIpsetMode> values = <ZapretIpsetMode>[
    ZAPRET_IPSET_MODE_UNSPECIFIED,
    ZAPRET_IPSET_MODE_ALL,
    ZAPRET_IPSET_MODE_LIST,
    ZAPRET_IPSET_MODE_OFF,
  ];

  static final $core.List<ZapretIpsetMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static ZapretIpsetMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ZapretIpsetMode._(super.value, super.name);
}

class ZapretSelectionMode extends $pb.ProtobufEnum {
  static const ZapretSelectionMode ZAPRET_SELECTION_MODE_UNSPECIFIED =
      ZapretSelectionMode._(
          0, _omitEnumNames ? '' : 'ZAPRET_SELECTION_MODE_UNSPECIFIED');
  static const ZapretSelectionMode ZAPRET_SELECTION_MODE_AUTO =
      ZapretSelectionMode._(
          1, _omitEnumNames ? '' : 'ZAPRET_SELECTION_MODE_AUTO');
  static const ZapretSelectionMode ZAPRET_SELECTION_MODE_MANUAL =
      ZapretSelectionMode._(
          2, _omitEnumNames ? '' : 'ZAPRET_SELECTION_MODE_MANUAL');

  static const $core.List<ZapretSelectionMode> values = <ZapretSelectionMode>[
    ZAPRET_SELECTION_MODE_UNSPECIFIED,
    ZAPRET_SELECTION_MODE_AUTO,
    ZAPRET_SELECTION_MODE_MANUAL,
  ];

  static final $core.List<ZapretSelectionMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static ZapretSelectionMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ZapretSelectionMode._(super.value, super.name);
}

class ZapretReserveUnavailableReason extends $pb.ProtobufEnum {
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED =
      ZapretReserveUnavailableReason._(
          0,
          _omitEnumNames
              ? ''
              : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE =
      ZapretReserveUnavailableReason._(1,
          _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_VPN_MODE =
      ZapretReserveUnavailableReason._(2,
          _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_VPN_MODE');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY =
      ZapretReserveUnavailableReason._(3,
          _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED =
      ZapretReserveUnavailableReason._(
          4, _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY =
      ZapretReserveUnavailableReason._(
          5, _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED =
      ZapretReserveUnavailableReason._(
          6,
          _omitEnumNames
              ? ''
              : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE =
      ZapretReserveUnavailableReason._(
          7,
          _omitEnumNames
              ? ''
              : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE');
  static const ZapretReserveUnavailableReason
      ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING =
      ZapretReserveUnavailableReason._(
          8, _omitEnumNames ? '' : 'ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING');

  static const $core.List<ZapretReserveUnavailableReason> values =
      <ZapretReserveUnavailableReason>[
    ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_VPN_MODE,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE,
    ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING,
  ];

  static final $core.List<ZapretReserveUnavailableReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 8);
  static ZapretReserveUnavailableReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ZapretReserveUnavailableReason._(super.value, super.name);
}

class ZapretWatchdogEventKind extends $pb.ProtobufEnum {
  static const ZapretWatchdogEventKind ZAPRET_WATCHDOG_EVENT_KIND_UNSPECIFIED =
      ZapretWatchdogEventKind._(
          0, _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_UNSPECIFIED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED =
      ZapretWatchdogEventKind._(
          1,
          _omitEnumNames
              ? ''
              : 'ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED =
      ZapretWatchdogEventKind._(
          2,
          _omitEnumNames
              ? ''
              : 'ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED = ZapretWatchdogEventKind._(
          3,
          _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED = ZapretWatchdogEventKind._(4,
          _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK =
      ZapretWatchdogEventKind._(
          5,
          _omitEnumNames
              ? ''
              : 'ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK');
  static const ZapretWatchdogEventKind ZAPRET_WATCHDOG_EVENT_KIND_QUARANTINED =
      ZapretWatchdogEventKind._(
          6, _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_QUARANTINED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED = ZapretWatchdogEventKind._(7,
          _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_NET_CHANGED_RESET = ZapretWatchdogEventKind._(
          8,
          _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_NET_CHANGED_RESET');
  static const ZapretWatchdogEventKind
      ZAPRET_WATCHDOG_EVENT_KIND_PROBE_CANCELLED = ZapretWatchdogEventKind._(9,
          _omitEnumNames ? '' : 'ZAPRET_WATCHDOG_EVENT_KIND_PROBE_CANCELLED');

  static const $core.List<ZapretWatchdogEventKind> values =
      <ZapretWatchdogEventKind>[
    ZAPRET_WATCHDOG_EVENT_KIND_UNSPECIFIED,
    ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
    ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED,
    ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
    ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED,
    ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK,
    ZAPRET_WATCHDOG_EVENT_KIND_QUARANTINED,
    ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED,
    ZAPRET_WATCHDOG_EVENT_KIND_NET_CHANGED_RESET,
    ZAPRET_WATCHDOG_EVENT_KIND_PROBE_CANCELLED,
  ];

  static final $core.List<ZapretWatchdogEventKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 9);
  static ZapretWatchdogEventKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ZapretWatchdogEventKind._(super.value, super.name);
}

class StepTaskKind extends $pb.ProtobufEnum {
  static const StepTaskKind STEP_TASK_KIND_UNSPECIFIED =
      StepTaskKind._(0, _omitEnumNames ? '' : 'STEP_TASK_KIND_UNSPECIFIED');
  static const StepTaskKind STEP_TASK_KIND_DIAGNOSTICS =
      StepTaskKind._(1, _omitEnumNames ? '' : 'STEP_TASK_KIND_DIAGNOSTICS');
  static const StepTaskKind STEP_TASK_KIND_ZAPRET_AUTO_PROBE = StepTaskKind._(
      2, _omitEnumNames ? '' : 'STEP_TASK_KIND_ZAPRET_AUTO_PROBE');

  static const $core.List<StepTaskKind> values = <StepTaskKind>[
    STEP_TASK_KIND_UNSPECIFIED,
    STEP_TASK_KIND_DIAGNOSTICS,
    STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
  ];

  static final $core.List<StepTaskKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static StepTaskKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const StepTaskKind._(super.value, super.name);
}

class StepStatus extends $pb.ProtobufEnum {
  static const StepStatus STEP_STATUS_UNSPECIFIED =
      StepStatus._(0, _omitEnumNames ? '' : 'STEP_STATUS_UNSPECIFIED');
  static const StepStatus STEP_STATUS_PENDING =
      StepStatus._(1, _omitEnumNames ? '' : 'STEP_STATUS_PENDING');
  static const StepStatus STEP_STATUS_RUNNING =
      StepStatus._(2, _omitEnumNames ? '' : 'STEP_STATUS_RUNNING');
  static const StepStatus STEP_STATUS_PASSED =
      StepStatus._(3, _omitEnumNames ? '' : 'STEP_STATUS_PASSED');
  static const StepStatus STEP_STATUS_WARNING =
      StepStatus._(4, _omitEnumNames ? '' : 'STEP_STATUS_WARNING');
  static const StepStatus STEP_STATUS_FAILED =
      StepStatus._(5, _omitEnumNames ? '' : 'STEP_STATUS_FAILED');
  static const StepStatus STEP_STATUS_CANCELLED =
      StepStatus._(6, _omitEnumNames ? '' : 'STEP_STATUS_CANCELLED');

  static const $core.List<StepStatus> values = <StepStatus>[
    STEP_STATUS_UNSPECIFIED,
    STEP_STATUS_PENDING,
    STEP_STATUS_RUNNING,
    STEP_STATUS_PASSED,
    STEP_STATUS_WARNING,
    STEP_STATUS_FAILED,
    STEP_STATUS_CANCELLED,
  ];

  static final $core.List<StepStatus?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 6);
  static StepStatus? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const StepStatus._(super.value, super.name);
}

class TransportMode extends $pb.ProtobufEnum {
  static const TransportMode TRANSPORT_MODE_UNSPECIFIED =
      TransportMode._(0, _omitEnumNames ? '' : 'TRANSPORT_MODE_UNSPECIFIED');
  static const TransportMode TRANSPORT_MODE_TUN =
      TransportMode._(1, _omitEnumNames ? '' : 'TRANSPORT_MODE_TUN');
  static const TransportMode TRANSPORT_MODE_SYSTEM_PROXY =
      TransportMode._(2, _omitEnumNames ? '' : 'TRANSPORT_MODE_SYSTEM_PROXY');

  static const $core.List<TransportMode> values = <TransportMode>[
    TRANSPORT_MODE_UNSPECIFIED,
    TRANSPORT_MODE_TUN,
    TRANSPORT_MODE_SYSTEM_PROXY,
  ];

  static final $core.List<TransportMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static TransportMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const TransportMode._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
