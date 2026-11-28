import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/data/reasons/reasons_repository.dart';
import 'package:gungnir_vpn/domain/reason_entry.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('ReasonsRepository (gungnir_api package asset)', () {
    test('loads all 18 canonical reason codes from package asset idempotently',
        () async {
      final ReasonsRepository repo = ReasonsRepository();
      expect(repo.isLoaded, isFalse);

      await repo.load();
      expect(repo.isLoaded, isTrue);
      expect(repo.hasAllCanonicalCodes, isTrue);
      expect(repo.entries.length, 18);

      // Idempotency: calling load() again preserves loaded catalog.
      await repo.load();
      expect(repo.entries.length, 18);

      final ReasonEntry subFetchFail =
          repo.resolve(pb.ReasonCode.REASON_CODE_SUB_FETCH_FAIL);
      expect(subFetchFail.code, 'SUB_FETCH_FAIL');
      expect(subFetchFail.severity, ReasonSeverity.inlineNotice);
      expect(subFetchFail.isFallback, isFalse);

      final ReasonEntry rollbackApplied =
          repo.resolve(pb.ReasonCode.REASON_CODE_ROLLBACK_APPLIED);
      expect(rollbackApplied.code, 'ROLLBACK_APPLIED');
      expect(rollbackApplied.severity, ReasonSeverity.inlineNotice);

      final ReasonEntry hwidLimit =
          repo.resolve(pb.ReasonCode.REASON_CODE_HWID_LIMIT);
      expect(hwidLimit.code, 'HWID_LIMIT');
      expect(hwidLimit.severity, ReasonSeverity.reasonCard);
      expect(hwidLimit.action, isNotEmpty);

      for (final pb.ReasonCode code in pb.ReasonCode.values) {
        if (code == pb.ReasonCode.REASON_CODE_UNSPECIFIED) {
          continue;
        }
        final ReasonEntry entry = repo.resolve(code);
        expect(entry.isFallback, isFalse, reason: 'Missing ${code.name}');
        expect(entry.title, isNotEmpty);
      }
    });

    test('degrades safely for UNSPECIFIED and unknown enum integers', () async {
      final ReasonsRepository repo = ReasonsRepository();
      await repo.load();

      final ReasonEntry unspecified =
          repo.resolve(pb.ReasonCode.REASON_CODE_UNSPECIFIED);
      expect(unspecified.isFallback, isTrue);
      expect(unspecified.title, isNotEmpty);

      final ReasonEntry unknown = repo.resolveRawInt(999);
      expect(unknown.isFallback, isTrue);
      expect(unknown.code, 'UNSPECIFIED');

      expect(reasonKeyToCode('HWID_LIMIT'), pb.ReasonCode.REASON_CODE_HWID_LIMIT);
      expect(
        reasonKeyToCode('FUTURE_UNKNOWN_REASON'),
        pb.ReasonCode.REASON_CODE_UNSPECIFIED,
      );
    });

    test('rejects malformed reasons JSON cleanly', () {
      final ReasonsRepository repo = ReasonsRepository();
      expect(
        () => repo.loadFromJsonString('[]'),
        throwsA(isA<FormatException>()),
      );
      expect(
        () => repo.loadFromJsonString('{"schemaVersion": 1}'),
        throwsA(isA<FormatException>()),
      );
    });
  });
}
