import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/ui/components/components.dart';

import 'test_harness.dart';

void main() {
  setUpAll(() async {
    await loadDeterministicTestFonts();
  });

  group('ConnectOrb', () {
    testWidgets('uses RepaintBoundary + CustomPaint and exposes Semantics customActions', (
      WidgetTester tester,
    ) async {
      int taps = 0;
      int longPresses = 0;

      final SemanticsHandle semanticsHandle = tester.ensureSemantics();
      try {
        await tester.pumpWidget(
          buildComponentTestApp(
            child: Center(
              child: ConnectOrb(
                state: pb.ConnectionState.CONNECTION_STATE_IDLE,
                onTap: () => taps++,
                onLongPress: () => longPresses++,
              ),
            ),
          ),
        );

        final Finder orbFinder = find.byType(ConnectOrb);
        expect(orbFinder, findsOneWidget);
        expect(
          find.descendant(of: orbFinder, matching: find.byType(RepaintBoundary)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: orbFinder, matching: find.byType(CustomPaint)),
          findsOneWidget,
        );
        expect(tester.getSize(orbFinder), const Size(220, 220));
        expectMinTouchTarget(tester, orbFinder);

        final ConnectOrbState state = tester.state<ConnectOrbState>(orbFinder);
        expect(state.isAnimatingForTest, isFalse);

        final SemanticsNode node = tester.getSemantics(orbFinder);
        final SemanticsData data = node.getSemanticsData();
        expect(data.customSemanticsActionIds, isNotNull);
        expect(data.customSemanticsActionIds!.length, 2);

        await tester.tap(orbFinder);
        await tester.longPress(orbFinder);
        expect(taps, 1);
        expect(longPresses, 1);
      } finally {
        semanticsHandle.dispose();
      }
    });

    testWidgets('stops breathing animation after 10 seconds in ConnectedVerified', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
            ),
          ),
        ),
      );

      final ConnectOrbState state =
          tester.state<ConnectOrbState>(find.byType(ConnectOrb));
      expect(state.isAnimatingForTest, isTrue);

      await tester.pump(const Duration(seconds: 5));
      expect(state.isAnimatingForTest, isTrue);

      await tester.pump(const Duration(seconds: 5));
      await tester.pump();
      expect(state.isAnimatingForTest, isFalse);
    });

    testWidgets('pauses animation when unfocused, hidden, paused, or reduceMotion', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              isFocused: true,
              isHidden: false,
            ),
          ),
        ),
      );
      final ConnectOrbState state =
          tester.state<ConnectOrbState>(find.byType(ConnectOrb));
      expect(state.isAnimatingForTest, isTrue);

      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              isFocused: false,
            ),
          ),
        ),
      );
      expect(state.isAnimatingForTest, isFalse);

      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              isFocused: true,
              isHidden: true,
            ),
          ),
        ),
      );
      expect(state.isAnimatingForTest, isFalse);

      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_CONNECTED_VERIFIED,
              isFocused: true,
              isHidden: false,
            ),
          ),
        ),
      );
      expect(state.isAnimatingForTest, isTrue);

      addTearDown(
        () => tester.binding.handleAppLifecycleStateChanged(
          AppLifecycleState.resumed,
        ),
      );
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      expect(state.isAnimatingForTest, isFalse);

      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      expect(state.isAnimatingForTest, isTrue);

      await tester.pumpWidget(
        buildComponentTestApp(
          disableAnimations: true,
          child: const Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_STARTING,
            ),
          ),
        ),
      );
      expect(
        tester
            .state<ConnectOrbState>(find.byType(ConnectOrb))
            .isAnimatingForTest,
        isFalse,
      );
    });

    testWidgets('renders every canonical ConnectionState without errors', (
      WidgetTester tester,
    ) async {
      for (final pb.ConnectionState fsmState in pb.ConnectionState.values) {
        await tester.pumpWidget(
          buildComponentTestApp(
            child: Center(
              child: ConnectOrb(
                state: fsmState,
                probeCompleted: 2,
                probeTotal: 5,
              ),
            ),
          ),
        );
        await tester.pump(const Duration(milliseconds: 50));
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('activates onTab + Enter and Space keyboard shortcuts', (
      WidgetTester tester,
    ) async {
      int taps = 0;

      await tester.pumpWidget(
        buildComponentTestApp(
          child: Center(
            child: ConnectOrb(
              state: pb.ConnectionState.CONNECTION_STATE_IDLE,
              onTap: () => taps++,
            ),
          ),
        ),
      );

      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();
      expect(FocusManager.instance.primaryFocus, isNotNull);

      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      await tester.pump();
      expect(taps, 1);

      await tester.sendKeyEvent(LogicalKeyboardKey.space);
      await tester.pump();
      expect(taps, 2);
    });
  });

  group('StatusHeader, NodeChip, LatencyChip, SpeedTile', () {
    testWidgets('StatusHeader toggles Streamer Mode and masks IP', (
      WidgetTester tester,
    ) async {
      bool streamer = false;
      await tester.pumpWidget(
        StatefulBuilder(
          builder: (BuildContext context, StateSetter setState) {
            return buildComponentTestApp(
              child: Center(
                child: StatusHeader(
                  title: 'VPN включён',
                  countryFlag: '🇫🇮',
                  locationName: 'Helsinki',
                  latencyMs: 42,
                  exitIp: '95.142.33.12',
                  streamerMode: streamer,
                  showGeoAttribution: true,
                  onToggleStreamerMode: () =>
                      setState(() => streamer = !streamer),
                ),
              ),
            );
          },
        ),
      );

      expect(find.text('VPN включён'), findsOneWidget);
      expect(find.textContaining('95.142.33.12'), findsOneWidget);
      expect(find.text('по данным геолокации'), findsOneWidget);

      final Finder toggleFinder = find.byType(InkWell);
      expectMinTouchTarget(tester, toggleFinder);

      await tester.tap(toggleFinder);
      await tester.pump();
      expect(find.textContaining('95.•••.•••.•••'), findsOneWidget);
      expect(find.textContaining('95.142.33.12'), findsNothing);
    });

    testWidgets('NodeChip shows server and meets 48x48 hit target', (
      WidgetTester tester,
    ) async {
      int tapped = 0;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: Center(
            child: NodeChip(
              countryFlag: '🇫🇮',
              name: 'Helsinki #1',
              isAuto: true,
              latencyMs: 42,
              onTap: () => tapped++,
            ),
          ),
        ),
      );

      expect(find.text('Авто · Helsinki #1'), findsOneWidget);
      expect(find.text('42 мс'), findsOneWidget);
      expectMinTouchTarget(tester, find.byType(NodeChip));

      await tester.tap(find.byType(NodeChip));
      expect(tapped, 1);
    });

    testWidgets('LatencyChip applies <80, <200, >=200 thresholds and fallback', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Row(
            children: <Widget>[
              LatencyChip(latencyMs: 42),
              LatencyChip(latencyMs: 140),
              LatencyChip(latencyMs: 260),
              LatencyChip(latencyMs: null),
            ],
          ),
        ),
      );

      expect(tester.widget<Text>(find.text('42 мс')).style?.color,
          AppTokens.accentText);
      expect(tester.widget<Text>(find.text('140 мс')).style?.color,
          AppTokens.warnText);
      expect(tester.widget<Text>(find.text('260 мс')).style?.color,
          AppTokens.danger);
      expect(
          tester.widget<Text>(find.text('—')).style?.color, AppTokens.textDim);
    });

    testWidgets('SpeedTilePair renders VPN and Direct rates with tabularFigures', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const Padding(
            padding: EdgeInsets.all(AppTokens.space16),
            child: SpeedTilePair(
              vpnDownBytesPerSec: 2202009,
              vpnUpBytesPerSec: 314572,
              directDownBytesPerSec: 51200,
              directUpBytesPerSec: 512,
            ),
          ),
        ),
      );

      expect(find.text('VPN'), findsOneWidget);
      expect(find.text('Direct'), findsOneWidget);
      expect(find.text('↓ 2.1 МБ/с'), findsOneWidget);
      expect(find.text('↑ 307.2 КБ/с'), findsOneWidget);
      expect(find.text('↓ 50.0 КБ/с'), findsOneWidget);
      expect(find.text('↑ 512 Б/с'), findsOneWidget);
    });
  });

  group('UsageBar (C-SUB-EXPIRY-VAL)', () {
    testWidgets('renders infinity symbol when totalBytes == 0', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const UsageBar(
            uploadBytes: 5368709120,
            downloadBytes: 21474836480,
            totalBytes: 0,
            isExpired: false,
            daysRemaining: 30,
            isUnlimited: true,
            showRenewButton: false,
          ),
        ),
      );

      expect(find.textContaining('∞'), findsOneWidget);
      expect(find.text('Осталось 30 дней'), findsOneWidget);
      expect(find.text('Продлить'), findsNothing);
    });

    testWidgets('renders infinity symbol when totalBytes == 0 even if isUnlimited == false', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const UsageBar(
            uploadBytes: 1073741824,
            downloadBytes: 2147483648,
            totalBytes: 0,
            isExpired: false,
            daysRemaining: 14,
            isUnlimited: false,
            showRenewButton: false,
          ),
        ),
      );

      expect(find.textContaining('∞'), findsOneWidget);
      expect(find.text('Осталось 14 дней'), findsOneWidget);
    });

    testWidgets('hides expiry countdown and renew fallback when hasExpiry == false', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const UsageBar(
            uploadBytes: 1073741824,
            downloadBytes: 4294967296,
            totalBytes: 10737418240,
            isExpired: false,
            daysRemaining: 0,
            hoursRemaining: 11,
            hasExpiry: false,
          ),
        ),
      );

      expect(find.textContaining('< 1 дн.'), findsNothing);
      expect(find.text('Подписка закончилась'), findsNothing);
      expect(find.text('Продлить'), findsNothing);

      // Explicit showRenewButton: true still takes precedence when hasExpiry == false.
      await tester.pumpWidget(
        buildComponentTestApp(
          child: UsageBar(
            uploadBytes: 1073741824,
            downloadBytes: 4294967296,
            totalBytes: 10737418240,
            isExpired: false,
            daysRemaining: 0,
            hasExpiry: false,
            showRenewButton: true,
            onRenew: () {},
          ),
        ),
      );

      expect(find.textContaining('< 1 дн.'), findsNothing);
      expect(find.widgetWithText(FilledButton, 'Продлить'), findsOneWidget);
    });

    testWidgets('renders non-expired <1 day with hours when isExpired=false and daysRemaining=0', (
      WidgetTester tester,
    ) async {
      int renewed = 0;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: UsageBar(
            uploadBytes: 1073741824,
            downloadBytes: 4294967296,
            totalBytes: 10737418240,
            isExpired: false,
            daysRemaining: 0,
            hoursRemaining: 11,
            usagePercent: 50,
            showRenewButton: true,
            onRenew: () => renewed++,
          ),
        ),
      );

      expect(find.text('< 1 дн. (11 ч)'), findsOneWidget);
      expect(find.text('Подписка закончилась'), findsNothing);
      final Finder renewBtn = find.widgetWithText(FilledButton, 'Продлить');
      expect(renewBtn, findsOneWidget);
      expectMinTouchTarget(tester, renewBtn);

      await tester.tap(renewBtn);
      expect(renewed, 1);
    });

    testWidgets('renders expired state only when isExpired=true', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(
          child: const UsageBar(
            uploadBytes: 0,
            downloadBytes: 1048576,
            totalBytes: 10737418240,
            isExpired: true,
            daysRemaining: 0,
            hoursRemaining: 0,
            onRenew: null,
          ),
        ),
      );

      expect(find.text('Подписка закончилась'), findsOneWidget);
      expect(find.text('Продлить'), findsOneWidget);
    });

    testWidgets('fill renders full AppTokens.space8 height, proportional width, and threshold colors', (
      WidgetTester tester,
    ) async {
      Future<void> pumpUsage({
        required int percent,
        bool unlimited = false,
      }) async {
        await tester.pumpWidget(
          buildComponentTestApp(
            child: SizedBox(
              width: 360,
              child: UsageBar(
                uploadBytes: 0,
                downloadBytes: unlimited ? 0 : percent * 10,
                totalBytes: unlimited ? 0 : 1000,
                isExpired: false,
                daysRemaining: 10,
                isUnlimited: unlimited,
                usagePercent: percent,
              ),
            ),
          ),
        );
      }

      final Finder trackFinder = find.descendant(
        of: find.byType(UsageBar),
        matching: find.byType(ClipRRect),
      );
      final Finder fillFinder = find.descendant(
        of: find.byType(FractionallySizedBox),
        matching: find.byType(ColoredBox),
      );

      // < 80%: accent
      await pumpUsage(percent: 50);
      final Size trackSize = tester.getSize(trackFinder);
      final Size fill50Size = tester.getSize(fillFinder);
      expect(fill50Size.height, AppTokens.space8);
      expect(fill50Size.width, closeTo(trackSize.width * 0.50, 0.01));
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.accent);

      await pumpUsage(percent: 79);
      expect(tester.getSize(fillFinder).height, AppTokens.space8);
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.accent);

      // 80–95%: warn
      await pumpUsage(percent: 80);
      final Size fill80Size = tester.getSize(fillFinder);
      expect(fill80Size.height, AppTokens.space8);
      expect(fill80Size.width, closeTo(trackSize.width * 0.80, 0.01));
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.warn);

      await pumpUsage(percent: 95);
      expect(tester.getSize(fillFinder).height, AppTokens.space8);
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.warn);

      // > 95%: danger
      await pumpUsage(percent: 96);
      final Size fill96Size = tester.getSize(fillFinder);
      expect(fill96Size.height, AppTokens.space8);
      expect(fill96Size.width, closeTo(trackSize.width * 0.96, 0.01));
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.danger);

      await pumpUsage(percent: 100);
      final Size fill100Size = tester.getSize(fillFinder);
      expect(fill100Size.height, AppTokens.space8);
      expect(fill100Size.width, closeTo(trackSize.width, 0.01));
      expect(tester.widget<ColoredBox>(fillFinder).color, AppTokens.danger);

      // Unlimited (total == 0): zero width, full track height
      await pumpUsage(percent: 0, unlimited: true);
      final Size fillUnlimitedSize = tester.getSize(fillFinder);
      expect(fillUnlimitedSize.height, AppTokens.space8);
      expect(fillUnlimitedSize.width, 0.0);
    });
  });

  group('AnnounceBanner, InlineNotice, ReasonCard, ConfirmSheet, LeakCard', () {
    testWidgets('AnnounceBanner passes SHA-256 on dismiss', (
      WidgetTester tester,
    ) async {
      String? dismissedHash;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: AnnounceBanner(
            text: 'Плановые работы на узлах в 03:00 UTC',
            sha256Hash: 'abc123sha',
            onDismiss: (String hash) => dismissedHash = hash,
          ),
        ),
      );

      expect(find.text('Плановые работы на узлах в 03:00 UTC'), findsOneWidget);
      final Finder dismissBtn = find.byType(IconButton);
      expectMinTouchTarget(tester, dismissBtn);

      await tester.tap(dismissBtn);
      expect(dismissedHash, 'abc123sha');
    });

    testWidgets('AnnounceBanner clamps >200 chars by grapheme cluster without splitting emoji', (
      WidgetTester tester,
    ) async {
      // 198 ASCII chars + 1 surrogate-pair emoji ('🚀', 2 UTF-16 code units)
      // + 1 flag emoji ('🇫🇮', 4 UTF-16 code units) + trailing 'bc' = 202 chars.
      final String longText = '${'a' * 198}🚀🇫🇮bc';
      final String expectedClamped = '${'a' * 198}🚀…';

      await tester.pumpWidget(
        buildComponentTestApp(
          child: AnnounceBanner(
            text: longText,
            sha256Hash: 'emoji-clamp',
          ),
        ),
      );

      final Finder clampedFinder = find.text(expectedClamped);
      expect(clampedFinder, findsOneWidget);

      final String rendered = tester.widget<Text>(clampedFinder).data!;
      expect(rendered.characters.length, AnnounceBanner.maxDisplayLength);
      // Verify no lone UTF-16 surrogates remain in the rendered string.
      for (final int unit in rendered.codeUnits) {
        final bool isHigh = unit >= 0xD800 && unit <= 0xDBFF;
        final bool isLow = unit >= 0xDC00 && unit <= 0xDFFF;
        if (isHigh || isLow) {
          // Only valid if part of a surrogate pair, verified via runes round-trip.
          expect(String.fromCharCodes(rendered.runes), rendered);
          break;
        }
      }
    });

    testWidgets('InlineNotice displays resolved props without reasons loader', (
      WidgetTester tester,
    ) async {
      int retried = 0;
      int dismissed = 0;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: InlineNotice(
            title: 'Не удалось обновить подписку',
            hint: 'Используется сохранённая копия',
            actionLabel: 'Повторить',
            onAction: () => retried++,
            onDismiss: () => dismissed++,
          ),
        ),
      );

      expect(find.text('Не удалось обновить подписку'), findsOneWidget);
      expect(find.text('Используется сохранённая копия'), findsOneWidget);
      expectMinTouchTarget(tester, find.widgetWithText(TextButton, 'Повторить'));
      expectMinTouchTarget(tester, find.byType(IconButton));

      await tester.tap(find.text('Повторить'));
      await tester.tap(find.byType(IconButton));
      expect(retried, 1);
      expect(dismissed, 1);
    });

    testWidgets('ReasonCard shows HWID_LIMIT details and copies masked HWID', (
      WidgetTester tester,
    ) async {
      String? copiedText;
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(SystemChannels.platform,
              (MethodCall call) async {
        if (call.method == 'Clipboard.setData') {
          copiedText = (call.arguments as Map<dynamic, dynamic>)['text'] as String?;
        }
        return null;
      });
      addTearDown(() {
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            .setMockMethodCallHandler(SystemChannels.platform, null);
      });

      int copyCount = 0;
      int actionCount = 0;
      int detailCount = 0;

      await tester.pumpWidget(
        buildComponentTestApp(
          child: SingleChildScrollView(
            child: ReasonCard(
              title: 'Достигнут лимит устройств',
              hint: 'Освободите слот в кабинете',
              actionLabel: 'Открыть кабинет',
              onAction: () => actionCount++,
              onDetails: () => detailCount++,
              deviceModel: 'Desktop-PC',
              deviceOs: 'Windows 11',
              maskedHwid: 'WIN-9a8b••••EF90',
              onCopyHwid: () => copyCount++,
            ),
          ),
        ),
      );

      expect(find.text('Достигнут лимит устройств'), findsOneWidget);
      expect(find.text('Desktop-PC'), findsOneWidget);
      expect(find.text('Windows 11'), findsOneWidget);
      expect(find.text('WIN-9a8b••••EF90'), findsOneWidget);

      final Finder copyBtn = find.text('Копировать HWID');
      final Finder actionBtn = find.widgetWithText(FilledButton, 'Открыть кабинет');
      final Finder detailsBtn = find.widgetWithText(OutlinedButton, 'Подробнее');

      expectMinTouchTarget(tester, actionBtn);
      expectMinTouchTarget(tester, detailsBtn);

      await tester.tap(copyBtn);
      await tester.pump();
      await tester.tap(actionBtn);
      await tester.tap(detailsBtn);

      expect(copiedText, 'WIN-9a8b••••EF90');
      expect(copyCount, 1);
      expect(actionCount, 1);
      expect(detailCount, 1);
    });

    testWidgets('ConfirmSheet renders warning and returns confirmation result', (
      WidgetTester tester,
    ) async {
      bool? result;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: Builder(
            builder: (BuildContext context) {
              return Center(
                child: FilledButton(
                  onPressed: () async {
                    result = await ConfirmSheet.show(
                      context,
                      title: 'Сбросить HWID?',
                      message: 'Будет создан новый идентификатор устройства.',
                      warningText:
                          'В Remnawave новый X-HWID займёт новый слот устройства.',
                    );
                  },
                  child: const Text('Открыть'),
                ),
              );
            },
          ),
        ),
      );

      await tester.tap(find.text('Открыть'));
      await tester.pumpAndSettle();

      expect(find.text('Сбросить HWID?'), findsOneWidget);
      expect(
        find.text('В Remnawave новый X-HWID займёт новый слот устройства.'),
        findsOneWidget,
      );
      expectMinTouchTarget(
        tester,
        find.widgetWithText(FilledButton, 'Подтвердить'),
      );
      expectMinTouchTarget(
        tester,
        find.widgetWithText(OutlinedButton, 'Отмена'),
      );

      await tester.tap(find.text('Подтвердить'));
      await tester.pumpAndSettle();
      expect(result, isTrue);
    });

    testWidgets('LeakCard masks exit and previous IPs in Streamer Mode', (
      WidgetTester tester,
    ) async {
      bool streamer = false;
      await tester.pumpWidget(
        StatefulBuilder(
          builder: (BuildContext context, StateSetter setState) {
            return buildComponentTestApp(
              child: LeakCard(
                countryFlag: '🇫🇮',
                countryName: 'Finland',
                exitIp: '95.142.33.12',
                previousExitIp: '178.44.10.2',
                dnsResolver: 'DoH Cloudflare',
                streamerMode: streamer,
                onToggleStreamerMode: () =>
                    setState(() => streamer = !streamer),
              ),
            );
          },
        ),
      );

      expect(find.textContaining('95.142.33.12'), findsOneWidget);
      expect(find.textContaining('178.44.10.2'), findsOneWidget);
      expect(find.text('DNS-резолвер: DoH Cloudflare'), findsOneWidget);

      await tester.tap(find.byType(IconButton));
      await tester.pump();

      expect(find.textContaining('95.•••.•••.•••'), findsOneWidget);
      expect(find.textContaining('178.•••.•••.•••'), findsOneWidget);
      expect(find.textContaining('95.142.33.12'), findsNothing);
    });
  });

  group('Timeline, StepList, EmptyState, Skeleton', () {
    testWidgets('Timeline renders empty and populated transition entries', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        buildComponentTestApp(child: const Timeline(items: <TimelineItem>[])),
      );
      expect(find.text('Событий пока нет'), findsOneWidget);

      await tester.pumpWidget(
        buildComponentTestApp(
          child: Timeline(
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
        ),
      );

      expect(find.text('09:05:03'), findsOneWidget);
      expect(find.text('09:06:12'), findsOneWidget);
      expect(find.text('NODE_STALL_16KB'), findsOneWidget);
    });

    testWidgets('StepList renders statuses, timings, and Cancel button', (
      WidgetTester tester,
    ) async {
      int cancelled = 0;
      await tester.pumpWidget(
        buildComponentTestApp(
          child: StepList(
            isRunning: true,
            totalElapsed: const Duration(milliseconds: 1620),
            onCancel: () => cancelled++,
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
                detail: 'Проверка DoH...',
                elapsed: Duration(milliseconds: 1500),
              ),
              StepListItem(
                id: 'sub',
                title: 'Подписка',
                status: pb.StepStatus.STEP_STATUS_PENDING,
              ),
            ],
          ),
        ),
      );

      expect(find.text('120 мс'), findsOneWidget);
      expect(find.text('1.5 с'), findsOneWidget);
      expect(find.text('Время: 1.6 с'), findsOneWidget);
      final Finder cancelBtn = find.widgetWithText(OutlinedButton, 'Отмена');
      expectMinTouchTarget(tester, cancelBtn);

      await tester.tap(cancelBtn);
      expect(cancelled, 1);
    });

    testWidgets('EmptyState and Skeleton render cleanly at 1.0x and 1.3x scale without overflow', (
      WidgetTester tester,
    ) async {
      for (final double scale in <double>[1.0, 1.3]) {
        tester.view.physicalSize = const Size(380, 900);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(tester.view.reset);

        await tester.pumpWidget(
          buildComponentTestApp(
            textScale: scale,
            disableAnimations: true,
            viewportSize: const Size(380, 900),
            child: ListView(
              padding: const EdgeInsets.all(AppTokens.space16),
              children: <Widget>[
                const Center(
                  child: ConnectOrb(
                    state: pb.ConnectionState.CONNECTION_STATE_IDLE,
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
                NodeChip(
                  countryFlag: '🇫🇮',
                  name: 'Helsinki',
                  isAuto: true,
                  latencyMs: 42,
                  onTap: () {},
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
                  uploadBytes: 1000,
                  downloadBytes: 4000,
                  totalBytes: 10000,
                  isExpired: false,
                  daysRemaining: 0,
                  hoursRemaining: 11,
                  onRenew: () {},
                ),
                const SizedBox(height: AppTokens.space12),
                AnnounceBanner(
                  text: 'Обновление серверов завершено',
                  sha256Hash: 'hash',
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
                EmptyState(
                  icon: Icons.wifi_off_outlined,
                  title: 'Нет подключения',
                  subtitle: 'Проверьте интернет и повторите',
                  actionLabel: 'Повторить',
                  onAction: () {},
                ),
                const SizedBox(height: AppTokens.space12),
                const SkeletonCard(),
              ],
            ),
          ),
        );
        await tester.pump();
        expect(tester.takeException(), isNull);
      }
    });
  });
}
