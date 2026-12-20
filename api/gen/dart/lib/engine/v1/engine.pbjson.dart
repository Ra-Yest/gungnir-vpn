// This is a generated file - do not edit.
//
// Generated from engine.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports
// ignore_for_file: unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use errorCodeDescriptor instead')
const ErrorCode$json = {
  '1': 'ErrorCode',
  '2': [
    {'1': 'ERROR_CODE_UNSPECIFIED', '2': 0},
    {'1': 'ERROR_CODE_INVALID_ARGUMENT', '2': 1},
    {'1': 'ERROR_CODE_FRAME_TOO_LARGE', '2': 2},
    {'1': 'ERROR_CODE_EMPTY_FRAME', '2': 3},
    {'1': 'ERROR_CODE_UNKNOWN_METHOD', '2': 4},
    {'1': 'ERROR_CODE_NOT_FOUND', '2': 5},
    {'1': 'ERROR_CODE_PERMISSION_DENIED', '2': 6},
    {'1': 'ERROR_CODE_LIFECYCLE_LOCKED', '2': 7},
    {'1': 'ERROR_CODE_INTERNAL', '2': 8},
    {'1': 'ERROR_CODE_UNAVAILABLE', '2': 9},
    {'1': 'ERROR_CODE_CANCELLED', '2': 10},
    {'1': 'ERROR_CODE_TIMEOUT', '2': 11},
  ],
};

/// Descriptor for `ErrorCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List errorCodeDescriptor = $convert.base64Decode(
    'CglFcnJvckNvZGUSGgoWRVJST1JfQ09ERV9VTlNQRUNJRklFRBAAEh8KG0VSUk9SX0NPREVfSU'
    '5WQUxJRF9BUkdVTUVOVBABEh4KGkVSUk9SX0NPREVfRlJBTUVfVE9PX0xBUkdFEAISGgoWRVJS'
    'T1JfQ09ERV9FTVBUWV9GUkFNRRADEh0KGUVSUk9SX0NPREVfVU5LTk9XTl9NRVRIT0QQBBIYCh'
    'RFUlJPUl9DT0RFX05PVF9GT1VORBAFEiAKHEVSUk9SX0NPREVfUEVSTUlTU0lPTl9ERU5JRUQQ'
    'BhIfChtFUlJPUl9DT0RFX0xJRkVDWUNMRV9MT0NLRUQQBxIXChNFUlJPUl9DT0RFX0lOVEVSTk'
    'FMEAgSGgoWRVJST1JfQ09ERV9VTkFWQUlMQUJMRRAJEhgKFEVSUk9SX0NPREVfQ0FOQ0VMTEVE'
    'EAoSFgoSRVJST1JfQ09ERV9USU1FT1VUEAs=');

@$core.Deprecated('Use connectionStateDescriptor instead')
const ConnectionState$json = {
  '1': 'ConnectionState',
  '2': [
    {'1': 'CONNECTION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'CONNECTION_STATE_IDLE', '2': 1},
    {'1': 'CONNECTION_STATE_PROBING', '2': 2},
    {'1': 'CONNECTION_STATE_STARTING', '2': 3},
    {'1': 'CONNECTION_STATE_CONNECTED_UNVERIFIED', '2': 4},
    {'1': 'CONNECTION_STATE_CONNECTED_VERIFIED', '2': 5},
    {'1': 'CONNECTION_STATE_APPLYING', '2': 6},
    {'1': 'CONNECTION_STATE_ROLLBACK', '2': 7},
    {'1': 'CONNECTION_STATE_VERIFYING', '2': 8},
    {'1': 'CONNECTION_STATE_DEGRADED', '2': 9},
    {'1': 'CONNECTION_STATE_SWITCHING', '2': 10},
    {'1': 'CONNECTION_STATE_QUARANTINE', '2': 11},
    {'1': 'CONNECTION_STATE_FAILOVER', '2': 12},
    {'1': 'CONNECTION_STATE_OFFLINE', '2': 13},
    {'1': 'CONNECTION_STATE_SUSPENDED', '2': 14},
    {'1': 'CONNECTION_STATE_ATTENTION', '2': 15},
    {'1': 'CONNECTION_STATE_FAULT', '2': 16},
    {'1': 'CONNECTION_STATE_STOPPING', '2': 17},
  ],
};

/// Descriptor for `ConnectionState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List connectionStateDescriptor = $convert.base64Decode(
    'Cg9Db25uZWN0aW9uU3RhdGUSIAocQ09OTkVDVElPTl9TVEFURV9VTlNQRUNJRklFRBAAEhkKFU'
    'NPTk5FQ1RJT05fU1RBVEVfSURMRRABEhwKGENPTk5FQ1RJT05fU1RBVEVfUFJPQklORxACEh0K'
    'GUNPTk5FQ1RJT05fU1RBVEVfU1RBUlRJTkcQAxIpCiVDT05ORUNUSU9OX1NUQVRFX0NPTk5FQ1'
    'RFRF9VTlZFUklGSUVEEAQSJwojQ09OTkVDVElPTl9TVEFURV9DT05ORUNURURfVkVSSUZJRUQQ'
    'BRIdChlDT05ORUNUSU9OX1NUQVRFX0FQUExZSU5HEAYSHQoZQ09OTkVDVElPTl9TVEFURV9ST0'
    'xMQkFDSxAHEh4KGkNPTk5FQ1RJT05fU1RBVEVfVkVSSUZZSU5HEAgSHQoZQ09OTkVDVElPTl9T'
    'VEFURV9ERUdSQURFRBAJEh4KGkNPTk5FQ1RJT05fU1RBVEVfU1dJVENISU5HEAoSHwobQ09OTk'
    'VDVElPTl9TVEFURV9RVUFSQU5USU5FEAsSHQoZQ09OTkVDVElPTl9TVEFURV9GQUlMT1ZFUhAM'
    'EhwKGENPTk5FQ1RJT05fU1RBVEVfT0ZGTElORRANEh4KGkNPTk5FQ1RJT05fU1RBVEVfU1VTUE'
    'VOREVEEA4SHgoaQ09OTkVDVElPTl9TVEFURV9BVFRFTlRJT04QDxIaChZDT05ORUNUSU9OX1NU'
    'QVRFX0ZBVUxUEBASHQoZQ09OTkVDVElPTl9TVEFURV9TVE9QUElORxAR');

@$core.Deprecated('Use reasonCodeDescriptor instead')
const ReasonCode$json = {
  '1': 'ReasonCode',
  '2': [
    {'1': 'REASON_CODE_UNSPECIFIED', '2': 0},
    {'1': 'REASON_CODE_NET_DOWN', '2': 1},
    {'1': 'REASON_CODE_NODE_STALL_16KB', '2': 2},
    {'1': 'REASON_CODE_DEAD_PIPE', '2': 3},
    {'1': 'REASON_CODE_NODE_TIMEOUT', '2': 4},
    {'1': 'REASON_CODE_DNS_FAIL', '2': 5},
    {'1': 'REASON_CODE_SUB_FETCH_FAIL', '2': 6},
    {'1': 'REASON_CODE_SUB_EXPIRED', '2': 7},
    {'1': 'REASON_CODE_SUB_QUOTA', '2': 8},
    {'1': 'REASON_CODE_SUB_STUB', '2': 9},
    {'1': 'REASON_CODE_HWID_LIMIT', '2': 10},
    {'1': 'REASON_CODE_CONFIG_INVALID', '2': 11},
    {'1': 'REASON_CODE_CORE_CRASH', '2': 12},
    {'1': 'REASON_CODE_TUN_FAIL', '2': 13},
    {'1': 'REASON_CODE_WINTUN_MISSING', '2': 14},
    {'1': 'REASON_CODE_PERM_VPN_DENIED', '2': 15},
    {'1': 'REASON_CODE_REVOKED_BY_SYSTEM', '2': 16},
    {'1': 'REASON_CODE_KILLSWITCH_ACTIVE', '2': 17},
    {'1': 'REASON_CODE_ROLLBACK_APPLIED', '2': 18},
  ],
};

/// Descriptor for `ReasonCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List reasonCodeDescriptor = $convert.base64Decode(
    'CgpSZWFzb25Db2RlEhsKF1JFQVNPTl9DT0RFX1VOU1BFQ0lGSUVEEAASGAoUUkVBU09OX0NPRE'
    'VfTkVUX0RPV04QARIfChtSRUFTT05fQ09ERV9OT0RFX1NUQUxMXzE2S0IQAhIZChVSRUFTT05f'
    'Q09ERV9ERUFEX1BJUEUQAxIcChhSRUFTT05fQ09ERV9OT0RFX1RJTUVPVVQQBBIYChRSRUFTT0'
    '5fQ09ERV9ETlNfRkFJTBAFEh4KGlJFQVNPTl9DT0RFX1NVQl9GRVRDSF9GQUlMEAYSGwoXUkVB'
    'U09OX0NPREVfU1VCX0VYUElSRUQQBxIZChVSRUFTT05fQ09ERV9TVUJfUVVPVEEQCBIYChRSRU'
    'FTT05fQ09ERV9TVUJfU1RVQhAJEhoKFlJFQVNPTl9DT0RFX0hXSURfTElNSVQQChIeChpSRUFT'
    'T05fQ09ERV9DT05GSUdfSU5WQUxJRBALEhoKFlJFQVNPTl9DT0RFX0NPUkVfQ1JBU0gQDBIYCh'
    'RSRUFTT05fQ09ERV9UVU5fRkFJTBANEh4KGlJFQVNPTl9DT0RFX1dJTlRVTl9NSVNTSU5HEA4S'
    'HwobUkVBU09OX0NPREVfUEVSTV9WUE5fREVOSUVEEA8SIQodUkVBU09OX0NPREVfUkVWT0tFRF'
    '9CWV9TWVNURU0QEBIhCh1SRUFTT05fQ09ERV9LSUxMU1dJVENIX0FDVElWRRAREiAKHFJFQVNP'
    'Tl9DT0RFX1JPTExCQUNLX0FQUExJRUQQEg==');

@$core.Deprecated('Use connectionModeDescriptor instead')
const ConnectionMode$json = {
  '1': 'ConnectionMode',
  '2': [
    {'1': 'CONNECTION_MODE_UNSPECIFIED', '2': 0},
    {'1': 'CONNECTION_MODE_VPN', '2': 1},
    {'1': 'CONNECTION_MODE_ZAPRET', '2': 2},
    {'1': 'CONNECTION_MODE_HYBRID', '2': 3},
  ],
};

/// Descriptor for `ConnectionMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List connectionModeDescriptor = $convert.base64Decode(
    'Cg5Db25uZWN0aW9uTW9kZRIfChtDT05ORUNUSU9OX01PREVfVU5TUEVDSUZJRUQQABIXChNDT0'
    '5ORUNUSU9OX01PREVfVlBOEAESGgoWQ09OTkVDVElPTl9NT0RFX1pBUFJFVBACEhoKFkNPTk5F'
    'Q1RJT05fTU9ERV9IWUJSSUQQAw==');

@$core.Deprecated('Use serverClassDescriptor instead')
const ServerClass$json = {
  '1': 'ServerClass',
  '2': [
    {'1': 'SERVER_CLASS_UNSPECIFIED', '2': 0},
    {'1': 'SERVER_CLASS_SINGLE', '2': 1},
    {'1': 'SERVER_CLASS_POOL', '2': 2},
    {'1': 'SERVER_CLASS_STUB', '2': 3},
  ],
};

/// Descriptor for `ServerClass`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List serverClassDescriptor = $convert.base64Decode(
    'CgtTZXJ2ZXJDbGFzcxIcChhTRVJWRVJfQ0xBU1NfVU5TUEVDSUZJRUQQABIXChNTRVJWRVJfQ0'
    'xBU1NfU0lOR0xFEAESFQoRU0VSVkVSX0NMQVNTX1BPT0wQAhIVChFTRVJWRVJfQ0xBU1NfU1RV'
    'QhAD');

@$core.Deprecated('Use networkTransportTypeDescriptor instead')
const NetworkTransportType$json = {
  '1': 'NetworkTransportType',
  '2': [
    {'1': 'NETWORK_TRANSPORT_TYPE_UNSPECIFIED', '2': 0},
    {'1': 'NETWORK_TRANSPORT_TYPE_WIFI', '2': 1},
    {'1': 'NETWORK_TRANSPORT_TYPE_CELLULAR', '2': 2},
    {'1': 'NETWORK_TRANSPORT_TYPE_ETHERNET', '2': 3},
    {'1': 'NETWORK_TRANSPORT_TYPE_OTHER', '2': 4},
  ],
};

/// Descriptor for `NetworkTransportType`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List networkTransportTypeDescriptor = $convert.base64Decode(
    'ChROZXR3b3JrVHJhbnNwb3J0VHlwZRImCiJORVRXT1JLX1RSQU5TUE9SVF9UWVBFX1VOU1BFQ0'
    'lGSUVEEAASHwobTkVUV09SS19UUkFOU1BPUlRfVFlQRV9XSUZJEAESIwofTkVUV09SS19UUkFO'
    'U1BPUlRfVFlQRV9DRUxMVUxBUhACEiMKH05FVFdPUktfVFJBTlNQT1JUX1RZUEVfRVRIRVJORV'
    'QQAxIgChxORVRXT1JLX1RSQU5TUE9SVF9UWVBFX09USEVSEAQ=');

@$core.Deprecated('Use watchdogPowerProfileDescriptor instead')
const WatchdogPowerProfile$json = {
  '1': 'WatchdogPowerProfile',
  '2': [
    {'1': 'WATCHDOG_POWER_PROFILE_UNSPECIFIED', '2': 0},
    {'1': 'WATCHDOG_POWER_PROFILE_AUTO', '2': 1},
    {'1': 'WATCHDOG_POWER_PROFILE_NORMAL', '2': 2},
    {'1': 'WATCHDOG_POWER_PROFILE_ECO', '2': 3},
  ],
};

/// Descriptor for `WatchdogPowerProfile`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List watchdogPowerProfileDescriptor = $convert.base64Decode(
    'ChRXYXRjaGRvZ1Bvd2VyUHJvZmlsZRImCiJXQVRDSERPR19QT1dFUl9QUk9GSUxFX1VOU1BFQ0'
    'lGSUVEEAASHwobV0FUQ0hET0dfUE9XRVJfUFJPRklMRV9BVVRPEAESIQodV0FUQ0hET0dfUE9X'
    'RVJfUFJPRklMRV9OT1JNQUwQAhIeChpXQVRDSERPR19QT1dFUl9QUk9GSUxFX0VDTxAD');

@$core.Deprecated('Use watchdogThresholdsSourceDescriptor instead')
const WatchdogThresholdsSource$json = {
  '1': 'WatchdogThresholdsSource',
  '2': [
    {'1': 'WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'WATCHDOG_THRESHOLDS_SOURCE_BUILTIN', '2': 1},
    {'1': 'WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE', '2': 2},
    {'1': 'WATCHDOG_THRESHOLDS_SOURCE_ERROR', '2': 3},
  ],
};

/// Descriptor for `WatchdogThresholdsSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List watchdogThresholdsSourceDescriptor = $convert.base64Decode(
    'ChhXYXRjaGRvZ1RocmVzaG9sZHNTb3VyY2USKgomV0FUQ0hET0dfVEhSRVNIT0xEU19TT1VSQ0'
    'VfVU5TUEVDSUZJRUQQABImCiJXQVRDSERPR19USFJFU0hPTERTX1NPVVJDRV9CVUlMVElOEAES'
    'LgoqV0FUQ0hET0dfVEhSRVNIT0xEU19TT1VSQ0VfVEhSRVNIT0xEU19GSUxFEAISJAogV0FUQ0'
    'hET0dfVEhSRVNIT0xEU19TT1VSQ0VfRVJST1IQAw==');

@$core.Deprecated('Use watchdogStandbyUnavailableReasonDescriptor instead')
const WatchdogStandbyUnavailableReason$json = {
  '1': 'WatchdogStandbyUnavailableReason',
  '2': [
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED', '2': 0},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE', '2': 1},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE', '2': 2},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL', '2': 3},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY', '2': 4},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE', '2': 5},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY', '2': 6},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED', '2': 7},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING', '2': 8},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED', '2': 9},
    {'1': 'WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET', '2': 10},
  ],
};

/// Descriptor for `WatchdogStandbyUnavailableReason`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List watchdogStandbyUnavailableReasonDescriptor = $convert.base64Decode(
    'CiBXYXRjaGRvZ1N0YW5kYnlVbmF2YWlsYWJsZVJlYXNvbhIzCi9XQVRDSERPR19TVEFOREJZX1'
    'VOQVZBSUxBQkxFX1JFQVNPTl9VTlNQRUNJRklFRBAAEjAKLFdBVENIRE9HX1NUQU5EQllfVU5B'
    'VkFJTEFCTEVfUkVBU09OX0lOQUNUSVZFEAESMwovV0FUQ0hET0dfU1RBTkRCWV9VTkFWQUlMQU'
    'JMRV9SRUFTT05fWkFQUkVUX01PREUQAhIvCitXQVRDSERPR19TVEFOREJZX1VOQVZBSUxBQkxF'
    'X1JFQVNPTl9OT19QT09MEAMSPAo4V0FUQ0hET0dfU1RBTkRCWV9VTkFWQUlMQUJMRV9SRUFTT0'
    '5fVU5TVVBQT1JURURfU1RSQVRFR1kQBBI7CjdXQVRDSERPR19TVEFOREJZX1VOQVZBSUxBQkxF'
    'X1JFQVNPTl9ST1VUSU5HX1VOQVZBSUxBQkxFEAUSMQotV0FUQ0hET0dfU1RBTkRCWV9VTkFWQU'
    'lMQUJMRV9SRUFTT05fTk9UX1JFQURZEAYSLworV0FUQ0hET0dfU1RBTkRCWV9VTkFWQUlMQUJM'
    'RV9SRUFTT05fRVhQSVJFRBAHEjkKNVdBVENIRE9HX1NUQU5EQllfVU5BVkFJTEFCTEVfUkVBU0'
    '9OX09WRVJSSURFX0NMRUFSSU5HEAgSMwovV0FUQ0hET0dfU1RBTkRCWV9VTkFWQUlMQUJMRV9S'
    'RUFTT05fUVVBUkFOVElORUQQCRI6CjZXQVRDSERPR19TVEFOREJZX1VOQVZBSUxBQkxFX1JFQV'
    'NPTl9OT19FTElHSUJMRV9UQVJHRVQQCg==');

@$core.Deprecated('Use watchdogAutoSwitchKindDescriptor instead')
const WatchdogAutoSwitchKind$json = {
  '1': 'WatchdogAutoSwitchKind',
  '2': [
    {'1': 'WATCHDOG_AUTO_SWITCH_KIND_UNSPECIFIED', '2': 0},
    {'1': 'WATCHDOG_AUTO_SWITCH_KIND_NODE', '2': 1},
    {'1': 'WATCHDOG_AUTO_SWITCH_KIND_ENTRY', '2': 2},
  ],
};

/// Descriptor for `WatchdogAutoSwitchKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List watchdogAutoSwitchKindDescriptor = $convert.base64Decode(
    'ChZXYXRjaGRvZ0F1dG9Td2l0Y2hLaW5kEikKJVdBVENIRE9HX0FVVE9fU1dJVENIX0tJTkRfVU'
    '5TUEVDSUZJRUQQABIiCh5XQVRDSERPR19BVVRPX1NXSVRDSF9LSU5EX05PREUQARIjCh9XQVRD'
    'SERPR19BVVRPX1NXSVRDSF9LSU5EX0VOVFJZEAI=');

@$core.Deprecated('Use appRoutingPolicyDescriptor instead')
const AppRoutingPolicy$json = {
  '1': 'AppRoutingPolicy',
  '2': [
    {'1': 'APP_ROUTING_POLICY_UNSPECIFIED', '2': 0},
    {'1': 'APP_ROUTING_POLICY_ALL_VIA_VPN', '2': 1},
    {'1': 'APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED', '2': 2},
    {'1': 'APP_ROUTING_POLICY_ONLY_SELECTED', '2': 3},
  ],
};

/// Descriptor for `AppRoutingPolicy`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List appRoutingPolicyDescriptor = $convert.base64Decode(
    'ChBBcHBSb3V0aW5nUG9saWN5EiIKHkFQUF9ST1VUSU5HX1BPTElDWV9VTlNQRUNJRklFRBAAEi'
    'IKHkFQUF9ST1VUSU5HX1BPTElDWV9BTExfVklBX1ZQThABEioKJkFQUF9ST1VUSU5HX1BPTElD'
    'WV9BTExfRVhDRVBUX1NFTEVDVEVEEAISJAogQVBQX1JPVVRJTkdfUE9MSUNZX09OTFlfU0VMRU'
    'NURUQQAw==');

@$core.Deprecated('Use domainRuleActionDescriptor instead')
const DomainRuleAction$json = {
  '1': 'DomainRuleAction',
  '2': [
    {'1': 'DOMAIN_RULE_ACTION_UNSPECIFIED', '2': 0},
    {'1': 'DOMAIN_RULE_ACTION_DIRECT', '2': 1},
    {'1': 'DOMAIN_RULE_ACTION_PROXY', '2': 2},
    {'1': 'DOMAIN_RULE_ACTION_BLOCK', '2': 3},
  ],
};

/// Descriptor for `DomainRuleAction`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List domainRuleActionDescriptor = $convert.base64Decode(
    'ChBEb21haW5SdWxlQWN0aW9uEiIKHkRPTUFJTl9SVUxFX0FDVElPTl9VTlNQRUNJRklFRBAAEh'
    '0KGURPTUFJTl9SVUxFX0FDVElPTl9ESVJFQ1QQARIcChhET01BSU5fUlVMRV9BQ1RJT05fUFJP'
    'WFkQAhIcChhET01BSU5fUlVMRV9BQ1RJT05fQkxPQ0sQAw==');

@$core.Deprecated('Use rulesModeDescriptor instead')
const RulesMode$json = {
  '1': 'RulesMode',
  '2': [
    {'1': 'RULES_MODE_UNSPECIFIED', '2': 0},
    {'1': 'RULES_MODE_USE_PROVIDER', '2': 1},
    {'1': 'RULES_MODE_ONLY_USER', '2': 2},
  ],
};

/// Descriptor for `RulesMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List rulesModeDescriptor = $convert.base64Decode(
    'CglSdWxlc01vZGUSGgoWUlVMRVNfTU9ERV9VTlNQRUNJRklFRBAAEhsKF1JVTEVTX01PREVfVV'
    'NFX1BST1ZJREVSEAESGAoUUlVMRVNfTU9ERV9PTkxZX1VTRVIQAg==');

@$core.Deprecated('Use ipv6PolicyDescriptor instead')
const Ipv6Policy$json = {
  '1': 'Ipv6Policy',
  '2': [
    {'1': 'IPV6_POLICY_UNSPECIFIED', '2': 0},
    {'1': 'IPV6_POLICY_BLOCK', '2': 1},
    {'1': 'IPV6_POLICY_ROUTE_VIA_TUN', '2': 2},
    {'1': 'IPV6_POLICY_DIRECT', '2': 3},
  ],
};

/// Descriptor for `Ipv6Policy`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List ipv6PolicyDescriptor = $convert.base64Decode(
    'CgpJcHY2UG9saWN5EhsKF0lQVjZfUE9MSUNZX1VOU1BFQ0lGSUVEEAASFQoRSVBWNl9QT0xJQ1'
    'lfQkxPQ0sQARIdChlJUFY2X1BPTElDWV9ST1VURV9WSUFfVFVOEAISFgoSSVBWNl9QT0xJQ1lf'
    'RElSRUNUEAM=');

@$core.Deprecated('Use zapretGameFilterModeDescriptor instead')
const ZapretGameFilterMode$json = {
  '1': 'ZapretGameFilterMode',
  '2': [
    {'1': 'ZAPRET_GAME_FILTER_MODE_UNSPECIFIED', '2': 0},
    {'1': 'ZAPRET_GAME_FILTER_MODE_OFF', '2': 1},
    {'1': 'ZAPRET_GAME_FILTER_MODE_RTMP_SAFE', '2': 2},
    {'1': 'ZAPRET_GAME_FILTER_MODE_FULL', '2': 3},
  ],
};

