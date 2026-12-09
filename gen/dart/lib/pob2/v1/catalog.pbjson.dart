// This is a generated file - do not edit.
//
// Generated from pob2/v1/catalog.proto.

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

@$core.Deprecated('Use catalogEntryDescriptor instead')
const CatalogEntry$json = {
  '1': 'CatalogEntry',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'id', '3': 2, '4': 1, '5': 9, '10': 'id'},
    {'1': 'name', '3': 3, '4': 1, '5': 9, '10': 'name'},
    {'1': 'aliases', '3': 4, '4': 3, '5': 9, '10': 'aliases'},
    {'1': 'levels', '3': 5, '4': 3, '5': 5, '10': 'levels'},
    {'1': 'qualities', '3': 6, '4': 3, '5': 5, '10': 'qualities'},
    {'1': 'modes', '3': 7, '4': 3, '5': 9, '10': 'modes'},
    {'1': 'support', '3': 8, '4': 1, '5': 8, '10': 'support'},
    {'1': 'family', '3': 9, '4': 1, '5': 9, '10': 'family'},
    {'1': 'slots', '3': 10, '4': 3, '5': 9, '10': 'slots'},
    {'1': 'class_ids', '3': 11, '4': 3, '5': 5, '10': 'classIds'},
    {'1': 'coverage', '3': 12, '4': 3, '5': 9, '10': 'coverage'},
    {'1': 'attribute_choice', '3': 13, '4': 1, '5': 8, '10': 'attributeChoice'},
  ],
};

/// Descriptor for `CatalogEntry`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List catalogEntryDescriptor = $convert.base64Decode(
    'CgxDYXRhbG9nRW50cnkSEgoEa2luZBgBIAEoCVIEa2luZBIOCgJpZBgCIAEoCVICaWQSEgoEbm'
    'FtZRgDIAEoCVIEbmFtZRIYCgdhbGlhc2VzGAQgAygJUgdhbGlhc2VzEhYKBmxldmVscxgFIAMo'
    'BVIGbGV2ZWxzEhwKCXF1YWxpdGllcxgGIAMoBVIJcXVhbGl0aWVzEhQKBW1vZGVzGAcgAygJUg'
    'Vtb2RlcxIYCgdzdXBwb3J0GAggASgIUgdzdXBwb3J0EhYKBmZhbWlseRgJIAEoCVIGZmFtaWx5'
    'EhQKBXNsb3RzGAogAygJUgVzbG90cxIbCgljbGFzc19pZHMYCyADKAVSCGNsYXNzSWRzEhoKCG'
    'NvdmVyYWdlGAwgAygJUghjb3ZlcmFnZRIpChBhdHRyaWJ1dGVfY2hvaWNlGA0gASgIUg9hdHRy'
    'aWJ1dGVDaG9pY2U=');

@$core.Deprecated('Use getCatalogRequestDescriptor instead')
const GetCatalogRequest$json = {
  '1': 'GetCatalogRequest',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'query', '3': 2, '4': 1, '5': 9, '10': 'query'},
    {'1': 'offset', '3': 3, '4': 1, '5': 5, '10': 'offset'},
    {'1': 'limit', '3': 4, '4': 1, '5': 5, '10': 'limit'},
  ],
};

/// Descriptor for `GetCatalogRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getCatalogRequestDescriptor = $convert.base64Decode(
    'ChFHZXRDYXRhbG9nUmVxdWVzdBISCgRraW5kGAEgASgJUgRraW5kEhQKBXF1ZXJ5GAIgASgJUg'
    'VxdWVyeRIWCgZvZmZzZXQYAyABKAVSBm9mZnNldBIUCgVsaW1pdBgEIAEoBVIFbGltaXQ=');

@$core.Deprecated('Use getCatalogResponseDescriptor instead')
const GetCatalogResponse$json = {
  '1': 'GetCatalogResponse',
  '2': [
    {'1': 'data_id', '3': 1, '4': 1, '5': 9, '10': 'dataId'},
    {'1': 'data_sha256', '3': 2, '4': 1, '5': 9, '10': 'dataSha256'},
    {'1': 'pob_commit', '3': 3, '4': 1, '5': 9, '10': 'pobCommit'},
    {'1': 'tree_version', '3': 4, '4': 1, '5': 9, '10': 'treeVersion'},
    {'1': 'kind', '3': 5, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'query', '3': 6, '4': 1, '5': 9, '10': 'query'},
    {'1': 'offset', '3': 7, '4': 1, '5': 5, '10': 'offset'},
    {'1': 'limit', '3': 8, '4': 1, '5': 5, '10': 'limit'},
    {'1': 'total', '3': 9, '4': 1, '5': 5, '10': 'total'},
    {
      '1': 'entries',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.pob2.v1.CatalogEntry',
      '10': 'entries'
    },
  ],
};

