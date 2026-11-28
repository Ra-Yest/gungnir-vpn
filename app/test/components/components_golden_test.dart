import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/ui/components/components.dart';

import 'test_harness.dart';

Widget _buildShowcase({required double textScale}) {
  return Padding(
    padding: const EdgeInsets.all(AppTokens.space16),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        const Center(
          child: ConnectOrb(
            state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            size: 160,
          ),
        ),
        const SizedBox(height: AppTokens.space12),
        StatusHeader(
          title: 'VPN включён',
          countryFlag: '🇫🇮',
          locationName: 'Helsinki',
          latencyMs: 42,
          exitIp: '95.142.33.12',
          streamerMode: true,
          onToggleStreamerMode: () {},
        ),
        const SizedBox(height: AppTokens.space12),
        Center(
          child: NodeChip(
            countryFlag: '🇫🇮',
            name: 'Helsinki #1',
            isAuto: true,
            latencyMs: 42,
            onTap: () {},
          ),
        ),
        const SizedBox(height: AppTokens.space12),
        const SpeedTilePair(
          vpnDownBytesPerSec: 2202009,
          vpnUpBytesPerSec: 314572,
          directDownBytesPerSec: 12000,
          directUpBytesPerSec: 4000,
        ),
        const SizedBox(height: AppTokens.space12),
        UsageBar(
          uploadBytes: 1073741824,
          downloadBytes: 4294967296,
          totalBytes: 10737418240,
          isExpired: false,
          daysRemaining: 0,
          hoursRemaining: 11,
          usagePercent: 50,
          showRenewButton: true,
          onRenew: () {},
        ),
        const SizedBox(height: AppTokens.space12),
        const UsageBar(
          uploadBytes: 5368709120,
          downloadBytes: 21474836480,
          totalBytes: 0,
          isExpired: false,
          daysRemaining: 30,
          isUnlimited: true,
          showRenewButton: false,
        ),
        const SizedBox(height: AppTokens.space12),
        AnnounceBanner(
          text: 'Плановые работы завершены, доступность восстановлена.',
          sha256Hash: 'abc123',
          onDismiss: (_) {},
        ),
        const SizedBox(height: AppTokens.space12),
        InlineNotice(
          title: 'Не удалось обновить подписку',
          hint: 'Используется сохранённая копия',
          actionLabel: 'Повторить',
          onAction: () {},
        ),
        const SizedBox(height: AppTokens.space12),
        ReasonCard(
          title: 'Достигнут лимит устройств',
          hint: 'Освободите слот в кабинете',
          actionLabel: 'Открыть кабинет',
          onAction: () {},
          onDetails: () {},
          deviceModel: 'Desktop-PC',
          deviceOs: 'Windows 11',
          maskedHwid: 'WIN-9a8b••••EF90',
        ),
        const SizedBox(height: AppTokens.space12),
        const LeakCard(
          countryFlag: '🇫🇮',
          countryName: 'Finland',
          exitIp: '95.142.33.12',
          previousExitIp: '178.44.10.2',
          dnsResolver: 'DoH Cloudflare',
          streamerMode: true,
        ),
        const SizedBox(height: AppTokens.space12),
        Timeline(
          items: <TimelineItem>[
            TimelineItem(
              id: 1,
              timestamp: DateTime(2026, 11, 28, 9, 5, 3),
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              title: 'VPN включён',
              summary: 'Подключено к Helsinki',
            ),
            TimelineItem(
              id: 2,
              timestamp: DateTime(2026, 11, 28, 9, 6, 12),
              state: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
              title: 'Связь нестабильна',
              reasonLabel: 'NODE_STALL_16KB',
            ),
          ],
        ),
        const SizedBox(height: AppTokens.space12),
        StepList(
          isRunning: true,
          totalElapsed: const Duration(milliseconds: 1620),
          onCancel: () {},
          items: const <StepListItem>[
            StepListItem(
              id: 'net',
              title: 'Сеть',
              status: pb.StepStatus.STEP_STATUS_PASSED,
              elapsed: Duration(milliseconds: 120),
            ),
            StepListItem(
              id: 'dns',
              title: 'DNS',
              status: pb.StepStatus.STEP_STATUS_RUNNING,
              elapsed: Duration(milliseconds: 1500),
            ),
          ],
        ),
        const SizedBox(height: AppTokens.space12),
        ConfirmSheet(
          title: 'Сбросить HWID?',
          message: 'Будет создан новый идентификатор устройства.',
          warningText: 'В Remnawave новый X-HWID займёт новый слот.',
          onConfirm: () {},
          onCancel: () {},
        ),
        const SizedBox(height: AppTokens.space12),
        EmptyState(
          icon: Icons.wifi_off_outlined,
          title: 'Нет подключения',
          subtitle: 'Проверьте сеть и повторите попытку',
          actionLabel: 'Повторить',
          onAction: () {},
        ),
        const SizedBox(height: AppTokens.space12),
        const SkeletonCard(),
      ],
    ),
  );
}

void main() {
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('Component Goldens', () {
    testWidgets('ConnectOrb states golden', (WidgetTester tester) async {
      const Size size = Size(680, 200);
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        buildComponentTestApp(
          disableAnimations: true,
          viewportSize: size,
          child: const Center(
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceEvenly,
              children: <Widget>[
                ConnectOrb(
                  state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                  size: 120,
                ),
                ConnectOrb(
                  state: pb.ConnectionState.CONNECTION_STATE_STARTING,
                  size: 120,
                ),
                ConnectOrb(
                  state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
                  size: 120,
                ),
                ConnectOrb(
                  state: pb.ConnectionState.CONNECTION_STATE_DEGRADED,
                  size: 120,
                ),
                ConnectOrb(
                  state: pb.ConnectionState.CONNECTION_STATE_ATTENTION,
                  size: 120,
                ),
              ],
            ),
          ),
        ),
      );
      await tester.pump();

      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/connect_orb_states.png'),
      );
    });

    for (final double scale in <double>[1.0, 1.3]) {
      testWidgets('14 components showcase golden at ${scale}x text scale', (
        WidgetTester tester,
      ) async {
        const Size size = Size(420, 2650);
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        await tester.pumpWidget(
          buildComponentTestApp(
            textScale: scale,
            disableAnimations: true,
            viewportSize: size,
            child: SingleChildScrollView(
              child: _buildShowcase(textScale: scale),
            ),
          ),
        );
        await tester.pump();

        final String suffix = scale == 1.0 ? '1_0' : '1_3';
        await expectLater(
          find.byType(MaterialApp),
          matchesGoldenFile('goldens/components_showcase_$suffix.png'),
        );
      });
    }
  });
}