/// Descriptor for `ZapretGameFilterMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List zapretGameFilterModeDescriptor = $convert.base64Decode(
    'ChRaYXByZXRHYW1lRmlsdGVyTW9kZRInCiNaQVBSRVRfR0FNRV9GSUxURVJfTU9ERV9VTlNQRU'
    'NJRklFRBAAEh8KG1pBUFJFVF9HQU1FX0ZJTFRFUl9NT0RFX09GRhABEiUKIVpBUFJFVF9HQU1F'
    'X0ZJTFRFUl9NT0RFX1JUTVBfU0FGRRACEiAKHFpBUFJFVF9HQU1FX0ZJTFRFUl9NT0RFX0ZVTE'
    'wQAw==');

@$core.Deprecated('Use zapretIpsetModeDescriptor instead')
const ZapretIpsetMode$json = {
  '1': 'ZapretIpsetMode',
  '2': [
    {'1': 'ZAPRET_IPSET_MODE_UNSPECIFIED', '2': 0},
    {'1': 'ZAPRET_IPSET_MODE_ALL', '2': 1},
    {'1': 'ZAPRET_IPSET_MODE_LIST', '2': 2},
    {'1': 'ZAPRET_IPSET_MODE_OFF', '2': 3},
  ],
};

/// Descriptor for `ZapretIpsetMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List zapretIpsetModeDescriptor = $convert.base64Decode(
    'Cg9aYXByZXRJcHNldE1vZGUSIQodWkFQUkVUX0lQU0VUX01PREVfVU5TUEVDSUZJRUQQABIZCh'
    'VaQVBSRVRfSVBTRVRfTU9ERV9BTEwQARIaChZaQVBSRVRfSVBTRVRfTU9ERV9MSVNUEAISGQoV'
    'WkFQUkVUX0lQU0VUX01PREVfT0ZGEAM=');

@$core.Deprecated('Use zapretSelectionModeDescriptor instead')
const ZapretSelectionMode$json = {
  '1': 'ZapretSelectionMode',
  '2': [
    {'1': 'ZAPRET_SELECTION_MODE_UNSPECIFIED', '2': 0},
    {'1': 'ZAPRET_SELECTION_MODE_AUTO', '2': 1},
    {'1': 'ZAPRET_SELECTION_MODE_MANUAL', '2': 2},
  ],
};

/// Descriptor for `ZapretSelectionMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List zapretSelectionModeDescriptor = $convert.base64Decode(
    'ChNaYXByZXRTZWxlY3Rpb25Nb2RlEiUKIVpBUFJFVF9TRUxFQ1RJT05fTU9ERV9VTlNQRUNJRk'
    'lFRBAAEh4KGlpBUFJFVF9TRUxFQ1RJT05fTU9ERV9BVVRPEAESIAocWkFQUkVUX1NFTEVDVElP'
    'Tl9NT0RFX01BTlVBTBAC');

@$core.Deprecated('Use zapretReserveUnavailableReasonDescriptor instead')
const ZapretReserveUnavailableReason$json = {
  '1': 'ZapretReserveUnavailableReason',
  '2': [
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED', '2': 0},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE', '2': 1},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_VPN_MODE', '2': 2},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY', '2': 3},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED', '2': 4},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY', '2': 5},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED', '2': 6},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE', '2': 7},
    {'1': 'ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING', '2': 8},
  ],
};

/// Descriptor for `ZapretReserveUnavailableReason`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List zapretReserveUnavailableReasonDescriptor = $convert.base64Decode(
    'Ch5aYXByZXRSZXNlcnZlVW5hdmFpbGFibGVSZWFzb24SMQotWkFQUkVUX1JFU0VSVkVfVU5BVk'
    'FJTEFCTEVfUkVBU09OX1VOU1BFQ0lGSUVEEAASLgoqWkFQUkVUX1JFU0VSVkVfVU5BVkFJTEFC'
    'TEVfUkVBU09OX0lOQUNUSVZFEAESLgoqWkFQUkVUX1JFU0VSVkVfVU5BVkFJTEFCTEVfUkVBU0'
    '9OX1ZQTl9NT0RFEAISLworWkFQUkVUX1JFU0VSVkVfVU5BVkFJTEFCTEVfUkVBU09OX05PVF9S'
    'RUFEWRADEi0KKVpBUFJFVF9SRVNFUlZFX1VOQVZBSUxBQkxFX1JFQVNPTl9FWFBJUkVEEAQSKw'
    'onWkFQUkVUX1JFU0VSVkVfVU5BVkFJTEFCTEVfUkVBU09OX0VNUFRZEAUSMQotWkFQUkVUX1JF'
    'U0VSVkVfVU5BVkFJTEFCTEVfUkVBU09OX1FVQVJBTlRJTkVEEAYSMQotWkFQUkVUX1JFU0VSVk'
    'VfVU5BVkFJTEFCTEVfUkVBU09OX01BTlVBTF9NT0RFEAcSLQopWkFQUkVUX1JFU0VSVkVfVU5B'
    'VkFJTEFCTEVfUkVBU09OX1BST0JJTkcQCA==');

@$core.Deprecated('Use zapretWatchdogEventKindDescriptor instead')
const ZapretWatchdogEventKind$json = {
  '1': 'ZapretWatchdogEventKind',
  '2': [
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_UNSPECIFIED', '2': 0},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED', '2': 1},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED', '2': 2},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED', '2': 3},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED', '2': 4},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK', '2': 5},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_QUARANTINED', '2': 6},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED', '2': 7},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_NET_CHANGED_RESET', '2': 8},
    {'1': 'ZAPRET_WATCHDOG_EVENT_KIND_PROBE_CANCELLED', '2': 9},
  ],
};

/// Descriptor for `ZapretWatchdogEventKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List zapretWatchdogEventKindDescriptor = $convert.base64Decode(
    'ChdaYXByZXRXYXRjaGRvZ0V2ZW50S2luZBIqCiZaQVBSRVRfV0FUQ0hET0dfRVZFTlRfS0lORF'
    '9VTlNQRUNJRklFRBAAEjIKLlpBUFJFVF9XQVRDSERPR19FVkVOVF9LSU5EX0FVVE9fUFJPQkVf'
    'U0VMRUNURUQQARIyCi5aQVBSRVRfV0FUQ0hET0dfRVZFTlRfS0lORF9IRUFMVEhfQ0hFQ0tfRk'
    'FJTEVEEAISMAosWkFQUkVUX1dBVENIRE9HX0VWRU5UX0tJTkRfUkVTRVJWRV9BQ1RJVkFURUQQ'
    'AxIvCitaQVBSRVRfV0FUQ0hET0dfRVZFTlRfS0lORF9SRVNFUlZFX1JFSkVDVEVEEAQSMgouWk'
    'FQUkVUX1dBVENIRE9HX0VWRU5UX0tJTkRfRlVMTF9QUk9CRV9GQUxMQkFDSxAFEioKJlpBUFJF'
    'VF9XQVRDSERPR19FVkVOVF9LSU5EX1FVQVJBTlRJTkVEEAYSLgoqWkFQUkVUX1dBVENIRE9HX0'
    'VWRU5UX0tJTkRfTUFOVUFMX1NFTEVDVEVEEAcSMAosWkFQUkVUX1dBVENIRE9HX0VWRU5UX0tJ'
    'TkRfTkVUX0NIQU5HRURfUkVTRVQQCBIuCipaQVBSRVRfV0FUQ0hET0dfRVZFTlRfS0lORF9QUk'
    '9CRV9DQU5DRUxMRUQQCQ==');

@$core.Deprecated('Use stepTaskKindDescriptor instead')
const StepTaskKind$json = {
  '1': 'StepTaskKind',
  '2': [
    {'1': 'STEP_TASK_KIND_UNSPECIFIED', '2': 0},
    {'1': 'STEP_TASK_KIND_DIAGNOSTICS', '2': 1},
    {'1': 'STEP_TASK_KIND_ZAPRET_AUTO_PROBE', '2': 2},
  ],
};

/// Descriptor for `StepTaskKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List stepTaskKindDescriptor = $convert.base64Decode(
    'CgxTdGVwVGFza0tpbmQSHgoaU1RFUF9UQVNLX0tJTkRfVU5TUEVDSUZJRUQQABIeChpTVEVQX1'
    'RBU0tfS0lORF9ESUFHTk9TVElDUxABEiQKIFNURVBfVEFTS19LSU5EX1pBUFJFVF9BVVRPX1BS'
    'T0JFEAI=');

@$core.Deprecated('Use stepStatusDescriptor instead')
const StepStatus$json = {
  '1': 'StepStatus',
  '2': [
    {'1': 'STEP_STATUS_UNSPECIFIED', '2': 0},
    {'1': 'STEP_STATUS_PENDING', '2': 1},
    {'1': 'STEP_STATUS_RUNNING', '2': 2},
    {'1': 'STEP_STATUS_PASSED', '2': 3},
    {'1': 'STEP_STATUS_WARNING', '2': 4},
    {'1': 'STEP_STATUS_FAILED', '2': 5},
    {'1': 'STEP_STATUS_CANCELLED', '2': 6},
  ],
};

/// Descriptor for `StepStatus`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List stepStatusDescriptor = $convert.base64Decode(
    'CgpTdGVwU3RhdHVzEhsKF1NURVBfU1RBVFVTX1VOU1BFQ0lGSUVEEAASFwoTU1RFUF9TVEFUVV'
    'NfUEVORElORxABEhcKE1NURVBfU1RBVFVTX1JVTk5JTkcQAhIWChJTVEVQX1NUQVRVU19QQVNT'
    'RUQQAxIXChNTVEVQX1NUQVRVU19XQVJOSU5HEAQSFgoSU1RFUF9TVEFUVVNfRkFJTEVEEAUSGQ'
    'oVU1RFUF9TVEFUVVNfQ0FOQ0VMTEVEEAY=');

@$core.Deprecated('Use transportModeDescriptor instead')
const TransportMode$json = {
  '1': 'TransportMode',
  '2': [
    {'1': 'TRANSPORT_MODE_UNSPECIFIED', '2': 0},
    {'1': 'TRANSPORT_MODE_TUN', '2': 1},
    {'1': 'TRANSPORT_MODE_SYSTEM_PROXY', '2': 2},
  ],
};

/// Descriptor for `TransportMode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List transportModeDescriptor = $convert.base64Decode(
    'Cg1UcmFuc3BvcnRNb2RlEh4KGlRSQU5TUE9SVF9NT0RFX1VOU1BFQ0lGSUVEEAASFgoSVFJBTl'
    'NQT1JUX01PREVfVFVOEAESHwobVFJBTlNQT1JUX01PREVfU1lTVEVNX1BST1hZEAI=');

@$core.Deprecated('Use engineEnvelopeDescriptor instead')
const EngineEnvelope$json = {
  '1': 'EngineEnvelope',
  '2': [
    {'1': 'request_id', '3': 1, '4': 1, '5': 9, '10': 'requestId'},
    {
      '1': 'request',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineRequest',
      '9': 0,
      '10': 'request'
    },
    {
      '1': 'response',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineResponse',
      '9': 0,
      '10': 'response'
    },
    {
      '1': 'event',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineEvent',
      '9': 0,
      '10': 'event'
    },
  ],
  '8': [
    {'1': 'body'},
  ],
};

/// Descriptor for `EngineEnvelope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List engineEnvelopeDescriptor = $convert.base64Decode(
    'Cg5FbmdpbmVFbnZlbG9wZRIdCgpyZXF1ZXN0X2lkGAEgASgJUglyZXF1ZXN0SWQSPAoHcmVxdW'
    'VzdBgCIAEoCzIgLmd1bmduaXIuZW5naW5lLnYxLkVuZ2luZVJlcXVlc3RIAFIHcmVxdWVzdBI/'
    'CghyZXNwb25zZRgDIAEoCzIhLmd1bmduaXIuZW5naW5lLnYxLkVuZ2luZVJlc3BvbnNlSABSCH'
    'Jlc3BvbnNlEjYKBWV2ZW50GAQgASgLMh4uZ3VuZ25pci5lbmdpbmUudjEuRW5naW5lRXZlbnRI'
    'AFIFZXZlbnRCBgoEYm9keQ==');

@$core.Deprecated('Use rpcErrorDescriptor instead')
const RpcError$json = {
  '1': 'RpcError',
  '2': [
    {
      '1': 'code',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ErrorCode',
      '10': 'code'
    },
    {'1': 'message', '3': 2, '4': 1, '5': 9, '10': 'message'},
    {
      '1': 'reason_code',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
    {'1': 'detail', '3': 4, '4': 1, '5': 9, '10': 'detail'},
  ],
};

/// Descriptor for `RpcError`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List rpcErrorDescriptor = $convert.base64Decode(
    'CghScGNFcnJvchIwCgRjb2RlGAEgASgOMhwuZ3VuZ25pci5lbmdpbmUudjEuRXJyb3JDb2RlUg'
    'Rjb2RlEhgKB21lc3NhZ2UYAiABKAlSB21lc3NhZ2USPgoLcmVhc29uX2NvZGUYAyABKA4yHS5n'
    'dW5nbmlyLmVuZ2luZS52MS5SZWFzb25Db2RlUgpyZWFzb25Db2RlEhYKBmRldGFpbBgEIAEoCV'
    'IGZGV0YWls');

@$core.Deprecated('Use engineRequestDescriptor instead')
const EngineRequest$json = {
  '1': 'EngineRequest',
  '2': [
    {
      '1': 'hello',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.HelloRequest',
      '9': 0,
      '10': 'hello'
    },
    {
      '1': 'get_snapshot',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetSnapshotRequest',
      '9': 0,
      '10': 'getSnapshot'
    },
    {
      '1': 'connect',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ConnectRequest',
      '9': 0,
      '10': 'connect'
    },
    {
      '1': 'disconnect',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DisconnectRequest',
      '9': 0,
      '10': 'disconnect'
    },
    {
      '1': 'reset_error',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetErrorRequest',
      '9': 0,
      '10': 'resetError'
    },
    {
      '1': 'subscribe_events',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscribeEventsRequest',
      '9': 0,
      '10': 'subscribeEvents'
    },
    {
      '1': 'add_subscription',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.AddSubscriptionRequest',
      '9': 0,
      '10': 'addSubscription'
    },
    {
      '1': 'refresh_subscription',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RefreshSubscriptionRequest',
      '9': 0,
      '10': 'refreshSubscription'
    },
    {
      '1': 'delete_subscription',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DeleteSubscriptionRequest',
      '9': 0,
      '10': 'deleteSubscription'
    },
    {
      '1': 'list_servers',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ListServersRequest',
      '9': 0,
      '10': 'listServers'
    },
    {
      '1': 'select_server',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SelectServerRequest',
      '9': 0,
      '10': 'selectServer'
    },
    {
      '1': 'toggle_favorite',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ToggleFavoriteRequest',
      '9': 0,
      '10': 'toggleFavorite'
    },
    {
      '1': 'ping_servers',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.PingServersRequest',
      '9': 0,
      '10': 'pingServers'
    },
    {
      '1': 'cancel_ping',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CancelPingRequest',
      '9': 0,
      '10': 'cancelPing'
    },
    {
      '1': 'set_active_subscription',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetActiveSubscriptionRequest',
      '9': 0,
      '10': 'setActiveSubscription'
    },
    {
      '1': 'add_manual_server',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.AddManualServerRequest',
      '9': 0,
      '10': 'addManualServer'
    },
    {
      '1': 'get_settings',
      '3': 20,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetSettingsRequest',
      '9': 0,
      '10': 'getSettings'
    },
    {
      '1': 'set_settings',
      '3': 21,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetSettingsRequest',
      '9': 0,
      '10': 'setSettings'
    },
    {
      '1': 'reset_hwid',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetHwidRequest',
      '9': 0,
      '10': 'resetHwid'
    },
    {
      '1': 'test_route',
      '3': 23,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.TestRouteRequest',
      '9': 0,
      '10': 'testRoute'
    },
    {
      '1': 'delete_manual_server',
      '3': 24,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DeleteManualServerRequest',
      '9': 0,
      '10': 'deleteManualServer'
    },
    {
      '1': 'export_settings_backup',
      '3': 25,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ExportSettingsBackupRequest',
      '9': 0,
      '10': 'exportSettingsBackup'
    },
    {
      '1': 'import_settings_backup',
      '3': 26,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ImportSettingsBackupRequest',
      '9': 0,
      '10': 'importSettingsBackup'
    },
    {
      '1': 'get_zapret_status',
      '3': 30,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetZapretStatusRequest',
      '9': 0,
      '10': 'getZapretStatus'
    },
    {
      '1': 'set_zapret_config',
      '3': 31,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetZapretConfigRequest',
      '9': 0,
      '10': 'setZapretConfig'
    },
    {
      '1': 'install_or_update_zapret',
      '3': 32,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.InstallOrUpdateZapretRequest',
      '9': 0,
      '10': 'installOrUpdateZapret'
    },
    {
      '1': 'rollback_zapret',
      '3': 33,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RollbackZapretRequest',
      '9': 0,
      '10': 'rollbackZapret'
    },
    {
      '1': 'read_zapret_user_list',
      '3': 34,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ReadZapretUserListRequest',
      '9': 0,
      '10': 'readZapretUserList'
    },
    {
      '1': 'write_zapret_user_list',
      '3': 35,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.WriteZapretUserListRequest',
      '9': 0,
      '10': 'writeZapretUserList'
    },
    {
      '1': 'start_zapret_auto_probe',
      '3': 36,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StartZapretAutoProbeRequest',
      '9': 0,
      '10': 'startZapretAutoProbe'
    },
    {
      '1': 'cancel_step_operation',
      '3': 37,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CancelStepOperationRequest',
      '9': 0,
      '10': 'cancelStepOperation'
    },
    {
      '1': 'clear_discord_cache',
      '3': 38,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ClearDiscordCacheRequest',
      '9': 0,
      '10': 'clearDiscordCache'
    },
    {
      '1': 'start_diagnostics',
      '3': 40,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StartDiagnosticsRequest',
      '9': 0,
      '10': 'startDiagnostics'
    },
    {
      '1': 'get_timeline',
      '3': 41,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetTimelineRequest',
      '9': 0,
      '10': 'getTimeline'
    },
    {
      '1': 'reset_network',
      '3': 42,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetNetworkRequest',
      '9': 0,
      '10': 'resetNetwork'
    },
    {
      '1': 'export_diagnostics',
      '3': 43,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ExportDiagnosticsRequest',
      '9': 0,
      '10': 'exportDiagnostics'
    },
    {
      '1': 'check_update',
      '3': 50,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CheckUpdateRequest',
      '9': 0,
      '10': 'checkUpdate'
    },
    {
      '1': 'download_update',
      '3': 51,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DownloadUpdateRequest',
      '9': 0,
      '10': 'downloadUpdate'
    },
  ],
  '8': [
    {'1': 'method'},
  ],
};

/// Descriptor for `EngineRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List engineRequestDescriptor = $convert.base64Decode(
    'Cg1FbmdpbmVSZXF1ZXN0EjcKBWhlbGxvGAEgASgLMh8uZ3VuZ25pci5lbmdpbmUudjEuSGVsbG'
    '9SZXF1ZXN0SABSBWhlbGxvEkoKDGdldF9zbmFwc2hvdBgCIAEoCzIlLmd1bmduaXIuZW5naW5l'
    'LnYxLkdldFNuYXBzaG90UmVxdWVzdEgAUgtnZXRTbmFwc2hvdBI9Cgdjb25uZWN0GAMgASgLMi'
    'EuZ3VuZ25pci5lbmdpbmUudjEuQ29ubmVjdFJlcXVlc3RIAFIHY29ubmVjdBJGCgpkaXNjb25u'
    'ZWN0GAQgASgLMiQuZ3VuZ25pci5lbmdpbmUudjEuRGlzY29ubmVjdFJlcXVlc3RIAFIKZGlzY2'
    '9ubmVjdBJHCgtyZXNldF9lcnJvchgFIAEoCzIkLmd1bmduaXIuZW5naW5lLnYxLlJlc2V0RXJy'
    'b3JSZXF1ZXN0SABSCnJlc2V0RXJyb3ISVgoQc3Vic2NyaWJlX2V2ZW50cxgGIAEoCzIpLmd1bm'
    'duaXIuZW5naW5lLnYxLlN1YnNjcmliZUV2ZW50c1JlcXVlc3RIAFIPc3Vic2NyaWJlRXZlbnRz'
    'ElYKEGFkZF9zdWJzY3JpcHRpb24YCiABKAsyKS5ndW5nbmlyLmVuZ2luZS52MS5BZGRTdWJzY3'
    'JpcHRpb25SZXF1ZXN0SABSD2FkZFN1YnNjcmlwdGlvbhJiChRyZWZyZXNoX3N1YnNjcmlwdGlv'
    'bhgLIAEoCzItLmd1bmduaXIuZW5naW5lLnYxLlJlZnJlc2hTdWJzY3JpcHRpb25SZXF1ZXN0SA'
    'BSE3JlZnJlc2hTdWJzY3JpcHRpb24SXwoTZGVsZXRlX3N1YnNjcmlwdGlvbhgMIAEoCzIsLmd1'
    'bmduaXIuZW5naW5lLnYxLkRlbGV0ZVN1YnNjcmlwdGlvblJlcXVlc3RIAFISZGVsZXRlU3Vic2'
    'NyaXB0aW9uEkoKDGxpc3Rfc2VydmVycxgNIAEoCzIlLmd1bmduaXIuZW5naW5lLnYxLkxpc3RT'
    'ZXJ2ZXJzUmVxdWVzdEgAUgtsaXN0U2VydmVycxJNCg1zZWxlY3Rfc2VydmVyGA4gASgLMiYuZ3'
    'VuZ25pci5lbmdpbmUudjEuU2VsZWN0U2VydmVyUmVxdWVzdEgAUgxzZWxlY3RTZXJ2ZXISUwoP'
    'dG9nZ2xlX2Zhdm9yaXRlGA8gASgLMiguZ3VuZ25pci5lbmdpbmUudjEuVG9nZ2xlRmF2b3JpdG'
    'VSZXF1ZXN0SABSDnRvZ2dsZUZhdm9yaXRlEkoKDHBpbmdfc2VydmVycxgQIAEoCzIlLmd1bmdu'
    'aXIuZW5naW5lLnYxLlBpbmdTZXJ2ZXJzUmVxdWVzdEgAUgtwaW5nU2VydmVycxJHCgtjYW5jZW'
    'xfcGluZxgRIAEoCzIkLmd1bmduaXIuZW5naW5lLnYxLkNhbmNlbFBpbmdSZXF1ZXN0SABSCmNh'
    'bmNlbFBpbmcSaQoXc2V0X2FjdGl2ZV9zdWJzY3JpcHRpb24YEiABKAsyLy5ndW5nbmlyLmVuZ2'
    'luZS52MS5TZXRBY3RpdmVTdWJzY3JpcHRpb25SZXF1ZXN0SABSFXNldEFjdGl2ZVN1YnNjcmlw'
    'dGlvbhJXChFhZGRfbWFudWFsX3NlcnZlchgTIAEoCzIpLmd1bmduaXIuZW5naW5lLnYxLkFkZE'
    '1hbnVhbFNlcnZlclJlcXVlc3RIAFIPYWRkTWFudWFsU2VydmVyEkoKDGdldF9zZXR0aW5ncxgU'
    'IAEoCzIlLmd1bmduaXIuZW5naW5lLnYxLkdldFNldHRpbmdzUmVxdWVzdEgAUgtnZXRTZXR0aW'
    '5ncxJKCgxzZXRfc2V0dGluZ3MYFSABKAsyJS5ndW5nbmlyLmVuZ2luZS52MS5TZXRTZXR0aW5n'
    'c1JlcXVlc3RIAFILc2V0U2V0dGluZ3MSRAoKcmVzZXRfaHdpZBgWIAEoCzIjLmd1bmduaXIuZW'
    '5naW5lLnYxLlJlc2V0SHdpZFJlcXVlc3RIAFIJcmVzZXRId2lkEkQKCnRlc3Rfcm91dGUYFyAB'
    'KAsyIy5ndW5nbmlyLmVuZ2luZS52MS5UZXN0Um91dGVSZXF1ZXN0SABSCXRlc3RSb3V0ZRJgCh'
    'RkZWxldGVfbWFudWFsX3NlcnZlchgYIAEoCzIsLmd1bmduaXIuZW5naW5lLnYxLkRlbGV0ZU1h'
    'bnVhbFNlcnZlclJlcXVlc3RIAFISZGVsZXRlTWFudWFsU2VydmVyEmYKFmV4cG9ydF9zZXR0aW'
    '5nc19iYWNrdXAYGSABKAsyLi5ndW5nbmlyLmVuZ2luZS52MS5FeHBvcnRTZXR0aW5nc0JhY2t1'
    'cFJlcXVlc3RIAFIUZXhwb3J0U2V0dGluZ3NCYWNrdXASZgoWaW1wb3J0X3NldHRpbmdzX2JhY2'
    't1cBgaIAEoCzIuLmd1bmduaXIuZW5naW5lLnYxLkltcG9ydFNldHRpbmdzQmFja3VwUmVxdWVz'
    'dEgAUhRpbXBvcnRTZXR0aW5nc0JhY2t1cBJXChFnZXRfemFwcmV0X3N0YXR1cxgeIAEoCzIpLm'
    'd1bmduaXIuZW5naW5lLnYxLkdldFphcHJldFN0YXR1c1JlcXVlc3RIAFIPZ2V0WmFwcmV0U3Rh'
    'dHVzElcKEXNldF96YXByZXRfY29uZmlnGB8gASgLMikuZ3VuZ25pci5lbmdpbmUudjEuU2V0Wm'
    'FwcmV0Q29uZmlnUmVxdWVzdEgAUg9zZXRaYXByZXRDb25maWcSagoYaW5zdGFsbF9vcl91cGRh'
    'dGVfemFwcmV0GCAgASgLMi8uZ3VuZ25pci5lbmdpbmUudjEuSW5zdGFsbE9yVXBkYXRlWmFwcm'
    'V0UmVxdWVzdEgAUhVpbnN0YWxsT3JVcGRhdGVaYXByZXQSUwoPcm9sbGJhY2tfemFwcmV0GCEg'
    'ASgLMiguZ3VuZ25pci5lbmdpbmUudjEuUm9sbGJhY2taYXByZXRSZXF1ZXN0SABSDnJvbGxiYW'
    'NrWmFwcmV0EmEKFXJlYWRfemFwcmV0X3VzZXJfbGlzdBgiIAEoCzIsLmd1bmduaXIuZW5naW5l'
    'LnYxLlJlYWRaYXByZXRVc2VyTGlzdFJlcXVlc3RIAFIScmVhZFphcHJldFVzZXJMaXN0EmQKFn'
    'dyaXRlX3phcHJldF91c2VyX2xpc3QYIyABKAsyLS5ndW5nbmlyLmVuZ2luZS52MS5Xcml0ZVph'
    'cHJldFVzZXJMaXN0UmVxdWVzdEgAUhN3cml0ZVphcHJldFVzZXJMaXN0EmcKF3N0YXJ0X3phcH'
    'JldF9hdXRvX3Byb2JlGCQgASgLMi4uZ3VuZ25pci5lbmdpbmUudjEuU3RhcnRaYXByZXRBdXRv'
    'UHJvYmVSZXF1ZXN0SABSFHN0YXJ0WmFwcmV0QXV0b1Byb2JlEmMKFWNhbmNlbF9zdGVwX29wZX'
    'JhdGlvbhglIAEoCzItLmd1bmduaXIuZW5naW5lLnYxLkNhbmNlbFN0ZXBPcGVyYXRpb25SZXF1'
    'ZXN0SABSE2NhbmNlbFN0ZXBPcGVyYXRpb24SXQoTY2xlYXJfZGlzY29yZF9jYWNoZRgmIAEoCz'
    'IrLmd1bmduaXIuZW5naW5lLnYxLkNsZWFyRGlzY29yZENhY2hlUmVxdWVzdEgAUhFjbGVhckRp'
    'c2NvcmRDYWNoZRJZChFzdGFydF9kaWFnbm9zdGljcxgoIAEoCzIqLmd1bmduaXIuZW5naW5lLn'
    'YxLlN0YXJ0RGlhZ25vc3RpY3NSZXF1ZXN0SABSEHN0YXJ0RGlhZ25vc3RpY3MSSgoMZ2V0X3Rp'
    'bWVsaW5lGCkgASgLMiUuZ3VuZ25pci5lbmdpbmUudjEuR2V0VGltZWxpbmVSZXF1ZXN0SABSC2'
    'dldFRpbWVsaW5lEk0KDXJlc2V0X25ldHdvcmsYKiABKAsyJi5ndW5nbmlyLmVuZ2luZS52MS5S'
    'ZXNldE5ldHdvcmtSZXF1ZXN0SABSDHJlc2V0TmV0d29yaxJcChJleHBvcnRfZGlhZ25vc3RpY3'
    'MYKyABKAsyKy5ndW5nbmlyLmVuZ2luZS52MS5FeHBvcnREaWFnbm9zdGljc1JlcXVlc3RIAFIR'
    'ZXhwb3J0RGlhZ25vc3RpY3MSSgoMY2hlY2tfdXBkYXRlGDIgASgLMiUuZ3VuZ25pci5lbmdpbm'
    'UudjEuQ2hlY2tVcGRhdGVSZXF1ZXN0SABSC2NoZWNrVXBkYXRlElMKD2Rvd25sb2FkX3VwZGF0'
    'ZRgzIAEoCzIoLmd1bmduaXIuZW5naW5lLnYxLkRvd25sb2FkVXBkYXRlUmVxdWVzdEgAUg5kb3'
    'dubG9hZFVwZGF0ZUIICgZtZXRob2Q=');