/// Descriptor for `GetCatalogResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getCatalogResponseDescriptor = $convert.base64Decode(
    'ChJHZXRDYXRhbG9nUmVzcG9uc2USFwoHZGF0YV9pZBgBIAEoCVIGZGF0YUlkEh8KC2RhdGFfc2'
    'hhMjU2GAIgASgJUgpkYXRhU2hhMjU2Eh0KCnBvYl9jb21taXQYAyABKAlSCXBvYkNvbW1pdBIh'
    'Cgx0cmVlX3ZlcnNpb24YBCABKAlSC3RyZWVWZXJzaW9uEhIKBGtpbmQYBSABKAlSBGtpbmQSFA'
    'oFcXVlcnkYBiABKAlSBXF1ZXJ5EhYKBm9mZnNldBgHIAEoBVIGb2Zmc2V0EhQKBWxpbWl0GAgg'
    'ASgFUgVsaW1pdBIUCgV0b3RhbBgJIAEoBVIFdG90YWwSLwoHZW50cmllcxgKIAMoCzIVLnBvYj'
    'IudjEuQ2F0YWxvZ0VudHJ5UgdlbnRyaWVz');

@$core.Deprecated('Use getCompatibleSupportsRequestDescriptor instead')
const GetCompatibleSupportsRequest$json = {
  '1': 'GetCompatibleSupportsRequest',
  '2': [
    {'1': 'session_id', '3': 1, '4': 1, '5': 9, '10': 'sessionId'},
    {
      '1': 'expected_revision',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'expectedRevision'
    },
    {'1': 'group_id', '3': 3, '4': 1, '5': 13, '10': 'groupId'},
    {'1': 'target_index', '3': 4, '4': 1, '5': 13, '10': 'targetIndex'},
    {'1': 'support_id', '3': 5, '4': 1, '5': 9, '10': 'supportId'},
  ],
};

/// Descriptor for `GetCompatibleSupportsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getCompatibleSupportsRequestDescriptor = $convert.base64Decode(
    'ChxHZXRDb21wYXRpYmxlU3VwcG9ydHNSZXF1ZXN0Eh0KCnNlc3Npb25faWQYASABKAlSCXNlc3'
    'Npb25JZBIrChFleHBlY3RlZF9yZXZpc2lvbhgCIAEoBFIQZXhwZWN0ZWRSZXZpc2lvbhIZCghn'
    'cm91cF9pZBgDIAEoDVIHZ3JvdXBJZBIhCgx0YXJnZXRfaW5kZXgYBCABKA1SC3RhcmdldEluZG'
    'V4Eh0KCnN1cHBvcnRfaWQYBSABKAlSCXN1cHBvcnRJZA==');

@$core.Deprecated('Use getCompatibleSupportsResponseDescriptor instead')
const GetCompatibleSupportsResponse$json = {
  '1': 'GetCompatibleSupportsResponse',
  '2': [
    {'1': 'revision', '3': 1, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'group_id', '3': 2, '4': 1, '5': 13, '10': 'groupId'},
    {'1': 'target_index', '3': 3, '4': 1, '5': 13, '10': 'targetIndex'},
    {'1': 'effect_id', '3': 4, '4': 1, '5': 9, '10': 'effectId'},
    {'1': 'scope', '3': 5, '4': 1, '5': 9, '10': 'scope'},
    {'1': 'support_ids', '3': 6, '4': 3, '5': 9, '10': 'supportIds'},
    {
      '1': 'existing_support_ids',
      '3': 7,
      '4': 3,
      '5': 9,
      '10': 'existingSupportIds'
    },
    {
      '1': 'candidate',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.SupportEligibility',
      '10': 'candidate'
    },
    {
      '1': 'sockets',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.SupportSockets',
      '10': 'sockets'
    },
  ],
};