@$core.Deprecated('Use engineResponseDescriptor instead')
const EngineResponse$json = {
  '1': 'EngineResponse',
  '2': [
    {
      '1': 'error',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RpcError',
      '9': 0,
      '10': 'error'
    },
    {
      '1': 'hello',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.HelloResponse',
      '9': 0,
      '10': 'hello'
    },
    {
      '1': 'get_snapshot',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetSnapshotResponse',
      '9': 0,
      '10': 'getSnapshot'
    },
    {
      '1': 'connect',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ConnectResponse',
      '9': 0,
      '10': 'connect'
    },
    {
      '1': 'disconnect',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DisconnectResponse',
      '9': 0,
      '10': 'disconnect'
    },
    {
      '1': 'reset_error',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetErrorResponse',
      '9': 0,
      '10': 'resetError'
    },
    {
      '1': 'subscribe_events',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscribeEventsResponse',
      '9': 0,
      '10': 'subscribeEvents'
    },
    {
      '1': 'add_subscription',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.AddSubscriptionResponse',
      '9': 0,
      '10': 'addSubscription'
    },
    {
      '1': 'refresh_subscription',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RefreshSubscriptionResponse',
      '9': 0,
      '10': 'refreshSubscription'
    },
    {
      '1': 'delete_subscription',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DeleteSubscriptionResponse',
      '9': 0,
      '10': 'deleteSubscription'
    },
    {
      '1': 'list_servers',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ListServersResponse',
      '9': 0,
      '10': 'listServers'
    },
    {
      '1': 'select_server',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SelectServerResponse',
      '9': 0,
      '10': 'selectServer'
    },
    {
      '1': 'toggle_favorite',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ToggleFavoriteResponse',
      '9': 0,
      '10': 'toggleFavorite'
    },
    {
      '1': 'ping_servers',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.PingServersResponse',
      '9': 0,
      '10': 'pingServers'
    },
    {
      '1': 'cancel_ping',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CancelPingResponse',
      '9': 0,
      '10': 'cancelPing'
    },
    {
      '1': 'set_active_subscription',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetActiveSubscriptionResponse',
      '9': 0,
      '10': 'setActiveSubscription'
    },
    {
      '1': 'add_manual_server',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.AddManualServerResponse',
      '9': 0,
      '10': 'addManualServer'
    },
    {
      '1': 'get_settings',
      '3': 20,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetSettingsResponse',
      '9': 0,
      '10': 'getSettings'
    },
    {
      '1': 'set_settings',
      '3': 21,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetSettingsResponse',
      '9': 0,
      '10': 'setSettings'
    },
    {
      '1': 'reset_hwid',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetHwidResponse',
      '9': 0,
      '10': 'resetHwid'
    },
    {
      '1': 'test_route',
      '3': 23,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.TestRouteResponse',
      '9': 0,
      '10': 'testRoute'
    },
    {
      '1': 'delete_manual_server',
      '3': 24,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DeleteManualServerResponse',
      '9': 0,
      '10': 'deleteManualServer'
    },
    {
      '1': 'export_settings_backup',
      '3': 25,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ExportSettingsBackupResponse',
      '9': 0,
      '10': 'exportSettingsBackup'
    },
    {
      '1': 'import_settings_backup',
      '3': 26,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ImportSettingsBackupResponse',
      '9': 0,
      '10': 'importSettingsBackup'
    },
    {
      '1': 'get_zapret_status',
      '3': 30,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetZapretStatusResponse',
      '9': 0,
      '10': 'getZapretStatus'
    },
    {
      '1': 'set_zapret_config',
      '3': 31,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SetZapretConfigResponse',
      '9': 0,
      '10': 'setZapretConfig'
    },
    {
      '1': 'install_or_update_zapret',
      '3': 32,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.InstallOrUpdateZapretResponse',
      '9': 0,
      '10': 'installOrUpdateZapret'
    },
    {
      '1': 'rollback_zapret',
      '3': 33,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RollbackZapretResponse',
      '9': 0,
      '10': 'rollbackZapret'
    },
    {
      '1': 'read_zapret_user_list',
      '3': 34,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ReadZapretUserListResponse',
      '9': 0,
      '10': 'readZapretUserList'
    },
    {
      '1': 'write_zapret_user_list',
      '3': 35,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.WriteZapretUserListResponse',
      '9': 0,
      '10': 'writeZapretUserList'
    },
    {
      '1': 'start_zapret_auto_probe',
      '3': 36,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StartZapretAutoProbeResponse',
      '9': 0,
      '10': 'startZapretAutoProbe'
    },
    {
      '1': 'cancel_step_operation',
      '3': 37,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CancelStepOperationResponse',
      '9': 0,
      '10': 'cancelStepOperation'
    },
    {
      '1': 'clear_discord_cache',
      '3': 38,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ClearDiscordCacheResponse',
      '9': 0,
      '10': 'clearDiscordCache'
    },
    {
      '1': 'start_diagnostics',
      '3': 40,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StartDiagnosticsResponse',
      '9': 0,
      '10': 'startDiagnostics'
    },
    {
      '1': 'get_timeline',
      '3': 41,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.GetTimelineResponse',
      '9': 0,
      '10': 'getTimeline'
    },
    {
      '1': 'reset_network',
      '3': 42,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ResetNetworkResponse',
      '9': 0,
      '10': 'resetNetwork'
    },
    {
      '1': 'export_diagnostics',
      '3': 43,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ExportDiagnosticsResponse',
      '9': 0,
      '10': 'exportDiagnostics'
    },
    {
      '1': 'check_update',
      '3': 50,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.CheckUpdateResponse',
      '9': 0,
      '10': 'checkUpdate'
    },
    {
      '1': 'download_update',
      '3': 51,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.DownloadUpdateResponse',
      '9': 0,
      '10': 'downloadUpdate'
    },
  ],
  '8': [
    {'1': 'result'},
  ],
};

/// Descriptor for `EngineResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List engineResponseDescriptor = $convert.base64Decode(
    'Cg5FbmdpbmVSZXNwb25zZRIzCgVlcnJvchgBIAEoCzIbLmd1bmduaXIuZW5naW5lLnYxLlJwY0'
    'Vycm9ySABSBWVycm9yEjgKBWhlbGxvGAIgASgLMiAuZ3VuZ25pci5lbmdpbmUudjEuSGVsbG9S'
    'ZXNwb25zZUgAUgVoZWxsbxJLCgxnZXRfc25hcHNob3QYAyABKAsyJi5ndW5nbmlyLmVuZ2luZS'
    '52MS5HZXRTbmFwc2hvdFJlc3BvbnNlSABSC2dldFNuYXBzaG90Ej4KB2Nvbm5lY3QYBCABKAsy'
    'Ii5ndW5nbmlyLmVuZ2luZS52MS5Db25uZWN0UmVzcG9uc2VIAFIHY29ubmVjdBJHCgpkaXNjb2'
    '5uZWN0GAUgASgLMiUuZ3VuZ25pci5lbmdpbmUudjEuRGlzY29ubmVjdFJlc3BvbnNlSABSCmRp'
    'c2Nvbm5lY3QSSAoLcmVzZXRfZXJyb3IYBiABKAsyJS5ndW5nbmlyLmVuZ2luZS52MS5SZXNldE'
    'Vycm9yUmVzcG9uc2VIAFIKcmVzZXRFcnJvchJXChBzdWJzY3JpYmVfZXZlbnRzGAcgASgLMiou'
    'Z3VuZ25pci5lbmdpbmUudjEuU3Vic2NyaWJlRXZlbnRzUmVzcG9uc2VIAFIPc3Vic2NyaWJlRX'
    'ZlbnRzElcKEGFkZF9zdWJzY3JpcHRpb24YCiABKAsyKi5ndW5nbmlyLmVuZ2luZS52MS5BZGRT'
    'dWJzY3JpcHRpb25SZXNwb25zZUgAUg9hZGRTdWJzY3JpcHRpb24SYwoUcmVmcmVzaF9zdWJzY3'
    'JpcHRpb24YCyABKAsyLi5ndW5nbmlyLmVuZ2luZS52MS5SZWZyZXNoU3Vic2NyaXB0aW9uUmVz'
    'cG9uc2VIAFITcmVmcmVzaFN1YnNjcmlwdGlvbhJgChNkZWxldGVfc3Vic2NyaXB0aW9uGAwgAS'
    'gLMi0uZ3VuZ25pci5lbmdpbmUudjEuRGVsZXRlU3Vic2NyaXB0aW9uUmVzcG9uc2VIAFISZGVs'
    'ZXRlU3Vic2NyaXB0aW9uEksKDGxpc3Rfc2VydmVycxgNIAEoCzImLmd1bmduaXIuZW5naW5lLn'
    'YxLkxpc3RTZXJ2ZXJzUmVzcG9uc2VIAFILbGlzdFNlcnZlcnMSTgoNc2VsZWN0X3NlcnZlchgO'
    'IAEoCzInLmd1bmduaXIuZW5naW5lLnYxLlNlbGVjdFNlcnZlclJlc3BvbnNlSABSDHNlbGVjdF'
    'NlcnZlchJUCg90b2dnbGVfZmF2b3JpdGUYDyABKAsyKS5ndW5nbmlyLmVuZ2luZS52MS5Ub2dn'
    'bGVGYXZvcml0ZVJlc3BvbnNlSABSDnRvZ2dsZUZhdm9yaXRlEksKDHBpbmdfc2VydmVycxgQIA'
    'EoCzImLmd1bmduaXIuZW5naW5lLnYxLlBpbmdTZXJ2ZXJzUmVzcG9uc2VIAFILcGluZ1NlcnZl'
    'cnMSSAoLY2FuY2VsX3BpbmcYESABKAsyJS5ndW5nbmlyLmVuZ2luZS52MS5DYW5jZWxQaW5nUm'
    'VzcG9uc2VIAFIKY2FuY2VsUGluZxJqChdzZXRfYWN0aXZlX3N1YnNjcmlwdGlvbhgSIAEoCzIw'
    'Lmd1bmduaXIuZW5naW5lLnYxLlNldEFjdGl2ZVN1YnNjcmlwdGlvblJlc3BvbnNlSABSFXNldE'
    'FjdGl2ZVN1YnNjcmlwdGlvbhJYChFhZGRfbWFudWFsX3NlcnZlchgTIAEoCzIqLmd1bmduaXIu'
    'ZW5naW5lLnYxLkFkZE1hbnVhbFNlcnZlclJlc3BvbnNlSABSD2FkZE1hbnVhbFNlcnZlchJLCg'
    'xnZXRfc2V0dGluZ3MYFCABKAsyJi5ndW5nbmlyLmVuZ2luZS52MS5HZXRTZXR0aW5nc1Jlc3Bv'
    'bnNlSABSC2dldFNldHRpbmdzEksKDHNldF9zZXR0aW5ncxgVIAEoCzImLmd1bmduaXIuZW5naW'
    '5lLnYxLlNldFNldHRpbmdzUmVzcG9uc2VIAFILc2V0U2V0dGluZ3MSRQoKcmVzZXRfaHdpZBgW'
    'IAEoCzIkLmd1bmduaXIuZW5naW5lLnYxLlJlc2V0SHdpZFJlc3BvbnNlSABSCXJlc2V0SHdpZB'
    'JFCgp0ZXN0X3JvdXRlGBcgASgLMiQuZ3VuZ25pci5lbmdpbmUudjEuVGVzdFJvdXRlUmVzcG9u'
    'c2VIAFIJdGVzdFJvdXRlEmEKFGRlbGV0ZV9tYW51YWxfc2VydmVyGBggASgLMi0uZ3VuZ25pci'
    '5lbmdpbmUudjEuRGVsZXRlTWFudWFsU2VydmVyUmVzcG9uc2VIAFISZGVsZXRlTWFudWFsU2Vy'
    'dmVyEmcKFmV4cG9ydF9zZXR0aW5nc19iYWNrdXAYGSABKAsyLy5ndW5nbmlyLmVuZ2luZS52MS'
    '5FeHBvcnRTZXR0aW5nc0JhY2t1cFJlc3BvbnNlSABSFGV4cG9ydFNldHRpbmdzQmFja3VwEmcK'
    'FmltcG9ydF9zZXR0aW5nc19iYWNrdXAYGiABKAsyLy5ndW5nbmlyLmVuZ2luZS52MS5JbXBvcn'
    'RTZXR0aW5nc0JhY2t1cFJlc3BvbnNlSABSFGltcG9ydFNldHRpbmdzQmFja3VwElgKEWdldF96'
    'YXByZXRfc3RhdHVzGB4gASgLMiouZ3VuZ25pci5lbmdpbmUudjEuR2V0WmFwcmV0U3RhdHVzUm'
    'VzcG9uc2VIAFIPZ2V0WmFwcmV0U3RhdHVzElgKEXNldF96YXByZXRfY29uZmlnGB8gASgLMiou'
    'Z3VuZ25pci5lbmdpbmUudjEuU2V0WmFwcmV0Q29uZmlnUmVzcG9uc2VIAFIPc2V0WmFwcmV0Q2'
    '9uZmlnEmsKGGluc3RhbGxfb3JfdXBkYXRlX3phcHJldBggIAEoCzIwLmd1bmduaXIuZW5naW5l'
    'LnYxLkluc3RhbGxPclVwZGF0ZVphcHJldFJlc3BvbnNlSABSFWluc3RhbGxPclVwZGF0ZVphcH'
    'JldBJUCg9yb2xsYmFja196YXByZXQYISABKAsyKS5ndW5nbmlyLmVuZ2luZS52MS5Sb2xsYmFj'
    'a1phcHJldFJlc3BvbnNlSABSDnJvbGxiYWNrWmFwcmV0EmIKFXJlYWRfemFwcmV0X3VzZXJfbG'
    'lzdBgiIAEoCzItLmd1bmduaXIuZW5naW5lLnYxLlJlYWRaYXByZXRVc2VyTGlzdFJlc3BvbnNl'
    'SABSEnJlYWRaYXByZXRVc2VyTGlzdBJlChZ3cml0ZV96YXByZXRfdXNlcl9saXN0GCMgASgLMi'
    '4uZ3VuZ25pci5lbmdpbmUudjEuV3JpdGVaYXByZXRVc2VyTGlzdFJlc3BvbnNlSABSE3dyaXRl'
    'WmFwcmV0VXNlckxpc3QSaAoXc3RhcnRfemFwcmV0X2F1dG9fcHJvYmUYJCABKAsyLy5ndW5nbm'
    'lyLmVuZ2luZS52MS5TdGFydFphcHJldEF1dG9Qcm9iZVJlc3BvbnNlSABSFHN0YXJ0WmFwcmV0'
    'QXV0b1Byb2JlEmQKFWNhbmNlbF9zdGVwX29wZXJhdGlvbhglIAEoCzIuLmd1bmduaXIuZW5naW'
    '5lLnYxLkNhbmNlbFN0ZXBPcGVyYXRpb25SZXNwb25zZUgAUhNjYW5jZWxTdGVwT3BlcmF0aW9u'
    'El4KE2NsZWFyX2Rpc2NvcmRfY2FjaGUYJiABKAsyLC5ndW5nbmlyLmVuZ2luZS52MS5DbGVhck'
    'Rpc2NvcmRDYWNoZVJlc3BvbnNlSABSEWNsZWFyRGlzY29yZENhY2hlEloKEXN0YXJ0X2RpYWdu'
    'b3N0aWNzGCggASgLMisuZ3VuZ25pci5lbmdpbmUudjEuU3RhcnREaWFnbm9zdGljc1Jlc3Bvbn'
    'NlSABSEHN0YXJ0RGlhZ25vc3RpY3MSSwoMZ2V0X3RpbWVsaW5lGCkgASgLMiYuZ3VuZ25pci5l'
    'bmdpbmUudjEuR2V0VGltZWxpbmVSZXNwb25zZUgAUgtnZXRUaW1lbGluZRJOCg1yZXNldF9uZX'
    'R3b3JrGCogASgLMicuZ3VuZ25pci5lbmdpbmUudjEuUmVzZXROZXR3b3JrUmVzcG9uc2VIAFIM'
    'cmVzZXROZXR3b3JrEl0KEmV4cG9ydF9kaWFnbm9zdGljcxgrIAEoCzIsLmd1bmduaXIuZW5naW'
    '5lLnYxLkV4cG9ydERpYWdub3N0aWNzUmVzcG9uc2VIAFIRZXhwb3J0RGlhZ25vc3RpY3MSSwoM'
    'Y2hlY2tfdXBkYXRlGDIgASgLMiYuZ3VuZ25pci5lbmdpbmUudjEuQ2hlY2tVcGRhdGVSZXNwb2'
    '5zZUgAUgtjaGVja1VwZGF0ZRJUCg9kb3dubG9hZF91cGRhdGUYMyABKAsyKS5ndW5nbmlyLmVu'
    'Z2luZS52MS5Eb3dubG9hZFVwZGF0ZVJlc3BvbnNlSABSDmRvd25sb2FkVXBkYXRlQggKBnJlc3'
    'VsdA==');

@$core.Deprecated('Use networkFingerprintDescriptor instead')
const NetworkFingerprint$json = {
  '1': 'NetworkFingerprint',
  '2': [
    {'1': 'fingerprint_id', '3': 1, '4': 1, '5': 9, '10': 'fingerprintId'},
    {
      '1': 'transport',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.NetworkTransportType',
      '10': 'transport'
    },
    {'1': 'interface_name', '3': 3, '4': 1, '5': 9, '10': 'interfaceName'},
    {'1': 'ssid_hint', '3': 4, '4': 1, '5': 9, '10': 'ssidHint'},
    {'1': 'country_code', '3': 5, '4': 1, '5': 9, '10': 'countryCode'},
    {'1': 'asn', '3': 6, '4': 1, '5': 9, '10': 'asn'},
  ],
};

/// Descriptor for `NetworkFingerprint`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List networkFingerprintDescriptor = $convert.base64Decode(
    'ChJOZXR3b3JrRmluZ2VycHJpbnQSJQoOZmluZ2VycHJpbnRfaWQYASABKAlSDWZpbmdlcnByaW'
    '50SWQSRQoJdHJhbnNwb3J0GAIgASgOMicuZ3VuZ25pci5lbmdpbmUudjEuTmV0d29ya1RyYW5z'
    'cG9ydFR5cGVSCXRyYW5zcG9ydBIlCg5pbnRlcmZhY2VfbmFtZRgDIAEoCVINaW50ZXJmYWNlTm'
    'FtZRIbCglzc2lkX2hpbnQYBCABKAlSCHNzaWRIaW50EiEKDGNvdW50cnlfY29kZRgFIAEoCVIL'
    'Y291bnRyeUNvZGUSEAoDYXNuGAYgASgJUgNhc24=');

@$core.Deprecated('Use watchdogAutoSwitchDescriptor instead')
const WatchdogAutoSwitch$json = {
  '1': 'WatchdogAutoSwitch',
  '2': [
    {
      '1': 'switched_at_unix_ms',
      '3': 1,
      '4': 1,
      '5': 3,
      '10': 'switchedAtUnixMs'
    },
    {
      '1': 'kind',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.WatchdogAutoSwitchKind',
      '10': 'kind'
    },
    {'1': 'from_entry_id', '3': 3, '4': 1, '5': 9, '10': 'fromEntryId'},
    {'1': 'to_entry_id', '3': 4, '4': 1, '5': 9, '10': 'toEntryId'},
    {'1': 'from_node_tag', '3': 5, '4': 1, '5': 9, '10': 'fromNodeTag'},
    {'1': 'to_node_tag', '3': 6, '4': 1, '5': 9, '10': 'toNodeTag'},
    {
      '1': 'reason_code',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
  ],
};

/// Descriptor for `WatchdogAutoSwitch`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List watchdogAutoSwitchDescriptor = $convert.base64Decode(
    'ChJXYXRjaGRvZ0F1dG9Td2l0Y2gSLQoTc3dpdGNoZWRfYXRfdW5peF9tcxgBIAEoA1IQc3dpdG'
    'NoZWRBdFVuaXhNcxI9CgRraW5kGAIgASgOMikuZ3VuZ25pci5lbmdpbmUudjEuV2F0Y2hkb2dB'
    'dXRvU3dpdGNoS2luZFIEa2luZBIiCg1mcm9tX2VudHJ5X2lkGAMgASgJUgtmcm9tRW50cnlJZB'
    'IeCgt0b19lbnRyeV9pZBgEIAEoCVIJdG9FbnRyeUlkEiIKDWZyb21fbm9kZV90YWcYBSABKAlS'
    'C2Zyb21Ob2RlVGFnEh4KC3RvX25vZGVfdGFnGAYgASgJUgl0b05vZGVUYWcSPgoLcmVhc29uX2'
    'NvZGUYByABKA4yHS5ndW5nbmlyLmVuZ2luZS52MS5SZWFzb25Db2RlUgpyZWFzb25Db2Rl');

@$core.Deprecated('Use zapretReserveStrategyDescriptor instead')
const ZapretReserveStrategy$json = {
  '1': 'ZapretReserveStrategy',
  '2': [
    {'1': 'strategy_id', '3': 1, '4': 1, '5': 9, '10': 'strategyId'},
    {'1': 'score', '3': 2, '4': 1, '5': 5, '10': 'score'},
    {'1': 'latency_ms', '3': 3, '4': 1, '5': 3, '10': 'latencyMs'},
    {
      '1': 'verified_at_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'verifiedAtUnixMs'
    },
    {
      '1': 'expires_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'expiresAtUnixMs'
    },
  ],
};

/// Descriptor for `ZapretReserveStrategy`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretReserveStrategyDescriptor = $convert.base64Decode(
    'ChVaYXByZXRSZXNlcnZlU3RyYXRlZ3kSHwoLc3RyYXRlZ3lfaWQYASABKAlSCnN0cmF0ZWd5SW'
    'QSFAoFc2NvcmUYAiABKAVSBXNjb3JlEh0KCmxhdGVuY3lfbXMYAyABKANSCWxhdGVuY3lNcxIt'
    'ChN2ZXJpZmllZF9hdF91bml4X21zGAQgASgDUhB2ZXJpZmllZEF0VW5peE1zEisKEmV4cGlyZX'
    'NfYXRfdW5peF9tcxgFIAEoA1IPZXhwaXJlc0F0VW5peE1z');

@$core.Deprecated('Use zapretQuarantinedStrategyDescriptor instead')
const ZapretQuarantinedStrategy$json = {
  '1': 'ZapretQuarantinedStrategy',
  '2': [
    {'1': 'strategy_id', '3': 1, '4': 1, '5': 9, '10': 'strategyId'},
    {'1': 'until_unix_ms', '3': 2, '4': 1, '5': 3, '10': 'untilUnixMs'},
    {'1': 'strikes', '3': 3, '4': 1, '5': 13, '10': 'strikes'},
    {'1': 'reason', '3': 4, '4': 1, '5': 9, '10': 'reason'},
  ],
};

/// Descriptor for `ZapretQuarantinedStrategy`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretQuarantinedStrategyDescriptor = $convert.base64Decode(
    'ChlaYXByZXRRdWFyYW50aW5lZFN0cmF0ZWd5Eh8KC3N0cmF0ZWd5X2lkGAEgASgJUgpzdHJhdG'
    'VneUlkEiIKDXVudGlsX3VuaXhfbXMYAiABKANSC3VudGlsVW5peE1zEhgKB3N0cmlrZXMYAyAB'
    'KA1SB3N0cmlrZXMSFgoGcmVhc29uGAQgASgJUgZyZWFzb24=');

@$core.Deprecated('Use zapretSwitchRecordDescriptor instead')
const ZapretSwitchRecord$json = {
  '1': 'ZapretSwitchRecord',
  '2': [
    {'1': 'timestamp_unix_ms', '3': 1, '4': 1, '5': 3, '10': 'timestampUnixMs'},
    {
      '1': 'kind',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretWatchdogEventKind',
      '10': 'kind'
    },
    {'1': 'from_strategy_id', '3': 3, '4': 1, '5': 9, '10': 'fromStrategyId'},
    {'1': 'to_strategy_id', '3': 4, '4': 1, '5': 9, '10': 'toStrategyId'},
    {'1': 'reason', '3': 5, '4': 1, '5': 9, '10': 'reason'},
    {'1': 'latency_ms', '3': 6, '4': 1, '5': 3, '10': 'latencyMs'},
  ],
};

/// Descriptor for `ZapretSwitchRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretSwitchRecordDescriptor = $convert.base64Decode(
    'ChJaYXByZXRTd2l0Y2hSZWNvcmQSKgoRdGltZXN0YW1wX3VuaXhfbXMYASABKANSD3RpbWVzdG'
    'FtcFVuaXhNcxI+CgRraW5kGAIgASgOMiouZ3VuZ25pci5lbmdpbmUudjEuWmFwcmV0V2F0Y2hk'
    'b2dFdmVudEtpbmRSBGtpbmQSKAoQZnJvbV9zdHJhdGVneV9pZBgDIAEoCVIOZnJvbVN0cmF0ZW'
    'd5SWQSJAoOdG9fc3RyYXRlZ3lfaWQYBCABKAlSDHRvU3RyYXRlZ3lJZBIWCgZyZWFzb24YBSAB'
    'KAlSBnJlYXNvbhIdCgpsYXRlbmN5X21zGAYgASgDUglsYXRlbmN5TXM=');

@$core.Deprecated('Use zapretWatchdogStatusDescriptor instead')
const ZapretWatchdogStatus$json = {
  '1': 'ZapretWatchdogStatus',
  '2': [
    {'1': 'active', '3': 1, '4': 1, '5': 8, '10': 'active'},
    {
      '1': 'active_strategy_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'activeStrategyId'
    },
    {'1': 'manual_mode', '3': 3, '4': 1, '5': 8, '10': 'manualMode'},
    {
      '1': 'reserves',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretReserveStrategy',
      '10': 'reserves'
    },
    {'1': 'reserve_ttl_ms', '3': 5, '4': 1, '5': 3, '10': 'reserveTtlMs'},
    {
      '1': 'reserve_updated_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'reserveUpdatedAtUnixMs'
    },
    {
      '1': 'reserve_expires_at_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'reserveExpiresAtUnixMs'
    },
    {
      '1': 'reserve_unavailable_reason',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretReserveUnavailableReason',
      '10': 'reserveUnavailableReason'
    },
    {
      '1': 'last_health_check_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'lastHealthCheckUnixMs'
    },
    {
      '1': 'last_health_check_passed',
      '3': 10,
      '4': 1,
      '5': 8,
      '10': 'lastHealthCheckPassed'
    },
    {
      '1': 'last_auto_probe_at_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'lastAutoProbeAtUnixMs'
    },
    {
      '1': 'next_health_check_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'nextHealthCheckUnixMs'
    },
    {
      '1': 'quarantined_count',
      '3': 13,
      '4': 1,
      '5': 13,
      '10': 'quarantinedCount'
    },
    {
      '1': 'quarantined',
      '3': 14,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretQuarantinedStrategy',
      '10': 'quarantined'
    },
    {
      '1': 'last_switch',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretSwitchRecord',
      '10': 'lastSwitch'
    },
    {
      '1': 'history',
      '3': 16,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretSwitchRecord',
      '10': 'history'
    },
    {'1': 'last_reason', '3': 17, '4': 1, '5': 9, '10': 'lastReason'},
  ],
};

/// Descriptor for `ZapretWatchdogStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretWatchdogStatusDescriptor = $convert.base64Decode(
    'ChRaYXByZXRXYXRjaGRvZ1N0YXR1cxIWCgZhY3RpdmUYASABKAhSBmFjdGl2ZRIsChJhY3Rpdm'
    'Vfc3RyYXRlZ3lfaWQYAiABKAlSEGFjdGl2ZVN0cmF0ZWd5SWQSHwoLbWFudWFsX21vZGUYAyAB'
    'KAhSCm1hbnVhbE1vZGUSRAoIcmVzZXJ2ZXMYBCADKAsyKC5ndW5nbmlyLmVuZ2luZS52MS5aYX'
    'ByZXRSZXNlcnZlU3RyYXRlZ3lSCHJlc2VydmVzEiQKDnJlc2VydmVfdHRsX21zGAUgASgDUgxy'
    'ZXNlcnZlVHRsTXMSOgoacmVzZXJ2ZV91cGRhdGVkX2F0X3VuaXhfbXMYBiABKANSFnJlc2Vydm'
    'VVcGRhdGVkQXRVbml4TXMSOgoacmVzZXJ2ZV9leHBpcmVzX2F0X3VuaXhfbXMYByABKANSFnJl'
    'c2VydmVFeHBpcmVzQXRVbml4TXMSbwoacmVzZXJ2ZV91bmF2YWlsYWJsZV9yZWFzb24YCCABKA'
    '4yMS5ndW5nbmlyLmVuZ2luZS52MS5aYXByZXRSZXNlcnZlVW5hdmFpbGFibGVSZWFzb25SGHJl'
    'c2VydmVVbmF2YWlsYWJsZVJlYXNvbhI4ChlsYXN0X2hlYWx0aF9jaGVja191bml4X21zGAkgAS'
    'gDUhVsYXN0SGVhbHRoQ2hlY2tVbml4TXMSNwoYbGFzdF9oZWFsdGhfY2hlY2tfcGFzc2VkGAog'
    'ASgIUhVsYXN0SGVhbHRoQ2hlY2tQYXNzZWQSOQoabGFzdF9hdXRvX3Byb2JlX2F0X3VuaXhfbX'
    'MYCyABKANSFWxhc3RBdXRvUHJvYmVBdFVuaXhNcxI4ChluZXh0X2hlYWx0aF9jaGVja191bml4'
    'X21zGAwgASgDUhVuZXh0SGVhbHRoQ2hlY2tVbml4TXMSKwoRcXVhcmFudGluZWRfY291bnQYDS'
    'ABKA1SEHF1YXJhbnRpbmVkQ291bnQSTgoLcXVhcmFudGluZWQYDiADKAsyLC5ndW5nbmlyLmVu'
    'Z2luZS52MS5aYXByZXRRdWFyYW50aW5lZFN0cmF0ZWd5UgtxdWFyYW50aW5lZBJGCgtsYXN0X3'
    'N3aXRjaBgPIAEoCzIlLmd1bmduaXIuZW5naW5lLnYxLlphcHJldFN3aXRjaFJlY29yZFIKbGFz'
    'dFN3aXRjaBI/CgdoaXN0b3J5GBAgAygLMiUuZ3VuZ25pci5lbmdpbmUudjEuWmFwcmV0U3dpdG'
    'NoUmVjb3JkUgdoaXN0b3J5Eh8KC2xhc3RfcmVhc29uGBEgASgJUgpsYXN0UmVhc29u');

@$core.Deprecated('Use watchdogStatusDescriptor instead')
const WatchdogStatus$json = {
  '1': 'WatchdogStatus',
  '2': [
    {'1': 'active', '3': 1, '4': 1, '5': 8, '10': 'active'},
    {'1': 'current_node_tag', '3': 2, '4': 1, '5': 9, '10': 'currentNodeTag'},
    {
      '1': 'effective_profile',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.WatchdogPowerProfile',
      '10': 'effectiveProfile'
    },
    {
      '1': 'thresholds_source',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.WatchdogThresholdsSource',
      '10': 'thresholdsSource'
    },
    {'1': 'thresholds_error', '3': 5, '4': 1, '5': 9, '10': 'thresholdsError'},
    {'1': 'standby_node_tag', '3': 6, '4': 1, '5': 9, '10': 'standbyNodeTag'},
    {'1': 'standby_ttl_ms', '3': 7, '4': 1, '5': 3, '10': 'standbyTtlMs'},
    {
      '1': 'standby_updated_at_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'standbyUpdatedAtUnixMs'
    },
    {
      '1': 'standby_expires_at_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'standbyExpiresAtUnixMs'
    },
    {
      '1': 'standby_unavailable_reason',
      '3': 10,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.WatchdogStandbyUnavailableReason',
      '10': 'standbyUnavailableReason'
    },
    {
      '1': 'quarantined_nodes_count',
      '3': 11,
      '4': 1,
      '5': 13,
      '10': 'quarantinedNodesCount'
    },
    {
      '1': 'last_auto_switch',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.WatchdogAutoSwitch',
      '10': 'lastAutoSwitch'
    },
    {
      '1': 'zapret',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretWatchdogStatus',
      '10': 'zapret'
    },
  ],
};

/// Descriptor for `WatchdogStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List watchdogStatusDescriptor = $convert.base64Decode(
    'Cg5XYXRjaGRvZ1N0YXR1cxIWCgZhY3RpdmUYASABKAhSBmFjdGl2ZRIoChBjdXJyZW50X25vZG'
    'VfdGFnGAIgASgJUg5jdXJyZW50Tm9kZVRhZxJUChFlZmZlY3RpdmVfcHJvZmlsZRgDIAEoDjIn'
    'Lmd1bmduaXIuZW5naW5lLnYxLldhdGNoZG9nUG93ZXJQcm9maWxlUhBlZmZlY3RpdmVQcm9maW'
    'xlElgKEXRocmVzaG9sZHNfc291cmNlGAQgASgOMisuZ3VuZ25pci5lbmdpbmUudjEuV2F0Y2hk'
    'b2dUaHJlc2hvbGRzU291cmNlUhB0aHJlc2hvbGRzU291cmNlEikKEHRocmVzaG9sZHNfZXJyb3'
    'IYBSABKAlSD3RocmVzaG9sZHNFcnJvchIoChBzdGFuZGJ5X25vZGVfdGFnGAYgASgJUg5zdGFu'
    'ZGJ5Tm9kZVRhZxIkCg5zdGFuZGJ5X3R0bF9tcxgHIAEoA1IMc3RhbmRieVR0bE1zEjoKGnN0YW'
    '5kYnlfdXBkYXRlZF9hdF91bml4X21zGAggASgDUhZzdGFuZGJ5VXBkYXRlZEF0VW5peE1zEjoK'
    'GnN0YW5kYnlfZXhwaXJlc19hdF91bml4X21zGAkgASgDUhZzdGFuZGJ5RXhwaXJlc0F0VW5peE'
    '1zEnEKGnN0YW5kYnlfdW5hdmFpbGFibGVfcmVhc29uGAogASgOMjMuZ3VuZ25pci5lbmdpbmUu'
    'djEuV2F0Y2hkb2dTdGFuZGJ5VW5hdmFpbGFibGVSZWFzb25SGHN0YW5kYnlVbmF2YWlsYWJsZV'
    'JlYXNvbhI2ChdxdWFyYW50aW5lZF9ub2Rlc19jb3VudBgLIAEoDVIVcXVhcmFudGluZWROb2Rl'
    'c0NvdW50Ek8KEGxhc3RfYXV0b19zd2l0Y2gYDCABKAsyJS5ndW5nbmlyLmVuZ2luZS52MS5XYX'
    'RjaGRvZ0F1dG9Td2l0Y2hSDmxhc3RBdXRvU3dpdGNoEj8KBnphcHJldBgNIAEoCzInLmd1bmdu'
    'aXIuZW5naW5lLnYxLlphcHJldFdhdGNoZG9nU3RhdHVzUgZ6YXByZXQ=');

@$core.Deprecated('Use engineStatusDescriptor instead')
const EngineStatus$json = {
  '1': 'EngineStatus',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionState',
      '10': 'state'
    },
    {
      '1': 'mode',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionMode',
      '10': 'mode'
    },
    {
      '1': 'reason_code',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
    {'1': 'active_entry_id', '3': 4, '4': 1, '5': 9, '10': 'activeEntryId'},
    {
      '1': 'active_outbound_tag',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'activeOutboundTag'
    },
    {'1': 'exit_ip', '3': 6, '4': 1, '5': 9, '10': 'exitIp'},
    {'1': 'exit_country_code', '3': 7, '4': 1, '5': 9, '10': 'exitCountryCode'},
    {'1': 'previous_exit_ip', '3': 8, '4': 1, '5': 9, '10': 'previousExitIp'},
    {'1': 'active_latency_ms', '3': 9, '4': 1, '5': 5, '10': 'activeLatencyMs'},
    {
      '1': 'connected_since_unix',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'connectedSinceUnix'
    },
    {
      '1': 'network',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.NetworkFingerprint',
      '10': 'network'
    },
    {'1': 'probe_completed', '3': 12, '4': 1, '5': 13, '10': 'probeCompleted'},
    {'1': 'probe_total', '3': 13, '4': 1, '5': 13, '10': 'probeTotal'},
    {'1': 'detail', '3': 14, '4': 1, '5': 9, '10': 'detail'},
    {
      '1': 'watchdog',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.WatchdogStatus',
      '10': 'watchdog'
    },
    {
      '1': 'system_proxy_address',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'systemProxyAddress'
    },
  ],
};

/// Descriptor for `EngineStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List engineStatusDescriptor = $convert.base64Decode(
    'CgxFbmdpbmVTdGF0dXMSOAoFc3RhdGUYASABKA4yIi5ndW5nbmlyLmVuZ2luZS52MS5Db25uZW'
    'N0aW9uU3RhdGVSBXN0YXRlEjUKBG1vZGUYAiABKA4yIS5ndW5nbmlyLmVuZ2luZS52MS5Db25u'
    'ZWN0aW9uTW9kZVIEbW9kZRI+CgtyZWFzb25fY29kZRgDIAEoDjIdLmd1bmduaXIuZW5naW5lLn'
    'YxLlJlYXNvbkNvZGVSCnJlYXNvbkNvZGUSJgoPYWN0aXZlX2VudHJ5X2lkGAQgASgJUg1hY3Rp'
    'dmVFbnRyeUlkEi4KE2FjdGl2ZV9vdXRib3VuZF90YWcYBSABKAlSEWFjdGl2ZU91dGJvdW5kVG'
    'FnEhcKB2V4aXRfaXAYBiABKAlSBmV4aXRJcBIqChFleGl0X2NvdW50cnlfY29kZRgHIAEoCVIP'
    'ZXhpdENvdW50cnlDb2RlEigKEHByZXZpb3VzX2V4aXRfaXAYCCABKAlSDnByZXZpb3VzRXhpdE'
    'lwEioKEWFjdGl2ZV9sYXRlbmN5X21zGAkgASgFUg9hY3RpdmVMYXRlbmN5TXMSMAoUY29ubmVj'
    'dGVkX3NpbmNlX3VuaXgYCiABKANSEmNvbm5lY3RlZFNpbmNlVW5peBI/CgduZXR3b3JrGAsgAS'
    'gLMiUuZ3VuZ25pci5lbmdpbmUudjEuTmV0d29ya0ZpbmdlcnByaW50UgduZXR3b3JrEicKD3By'
    'b2JlX2NvbXBsZXRlZBgMIAEoDVIOcHJvYmVDb21wbGV0ZWQSHwoLcHJvYmVfdG90YWwYDSABKA'
    '1SCnByb2JlVG90YWwSFgoGZGV0YWlsGA4gASgJUgZkZXRhaWwSPQoId2F0Y2hkb2cYDyABKAsy'
    'IS5ndW5nbmlyLmVuZ2luZS52MS5XYXRjaGRvZ1N0YXR1c1IId2F0Y2hkb2cSMAoUc3lzdGVtX3'
    'Byb3h5X2FkZHJlc3MYECABKAlSEnN5c3RlbVByb3h5QWRkcmVzcw==');

@$core.Deprecated('Use hwidInfoDescriptor instead')
const HwidInfo$json = {
  '1': 'HwidInfo',
  '2': [
    {'1': 'masked_hwid', '3': 1, '4': 1, '5': 9, '10': 'maskedHwid'},
    {'1': 'device_model', '3': 2, '4': 1, '5': 9, '10': 'deviceModel'},
    {'1': 'device_os', '3': 3, '4': 1, '5': 9, '10': 'deviceOs'},
    {'1': 'hwid_active', '3': 4, '4': 1, '5': 8, '10': 'hwidActive'},
    {'1': 'hwid_limit', '3': 5, '4': 1, '5': 13, '10': 'hwidLimit'},
    {
      '1': 'hwid_max_devices_reached',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'hwidMaxDevicesReached'
    },
    {
      '1': 'hwid_not_supported',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'hwidNotSupported'
    },
    {'1': 'last_http_status', '3': 8, '4': 1, '5': 13, '10': 'lastHttpStatus'},
  ],
};

/// Descriptor for `HwidInfo`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List hwidInfoDescriptor = $convert.base64Decode(
    'CghId2lkSW5mbxIfCgttYXNrZWRfaHdpZBgBIAEoCVIKbWFza2VkSHdpZBIhCgxkZXZpY2VfbW'
    '9kZWwYAiABKAlSC2RldmljZU1vZGVsEhsKCWRldmljZV9vcxgDIAEoCVIIZGV2aWNlT3MSHwoL'
    'aHdpZF9hY3RpdmUYBCABKAhSCmh3aWRBY3RpdmUSHQoKaHdpZF9saW1pdBgFIAEoDVIJaHdpZE'
    'xpbWl0EjcKGGh3aWRfbWF4X2RldmljZXNfcmVhY2hlZBgGIAEoCFIVaHdpZE1heERldmljZXNS'
    'ZWFjaGVkEiwKEmh3aWRfbm90X3N1cHBvcnRlZBgHIAEoCFIQaHdpZE5vdFN1cHBvcnRlZBIoCh'
    'BsYXN0X2h0dHBfc3RhdHVzGAggASgNUg5sYXN0SHR0cFN0YXR1cw==');

@$core.Deprecated('Use subscriptionInfoDescriptor instead')
const SubscriptionInfo$json = {
  '1': 'SubscriptionInfo',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'title', '3': 2, '4': 1, '5': 9, '10': 'title'},
    {'1': 'upload_bytes', '3': 3, '4': 1, '5': 4, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 4, '4': 1, '5': 4, '10': 'downloadBytes'},
    {'1': 'total_bytes', '3': 5, '4': 1, '5': 4, '10': 'totalBytes'},
    {'1': 'expire_unix', '3': 6, '4': 1, '5': 3, '10': 'expireUnix'},
    {'1': 'server_now_unix', '3': 7, '4': 1, '5': 3, '10': 'serverNowUnix'},
    {'1': 'is_expired', '3': 8, '4': 1, '5': 8, '10': 'isExpired'},
    {
      '1': 'remaining_seconds',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'remainingSeconds'
    },
    {'1': 'days_remaining', '3': 10, '4': 1, '5': 5, '10': 'daysRemaining'},
    {'1': 'hours_remaining', '3': 11, '4': 1, '5': 5, '10': 'hoursRemaining'},
    {'1': 'is_unlimited', '3': 12, '4': 1, '5': 8, '10': 'isUnlimited'},
    {
      '1': 'is_quota_exceeded',
      '3': 13,
      '4': 1,
      '5': 8,
      '10': 'isQuotaExceeded'
    },
    {'1': 'usage_percent', '3': 14, '4': 1, '5': 13, '10': 'usagePercent'},
    {
      '1': 'show_renew_button',
      '3': 15,
      '4': 1,
      '5': 8,
      '10': 'showRenewButton'
    },
    {
      '1': 'expire_button_link',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'expireButtonLink'
    },
    {
      '1': 'profile_web_page_url',
      '3': 17,
      '4': 1,
      '5': 9,
      '10': 'profileWebPageUrl'
    },
    {'1': 'support_url', '3': 18, '4': 1, '5': 9, '10': 'supportUrl'},
    {
      '1': 'update_interval_hours',
      '3': 19,
      '4': 1,
      '5': 13,
      '10': 'updateIntervalHours'
    },
    {'1': 'announce_text', '3': 20, '4': 1, '5': 9, '10': 'announceText'},
    {'1': 'announce_sha256', '3': 21, '4': 1, '5': 9, '10': 'announceSha256'},
    {'1': 'announce_url', '3': 22, '4': 1, '5': 9, '10': 'announceUrl'},
    {
      '1': 'always_hwid_enabled',
      '3': 23,
      '4': 1,
      '5': 8,
      '10': 'alwaysHwidEnabled'
    },
    {
      '1': 'provider_app_mode',
      '3': 24,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.AppRoutingPolicy',
      '10': 'providerAppMode'
    },
    {
      '1': 'provider_app_list',
      '3': 25,
      '4': 3,
      '5': 9,
      '10': 'providerAppList'
    },
    {
      '1': 'autoconnect_enabled',
      '3': 26,
      '4': 1,
      '5': 8,
      '10': 'autoconnectEnabled'
    },
    {'1': 'autoconnect_type', '3': 27, '4': 1, '5': 9, '10': 'autoconnectType'},
    {'1': 'no_limit_xhttp', '3': 28, '4': 1, '5': 8, '10': 'noLimitXhttp'},
    {
      '1': 'hwid',
      '3': 29,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.HwidInfo',
      '10': 'hwid'
    },
    {
      '1': 'last_updated_unix',
      '3': 30,
      '4': 1,
      '5': 3,
      '10': 'lastUpdatedUnix'
    },
    {'1': 'is_stub', '3': 31, '4': 1, '5': 8, '10': 'isStub'},
    {'1': 'is_active', '3': 32, '4': 1, '5': 8, '10': 'isActive'},
    {'1': 'masked_url', '3': 33, '4': 1, '5': 9, '10': 'maskedUrl'},
  ],
};