/// Descriptor for `GetCompatibleSupportsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getCompatibleSupportsResponseDescriptor = $convert.base64Decode(
    'Ch1HZXRDb21wYXRpYmxlU3VwcG9ydHNSZXNwb25zZRIaCghyZXZpc2lvbhgBIAEoBFIIcmV2aX'
    'Npb24SGQoIZ3JvdXBfaWQYAiABKA1SB2dyb3VwSWQSIQoMdGFyZ2V0X2luZGV4GAMgASgNUgt0'
    'YXJnZXRJbmRleBIbCgllZmZlY3RfaWQYBCABKAlSCGVmZmVjdElkEhQKBXNjb3BlGAUgASgJUg'
    'VzY29wZRIfCgtzdXBwb3J0X2lkcxgGIAMoCVIKc3VwcG9ydElkcxIwChRleGlzdGluZ19zdXBw'
    'b3J0X2lkcxgHIAMoCVISZXhpc3RpbmdTdXBwb3J0SWRzEjkKCWNhbmRpZGF0ZRgIIAEoCzIbLn'
    'BvYjIudjEuU3VwcG9ydEVsaWdpYmlsaXR5UgljYW5kaWRhdGUSMQoHc29ja2V0cxgJIAEoCzIX'
    'LnBvYjIudjEuU3VwcG9ydFNvY2tldHNSB3NvY2tldHM=');

@$core.Deprecated('Use supportSocketsDescriptor instead')
const SupportSockets$json = {
  '1': 'SupportSockets',
  '2': [
    {'1': 'support_count', '3': 1, '4': 1, '5': 13, '10': 'supportCount'},
    {
      '1': 'enabled_support_count',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'enabledSupportCount'
    },
    {'1': 'supports_allowed', '3': 3, '4': 1, '5': 8, '10': 'supportsAllowed'},
    {'1': 'max_support_gems', '3': 4, '4': 1, '5': 13, '10': 'maxSupportGems'},
    {
      '1': 'capacity',
      '3': 5,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'capacity',
      '17': true
    },
  ],
  '8': [
    {'1': '_capacity'},
  ],
};

/// Descriptor for `SupportSockets`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List supportSocketsDescriptor = $convert.base64Decode(
    'Cg5TdXBwb3J0U29ja2V0cxIjCg1zdXBwb3J0X2NvdW50GAEgASgNUgxzdXBwb3J0Q291bnQSMg'
    'oVZW5hYmxlZF9zdXBwb3J0X2NvdW50GAIgASgNUhNlbmFibGVkU3VwcG9ydENvdW50EikKEHN1'
    'cHBvcnRzX2FsbG93ZWQYAyABKAhSD3N1cHBvcnRzQWxsb3dlZBIoChBtYXhfc3VwcG9ydF9nZW'
    '1zGAQgASgNUg5tYXhTdXBwb3J0R2VtcxIfCghjYXBhY2l0eRgFIAEoDUgAUghjYXBhY2l0eYgB'
    'AUILCglfY2FwYWNpdHk=');

@$core.Deprecated('Use supportEligibilityDescriptor instead')
const SupportEligibility$json = {
  '1': 'SupportEligibility',
  '2': [
    {'1': 'support_id', '3': 1, '4': 1, '5': 9, '10': 'supportId'},
    {'1': 'compatible', '3': 2, '4': 1, '5': 8, '10': 'compatible'},
    {'1': 'reason_code', '3': 3, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'reason', '3': 4, '4': 1, '5': 9, '10': 'reason'},
  ],
};

/// Descriptor for `SupportEligibility`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List supportEligibilityDescriptor = $convert.base64Decode(
    'ChJTdXBwb3J0RWxpZ2liaWxpdHkSHQoKc3VwcG9ydF9pZBgBIAEoCVIJc3VwcG9ydElkEh4KCm'
    'NvbXBhdGlibGUYAiABKAhSCmNvbXBhdGlibGUSHwoLcmVhc29uX2NvZGUYAyABKAlSCnJlYXNv'
    'bkNvZGUSFgoGcmVhc29uGAQgASgJUgZyZWFzb24=');

@$core.Deprecated('Use compareSupportsRequestDescriptor instead')
const CompareSupportsRequest$json = {
  '1': 'CompareSupportsRequest',
  '2': [
    {'1': 'session_id', '3': 1, '4': 1, '5': 9, '10': 'sessionId'},
    {
      '1': 'expected_revision',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'expectedRevision'
    },
    {'1': 'group_id', '3': 3, '4': 1, '5': 13, '10': 'groupId'},
    {
      '1': 'gems',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.pob2.v1.SkillGroupGem',
      '10': 'gems'
    },
    {'1': 'target_index', '3': 5, '4': 1, '5': 13, '10': 'targetIndex'},
    {'1': 'support_ids', '3': 6, '4': 3, '5': 9, '10': 'supportIds'},
  ],
};