/// Descriptor for `SubscriptionInfo`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List subscriptionInfoDescriptor = $convert.base64Decode(
    'ChBTdWJzY3JpcHRpb25JbmZvEg4KAmlkGAEgASgJUgJpZBIUCgV0aXRsZRgCIAEoCVIFdGl0bG'
    'USIQoMdXBsb2FkX2J5dGVzGAMgASgEUgt1cGxvYWRCeXRlcxIlCg5kb3dubG9hZF9ieXRlcxgE'
    'IAEoBFINZG93bmxvYWRCeXRlcxIfCgt0b3RhbF9ieXRlcxgFIAEoBFIKdG90YWxCeXRlcxIfCg'
    'tleHBpcmVfdW5peBgGIAEoA1IKZXhwaXJlVW5peBImCg9zZXJ2ZXJfbm93X3VuaXgYByABKANS'
    'DXNlcnZlck5vd1VuaXgSHQoKaXNfZXhwaXJlZBgIIAEoCFIJaXNFeHBpcmVkEisKEXJlbWFpbm'
    'luZ19zZWNvbmRzGAkgASgDUhByZW1haW5pbmdTZWNvbmRzEiUKDmRheXNfcmVtYWluaW5nGAog'
    'ASgFUg1kYXlzUmVtYWluaW5nEicKD2hvdXJzX3JlbWFpbmluZxgLIAEoBVIOaG91cnNSZW1haW'
    '5pbmcSIQoMaXNfdW5saW1pdGVkGAwgASgIUgtpc1VubGltaXRlZBIqChFpc19xdW90YV9leGNl'
    'ZWRlZBgNIAEoCFIPaXNRdW90YUV4Y2VlZGVkEiMKDXVzYWdlX3BlcmNlbnQYDiABKA1SDHVzYW'
    'dlUGVyY2VudBIqChFzaG93X3JlbmV3X2J1dHRvbhgPIAEoCFIPc2hvd1JlbmV3QnV0dG9uEiwK'
    'EmV4cGlyZV9idXR0b25fbGluaxgQIAEoCVIQZXhwaXJlQnV0dG9uTGluaxIvChRwcm9maWxlX3'
    'dlYl9wYWdlX3VybBgRIAEoCVIRcHJvZmlsZVdlYlBhZ2VVcmwSHwoLc3VwcG9ydF91cmwYEiAB'
    'KAlSCnN1cHBvcnRVcmwSMgoVdXBkYXRlX2ludGVydmFsX2hvdXJzGBMgASgNUhN1cGRhdGVJbn'
    'RlcnZhbEhvdXJzEiMKDWFubm91bmNlX3RleHQYFCABKAlSDGFubm91bmNlVGV4dBInCg9hbm5v'
    'dW5jZV9zaGEyNTYYFSABKAlSDmFubm91bmNlU2hhMjU2EiEKDGFubm91bmNlX3VybBgWIAEoCV'
    'ILYW5ub3VuY2VVcmwSLgoTYWx3YXlzX2h3aWRfZW5hYmxlZBgXIAEoCFIRYWx3YXlzSHdpZEVu'
    'YWJsZWQSTwoRcHJvdmlkZXJfYXBwX21vZGUYGCABKA4yIy5ndW5nbmlyLmVuZ2luZS52MS5BcH'
    'BSb3V0aW5nUG9saWN5Ug9wcm92aWRlckFwcE1vZGUSKgoRcHJvdmlkZXJfYXBwX2xpc3QYGSAD'
    'KAlSD3Byb3ZpZGVyQXBwTGlzdBIvChNhdXRvY29ubmVjdF9lbmFibGVkGBogASgIUhJhdXRvY2'
    '9ubmVjdEVuYWJsZWQSKQoQYXV0b2Nvbm5lY3RfdHlwZRgbIAEoCVIPYXV0b2Nvbm5lY3RUeXBl'
    'EiQKDm5vX2xpbWl0X3hodHRwGBwgASgIUgxub0xpbWl0WGh0dHASLwoEaHdpZBgdIAEoCzIbLm'
    'd1bmduaXIuZW5naW5lLnYxLkh3aWRJbmZvUgRod2lkEioKEWxhc3RfdXBkYXRlZF91bml4GB4g'
    'ASgDUg9sYXN0VXBkYXRlZFVuaXgSFwoHaXNfc3R1YhgfIAEoCFIGaXNTdHViEhsKCWlzX2FjdG'
    'l2ZRggIAEoCFIIaXNBY3RpdmUSHQoKbWFza2VkX3VybBghIAEoCVIJbWFza2VkVXJs');

@$core.Deprecated('Use serverSummaryDescriptor instead')
const ServerSummary$json = {
  '1': 'ServerSummary',
  '2': [
    {'1': 'entry_id', '3': 1, '4': 1, '5': 9, '10': 'entryId'},
    {'1': 'subscription_id', '3': 2, '4': 1, '5': 9, '10': 'subscriptionId'},
    {'1': 'remarks', '3': 3, '4': 1, '5': 9, '10': 'remarks'},
    {'1': 'description', '3': 4, '4': 1, '5': 9, '10': 'description'},
    {'1': 'country_code', '3': 5, '4': 1, '5': 9, '10': 'countryCode'},
    {
      '1': 'server_class',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ServerClass',
      '10': 'serverClass'
    },
    {'1': 'is_favorite', '3': 8, '4': 1, '5': 8, '10': 'isFavorite'},
    {'1': 'is_last_used', '3': 9, '4': 1, '5': 8, '10': 'isLastUsed'},
    {'1': 'latency_ms', '3': 10, '4': 1, '5': 5, '10': 'latencyMs'},
    {
      '1': 'ping_cached_at_unix',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'pingCachedAtUnix'
    },
    {'1': 'exit_ip', '3': 12, '4': 1, '5': 9, '10': 'exitIp'},
    {'1': 'geo_country_code', '3': 13, '4': 1, '5': 9, '10': 'geoCountryCode'},
    {
      '1': 'quarantine_until_unix',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'quarantineUntilUnix'
    },
    {'1': 'node_count', '3': 15, '4': 1, '5': 13, '10': 'nodeCount'},
    {
      '1': 'active_outbound_tag',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'activeOutboundTag'
    },
    {'1': 'is_manual', '3': 17, '4': 1, '5': 8, '10': 'isManual'},
  ],
  '9': [
    {'1': 7, '2': 8},
  ],
  '10': ['network_tags'],
};

/// Descriptor for `ServerSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List serverSummaryDescriptor = $convert.base64Decode(
    'Cg1TZXJ2ZXJTdW1tYXJ5EhkKCGVudHJ5X2lkGAEgASgJUgdlbnRyeUlkEicKD3N1YnNjcmlwdG'
    'lvbl9pZBgCIAEoCVIOc3Vic2NyaXB0aW9uSWQSGAoHcmVtYXJrcxgDIAEoCVIHcmVtYXJrcxIg'
    'CgtkZXNjcmlwdGlvbhgEIAEoCVILZGVzY3JpcHRpb24SIQoMY291bnRyeV9jb2RlGAUgASgJUg'
    'tjb3VudHJ5Q29kZRJBCgxzZXJ2ZXJfY2xhc3MYBiABKA4yHi5ndW5nbmlyLmVuZ2luZS52MS5T'
    'ZXJ2ZXJDbGFzc1ILc2VydmVyQ2xhc3MSHwoLaXNfZmF2b3JpdGUYCCABKAhSCmlzRmF2b3JpdG'
    'USIAoMaXNfbGFzdF91c2VkGAkgASgIUgppc0xhc3RVc2VkEh0KCmxhdGVuY3lfbXMYCiABKAVS'
    'CWxhdGVuY3lNcxItChNwaW5nX2NhY2hlZF9hdF91bml4GAsgASgDUhBwaW5nQ2FjaGVkQXRVbm'
    'l4EhcKB2V4aXRfaXAYDCABKAlSBmV4aXRJcBIoChBnZW9fY291bnRyeV9jb2RlGA0gASgJUg5n'
    'ZW9Db3VudHJ5Q29kZRIyChVxdWFyYW50aW5lX3VudGlsX3VuaXgYDiABKANSE3F1YXJhbnRpbm'
    'VVbnRpbFVuaXgSHQoKbm9kZV9jb3VudBgPIAEoDVIJbm9kZUNvdW50Ei4KE2FjdGl2ZV9vdXRi'
    'b3VuZF90YWcYECABKAlSEWFjdGl2ZU91dGJvdW5kVGFnEhsKCWlzX21hbnVhbBgRIAEoCFIIaX'
    'NNYW51YWxKBAgHEAhSDG5ldHdvcmtfdGFncw==');

@$core.Deprecated('Use domainRuleDescriptor instead')
const DomainRule$json = {
  '1': 'DomainRule',
  '2': [
    {'1': 'pattern', '3': 1, '4': 1, '5': 9, '10': 'pattern'},
    {
      '1': 'action',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.DomainRuleAction',
      '10': 'action'
    },
  ],
};

/// Descriptor for `DomainRule`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List domainRuleDescriptor = $convert.base64Decode(
    'CgpEb21haW5SdWxlEhgKB3BhdHRlcm4YASABKAlSB3BhdHRlcm4SOwoGYWN0aW9uGAIgASgOMi'
    'MuZ3VuZ25pci5lbmdpbmUudjEuRG9tYWluUnVsZUFjdGlvblIGYWN0aW9u');

@$core.Deprecated('Use rulesConfigDescriptor instead')
const RulesConfig$json = {
  '1': 'RulesConfig',
  '2': [
    {
      '1': 'mode',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.RulesMode',
      '10': 'mode'
    },
    {
      '1': 'app_policy',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.AppRoutingPolicy',
      '10': 'appPolicy'
    },
    {'1': 'app_rules', '3': 3, '4': 3, '5': 9, '10': 'appRules'},
    {
      '1': 'use_provider_app_preset',
      '3': 4,
      '4': 1,
      '5': 8,
      '10': 'useProviderAppPreset'
    },
    {
      '1': 'domain_rules',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.DomainRule',
      '10': 'domainRules'
    },
    {
      '1': 'direct_ru_preset_enabled',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'directRuPresetEnabled'
    },
    {
      '1': 'direct_antidpi_enabled',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'directAntidpiEnabled'
    },
  ],
};

/// Descriptor for `RulesConfig`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List rulesConfigDescriptor = $convert.base64Decode(
    'CgtSdWxlc0NvbmZpZxIwCgRtb2RlGAEgASgOMhwuZ3VuZ25pci5lbmdpbmUudjEuUnVsZXNNb2'
    'RlUgRtb2RlEkIKCmFwcF9wb2xpY3kYAiABKA4yIy5ndW5nbmlyLmVuZ2luZS52MS5BcHBSb3V0'
    'aW5nUG9saWN5UglhcHBQb2xpY3kSGwoJYXBwX3J1bGVzGAMgAygJUghhcHBSdWxlcxI1Chd1c2'
    'VfcHJvdmlkZXJfYXBwX3ByZXNldBgEIAEoCFIUdXNlUHJvdmlkZXJBcHBQcmVzZXQSQAoMZG9t'
    'YWluX3J1bGVzGAUgAygLMh0uZ3VuZ25pci5lbmdpbmUudjEuRG9tYWluUnVsZVILZG9tYWluUn'
    'VsZXMSNwoYZGlyZWN0X3J1X3ByZXNldF9lbmFibGVkGAYgASgIUhVkaXJlY3RSdVByZXNldEVu'
    'YWJsZWQSNAoWZGlyZWN0X2FudGlkcGlfZW5hYmxlZBgHIAEoCFIUZGlyZWN0QW50aWRwaUVuYW'
    'JsZWQ=');

@$core.Deprecated('Use settingsDescriptor instead')
const Settings$json = {
  '1': 'Settings',
  '2': [
    {
      '1': 'default_mode',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionMode',
      '10': 'defaultMode'
    },
    {
      '1': 'autoconnect_on_os_boot',
      '3': 2,
      '4': 1,
      '5': 8,
      '10': 'autoconnectOnOsBoot'
    },
    {
      '1': 'autoconnect_on_app_launch',
      '3': 3,
      '4': 1,
      '5': 8,
      '10': 'autoconnectOnAppLaunch'
    },
    {'1': 'minimize_to_tray', '3': 4, '4': 1, '5': 8, '10': 'minimizeToTray'},
    {'1': 'global_hotkey', '3': 5, '4': 1, '5': 9, '10': 'globalHotkey'},
    {
      '1': 'watchdog_profile',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.WatchdogPowerProfile',
      '10': 'watchdogProfile'
    },
    {
      '1': 'ipv6_policy',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.Ipv6Policy',
      '10': 'ipv6Policy'
    },
    {'1': 'allow_lan_access', '3': 8, '4': 1, '5': 8, '10': 'allowLanAccess'},
    {
      '1': 'auto_update_interval_hours',
      '3': 9,
      '4': 1,
      '5': 13,
      '10': 'autoUpdateIntervalHours'
    },
    {'1': 'streamer_mode', '3': 10, '4': 1, '5': 8, '10': 'streamerMode'},
    {
      '1': 'crash_reports_enabled',
      '3': 11,
      '4': 1,
      '5': 8,
      '10': 'crashReportsEnabled'
    },
    {'1': 'mtu', '3': 12, '4': 1, '5': 13, '10': 'mtu'},
    {'1': 'bootstrap_dns', '3': 13, '4': 1, '5': 9, '10': 'bootstrapDns'},
    {
      '1': 'pin_last_working_ip',
      '3': 14,
      '4': 1,
      '5': 8,
      '10': 'pinLastWorkingIp'
    },
    {
      '1': 'rules',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.RulesConfig',
      '10': 'rules'
    },
    {
      '1': 'transport_mode',
      '3': 16,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.TransportMode',
      '10': 'transportMode'
    },
  ],
};

/// Descriptor for `Settings`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List settingsDescriptor = $convert.base64Decode(
    'CghTZXR0aW5ncxJECgxkZWZhdWx0X21vZGUYASABKA4yIS5ndW5nbmlyLmVuZ2luZS52MS5Db2'
    '5uZWN0aW9uTW9kZVILZGVmYXVsdE1vZGUSMwoWYXV0b2Nvbm5lY3Rfb25fb3NfYm9vdBgCIAEo'
    'CFITYXV0b2Nvbm5lY3RPbk9zQm9vdBI5ChlhdXRvY29ubmVjdF9vbl9hcHBfbGF1bmNoGAMgAS'
    'gIUhZhdXRvY29ubmVjdE9uQXBwTGF1bmNoEigKEG1pbmltaXplX3RvX3RyYXkYBCABKAhSDm1p'
    'bmltaXplVG9UcmF5EiMKDWdsb2JhbF9ob3RrZXkYBSABKAlSDGdsb2JhbEhvdGtleRJSChB3YX'
    'RjaGRvZ19wcm9maWxlGAYgASgOMicuZ3VuZ25pci5lbmdpbmUudjEuV2F0Y2hkb2dQb3dlclBy'
    'b2ZpbGVSD3dhdGNoZG9nUHJvZmlsZRI+CgtpcHY2X3BvbGljeRgHIAEoDjIdLmd1bmduaXIuZW'
    '5naW5lLnYxLklwdjZQb2xpY3lSCmlwdjZQb2xpY3kSKAoQYWxsb3dfbGFuX2FjY2VzcxgIIAEo'
    'CFIOYWxsb3dMYW5BY2Nlc3MSOwoaYXV0b191cGRhdGVfaW50ZXJ2YWxfaG91cnMYCSABKA1SF2'
    'F1dG9VcGRhdGVJbnRlcnZhbEhvdXJzEiMKDXN0cmVhbWVyX21vZGUYCiABKAhSDHN0cmVhbWVy'
    'TW9kZRIyChVjcmFzaF9yZXBvcnRzX2VuYWJsZWQYCyABKAhSE2NyYXNoUmVwb3J0c0VuYWJsZW'
    'QSEAoDbXR1GAwgASgNUgNtdHUSIwoNYm9vdHN0cmFwX2RucxgNIAEoCVIMYm9vdHN0cmFwRG5z'
    'Ei0KE3Bpbl9sYXN0X3dvcmtpbmdfaXAYDiABKAhSEHBpbkxhc3RXb3JraW5nSXASNAoFcnVsZX'
    'MYDyABKAsyHi5ndW5nbmlyLmVuZ2luZS52MS5SdWxlc0NvbmZpZ1IFcnVsZXMSRwoOdHJhbnNw'
    'b3J0X21vZGUYECABKA4yIC5ndW5nbmlyLmVuZ2luZS52MS5UcmFuc3BvcnRNb2RlUg10cmFuc3'
    'BvcnRNb2Rl');

@$core.Deprecated('Use zapretStrategyDescriptor instead')
const ZapretStrategy$json = {
  '1': 'ZapretStrategy',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'display_name', '3': 2, '4': 1, '5': 9, '10': 'displayName'},
    {'1': 'description', '3': 3, '4': 1, '5': 9, '10': 'description'},
    {'1': 'recommended', '3': 4, '4': 1, '5': 8, '10': 'recommended'},
  ],
};

/// Descriptor for `ZapretStrategy`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretStrategyDescriptor = $convert.base64Decode(
    'Cg5aYXByZXRTdHJhdGVneRIOCgJpZBgBIAEoCVICaWQSIQoMZGlzcGxheV9uYW1lGAIgASgJUg'
    'tkaXNwbGF5TmFtZRIgCgtkZXNjcmlwdGlvbhgDIAEoCVILZGVzY3JpcHRpb24SIAoLcmVjb21t'
    'ZW5kZWQYBCABKAhSC3JlY29tbWVuZGVk');

@$core.Deprecated('Use zapretStatusDescriptor instead')
const ZapretStatus$json = {
  '1': 'ZapretStatus',
  '2': [
    {'1': 'installed', '3': 1, '4': 1, '5': 8, '10': 'installed'},
    {'1': 'version', '3': 2, '4': 1, '5': 9, '10': 'version'},
    {'1': 'previous_version', '3': 3, '4': 1, '5': 9, '10': 'previousVersion'},
    {
      '1': 'rollback_available',
      '3': 4,
      '4': 1,
      '5': 8,
      '10': 'rollbackAvailable'
    },
    {'1': 'running', '3': 5, '4': 1, '5': 8, '10': 'running'},
    {
      '1': 'active_strategy_id',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'activeStrategyId'
    },
    {
      '1': 'strategies',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStrategy',
      '10': 'strategies'
    },
    {
      '1': 'game_filter_mode',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretGameFilterMode',
      '10': 'gameFilterMode'
    },
    {
      '1': 'ipset_mode',
      '3': 9,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretIpsetMode',
      '10': 'ipsetMode'
    },
    {'1': 'last_error', '3': 10, '4': 1, '5': 9, '10': 'lastError'},
  ],
};

/// Descriptor for `ZapretStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List zapretStatusDescriptor = $convert.base64Decode(
    'CgxaYXByZXRTdGF0dXMSHAoJaW5zdGFsbGVkGAEgASgIUglpbnN0YWxsZWQSGAoHdmVyc2lvbh'
    'gCIAEoCVIHdmVyc2lvbhIpChBwcmV2aW91c192ZXJzaW9uGAMgASgJUg9wcmV2aW91c1ZlcnNp'
    'b24SLQoScm9sbGJhY2tfYXZhaWxhYmxlGAQgASgIUhFyb2xsYmFja0F2YWlsYWJsZRIYCgdydW'
    '5uaW5nGAUgASgIUgdydW5uaW5nEiwKEmFjdGl2ZV9zdHJhdGVneV9pZBgGIAEoCVIQYWN0aXZl'
    'U3RyYXRlZ3lJZBJBCgpzdHJhdGVnaWVzGAcgAygLMiEuZ3VuZ25pci5lbmdpbmUudjEuWmFwcm'
    'V0U3RyYXRlZ3lSCnN0cmF0ZWdpZXMSUQoQZ2FtZV9maWx0ZXJfbW9kZRgIIAEoDjInLmd1bmdu'
    'aXIuZW5naW5lLnYxLlphcHJldEdhbWVGaWx0ZXJNb2RlUg5nYW1lRmlsdGVyTW9kZRJBCgppcH'
    'NldF9tb2RlGAkgASgOMiIuZ3VuZ25pci5lbmdpbmUudjEuWmFwcmV0SXBzZXRNb2RlUglpcHNl'
    'dE1vZGUSHQoKbGFzdF9lcnJvchgKIAEoCVIJbGFzdEVycm9y');

@$core.Deprecated('Use timelineEntryDescriptor instead')
const TimelineEntry$json = {
  '1': 'TimelineEntry',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 4, '10': 'id'},
    {'1': 'timestamp_unix_ms', '3': 2, '4': 1, '5': 3, '10': 'timestampUnixMs'},
    {
      '1': 'from_state',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionState',
      '10': 'fromState'
    },
    {
      '1': 'to_state',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionState',
      '10': 'toState'
    },
    {
      '1': 'reason_code',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
    {'1': 'transition_id', '3': 6, '4': 1, '5': 9, '10': 'transitionId'},
    {'1': 'summary', '3': 7, '4': 1, '5': 9, '10': 'summary'},
  ],
};

/// Descriptor for `TimelineEntry`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List timelineEntryDescriptor = $convert.base64Decode(
    'Cg1UaW1lbGluZUVudHJ5Eg4KAmlkGAEgASgEUgJpZBIqChF0aW1lc3RhbXBfdW5peF9tcxgCIA'
    'EoA1IPdGltZXN0YW1wVW5peE1zEkEKCmZyb21fc3RhdGUYAyABKA4yIi5ndW5nbmlyLmVuZ2lu'
    'ZS52MS5Db25uZWN0aW9uU3RhdGVSCWZyb21TdGF0ZRI9Cgh0b19zdGF0ZRgEIAEoDjIiLmd1bm'
    'duaXIuZW5naW5lLnYxLkNvbm5lY3Rpb25TdGF0ZVIHdG9TdGF0ZRI+CgtyZWFzb25fY29kZRgF'
    'IAEoDjIdLmd1bmduaXIuZW5naW5lLnYxLlJlYXNvbkNvZGVSCnJlYXNvbkNvZGUSIwoNdHJhbn'
    'NpdGlvbl9pZBgGIAEoCVIMdHJhbnNpdGlvbklkEhgKB3N1bW1hcnkYByABKAlSB3N1bW1hcnk=');

@$core.Deprecated('Use helloRequestDescriptor instead')
const HelloRequest$json = {
  '1': 'HelloRequest',
  '2': [
    {'1': 'protocol_version', '3': 1, '4': 1, '5': 13, '10': 'protocolVersion'},
    {'1': 'client_name', '3': 2, '4': 1, '5': 9, '10': 'clientName'},
    {'1': 'client_version', '3': 3, '4': 1, '5': 9, '10': 'clientVersion'},
  ],
};