/// Descriptor for `CompareSupportsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List compareSupportsRequestDescriptor = $convert.base64Decode(
    'ChZDb21wYXJlU3VwcG9ydHNSZXF1ZXN0Eh0KCnNlc3Npb25faWQYASABKAlSCXNlc3Npb25JZB'
    'IrChFleHBlY3RlZF9yZXZpc2lvbhgCIAEoBFIQZXhwZWN0ZWRSZXZpc2lvbhIZCghncm91cF9p'
    'ZBgDIAEoDVIHZ3JvdXBJZBIqCgRnZW1zGAQgAygLMhYucG9iMi52MS5Ta2lsbEdyb3VwR2VtUg'
    'RnZW1zEiEKDHRhcmdldF9pbmRleBgFIAEoDVILdGFyZ2V0SW5kZXgSHwoLc3VwcG9ydF9pZHMY'
    'BiADKAlSCnN1cHBvcnRJZHM=');

@$core.Deprecated('Use compareSupportsResponseDescriptor instead')
const CompareSupportsResponse$json = {
  '1': 'CompareSupportsResponse',
  '2': [
    {'1': 'revision', '3': 1, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'xml_sha256', '3': 2, '4': 1, '5': 9, '10': 'xmlSha256'},
    {'1': 'effect_id', '3': 3, '4': 1, '5': 9, '10': 'effectId'},
    {
      '1': 'before_dps',
      '3': 4,
      '4': 1,
      '5': 1,
      '9': 0,
      '10': 'beforeDps',
      '17': true
    },
    {
      '1': 'results',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.pob2.v1.SupportComparisonVariant',
      '10': 'results'
    },
  ],
  '8': [
    {'1': '_before_dps'},
  ],
};

/// Descriptor for `CompareSupportsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List compareSupportsResponseDescriptor = $convert.base64Decode(
    'ChdDb21wYXJlU3VwcG9ydHNSZXNwb25zZRIaCghyZXZpc2lvbhgBIAEoBFIIcmV2aXNpb24SHQ'
    'oKeG1sX3NoYTI1NhgCIAEoCVIJeG1sU2hhMjU2EhsKCWVmZmVjdF9pZBgDIAEoCVIIZWZmZWN0'
    'SWQSIgoKYmVmb3JlX2RwcxgEIAEoAUgAUgliZWZvcmVEcHOIAQESOwoHcmVzdWx0cxgFIAMoCz'
    'IhLnBvYjIudjEuU3VwcG9ydENvbXBhcmlzb25WYXJpYW50UgdyZXN1bHRzQg0KC19iZWZvcmVf'
    'ZHBz');

@$core.Deprecated('Use supportComparisonVariantDescriptor instead')
const SupportComparisonVariant$json = {
  '1': 'SupportComparisonVariant',
  '2': [
    {'1': 'support_id', '3': 1, '4': 1, '5': 9, '10': 'supportId'},
    {
      '1': 'metrics',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.SupportComparisonMetrics',
      '9': 0,
      '10': 'metrics'
    },
    {
      '1': 'error',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.SupportComparisonFailure',
      '9': 0,
      '10': 'error'
    },
  ],
  '8': [
    {'1': 'outcome'},
  ],
};

/// Descriptor for `SupportComparisonVariant`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List supportComparisonVariantDescriptor = $convert.base64Decode(
    'ChhTdXBwb3J0Q29tcGFyaXNvblZhcmlhbnQSHQoKc3VwcG9ydF9pZBgBIAEoCVIJc3VwcG9ydE'
    'lkEj0KB21ldHJpY3MYAiABKAsyIS5wb2IyLnYxLlN1cHBvcnRDb21wYXJpc29uTWV0cmljc0gA'
    'UgdtZXRyaWNzEjkKBWVycm9yGAMgASgLMiEucG9iMi52MS5TdXBwb3J0Q29tcGFyaXNvbkZhaW'
    'x1cmVIAFIFZXJyb3JCCQoHb3V0Y29tZQ==');

@$core.Deprecated('Use supportComparisonMetricsDescriptor instead')
const SupportComparisonMetrics$json = {
  '1': 'SupportComparisonMetrics',
  '2': [
    {
      '1': 'after_dps',
      '3': 1,
      '4': 1,
      '5': 1,
      '9': 0,
      '10': 'afterDps',
      '17': true
    },
    {
      '1': 'delta_dps',
      '3': 2,
      '4': 1,
      '5': 1,
      '9': 1,
      '10': 'deltaDps',
      '17': true
    },
    {'1': 'warnings', '3': 3, '4': 3, '5': 9, '10': 'warnings'},
  ],
  '8': [
    {'1': '_after_dps'},
    {'1': '_delta_dps'},
  ],
};