/// Descriptor for `HelloRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List helloRequestDescriptor = $convert.base64Decode(
    'CgxIZWxsb1JlcXVlc3QSKQoQcHJvdG9jb2xfdmVyc2lvbhgBIAEoDVIPcHJvdG9jb2xWZXJzaW'
    '9uEh8KC2NsaWVudF9uYW1lGAIgASgJUgpjbGllbnROYW1lEiUKDmNsaWVudF92ZXJzaW9uGAMg'
    'ASgJUg1jbGllbnRWZXJzaW9u');

@$core.Deprecated('Use helloResponseDescriptor instead')
const HelloResponse$json = {
  '1': 'HelloResponse',
  '2': [
    {'1': 'protocol_version', '3': 1, '4': 1, '5': 13, '10': 'protocolVersion'},
    {'1': 'compatible', '3': 2, '4': 1, '5': 8, '10': 'compatible'},
    {'1': 'engine_version', '3': 3, '4': 1, '5': 9, '10': 'engineVersion'},
    {'1': 'xray_version', '3': 4, '4': 1, '5': 9, '10': 'xrayVersion'},
    {'1': 'libxray_version', '3': 5, '4': 1, '5': 9, '10': 'libxrayVersion'},
    {'1': 'features', '3': 6, '4': 3, '5': 9, '10': 'features'},
  ],
};

/// Descriptor for `HelloResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List helloResponseDescriptor = $convert.base64Decode(
    'Cg1IZWxsb1Jlc3BvbnNlEikKEHByb3RvY29sX3ZlcnNpb24YASABKA1SD3Byb3RvY29sVmVyc2'
    'lvbhIeCgpjb21wYXRpYmxlGAIgASgIUgpjb21wYXRpYmxlEiUKDmVuZ2luZV92ZXJzaW9uGAMg'
    'ASgJUg1lbmdpbmVWZXJzaW9uEiEKDHhyYXlfdmVyc2lvbhgEIAEoCVILeHJheVZlcnNpb24SJw'
    'oPbGlieHJheV92ZXJzaW9uGAUgASgJUg5saWJ4cmF5VmVyc2lvbhIaCghmZWF0dXJlcxgGIAMo'
    'CVIIZmVhdHVyZXM=');

@$core.Deprecated('Use getSnapshotRequestDescriptor instead')
const GetSnapshotRequest$json = {
  '1': 'GetSnapshotRequest',
  '2': [
    {'1': 'include_servers', '3': 1, '4': 1, '5': 8, '10': 'includeServers'},
    {'1': 'include_timeline', '3': 2, '4': 1, '5': 8, '10': 'includeTimeline'},
  ],
};

/// Descriptor for `GetSnapshotRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getSnapshotRequestDescriptor = $convert.base64Decode(
    'ChJHZXRTbmFwc2hvdFJlcXVlc3QSJwoPaW5jbHVkZV9zZXJ2ZXJzGAEgASgIUg5pbmNsdWRlU2'
    'VydmVycxIpChBpbmNsdWRlX3RpbWVsaW5lGAIgASgIUg9pbmNsdWRlVGltZWxpbmU=');

@$core.Deprecated('Use getSnapshotResponseDescriptor instead')
const GetSnapshotResponse$json = {
  '1': 'GetSnapshotResponse',
  '2': [
    {'1': 'current_seq', '3': 1, '4': 1, '5': 4, '10': 'currentSeq'},
    {
      '1': 'status',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
    {
      '1': 'subscription',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscriptionInfo',
      '10': 'subscription'
    },
    {
      '1': 'servers',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ServerSummary',
      '10': 'servers'
    },
    {
      '1': 'settings',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.Settings',
      '10': 'settings'
    },
    {
      '1': 'zapret',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStatus',
      '10': 'zapret'
    },
    {
      '1': 'recent_timeline',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.TimelineEntry',
      '10': 'recentTimeline'
    },
    {
      '1': 'subscriptions',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscriptionInfo',
      '10': 'subscriptions'
    },
    {
      '1': 'active_subscription_id',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'activeSubscriptionId'
    },
  ],
};

/// Descriptor for `GetSnapshotResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getSnapshotResponseDescriptor = $convert.base64Decode(
    'ChNHZXRTbmFwc2hvdFJlc3BvbnNlEh8KC2N1cnJlbnRfc2VxGAEgASgEUgpjdXJyZW50U2VxEj'
    'cKBnN0YXR1cxgCIAEoCzIfLmd1bmduaXIuZW5naW5lLnYxLkVuZ2luZVN0YXR1c1IGc3RhdHVz'
    'EkcKDHN1YnNjcmlwdGlvbhgDIAEoCzIjLmd1bmduaXIuZW5naW5lLnYxLlN1YnNjcmlwdGlvbk'
    'luZm9SDHN1YnNjcmlwdGlvbhI6CgdzZXJ2ZXJzGAQgAygLMiAuZ3VuZ25pci5lbmdpbmUudjEu'
    'U2VydmVyU3VtbWFyeVIHc2VydmVycxI3CghzZXR0aW5ncxgFIAEoCzIbLmd1bmduaXIuZW5naW'
    '5lLnYxLlNldHRpbmdzUghzZXR0aW5ncxI3CgZ6YXByZXQYBiABKAsyHy5ndW5nbmlyLmVuZ2lu'
    'ZS52MS5aYXByZXRTdGF0dXNSBnphcHJldBJJCg9yZWNlbnRfdGltZWxpbmUYByADKAsyIC5ndW'
    '5nbmlyLmVuZ2luZS52MS5UaW1lbGluZUVudHJ5Ug5yZWNlbnRUaW1lbGluZRJJCg1zdWJzY3Jp'
    'cHRpb25zGAggAygLMiMuZ3VuZ25pci5lbmdpbmUudjEuU3Vic2NyaXB0aW9uSW5mb1INc3Vic2'
    'NyaXB0aW9ucxI0ChZhY3RpdmVfc3Vic2NyaXB0aW9uX2lkGAkgASgJUhRhY3RpdmVTdWJzY3Jp'
    'cHRpb25JZA==');

@$core.Deprecated('Use connectRequestDescriptor instead')
const ConnectRequest$json = {
  '1': 'ConnectRequest',
  '2': [
    {
      '1': 'mode',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionMode',
      '10': 'mode'
    },
    {'1': 'entry_id', '3': 2, '4': 1, '5': 9, '10': 'entryId'},
    {'1': 'target_tag', '3': 3, '4': 1, '5': 9, '10': 'targetTag'},
  ],
};

/// Descriptor for `ConnectRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List connectRequestDescriptor = $convert.base64Decode(
    'Cg5Db25uZWN0UmVxdWVzdBI1CgRtb2RlGAEgASgOMiEuZ3VuZ25pci5lbmdpbmUudjEuQ29ubm'
    'VjdGlvbk1vZGVSBG1vZGUSGQoIZW50cnlfaWQYAiABKAlSB2VudHJ5SWQSHQoKdGFyZ2V0X3Rh'
    'ZxgDIAEoCVIJdGFyZ2V0VGFn');

@$core.Deprecated('Use connectResponseDescriptor instead')
const ConnectResponse$json = {
  '1': 'ConnectResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `ConnectResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List connectResponseDescriptor = $convert.base64Decode(
    'Cg9Db25uZWN0UmVzcG9uc2USNwoGc3RhdHVzGAEgASgLMh8uZ3VuZ25pci5lbmdpbmUudjEuRW'
    '5naW5lU3RhdHVzUgZzdGF0dXM=');

@$core.Deprecated('Use disconnectRequestDescriptor instead')
const DisconnectRequest$json = {
  '1': 'DisconnectRequest',
};

/// Descriptor for `DisconnectRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List disconnectRequestDescriptor =
    $convert.base64Decode('ChFEaXNjb25uZWN0UmVxdWVzdA==');

@$core.Deprecated('Use disconnectResponseDescriptor instead')
const DisconnectResponse$json = {
  '1': 'DisconnectResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `DisconnectResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List disconnectResponseDescriptor = $convert.base64Decode(
    'ChJEaXNjb25uZWN0UmVzcG9uc2USNwoGc3RhdHVzGAEgASgLMh8uZ3VuZ25pci5lbmdpbmUudj'
    'EuRW5naW5lU3RhdHVzUgZzdGF0dXM=');

@$core.Deprecated('Use resetErrorRequestDescriptor instead')
const ResetErrorRequest$json = {
  '1': 'ResetErrorRequest',
};

/// Descriptor for `ResetErrorRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetErrorRequestDescriptor =
    $convert.base64Decode('ChFSZXNldEVycm9yUmVxdWVzdA==');

@$core.Deprecated('Use resetErrorResponseDescriptor instead')
const ResetErrorResponse$json = {
  '1': 'ResetErrorResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `ResetErrorResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetErrorResponseDescriptor = $convert.base64Decode(
    'ChJSZXNldEVycm9yUmVzcG9uc2USNwoGc3RhdHVzGAEgASgLMh8uZ3VuZ25pci5lbmdpbmUudj'
    'EuRW5naW5lU3RhdHVzUgZzdGF0dXM=');

@$core.Deprecated('Use subscribeEventsRequestDescriptor instead')
const SubscribeEventsRequest$json = {
  '1': 'SubscribeEventsRequest',
  '2': [
    {'1': 'last_seen_seq', '3': 1, '4': 1, '5': 4, '10': 'lastSeenSeq'},
  ],
};

/// Descriptor for `SubscribeEventsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List subscribeEventsRequestDescriptor =
    $convert.base64Decode(
        'ChZTdWJzY3JpYmVFdmVudHNSZXF1ZXN0EiIKDWxhc3Rfc2Vlbl9zZXEYASABKARSC2xhc3RTZW'
        'VuU2Vx');

@$core.Deprecated('Use subscribeEventsResponseDescriptor instead')
const SubscribeEventsResponse$json = {
  '1': 'SubscribeEventsResponse',
  '2': [
    {'1': 'current_seq', '3': 1, '4': 1, '5': 4, '10': 'currentSeq'},
    {
      '1': 'snapshot_required',
      '3': 2,
      '4': 1,
      '5': 8,
      '10': 'snapshotRequired'
    },
  ],
};

/// Descriptor for `SubscribeEventsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List subscribeEventsResponseDescriptor =
    $convert.base64Decode(
        'ChdTdWJzY3JpYmVFdmVudHNSZXNwb25zZRIfCgtjdXJyZW50X3NlcRgBIAEoBFIKY3VycmVudF'
        'NlcRIrChFzbmFwc2hvdF9yZXF1aXJlZBgCIAEoCFIQc25hcHNob3RSZXF1aXJlZA==');

@$core.Deprecated('Use engineEventDescriptor instead')
const EngineEvent$json = {
  '1': 'EngineEvent',
  '2': [
    {'1': 'seq', '3': 1, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'timestamp_unix_ms', '3': 2, '4': 1, '5': 3, '10': 'timestampUnixMs'},
    {
      '1': 'gap',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EventGap',
      '9': 0,
      '10': 'gap'
    },
    {
      '1': 'state_changed',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StateChangedEvent',
      '9': 0,
      '10': 'stateChanged'
    },
    {
      '1': 'speed',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SpeedEvent',
      '9': 0,
      '10': 'speed'
    },
    {
      '1': 'announce',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.AnnounceEvent',
      '9': 0,
      '10': 'announce'
    },
    {
      '1': 'user_info',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.UserInfoEvent',
      '9': 0,
      '10': 'userInfo'
    },
    {
      '1': 'net_changed',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.NetChangedEvent',
      '9': 0,
      '10': 'netChanged'
    },
    {
      '1': 'timeline_event',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.TimelineEvent',
      '9': 0,
      '10': 'timelineEvent'
    },
    {
      '1': 'step_progress',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.StepProgressEvent',
      '9': 0,
      '10': 'stepProgress'
    },
    {
      '1': 'ping_progress',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.PingProgressEvent',
      '9': 0,
      '10': 'pingProgress'
    },
  ],
  '8': [
    {'1': 'payload'},
  ],
};

/// Descriptor for `EngineEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List engineEventDescriptor = $convert.base64Decode(
    'CgtFbmdpbmVFdmVudBIQCgNzZXEYASABKARSA3NlcRIqChF0aW1lc3RhbXBfdW5peF9tcxgCIA'
    'EoA1IPdGltZXN0YW1wVW5peE1zEi8KA2dhcBgDIAEoCzIbLmd1bmduaXIuZW5naW5lLnYxLkV2'
    'ZW50R2FwSABSA2dhcBJLCg1zdGF0ZV9jaGFuZ2VkGAQgASgLMiQuZ3VuZ25pci5lbmdpbmUudj'
    'EuU3RhdGVDaGFuZ2VkRXZlbnRIAFIMc3RhdGVDaGFuZ2VkEjUKBXNwZWVkGAUgASgLMh0uZ3Vu'
    'Z25pci5lbmdpbmUudjEuU3BlZWRFdmVudEgAUgVzcGVlZBI+Cghhbm5vdW5jZRgGIAEoCzIgLm'
    'd1bmduaXIuZW5naW5lLnYxLkFubm91bmNlRXZlbnRIAFIIYW5ub3VuY2USPwoJdXNlcl9pbmZv'
    'GAcgASgLMiAuZ3VuZ25pci5lbmdpbmUudjEuVXNlckluZm9FdmVudEgAUgh1c2VySW5mbxJFCg'
    'tuZXRfY2hhbmdlZBgIIAEoCzIiLmd1bmduaXIuZW5naW5lLnYxLk5ldENoYW5nZWRFdmVudEgA'
    'UgpuZXRDaGFuZ2VkEkkKDnRpbWVsaW5lX2V2ZW50GAkgASgLMiAuZ3VuZ25pci5lbmdpbmUudj'
    'EuVGltZWxpbmVFdmVudEgAUg10aW1lbGluZUV2ZW50EksKDXN0ZXBfcHJvZ3Jlc3MYCiABKAsy'
    'JC5ndW5nbmlyLmVuZ2luZS52MS5TdGVwUHJvZ3Jlc3NFdmVudEgAUgxzdGVwUHJvZ3Jlc3MSSw'
    'oNcGluZ19wcm9ncmVzcxgLIAEoCzIkLmd1bmduaXIuZW5naW5lLnYxLlBpbmdQcm9ncmVzc0V2'
    'ZW50SABSDHBpbmdQcm9ncmVzc0IJCgdwYXlsb2Fk');

@$core.Deprecated('Use eventGapDescriptor instead')
const EventGap$json = {
  '1': 'EventGap',
  '2': [
    {'1': 'expected_seq', '3': 1, '4': 1, '5': 4, '10': 'expectedSeq'},
    {'1': 'actual_seq', '3': 2, '4': 1, '5': 4, '10': 'actualSeq'},
    {'1': 'dropped_count', '3': 3, '4': 1, '5': 4, '10': 'droppedCount'},
  ],
};

/// Descriptor for `EventGap`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List eventGapDescriptor = $convert.base64Decode(
    'CghFdmVudEdhcBIhCgxleHBlY3RlZF9zZXEYASABKARSC2V4cGVjdGVkU2VxEh0KCmFjdHVhbF'
    '9zZXEYAiABKARSCWFjdHVhbFNlcRIjCg1kcm9wcGVkX2NvdW50GAMgASgEUgxkcm9wcGVkQ291'
    'bnQ=');

@$core.Deprecated('Use stateChangedEventDescriptor instead')
const StateChangedEvent$json = {
  '1': 'StateChangedEvent',
  '2': [
    {
      '1': 'previous_state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionState',
      '10': 'previousState'
    },
    {
      '1': 'current_state',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ConnectionState',
      '10': 'currentState'
    },
    {
      '1': 'reason_code',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
    {'1': 'transition_id', '3': 4, '4': 1, '5': 9, '10': 'transitionId'},
    {
      '1': 'status',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `StateChangedEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stateChangedEventDescriptor = $convert.base64Decode(
    'ChFTdGF0ZUNoYW5nZWRFdmVudBJJCg5wcmV2aW91c19zdGF0ZRgBIAEoDjIiLmd1bmduaXIuZW'
    '5naW5lLnYxLkNvbm5lY3Rpb25TdGF0ZVINcHJldmlvdXNTdGF0ZRJHCg1jdXJyZW50X3N0YXRl'
    'GAIgASgOMiIuZ3VuZ25pci5lbmdpbmUudjEuQ29ubmVjdGlvblN0YXRlUgxjdXJyZW50U3RhdG'
    'USPgoLcmVhc29uX2NvZGUYAyABKA4yHS5ndW5nbmlyLmVuZ2luZS52MS5SZWFzb25Db2RlUgpy'
    'ZWFzb25Db2RlEiMKDXRyYW5zaXRpb25faWQYBCABKAlSDHRyYW5zaXRpb25JZBI3CgZzdGF0dX'
    'MYBSABKAsyHy5ndW5nbmlyLmVuZ2luZS52MS5FbmdpbmVTdGF0dXNSBnN0YXR1cw==');

@$core.Deprecated('Use speedEventDescriptor instead')
const SpeedEvent$json = {
  '1': 'SpeedEvent',
  '2': [
    {'1': 'vpn_down_bps', '3': 1, '4': 1, '5': 4, '10': 'vpnDownBps'},
    {'1': 'vpn_up_bps', '3': 2, '4': 1, '5': 4, '10': 'vpnUpBps'},
    {'1': 'direct_down_bps', '3': 3, '4': 1, '5': 4, '10': 'directDownBps'},
    {'1': 'direct_up_bps', '3': 4, '4': 1, '5': 4, '10': 'directUpBps'},
    {
      '1': 'vpn_total_rx_bytes',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'vpnTotalRxBytes'
    },
    {
      '1': 'vpn_total_tx_bytes',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'vpnTotalTxBytes'
    },
  ],
};

/// Descriptor for `SpeedEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List speedEventDescriptor = $convert.base64Decode(
    'CgpTcGVlZEV2ZW50EiAKDHZwbl9kb3duX2JwcxgBIAEoBFIKdnBuRG93bkJwcxIcCgp2cG5fdX'
    'BfYnBzGAIgASgEUgh2cG5VcEJwcxImCg9kaXJlY3RfZG93bl9icHMYAyABKARSDWRpcmVjdERv'
    'd25CcHMSIgoNZGlyZWN0X3VwX2JwcxgEIAEoBFILZGlyZWN0VXBCcHMSKwoSdnBuX3RvdGFsX3'
    'J4X2J5dGVzGAUgASgEUg92cG5Ub3RhbFJ4Qnl0ZXMSKwoSdnBuX3RvdGFsX3R4X2J5dGVzGAYg'
    'ASgEUg92cG5Ub3RhbFR4Qnl0ZXM=');

@$core.Deprecated('Use announceEventDescriptor instead')
const AnnounceEvent$json = {
  '1': 'AnnounceEvent',
  '2': [
    {'1': 'text', '3': 1, '4': 1, '5': 9, '10': 'text'},
    {'1': 'sha256_hash', '3': 2, '4': 1, '5': 9, '10': 'sha256Hash'},
    {'1': 'url', '3': 3, '4': 1, '5': 9, '10': 'url'},
  ],
};

/// Descriptor for `AnnounceEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List announceEventDescriptor = $convert.base64Decode(
    'Cg1Bbm5vdW5jZUV2ZW50EhIKBHRleHQYASABKAlSBHRleHQSHwoLc2hhMjU2X2hhc2gYAiABKA'
    'lSCnNoYTI1Nkhhc2gSEAoDdXJsGAMgASgJUgN1cmw=');

@$core.Deprecated('Use userInfoEventDescriptor instead')
const UserInfoEvent$json = {
  '1': 'UserInfoEvent',
  '2': [
    {
      '1': 'subscription',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscriptionInfo',
      '10': 'subscription'
    },
  ],
};

/// Descriptor for `UserInfoEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List userInfoEventDescriptor = $convert.base64Decode(
    'Cg1Vc2VySW5mb0V2ZW50EkcKDHN1YnNjcmlwdGlvbhgBIAEoCzIjLmd1bmduaXIuZW5naW5lLn'
    'YxLlN1YnNjcmlwdGlvbkluZm9SDHN1YnNjcmlwdGlvbg==');

@$core.Deprecated('Use netChangedEventDescriptor instead')
const NetChangedEvent$json = {
  '1': 'NetChangedEvent',
  '2': [
    {
      '1': 'network',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.NetworkFingerprint',
      '10': 'network'
    },
  ],
};

/// Descriptor for `NetChangedEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List netChangedEventDescriptor = $convert.base64Decode(
    'Cg9OZXRDaGFuZ2VkRXZlbnQSPwoHbmV0d29yaxgBIAEoCzIlLmd1bmduaXIuZW5naW5lLnYxLk'
    '5ldHdvcmtGaW5nZXJwcmludFIHbmV0d29yaw==');

@$core.Deprecated('Use timelineEventDescriptor instead')
const TimelineEvent$json = {
  '1': 'TimelineEvent',
  '2': [
    {
      '1': 'entry',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.TimelineEntry',
      '10': 'entry'
    },
  ],
};

/// Descriptor for `TimelineEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List timelineEventDescriptor = $convert.base64Decode(
    'Cg1UaW1lbGluZUV2ZW50EjYKBWVudHJ5GAEgASgLMiAuZ3VuZ25pci5lbmdpbmUudjEuVGltZW'
    'xpbmVFbnRyeVIFZW50cnk=');

@$core.Deprecated('Use stepProgressEventDescriptor instead')
const StepProgressEvent$json = {
  '1': 'StepProgressEvent',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {
      '1': 'task_kind',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.StepTaskKind',
      '10': 'taskKind'
    },
    {'1': 'step_index', '3': 3, '4': 1, '5': 13, '10': 'stepIndex'},
    {'1': 'total_steps', '3': 4, '4': 1, '5': 13, '10': 'totalSteps'},
    {'1': 'step_id', '3': 5, '4': 1, '5': 9, '10': 'stepId'},
    {'1': 'title', '3': 6, '4': 1, '5': 9, '10': 'title'},
    {
      '1': 'status',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.StepStatus',
      '10': 'status'
    },
    {'1': 'detail', '3': 8, '4': 1, '5': 9, '10': 'detail'},
    {'1': 'elapsed_ms', '3': 9, '4': 1, '5': 3, '10': 'elapsedMs'},
    {'1': 'finished', '3': 10, '4': 1, '5': 8, '10': 'finished'},
    {'1': 'cancelled', '3': 11, '4': 1, '5': 8, '10': 'cancelled'},
    {
      '1': 'reason_code',
      '3': 12,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
  ],
};

/// Descriptor for `StepProgressEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stepProgressEventDescriptor = $convert.base64Decode(
    'ChFTdGVwUHJvZ3Jlc3NFdmVudBIhCgxvcGVyYXRpb25faWQYASABKAlSC29wZXJhdGlvbklkEj'
    'wKCXRhc2tfa2luZBgCIAEoDjIfLmd1bmduaXIuZW5naW5lLnYxLlN0ZXBUYXNrS2luZFIIdGFz'
    'a0tpbmQSHQoKc3RlcF9pbmRleBgDIAEoDVIJc3RlcEluZGV4Eh8KC3RvdGFsX3N0ZXBzGAQgAS'
    'gNUgp0b3RhbFN0ZXBzEhcKB3N0ZXBfaWQYBSABKAlSBnN0ZXBJZBIUCgV0aXRsZRgGIAEoCVIF'
    'dGl0bGUSNQoGc3RhdHVzGAcgASgOMh0uZ3VuZ25pci5lbmdpbmUudjEuU3RlcFN0YXR1c1IGc3'
    'RhdHVzEhYKBmRldGFpbBgIIAEoCVIGZGV0YWlsEh0KCmVsYXBzZWRfbXMYCSABKANSCWVsYXBz'
    'ZWRNcxIaCghmaW5pc2hlZBgKIAEoCFIIZmluaXNoZWQSHAoJY2FuY2VsbGVkGAsgASgIUgljYW'
    '5jZWxsZWQSPgoLcmVhc29uX2NvZGUYDCABKA4yHS5ndW5nbmlyLmVuZ2luZS52MS5SZWFzb25D'
    'b2RlUgpyZWFzb25Db2Rl');

@$core.Deprecated('Use pingProgressEventDescriptor instead')
const PingProgressEvent$json = {
  '1': 'PingProgressEvent',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {'1': 'entry_id', '3': 2, '4': 1, '5': 9, '10': 'entryId'},
    {'1': 'latency_ms', '3': 3, '4': 1, '5': 5, '10': 'latencyMs'},
    {'1': 'success', '3': 4, '4': 1, '5': 8, '10': 'success'},
    {'1': 'completed', '3': 5, '4': 1, '5': 13, '10': 'completed'},
    {'1': 'total', '3': 6, '4': 1, '5': 13, '10': 'total'},
    {'1': 'finished', '3': 7, '4': 1, '5': 8, '10': 'finished'},
    {'1': 'cancelled', '3': 8, '4': 1, '5': 8, '10': 'cancelled'},
  ],
};

/// Descriptor for `PingProgressEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pingProgressEventDescriptor = $convert.base64Decode(
    'ChFQaW5nUHJvZ3Jlc3NFdmVudBIhCgxvcGVyYXRpb25faWQYASABKAlSC29wZXJhdGlvbklkEh'
    'kKCGVudHJ5X2lkGAIgASgJUgdlbnRyeUlkEh0KCmxhdGVuY3lfbXMYAyABKAVSCWxhdGVuY3lN'
    'cxIYCgdzdWNjZXNzGAQgASgIUgdzdWNjZXNzEhwKCWNvbXBsZXRlZBgFIAEoDVIJY29tcGxldG'
    'VkEhQKBXRvdGFsGAYgASgNUgV0b3RhbBIaCghmaW5pc2hlZBgHIAEoCFIIZmluaXNoZWQSHAoJ'
    'Y2FuY2VsbGVkGAggASgIUgljYW5jZWxsZWQ=');

@$core.Deprecated('Use addSubscriptionRequestDescriptor instead')
const AddSubscriptionRequest$json = {
  '1': 'AddSubscriptionRequest',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'title_override', '3': 2, '4': 1, '5': 9, '10': 'titleOverride'},
  ],
};

/// Descriptor for `AddSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'ChZBZGRTdWJzY3JpcHRpb25SZXF1ZXN0EhAKA3VybBgBIAEoCVIDdXJsEiUKDnRpdGxlX292ZX'
        'JyaWRlGAIgASgJUg10aXRsZU92ZXJyaWRl');

@$core.Deprecated('Use addSubscriptionResponseDescriptor instead')
const AddSubscriptionResponse$json = {
  '1': 'AddSubscriptionResponse',
  '2': [
    {
      '1': 'subscription',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscriptionInfo',
      '10': 'subscription'
    },
    {
      '1': 'servers',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ServerSummary',
      '10': 'servers'
    },
    {
      '1': 'reason_code',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
  ],
};

/// Descriptor for `AddSubscriptionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addSubscriptionResponseDescriptor = $convert.base64Decode(
    'ChdBZGRTdWJzY3JpcHRpb25SZXNwb25zZRJHCgxzdWJzY3JpcHRpb24YASABKAsyIy5ndW5nbm'
    'lyLmVuZ2luZS52MS5TdWJzY3JpcHRpb25JbmZvUgxzdWJzY3JpcHRpb24SOgoHc2VydmVycxgC'
    'IAMoCzIgLmd1bmduaXIuZW5naW5lLnYxLlNlcnZlclN1bW1hcnlSB3NlcnZlcnMSPgoLcmVhc2'
    '9uX2NvZGUYAyABKA4yHS5ndW5nbmlyLmVuZ2luZS52MS5SZWFzb25Db2RlUgpyZWFzb25Db2Rl');

@$core.Deprecated('Use refreshSubscriptionRequestDescriptor instead')
const RefreshSubscriptionRequest$json = {
  '1': 'RefreshSubscriptionRequest',
  '2': [
    {'1': 'subscription_id', '3': 1, '4': 1, '5': 9, '10': 'subscriptionId'},
    {'1': 'force', '3': 2, '4': 1, '5': 8, '10': 'force'},
  ],
};

/// Descriptor for `RefreshSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List refreshSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'ChpSZWZyZXNoU3Vic2NyaXB0aW9uUmVxdWVzdBInCg9zdWJzY3JpcHRpb25faWQYASABKAlSDn'
        'N1YnNjcmlwdGlvbklkEhQKBWZvcmNlGAIgASgIUgVmb3JjZQ==');

@$core.Deprecated('Use refreshSubscriptionResponseDescriptor instead')
const RefreshSubscriptionResponse$json = {
  '1': 'RefreshSubscriptionResponse',
  '2': [
    {
      '1': 'subscription',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.SubscriptionInfo',
      '10': 'subscription'
    },
    {
      '1': 'servers',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ServerSummary',
      '10': 'servers'
    },
    {
      '1': 'reason_code',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ReasonCode',
      '10': 'reasonCode'
    },
  ],
};

/// Descriptor for `RefreshSubscriptionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List refreshSubscriptionResponseDescriptor = $convert.base64Decode(
    'ChtSZWZyZXNoU3Vic2NyaXB0aW9uUmVzcG9uc2USRwoMc3Vic2NyaXB0aW9uGAEgASgLMiMuZ3'
    'VuZ25pci5lbmdpbmUudjEuU3Vic2NyaXB0aW9uSW5mb1IMc3Vic2NyaXB0aW9uEjoKB3NlcnZl'
    'cnMYAiADKAsyIC5ndW5nbmlyLmVuZ2luZS52MS5TZXJ2ZXJTdW1tYXJ5UgdzZXJ2ZXJzEj4KC3'
    'JlYXNvbl9jb2RlGAMgASgOMh0uZ3VuZ25pci5lbmdpbmUudjEuUmVhc29uQ29kZVIKcmVhc29u'
    'Q29kZQ==');

@$core.Deprecated('Use deleteSubscriptionRequestDescriptor instead')
const DeleteSubscriptionRequest$json = {
  '1': 'DeleteSubscriptionRequest',
  '2': [
    {'1': 'subscription_id', '3': 1, '4': 1, '5': 9, '10': 'subscriptionId'},
  ],
};

/// Descriptor for `DeleteSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'ChlEZWxldGVTdWJzY3JpcHRpb25SZXF1ZXN0EicKD3N1YnNjcmlwdGlvbl9pZBgBIAEoCVIOc3'
        'Vic2NyaXB0aW9uSWQ=');

@$core.Deprecated('Use deleteSubscriptionResponseDescriptor instead')
const DeleteSubscriptionResponse$json = {
  '1': 'DeleteSubscriptionResponse',
  '2': [
    {'1': 'deleted', '3': 1, '4': 1, '5': 8, '10': 'deleted'},
  ],
};

/// Descriptor for `DeleteSubscriptionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteSubscriptionResponseDescriptor =
    $convert.base64Decode(
        'ChpEZWxldGVTdWJzY3JpcHRpb25SZXNwb25zZRIYCgdkZWxldGVkGAEgASgIUgdkZWxldGVk');

@$core.Deprecated('Use setActiveSubscriptionRequestDescriptor instead')
const SetActiveSubscriptionRequest$json = {
  '1': 'SetActiveSubscriptionRequest',
  '2': [
    {'1': 'subscription_id', '3': 1, '4': 1, '5': 9, '10': 'subscriptionId'},
  ],
};

/// Descriptor for `SetActiveSubscriptionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setActiveSubscriptionRequestDescriptor =
    $convert.base64Decode(
        'ChxTZXRBY3RpdmVTdWJzY3JpcHRpb25SZXF1ZXN0EicKD3N1YnNjcmlwdGlvbl9pZBgBIAEoCV'
        'IOc3Vic2NyaXB0aW9uSWQ=');

@$core.Deprecated('Use setActiveSubscriptionResponseDescriptor instead')
const SetActiveSubscriptionResponse$json = {
  '1': 'SetActiveSubscriptionResponse',
  '2': [
    {
      '1': 'active_subscription_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'activeSubscriptionId'
    },
  ],
};

/// Descriptor for `SetActiveSubscriptionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setActiveSubscriptionResponseDescriptor =
    $convert.base64Decode(
        'Ch1TZXRBY3RpdmVTdWJzY3JpcHRpb25SZXNwb25zZRI0ChZhY3RpdmVfc3Vic2NyaXB0aW9uX2'
        'lkGAEgASgJUhRhY3RpdmVTdWJzY3JpcHRpb25JZA==');

@$core.Deprecated('Use addManualServerRequestDescriptor instead')
const AddManualServerRequest$json = {
  '1': 'AddManualServerRequest',
  '2': [
    {'1': 'uri', '3': 1, '4': 1, '5': 9, '10': 'uri'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
  ],
};

/// Descriptor for `AddManualServerRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addManualServerRequestDescriptor =
    $convert.base64Decode(
        'ChZBZGRNYW51YWxTZXJ2ZXJSZXF1ZXN0EhAKA3VyaRgBIAEoCVIDdXJpEhIKBG5hbWUYAiABKA'
        'lSBG5hbWU=');

@$core.Deprecated('Use addManualServerResponseDescriptor instead')
const AddManualServerResponse$json = {
  '1': 'AddManualServerResponse',
  '2': [
    {
      '1': 'server',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ServerSummary',
      '10': 'server'
    },
  ],
};

/// Descriptor for `AddManualServerResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addManualServerResponseDescriptor =
    $convert.base64Decode(
        'ChdBZGRNYW51YWxTZXJ2ZXJSZXNwb25zZRI4CgZzZXJ2ZXIYASABKAsyIC5ndW5nbmlyLmVuZ2'
        'luZS52MS5TZXJ2ZXJTdW1tYXJ5UgZzZXJ2ZXI=');

@$core.Deprecated('Use deleteManualServerRequestDescriptor instead')
const DeleteManualServerRequest$json = {
  '1': 'DeleteManualServerRequest',
  '2': [
    {'1': 'server_id', '3': 1, '4': 1, '5': 9, '10': 'serverId'},
  ],
};

/// Descriptor for `DeleteManualServerRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteManualServerRequestDescriptor =
    $convert.base64Decode(
        'ChlEZWxldGVNYW51YWxTZXJ2ZXJSZXF1ZXN0EhsKCXNlcnZlcl9pZBgBIAEoCVIIc2VydmVySW'
        'Q=');

@$core.Deprecated('Use deleteManualServerResponseDescriptor instead')
const DeleteManualServerResponse$json = {
  '1': 'DeleteManualServerResponse',
  '2': [
    {'1': 'deleted', '3': 1, '4': 1, '5': 8, '10': 'deleted'},
  ],
};

/// Descriptor for `DeleteManualServerResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteManualServerResponseDescriptor =
    $convert.base64Decode(
        'ChpEZWxldGVNYW51YWxTZXJ2ZXJSZXNwb25zZRIYCgdkZWxldGVkGAEgASgIUgdkZWxldGVk');

@$core.Deprecated('Use exportSettingsBackupRequestDescriptor instead')
const ExportSettingsBackupRequest$json = {
  '1': 'ExportSettingsBackupRequest',
  '2': [
    {'1': 'include_secrets', '3': 1, '4': 1, '5': 8, '10': 'includeSecrets'},
  ],
};

/// Descriptor for `ExportSettingsBackupRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportSettingsBackupRequestDescriptor =
    $convert.base64Decode(
        'ChtFeHBvcnRTZXR0aW5nc0JhY2t1cFJlcXVlc3QSJwoPaW5jbHVkZV9zZWNyZXRzGAEgASgIUg'
        '5pbmNsdWRlU2VjcmV0cw==');

@$core.Deprecated('Use exportSettingsBackupResponseDescriptor instead')
const ExportSettingsBackupResponse$json = {
  '1': 'ExportSettingsBackupResponse',
  '2': [
    {'1': 'payload', '3': 1, '4': 1, '5': 12, '10': 'payload'},
  ],
};

/// Descriptor for `ExportSettingsBackupResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportSettingsBackupResponseDescriptor =
    $convert.base64Decode(
        'ChxFeHBvcnRTZXR0aW5nc0JhY2t1cFJlc3BvbnNlEhgKB3BheWxvYWQYASABKAxSB3BheWxvYW'
        'Q=');

@$core.Deprecated('Use importSettingsBackupRequestDescriptor instead')
const ImportSettingsBackupRequest$json = {
  '1': 'ImportSettingsBackupRequest',
  '2': [
    {'1': 'payload', '3': 1, '4': 1, '5': 12, '10': 'payload'},
  ],
};

/// Descriptor for `ImportSettingsBackupRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List importSettingsBackupRequestDescriptor =
    $convert.base64Decode(
        'ChtJbXBvcnRTZXR0aW5nc0JhY2t1cFJlcXVlc3QSGAoHcGF5bG9hZBgBIAEoDFIHcGF5bG9hZA'
        '==');

@$core.Deprecated('Use importSettingsBackupResponseDescriptor instead')
const ImportSettingsBackupResponse$json = {
  '1': 'ImportSettingsBackupResponse',
  '2': [
    {
      '1': 'subscriptions_imported',
      '3': 1,
      '4': 1,
      '5': 13,
      '10': 'subscriptionsImported'
    },
    {
      '1': 'manual_servers_imported',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'manualServersImported'
    },
  ],
};

/// Descriptor for `ImportSettingsBackupResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List importSettingsBackupResponseDescriptor =
    $convert.base64Decode(
        'ChxJbXBvcnRTZXR0aW5nc0JhY2t1cFJlc3BvbnNlEjUKFnN1YnNjcmlwdGlvbnNfaW1wb3J0ZW'
        'QYASABKA1SFXN1YnNjcmlwdGlvbnNJbXBvcnRlZBI2ChdtYW51YWxfc2VydmVyc19pbXBvcnRl'
        'ZBgCIAEoDVIVbWFudWFsU2VydmVyc0ltcG9ydGVk');

@$core.Deprecated('Use listServersRequestDescriptor instead')
const ListServersRequest$json = {
  '1': 'ListServersRequest',
  '2': [
    {'1': 'subscription_id', '3': 1, '4': 1, '5': 9, '10': 'subscriptionId'},
    {'1': 'favorites_only', '3': 2, '4': 1, '5': 8, '10': 'favoritesOnly'},
    {'1': 'query', '3': 3, '4': 1, '5': 9, '10': 'query'},
  ],
};

/// Descriptor for `ListServersRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listServersRequestDescriptor = $convert.base64Decode(
    'ChJMaXN0U2VydmVyc1JlcXVlc3QSJwoPc3Vic2NyaXB0aW9uX2lkGAEgASgJUg5zdWJzY3JpcH'
    'Rpb25JZBIlCg5mYXZvcml0ZXNfb25seRgCIAEoCFINZmF2b3JpdGVzT25seRIUCgVxdWVyeRgD'
    'IAEoCVIFcXVlcnk=');

@$core.Deprecated('Use listServersResponseDescriptor instead')
const ListServersResponse$json = {
  '1': 'ListServersResponse',
  '2': [
    {
      '1': 'servers',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.ServerSummary',
      '10': 'servers'
    },
    {'1': 'active_entry_id', '3': 2, '4': 1, '5': 9, '10': 'activeEntryId'},
    {
      '1': 'last_good_entry_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'lastGoodEntryId'
    },
  ],
};

/// Descriptor for `ListServersResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listServersResponseDescriptor = $convert.base64Decode(
    'ChNMaXN0U2VydmVyc1Jlc3BvbnNlEjoKB3NlcnZlcnMYASADKAsyIC5ndW5nbmlyLmVuZ2luZS'
    '52MS5TZXJ2ZXJTdW1tYXJ5UgdzZXJ2ZXJzEiYKD2FjdGl2ZV9lbnRyeV9pZBgCIAEoCVINYWN0'
    'aXZlRW50cnlJZBIrChJsYXN0X2dvb2RfZW50cnlfaWQYAyABKAlSD2xhc3RHb29kRW50cnlJZA'
    '==');

@$core.Deprecated('Use selectServerRequestDescriptor instead')
const SelectServerRequest$json = {
  '1': 'SelectServerRequest',
  '2': [
    {'1': 'entry_id', '3': 1, '4': 1, '5': 9, '10': 'entryId'},
    {
      '1': 'reconnect_if_active',
      '3': 2,
      '4': 1,
      '5': 8,
      '10': 'reconnectIfActive'
    },
  ],
};

/// Descriptor for `SelectServerRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectServerRequestDescriptor = $convert.base64Decode(
    'ChNTZWxlY3RTZXJ2ZXJSZXF1ZXN0EhkKCGVudHJ5X2lkGAEgASgJUgdlbnRyeUlkEi4KE3JlY2'
    '9ubmVjdF9pZl9hY3RpdmUYAiABKAhSEXJlY29ubmVjdElmQWN0aXZl');

@$core.Deprecated('Use selectServerResponseDescriptor instead')
const SelectServerResponse$json = {
  '1': 'SelectServerResponse',
  '2': [
    {'1': 'active_entry_id', '3': 1, '4': 1, '5': 9, '10': 'activeEntryId'},
    {
      '1': 'status',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.EngineStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `SelectServerResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectServerResponseDescriptor = $convert.base64Decode(
    'ChRTZWxlY3RTZXJ2ZXJSZXNwb25zZRImCg9hY3RpdmVfZW50cnlfaWQYASABKAlSDWFjdGl2ZU'
    'VudHJ5SWQSNwoGc3RhdHVzGAIgASgLMh8uZ3VuZ25pci5lbmdpbmUudjEuRW5naW5lU3RhdHVz'
    'UgZzdGF0dXM=');

@$core.Deprecated('Use toggleFavoriteRequestDescriptor instead')
const ToggleFavoriteRequest$json = {
  '1': 'ToggleFavoriteRequest',
  '2': [
    {'1': 'entry_id', '3': 1, '4': 1, '5': 9, '10': 'entryId'},
    {'1': 'is_favorite', '3': 2, '4': 1, '5': 8, '10': 'isFavorite'},
  ],
};

/// Descriptor for `ToggleFavoriteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List toggleFavoriteRequestDescriptor = $convert.base64Decode(
    'ChVUb2dnbGVGYXZvcml0ZVJlcXVlc3QSGQoIZW50cnlfaWQYASABKAlSB2VudHJ5SWQSHwoLaX'
    'NfZmF2b3JpdGUYAiABKAhSCmlzRmF2b3JpdGU=');

@$core.Deprecated('Use toggleFavoriteResponseDescriptor instead')
const ToggleFavoriteResponse$json = {
  '1': 'ToggleFavoriteResponse',
  '2': [
    {'1': 'entry_id', '3': 1, '4': 1, '5': 9, '10': 'entryId'},
    {'1': 'is_favorite', '3': 2, '4': 1, '5': 8, '10': 'isFavorite'},
  ],
};

/// Descriptor for `ToggleFavoriteResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List toggleFavoriteResponseDescriptor =
    $convert.base64Decode(
        'ChZUb2dnbGVGYXZvcml0ZVJlc3BvbnNlEhkKCGVudHJ5X2lkGAEgASgJUgdlbnRyeUlkEh8KC2'
        'lzX2Zhdm9yaXRlGAIgASgIUgppc0Zhdm9yaXRl');

@$core.Deprecated('Use pingServersRequestDescriptor instead')
const PingServersRequest$json = {
  '1': 'PingServersRequest',
  '2': [
    {'1': 'entry_ids', '3': 1, '4': 3, '5': 9, '10': 'entryIds'},
    {'1': 'all_servers', '3': 2, '4': 1, '5': 8, '10': 'allServers'},
  ],
};

/// Descriptor for `PingServersRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pingServersRequestDescriptor = $convert.base64Decode(
    'ChJQaW5nU2VydmVyc1JlcXVlc3QSGwoJZW50cnlfaWRzGAEgAygJUghlbnRyeUlkcxIfCgthbG'
    'xfc2VydmVycxgCIAEoCFIKYWxsU2VydmVycw==');

@$core.Deprecated('Use pingServersResponseDescriptor instead')
const PingServersResponse$json = {
  '1': 'PingServersResponse',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {'1': 'total', '3': 2, '4': 1, '5': 13, '10': 'total'},
  ],
};

/// Descriptor for `PingServersResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pingServersResponseDescriptor = $convert.base64Decode(
    'ChNQaW5nU2VydmVyc1Jlc3BvbnNlEiEKDG9wZXJhdGlvbl9pZBgBIAEoCVILb3BlcmF0aW9uSW'
    'QSFAoFdG90YWwYAiABKA1SBXRvdGFs');

@$core.Deprecated('Use cancelPingRequestDescriptor instead')
const CancelPingRequest$json = {
  '1': 'CancelPingRequest',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
  ],
};

/// Descriptor for `CancelPingRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelPingRequestDescriptor = $convert.base64Decode(
    'ChFDYW5jZWxQaW5nUmVxdWVzdBIhCgxvcGVyYXRpb25faWQYASABKAlSC29wZXJhdGlvbklk');

@$core.Deprecated('Use cancelPingResponseDescriptor instead')
const CancelPingResponse$json = {
  '1': 'CancelPingResponse',
  '2': [
    {'1': 'cancelled', '3': 1, '4': 1, '5': 8, '10': 'cancelled'},
  ],
};

/// Descriptor for `CancelPingResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelPingResponseDescriptor =
    $convert.base64Decode(
        'ChJDYW5jZWxQaW5nUmVzcG9uc2USHAoJY2FuY2VsbGVkGAEgASgIUgljYW5jZWxsZWQ=');

@$core.Deprecated('Use getSettingsRequestDescriptor instead')
const GetSettingsRequest$json = {
  '1': 'GetSettingsRequest',
};

/// Descriptor for `GetSettingsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getSettingsRequestDescriptor =
    $convert.base64Decode('ChJHZXRTZXR0aW5nc1JlcXVlc3Q=');

@$core.Deprecated('Use getSettingsResponseDescriptor instead')
const GetSettingsResponse$json = {
  '1': 'GetSettingsResponse',
  '2': [
    {
      '1': 'settings',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.Settings',
      '10': 'settings'
    },
  ],
};

/// Descriptor for `GetSettingsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getSettingsResponseDescriptor = $convert.base64Decode(
    'ChNHZXRTZXR0aW5nc1Jlc3BvbnNlEjcKCHNldHRpbmdzGAEgASgLMhsuZ3VuZ25pci5lbmdpbm'
    'UudjEuU2V0dGluZ3NSCHNldHRpbmdz');

@$core.Deprecated('Use setSettingsRequestDescriptor instead')
const SetSettingsRequest$json = {
  '1': 'SetSettingsRequest',
  '2': [
    {
      '1': 'settings',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.Settings',
      '10': 'settings'
    },
  ],
};

/// Descriptor for `SetSettingsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setSettingsRequestDescriptor = $convert.base64Decode(
    'ChJTZXRTZXR0aW5nc1JlcXVlc3QSNwoIc2V0dGluZ3MYASABKAsyGy5ndW5nbmlyLmVuZ2luZS'
    '52MS5TZXR0aW5nc1IIc2V0dGluZ3M=');

@$core.Deprecated('Use setSettingsResponseDescriptor instead')
const SetSettingsResponse$json = {
  '1': 'SetSettingsResponse',
  '2': [
    {
      '1': 'settings',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.Settings',
      '10': 'settings'
    },
    {'1': 'hot_applied', '3': 2, '4': 1, '5': 8, '10': 'hotApplied'},
  ],
};

/// Descriptor for `SetSettingsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setSettingsResponseDescriptor = $convert.base64Decode(
    'ChNTZXRTZXR0aW5nc1Jlc3BvbnNlEjcKCHNldHRpbmdzGAEgASgLMhsuZ3VuZ25pci5lbmdpbm'
    'UudjEuU2V0dGluZ3NSCHNldHRpbmdzEh8KC2hvdF9hcHBsaWVkGAIgASgIUgpob3RBcHBsaWVk');

@$core.Deprecated('Use resetHwidRequestDescriptor instead')
const ResetHwidRequest$json = {
  '1': 'ResetHwidRequest',
  '2': [
    {'1': 'subscription_id', '3': 1, '4': 1, '5': 9, '10': 'subscriptionId'},
    {'1': 'confirmed', '3': 2, '4': 1, '5': 8, '10': 'confirmed'},
  ],
};

/// Descriptor for `ResetHwidRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetHwidRequestDescriptor = $convert.base64Decode(
    'ChBSZXNldEh3aWRSZXF1ZXN0EicKD3N1YnNjcmlwdGlvbl9pZBgBIAEoCVIOc3Vic2NyaXB0aW'
    '9uSWQSHAoJY29uZmlybWVkGAIgASgIUgljb25maXJtZWQ=');