/// Descriptor for `SupportComparisonMetrics`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List supportComparisonMetricsDescriptor = $convert.base64Decode(
    'ChhTdXBwb3J0Q29tcGFyaXNvbk1ldHJpY3MSIAoJYWZ0ZXJfZHBzGAEgASgBSABSCGFmdGVyRH'
    'BziAEBEiAKCWRlbHRhX2RwcxgCIAEoAUgBUghkZWx0YURwc4gBARIaCgh3YXJuaW5ncxgDIAMo'
    'CVIId2FybmluZ3NCDAoKX2FmdGVyX2Rwc0IMCgpfZGVsdGFfZHBz');

@$core.Deprecated('Use supportComparisonFailureDescriptor instead')
const SupportComparisonFailure$json = {
  '1': 'SupportComparisonFailure',
  '2': [
    {'1': 'code', '3': 1, '4': 1, '5': 9, '10': 'code'},
    {'1': 'message', '3': 2, '4': 1, '5': 9, '10': 'message'},
  ],
};

/// Descriptor for `SupportComparisonFailure`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List supportComparisonFailureDescriptor =
    $convert.base64Decode(
        'ChhTdXBwb3J0Q29tcGFyaXNvbkZhaWx1cmUSEgoEY29kZRgBIAEoCVIEY29kZRIYCgdtZXNzYW'
        'dlGAIgASgJUgdtZXNzYWdl');

@$core.Deprecated('Use previewSupportRequestDescriptor instead')
const PreviewSupportRequest$json = {
  '1': 'PreviewSupportRequest',
  '2': [
    {'1': 'session_id', '3': 1, '4': 1, '5': 9, '10': 'sessionId'},
    {
      '1': 'expected_revision',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'expectedRevision'
    },
    {'1': 'support_id', '3': 3, '4': 1, '5': 9, '10': 'supportId'},
    {'1': 'level', '3': 4, '4': 1, '5': 5, '10': 'level'},
    {'1': 'quality', '3': 5, '4': 1, '5': 5, '10': 'quality'},
  ],
};

/// Descriptor for `PreviewSupportRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewSupportRequestDescriptor = $convert.base64Decode(
    'ChVQcmV2aWV3U3VwcG9ydFJlcXVlc3QSHQoKc2Vzc2lvbl9pZBgBIAEoCVIJc2Vzc2lvbklkEi'
    'sKEWV4cGVjdGVkX3JldmlzaW9uGAIgASgEUhBleHBlY3RlZFJldmlzaW9uEh0KCnN1cHBvcnRf'
    'aWQYAyABKAlSCXN1cHBvcnRJZBIUCgVsZXZlbBgEIAEoBVIFbGV2ZWwSGAoHcXVhbGl0eRgFIA'
    'EoBVIHcXVhbGl0eQ==');

@$core.Deprecated('Use previewSupportResponseDescriptor instead')
const PreviewSupportResponse$json = {
  '1': 'PreviewSupportResponse',
  '2': [
    {'1': 'session_id', '3': 1, '4': 1, '5': 9, '10': 'sessionId'},
    {'1': 'revision', '3': 2, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'group_id', '3': 3, '4': 1, '5': 5, '10': 'groupId'},
    {
      '1': 'support',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.CatalogEntry',
      '10': 'support'
    },
    {'1': 'compatible', '3': 5, '4': 1, '5': 8, '10': 'compatible'},
    {'1': 'status', '3': 6, '4': 1, '5': 9, '10': 'status'},
    {
      '1': 'comparison',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.pob2.v1.BuildComparison',
      '10': 'comparison'
    },
  ],
};

/// Descriptor for `PreviewSupportResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewSupportResponseDescriptor = $convert.base64Decode(
    'ChZQcmV2aWV3U3VwcG9ydFJlc3BvbnNlEh0KCnNlc3Npb25faWQYASABKAlSCXNlc3Npb25JZB'
    'IaCghyZXZpc2lvbhgCIAEoBFIIcmV2aXNpb24SGQoIZ3JvdXBfaWQYAyABKAVSB2dyb3VwSWQS'
    'LwoHc3VwcG9ydBgEIAEoCzIVLnBvYjIudjEuQ2F0YWxvZ0VudHJ5UgdzdXBwb3J0Eh4KCmNvbX'
    'BhdGlibGUYBSABKAhSCmNvbXBhdGlibGUSFgoGc3RhdHVzGAYgASgJUgZzdGF0dXMSOAoKY29t'
    'cGFyaXNvbhgHIAEoCzIYLnBvYjIudjEuQnVpbGRDb21wYXJpc29uUgpjb21wYXJpc29u');