@$core.Deprecated('Use resetHwidResponseDescriptor instead')
const ResetHwidResponse$json = {
  '1': 'ResetHwidResponse',
  '2': [
    {
      '1': 'hwid',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.HwidInfo',
      '10': 'hwid'
    },
  ],
};

/// Descriptor for `ResetHwidResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetHwidResponseDescriptor = $convert.base64Decode(
    'ChFSZXNldEh3aWRSZXNwb25zZRIvCgRod2lkGAEgASgLMhsuZ3VuZ25pci5lbmdpbmUudjEuSH'
    'dpZEluZm9SBGh3aWQ=');

@$core.Deprecated('Use testRouteRequestDescriptor instead')
const TestRouteRequest$json = {
  '1': 'TestRouteRequest',
  '2': [
    {'1': 'domain', '3': 1, '4': 1, '5': 9, '10': 'domain'},
    {'1': 'ip', '3': 2, '4': 1, '5': 9, '10': 'ip'},
    {'1': 'process_name', '3': 3, '4': 1, '5': 9, '10': 'processName'},
    {'1': 'port', '3': 4, '4': 1, '5': 13, '10': 'port'},
    {'1': 'protocol', '3': 5, '4': 1, '5': 9, '10': 'protocol'},
  ],
};

/// Descriptor for `TestRouteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List testRouteRequestDescriptor = $convert.base64Decode(
    'ChBUZXN0Um91dGVSZXF1ZXN0EhYKBmRvbWFpbhgBIAEoCVIGZG9tYWluEg4KAmlwGAIgASgJUg'
    'JpcBIhCgxwcm9jZXNzX25hbWUYAyABKAlSC3Byb2Nlc3NOYW1lEhIKBHBvcnQYBCABKA1SBHBv'
    'cnQSGgoIcHJvdG9jb2wYBSABKAlSCHByb3RvY29s');

@$core.Deprecated('Use testRouteResponseDescriptor instead')
const TestRouteResponse$json = {
  '1': 'TestRouteResponse',
  '2': [
    {'1': 'outbound_tag', '3': 1, '4': 1, '5': 9, '10': 'outboundTag'},
    {'1': 'matched_rule', '3': 2, '4': 1, '5': 9, '10': 'matchedRule'},
    {'1': 'explanation', '3': 3, '4': 1, '5': 9, '10': 'explanation'},
    {'1': 'via_vpn', '3': 4, '4': 1, '5': 8, '10': 'viaVpn'},
  ],
};

/// Descriptor for `TestRouteResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List testRouteResponseDescriptor = $convert.base64Decode(
    'ChFUZXN0Um91dGVSZXNwb25zZRIhCgxvdXRib3VuZF90YWcYASABKAlSC291dGJvdW5kVGFnEi'
    'EKDG1hdGNoZWRfcnVsZRgCIAEoCVILbWF0Y2hlZFJ1bGUSIAoLZXhwbGFuYXRpb24YAyABKAlS'
    'C2V4cGxhbmF0aW9uEhcKB3ZpYV92cG4YBCABKAhSBnZpYVZwbg==');

@$core.Deprecated('Use getZapretStatusRequestDescriptor instead')
const GetZapretStatusRequest$json = {
  '1': 'GetZapretStatusRequest',
};

/// Descriptor for `GetZapretStatusRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getZapretStatusRequestDescriptor =
    $convert.base64Decode('ChZHZXRaYXByZXRTdGF0dXNSZXF1ZXN0');

@$core.Deprecated('Use getZapretStatusResponseDescriptor instead')
const GetZapretStatusResponse$json = {
  '1': 'GetZapretStatusResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `GetZapretStatusResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getZapretStatusResponseDescriptor =
    $convert.base64Decode(
        'ChdHZXRaYXByZXRTdGF0dXNSZXNwb25zZRI3CgZzdGF0dXMYASABKAsyHy5ndW5nbmlyLmVuZ2'
        'luZS52MS5aYXByZXRTdGF0dXNSBnN0YXR1cw==');

@$core.Deprecated('Use setZapretConfigRequestDescriptor instead')
const SetZapretConfigRequest$json = {
  '1': 'SetZapretConfigRequest',
  '2': [
    {'1': 'strategy_id', '3': 1, '4': 1, '5': 9, '10': 'strategyId'},
    {
      '1': 'game_filter_mode',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretGameFilterMode',
      '10': 'gameFilterMode'
    },
    {
      '1': 'ipset_mode',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretIpsetMode',
      '10': 'ipsetMode'
    },
    {
      '1': 'selection_mode',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.gungnir.engine.v1.ZapretSelectionMode',
      '10': 'selectionMode'
    },
  ],
};

/// Descriptor for `SetZapretConfigRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setZapretConfigRequestDescriptor = $convert.base64Decode(
    'ChZTZXRaYXByZXRDb25maWdSZXF1ZXN0Eh8KC3N0cmF0ZWd5X2lkGAEgASgJUgpzdHJhdGVneU'
    'lkElEKEGdhbWVfZmlsdGVyX21vZGUYAiABKA4yJy5ndW5nbmlyLmVuZ2luZS52MS5aYXByZXRH'
    'YW1lRmlsdGVyTW9kZVIOZ2FtZUZpbHRlck1vZGUSQQoKaXBzZXRfbW9kZRgDIAEoDjIiLmd1bm'
    'duaXIuZW5naW5lLnYxLlphcHJldElwc2V0TW9kZVIJaXBzZXRNb2RlEk0KDnNlbGVjdGlvbl9t'
    'b2RlGAQgASgOMiYuZ3VuZ25pci5lbmdpbmUudjEuWmFwcmV0U2VsZWN0aW9uTW9kZVINc2VsZW'
    'N0aW9uTW9kZQ==');

@$core.Deprecated('Use setZapretConfigResponseDescriptor instead')
const SetZapretConfigResponse$json = {
  '1': 'SetZapretConfigResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `SetZapretConfigResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setZapretConfigResponseDescriptor =
    $convert.base64Decode(
        'ChdTZXRaYXByZXRDb25maWdSZXNwb25zZRI3CgZzdGF0dXMYASABKAsyHy5ndW5nbmlyLmVuZ2'
        'luZS52MS5aYXByZXRTdGF0dXNSBnN0YXR1cw==');

@$core.Deprecated('Use installOrUpdateZapretRequestDescriptor instead')
const InstallOrUpdateZapretRequest$json = {
  '1': 'InstallOrUpdateZapretRequest',
  '2': [
    {'1': 'force', '3': 1, '4': 1, '5': 8, '10': 'force'},
  ],
};

/// Descriptor for `InstallOrUpdateZapretRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List installOrUpdateZapretRequestDescriptor =
    $convert.base64Decode(
        'ChxJbnN0YWxsT3JVcGRhdGVaYXByZXRSZXF1ZXN0EhQKBWZvcmNlGAEgASgIUgVmb3JjZQ==');

@$core.Deprecated('Use installOrUpdateZapretResponseDescriptor instead')
const InstallOrUpdateZapretResponse$json = {
  '1': 'InstallOrUpdateZapretResponse',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {
      '1': 'status',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `InstallOrUpdateZapretResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List installOrUpdateZapretResponseDescriptor =
    $convert.base64Decode(
        'Ch1JbnN0YWxsT3JVcGRhdGVaYXByZXRSZXNwb25zZRIhCgxvcGVyYXRpb25faWQYASABKAlSC2'
        '9wZXJhdGlvbklkEjcKBnN0YXR1cxgCIAEoCzIfLmd1bmduaXIuZW5naW5lLnYxLlphcHJldFN0'
        'YXR1c1IGc3RhdHVz');

@$core.Deprecated('Use rollbackZapretRequestDescriptor instead')
const RollbackZapretRequest$json = {
  '1': 'RollbackZapretRequest',
};

/// Descriptor for `RollbackZapretRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List rollbackZapretRequestDescriptor =
    $convert.base64Decode('ChVSb2xsYmFja1phcHJldFJlcXVlc3Q=');

@$core.Deprecated('Use rollbackZapretResponseDescriptor instead')
const RollbackZapretResponse$json = {
  '1': 'RollbackZapretResponse',
  '2': [
    {
      '1': 'status',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.gungnir.engine.v1.ZapretStatus',
      '10': 'status'
    },
  ],
};

/// Descriptor for `RollbackZapretResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List rollbackZapretResponseDescriptor =
    $convert.base64Decode(
        'ChZSb2xsYmFja1phcHJldFJlc3BvbnNlEjcKBnN0YXR1cxgBIAEoCzIfLmd1bmduaXIuZW5naW'
        '5lLnYxLlphcHJldFN0YXR1c1IGc3RhdHVz');

@$core.Deprecated('Use readZapretUserListRequestDescriptor instead')
const ReadZapretUserListRequest$json = {
  '1': 'ReadZapretUserListRequest',
};

/// Descriptor for `ReadZapretUserListRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readZapretUserListRequestDescriptor =
    $convert.base64Decode('ChlSZWFkWmFwcmV0VXNlckxpc3RSZXF1ZXN0');

@$core.Deprecated('Use readZapretUserListResponseDescriptor instead')
const ReadZapretUserListResponse$json = {
  '1': 'ReadZapretUserListResponse',
  '2': [
    {'1': 'lines', '3': 1, '4': 3, '5': 9, '10': 'lines'},
    {'1': 'raw_text', '3': 2, '4': 1, '5': 9, '10': 'rawText'},
  ],
};

/// Descriptor for `ReadZapretUserListResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readZapretUserListResponseDescriptor =
    $convert.base64Decode(
        'ChpSZWFkWmFwcmV0VXNlckxpc3RSZXNwb25zZRIUCgVsaW5lcxgBIAMoCVIFbGluZXMSGQoIcm'
        'F3X3RleHQYAiABKAlSB3Jhd1RleHQ=');

@$core.Deprecated('Use writeZapretUserListRequestDescriptor instead')
const WriteZapretUserListRequest$json = {
  '1': 'WriteZapretUserListRequest',
  '2': [
    {'1': 'lines', '3': 1, '4': 3, '5': 9, '10': 'lines'},
  ],
};

/// Descriptor for `WriteZapretUserListRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List writeZapretUserListRequestDescriptor =
    $convert.base64Decode(
        'ChpXcml0ZVphcHJldFVzZXJMaXN0UmVxdWVzdBIUCgVsaW5lcxgBIAMoCVIFbGluZXM=');

@$core.Deprecated('Use writeZapretUserListResponseDescriptor instead')
const WriteZapretUserListResponse$json = {
  '1': 'WriteZapretUserListResponse',
  '2': [
    {'1': 'line_count', '3': 1, '4': 1, '5': 13, '10': 'lineCount'},
  ],
};

/// Descriptor for `WriteZapretUserListResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List writeZapretUserListResponseDescriptor =
    $convert.base64Decode(
        'ChtXcml0ZVphcHJldFVzZXJMaXN0UmVzcG9uc2USHQoKbGluZV9jb3VudBgBIAEoDVIJbGluZU'
        'NvdW50');

@$core.Deprecated('Use startZapretAutoProbeRequestDescriptor instead')
const StartZapretAutoProbeRequest$json = {
  '1': 'StartZapretAutoProbeRequest',
};

/// Descriptor for `StartZapretAutoProbeRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startZapretAutoProbeRequestDescriptor =
    $convert.base64Decode('ChtTdGFydFphcHJldEF1dG9Qcm9iZVJlcXVlc3Q=');

@$core.Deprecated('Use startZapretAutoProbeResponseDescriptor instead')
const StartZapretAutoProbeResponse$json = {
  '1': 'StartZapretAutoProbeResponse',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {'1': 'total_steps', '3': 2, '4': 1, '5': 13, '10': 'totalSteps'},
  ],
};

/// Descriptor for `StartZapretAutoProbeResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startZapretAutoProbeResponseDescriptor =
    $convert.base64Decode(
        'ChxTdGFydFphcHJldEF1dG9Qcm9iZVJlc3BvbnNlEiEKDG9wZXJhdGlvbl9pZBgBIAEoCVILb3'
        'BlcmF0aW9uSWQSHwoLdG90YWxfc3RlcHMYAiABKA1SCnRvdGFsU3RlcHM=');

@$core.Deprecated('Use cancelStepOperationRequestDescriptor instead')
const CancelStepOperationRequest$json = {
  '1': 'CancelStepOperationRequest',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
  ],
};

/// Descriptor for `CancelStepOperationRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelStepOperationRequestDescriptor =
    $convert.base64Decode(
        'ChpDYW5jZWxTdGVwT3BlcmF0aW9uUmVxdWVzdBIhCgxvcGVyYXRpb25faWQYASABKAlSC29wZX'
        'JhdGlvbklk');

@$core.Deprecated('Use cancelStepOperationResponseDescriptor instead')
const CancelStepOperationResponse$json = {
  '1': 'CancelStepOperationResponse',
  '2': [
    {'1': 'cancelled', '3': 1, '4': 1, '5': 8, '10': 'cancelled'},
  ],
};

/// Descriptor for `CancelStepOperationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List cancelStepOperationResponseDescriptor =
    $convert.base64Decode(
        'ChtDYW5jZWxTdGVwT3BlcmF0aW9uUmVzcG9uc2USHAoJY2FuY2VsbGVkGAEgASgIUgljYW5jZW'
        'xsZWQ=');

@$core.Deprecated('Use clearDiscordCacheRequestDescriptor instead')
const ClearDiscordCacheRequest$json = {
  '1': 'ClearDiscordCacheRequest',
};

/// Descriptor for `ClearDiscordCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearDiscordCacheRequestDescriptor =
    $convert.base64Decode('ChhDbGVhckRpc2NvcmRDYWNoZVJlcXVlc3Q=');

@$core.Deprecated('Use clearDiscordCacheResponseDescriptor instead')
const ClearDiscordCacheResponse$json = {
  '1': 'ClearDiscordCacheResponse',
  '2': [
    {'1': 'cleared_branches', '3': 1, '4': 3, '5': 9, '10': 'clearedBranches'},
    {'1': 'freed_bytes', '3': 2, '4': 1, '5': 4, '10': 'freedBytes'},
  ],
};

/// Descriptor for `ClearDiscordCacheResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearDiscordCacheResponseDescriptor =
    $convert.base64Decode(
        'ChlDbGVhckRpc2NvcmRDYWNoZVJlc3BvbnNlEikKEGNsZWFyZWRfYnJhbmNoZXMYASADKAlSD2'
        'NsZWFyZWRCcmFuY2hlcxIfCgtmcmVlZF9ieXRlcxgCIAEoBFIKZnJlZWRCeXRlcw==');

@$core.Deprecated('Use startDiagnosticsRequestDescriptor instead')
const StartDiagnosticsRequest$json = {
  '1': 'StartDiagnosticsRequest',
};

/// Descriptor for `StartDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startDiagnosticsRequestDescriptor =
    $convert.base64Decode('ChdTdGFydERpYWdub3N0aWNzUmVxdWVzdA==');

@$core.Deprecated('Use startDiagnosticsResponseDescriptor instead')
const StartDiagnosticsResponse$json = {
  '1': 'StartDiagnosticsResponse',
  '2': [
    {'1': 'operation_id', '3': 1, '4': 1, '5': 9, '10': 'operationId'},
    {'1': 'total_steps', '3': 2, '4': 1, '5': 13, '10': 'totalSteps'},
  ],
};

/// Descriptor for `StartDiagnosticsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List startDiagnosticsResponseDescriptor =
    $convert.base64Decode(
        'ChhTdGFydERpYWdub3N0aWNzUmVzcG9uc2USIQoMb3BlcmF0aW9uX2lkGAEgASgJUgtvcGVyYX'
        'Rpb25JZBIfCgt0b3RhbF9zdGVwcxgCIAEoDVIKdG90YWxTdGVwcw==');

@$core.Deprecated('Use getTimelineRequestDescriptor instead')
const GetTimelineRequest$json = {
  '1': 'GetTimelineRequest',
  '2': [
    {'1': 'limit', '3': 1, '4': 1, '5': 13, '10': 'limit'},
    {'1': 'before_id', '3': 2, '4': 1, '5': 4, '10': 'beforeId'},
  ],
};

/// Descriptor for `GetTimelineRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getTimelineRequestDescriptor = $convert.base64Decode(
    'ChJHZXRUaW1lbGluZVJlcXVlc3QSFAoFbGltaXQYASABKA1SBWxpbWl0EhsKCWJlZm9yZV9pZB'
    'gCIAEoBFIIYmVmb3JlSWQ=');

@$core.Deprecated('Use getTimelineResponseDescriptor instead')
const GetTimelineResponse$json = {
  '1': 'GetTimelineResponse',
  '2': [
    {
      '1': 'entries',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.gungnir.engine.v1.TimelineEntry',
      '10': 'entries'
    },
  ],
};

/// Descriptor for `GetTimelineResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getTimelineResponseDescriptor = $convert.base64Decode(
    'ChNHZXRUaW1lbGluZVJlc3BvbnNlEjoKB2VudHJpZXMYASADKAsyIC5ndW5nbmlyLmVuZ2luZS'
    '52MS5UaW1lbGluZUVudHJ5UgdlbnRyaWVz');

@$core.Deprecated('Use resetNetworkRequestDescriptor instead')
const ResetNetworkRequest$json = {
  '1': 'ResetNetworkRequest',
  '2': [
    {'1': 'confirmed', '3': 1, '4': 1, '5': 8, '10': 'confirmed'},
  ],
};

/// Descriptor for `ResetNetworkRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetNetworkRequestDescriptor =
    $convert.base64Decode(
        'ChNSZXNldE5ldHdvcmtSZXF1ZXN0EhwKCWNvbmZpcm1lZBgBIAEoCFIJY29uZmlybWVk');

@$core.Deprecated('Use resetNetworkResponseDescriptor instead')
const ResetNetworkResponse$json = {
  '1': 'ResetNetworkResponse',
  '2': [
    {'1': 'succeeded', '3': 1, '4': 1, '5': 8, '10': 'succeeded'},
    {'1': 'summary', '3': 2, '4': 1, '5': 9, '10': 'summary'},
  ],
};

/// Descriptor for `ResetNetworkResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetNetworkResponseDescriptor = $convert.base64Decode(
    'ChRSZXNldE5ldHdvcmtSZXNwb25zZRIcCglzdWNjZWVkZWQYASABKAhSCXN1Y2NlZWRlZBIYCg'
    'dzdW1tYXJ5GAIgASgJUgdzdW1tYXJ5');

@$core.Deprecated('Use exportDiagnosticsRequestDescriptor instead')
const ExportDiagnosticsRequest$json = {
  '1': 'ExportDiagnosticsRequest',
  '2': [
    {'1': 'include_logs', '3': 1, '4': 1, '5': 8, '10': 'includeLogs'},
  ],
};

/// Descriptor for `ExportDiagnosticsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportDiagnosticsRequestDescriptor =
    $convert.base64Decode(
        'ChhFeHBvcnREaWFnbm9zdGljc1JlcXVlc3QSIQoMaW5jbHVkZV9sb2dzGAEgASgIUgtpbmNsdW'
        'RlTG9ncw==');

@$core.Deprecated('Use exportDiagnosticsResponseDescriptor instead')
const ExportDiagnosticsResponse$json = {
  '1': 'ExportDiagnosticsResponse',
  '2': [
    {'1': 'output_path', '3': 1, '4': 1, '5': 9, '10': 'outputPath'},
    {'1': 'size_bytes', '3': 2, '4': 1, '5': 4, '10': 'sizeBytes'},
    {'1': 'secrets_masked', '3': 3, '4': 1, '5': 8, '10': 'secretsMasked'},
  ],
};

/// Descriptor for `ExportDiagnosticsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List exportDiagnosticsResponseDescriptor = $convert.base64Decode(
    'ChlFeHBvcnREaWFnbm9zdGljc1Jlc3BvbnNlEh8KC291dHB1dF9wYXRoGAEgASgJUgpvdXRwdX'
    'RQYXRoEh0KCnNpemVfYnl0ZXMYAiABKARSCXNpemVCeXRlcxIlCg5zZWNyZXRzX21hc2tlZBgD'
    'IAEoCFINc2VjcmV0c01hc2tlZA==');

@$core.Deprecated('Use checkUpdateRequestDescriptor instead')
const CheckUpdateRequest$json = {
  '1': 'CheckUpdateRequest',
  '2': [
    {
      '1': 'include_prerelease',
      '3': 1,
      '4': 1,
      '5': 8,
      '10': 'includePrerelease'
    },
  ],
};

/// Descriptor for `CheckUpdateRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List checkUpdateRequestDescriptor = $convert.base64Decode(
    'ChJDaGVja1VwZGF0ZVJlcXVlc3QSLQoSaW5jbHVkZV9wcmVyZWxlYXNlGAEgASgIUhFpbmNsdW'
    'RlUHJlcmVsZWFzZQ==');

@$core.Deprecated('Use checkUpdateResponseDescriptor instead')
const CheckUpdateResponse$json = {
  '1': 'CheckUpdateResponse',
  '2': [
    {'1': 'update_available', '3': 1, '4': 1, '5': 8, '10': 'updateAvailable'},
    {'1': 'current_version', '3': 2, '4': 1, '5': 9, '10': 'currentVersion'},
    {'1': 'latest_version', '3': 3, '4': 1, '5': 9, '10': 'latestVersion'},
    {'1': 'changelog', '3': 4, '4': 1, '5': 9, '10': 'changelog'},
    {'1': 'download_url', '3': 5, '4': 1, '5': 9, '10': 'downloadUrl'},
    {'1': 'sha256', '3': 6, '4': 1, '5': 9, '10': 'sha256'},
    {'1': 'published_at_unix', '3': 7, '4': 1, '5': 3, '10': 'publishedAtUnix'},
  ],
};

/// Descriptor for `CheckUpdateResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List checkUpdateResponseDescriptor = $convert.base64Decode(
    'ChNDaGVja1VwZGF0ZVJlc3BvbnNlEikKEHVwZGF0ZV9hdmFpbGFibGUYASABKAhSD3VwZGF0ZU'
    'F2YWlsYWJsZRInCg9jdXJyZW50X3ZlcnNpb24YAiABKAlSDmN1cnJlbnRWZXJzaW9uEiUKDmxh'
    'dGVzdF92ZXJzaW9uGAMgASgJUg1sYXRlc3RWZXJzaW9uEhwKCWNoYW5nZWxvZxgEIAEoCVIJY2'
    'hhbmdlbG9nEiEKDGRvd25sb2FkX3VybBgFIAEoCVILZG93bmxvYWRVcmwSFgoGc2hhMjU2GAYg'
    'ASgJUgZzaGEyNTYSKgoRcHVibGlzaGVkX2F0X3VuaXgYByABKANSD3B1Ymxpc2hlZEF0VW5peA'
    '==');

@$core.Deprecated('Use downloadUpdateRequestDescriptor instead')
const DownloadUpdateRequest$json = {
  '1': 'DownloadUpdateRequest',
  '2': [
    {
      '1': 'include_prerelease',
      '3': 1,
      '4': 1,
      '5': 8,
      '10': 'includePrerelease'
    },
  ],
};

/// Descriptor for `DownloadUpdateRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List downloadUpdateRequestDescriptor = $convert.base64Decode(
    'ChVEb3dubG9hZFVwZGF0ZVJlcXVlc3QSLQoSaW5jbHVkZV9wcmVyZWxlYXNlGAEgASgIUhFpbm'
    'NsdWRlUHJlcmVsZWFzZQ==');

@$core.Deprecated('Use downloadUpdateResponseDescriptor instead')
const DownloadUpdateResponse$json = {
  '1': 'DownloadUpdateResponse',
  '2': [
    {'1': 'installer_path', '3': 1, '4': 1, '5': 9, '10': 'installerPath'},
    {'1': 'version', '3': 2, '4': 1, '5': 9, '10': 'version'},
    {'1': 'sha256', '3': 3, '4': 1, '5': 9, '10': 'sha256'},
  ],
};

/// Descriptor for `DownloadUpdateResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List downloadUpdateResponseDescriptor = $convert.base64Decode(
    'ChZEb3dubG9hZFVwZGF0ZVJlc3BvbnNlEiUKDmluc3RhbGxlcl9wYXRoGAEgASgJUg1pbnN0YW'
    'xsZXJQYXRoEhgKB3ZlcnNpb24YAiABKAlSB3ZlcnNpb24SFgoGc2hhMjU2GAMgASgJUgZzaGEy'
    'NTY=');
