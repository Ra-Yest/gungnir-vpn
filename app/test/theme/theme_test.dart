import 'dart:math' as math;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';

double _channelLinear(int value8bit) {
  final double s = value8bit / 255.0;
  return s <= 0.03928
      ? s / 12.92
      : math.pow((s + 0.055) / 1.055, 2.4).toDouble();
}

double _relativeLuminance(Color color) {
  final double r = _channelLinear(color.red);
  final double g = _channelLinear(color.green);
  final double b = _channelLinear(color.blue);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

double _contrastRatio(Color fg, Color bg) {
  final double l1 = _relativeLuminance(fg);
  final double l2 = _relativeLuminance(bg);
  final double lighter = math.max(l1, l2);
  final double darker = math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

void main() {
  group('AppPalette & WCAG AA Contrast Checks', () {
    test('Dark and Light palettes instantiate all 15 required tokens', () {
      const List<AppPalette> palettes = <AppPalette>[
        AppPalette.dark,
        AppPalette.light,
      ];
      for (final AppPalette palette in palettes) {
        expect(palette.bg, isNotNull);
        expect(palette.surface, isNotNull);
        expect(palette.surfaceHi, isNotNull);
        expect(palette.outline, isNotNull);
        expect(palette.text, isNotNull);
        expect(palette.textDim, isNotNull);
        expect(palette.accent, isNotNull);
        expect(palette.accentFill, isNotNull);
        expect(palette.accentFillText, isNotNull);
        expect(palette.accentText, isNotNull);
        expect(palette.warn, isNotNull);
        expect(palette.warnText, isNotNull);
        expect(palette.danger, isNotNull);
        expect(palette.dangerText, isNotNull);
        expect(palette.info, isNotNull);
      }
    });

    test('All text/surface pairs achieve required >= 4.5:1 / >= 3.0:1 WCAG contrast', () {
      final List<(String, AppPalette)> palettes = <(String, AppPalette)>[
        ('dark', AppPalette.dark),
        ('light', AppPalette.light),
      ];

      for (final (String name, AppPalette palette) in palettes) {
        // Normal text pairs (>= 4.5:1)
        final List<(String, Color, String, Color, double)> normalTextPairs =
            <(String, Color, String, Color, double)>[
          ('text', palette.text, 'bg', palette.bg, 4.5),
          ('text', palette.text, 'surface', palette.surface, 4.5),
          ('text', palette.text, 'surfaceHi', palette.surfaceHi, 4.5),
          ('textDim', palette.textDim, 'bg', palette.bg, 4.5),
          ('textDim', palette.textDim, 'surface', palette.surface, 4.5),
          ('textDim', palette.textDim, 'surfaceHi', palette.surfaceHi, 4.5),
          ('accentText', palette.accentText, 'bg', palette.bg, 4.5),
          ('accentText', palette.accentText, 'surface', palette.surface, 4.5),
          ('accentFillText', palette.accentFillText, 'accentFill', palette.accentFill, 4.5),
          ('warnText', palette.warnText, 'bg', palette.bg, 4.5),
          ('warnText', palette.warnText, 'surface', palette.surface, 4.5),
          ('dangerText', palette.dangerText, 'bg', palette.bg, 4.5),
          ('dangerText', palette.dangerText, 'surface', palette.surface, 4.5),
          ('info', palette.info, 'bg', palette.bg, 4.5),
          ('info', palette.info, 'surface', palette.surface, 4.5),
          // Large text / graphic pairs (>= 3.0:1)
          ('accent', palette.accent, 'bg', palette.bg, 3.0),
          ('accent', palette.accent, 'surface', palette.surface, 3.0),
          ('warn', palette.warn, 'bg', palette.bg, 3.0),
          ('warn', palette.warn, 'surface', palette.surface, 3.0),
          ('danger', palette.danger, 'bg', palette.bg, 3.0),
          ('danger', palette.danger, 'surface', palette.surface, 3.0),
        ];

        for (final (String fgName, Color fg, String bgName, Color bg, double minRatio)
            in normalTextPairs) {
          final double ratio = _contrastRatio(fg, bg);
          expect(
            ratio,
            greaterThanOrEqualTo(minRatio),
            reason:
                '[$name] $fgName on $bgName contrast $ratio:1 is below required $minRatio:1',
          );
        }
      }
    });

    test('AppPalette copyWith and lerp operate symmetrically', () {
      final AppPalette lerped = AppPalette.dark.lerp(AppPalette.light, 0.5);
      expect(lerped.bg, isNotNull);
      expect(lerped.text, isNotNull);

      final AppPalette copied = AppPalette.dark.copyWith(bg: const Color(0xFF000000));
      expect(copied.bg, const Color(0xFF000000));
      expect(copied.surface, AppPalette.dark.surface);
      expect(copied == AppPalette.dark, isFalse);
    });
  });

  group('Tokens Geometry & Durations', () {
    test('AppSpacing adheres to 4 px grid scale: 4, 8, 12, 16, 24, 32', () {
      expect(AppSpacing.baseStep, 4.0);
      expect(AppSpacing.s4, 4.0);
      expect(AppSpacing.s8, 8.0);
      expect(AppSpacing.s12, 12.0);
      expect(AppSpacing.s16, 16.0);
      expect(AppSpacing.s24, 24.0);
      expect(AppSpacing.s32, 32.0);
      expect(AppSpacing.edgeInsets16, const EdgeInsets.all(16.0));
      expect(AppSpacing.horizontal24, const EdgeInsets.symmetric(horizontal: 24.0));
      expect(AppSpacing.vertical12, const EdgeInsets.symmetric(vertical: 12.0));
    });

    test('AppRadii adheres to exact specs: card 16, sheet 24, circle 9999', () {
      expect(AppRadii.card, 16.0);
      expect(AppRadii.sheet, 24.0);
      expect(AppRadii.circle, 9999.0);
      expect(AppRadii.cardBorder, BorderRadius.circular(16.0));
      expect(
        AppRadii.sheetBorder,
        const BorderRadius.vertical(top: Radius.circular(24.0)),
      );
      expect(AppRadii.circleBorder, BorderRadius.circular(9999.0));
    });

    test('AppDurations and AppCurves adhere to 150ms, 250ms, 400ms, easeOutCubic', () {
      expect(AppDurations.fast, const Duration(milliseconds: 150));
      expect(AppDurations.base, const Duration(milliseconds: 250));
      expect(AppDurations.slow, const Duration(milliseconds: 400));
      expect(AppCurves.easeOutCubic, Curves.easeOutCubic);
    });

    test('AppTypography specifies display, title, body, caption and tabular figures', () {
      expect(AppTypography.display.fontSize, 32.0);
      expect(AppTypography.title.fontSize, 20.0);
      expect(AppTypography.body.fontSize, 15.0);
      expect(AppTypography.caption.fontSize, 12.0);

      final TextStyle tabular =
          AppTypography.withTabularFigures(AppTypography.body);
      expect(tabular.fontFeatures, isNotEmpty);
      expect(tabular.fontFeatures, contains(const FontFeature.tabularFigures()));
    });
  });

  group('AppTheme & Zero BoxShadow Invariant', () {
    test('Dark and Light ThemeData enforce elevation 0 and transparent shadowColor', () {
      final List<ThemeData> themes = <ThemeData>[
        AppTheme.dark,
        AppTheme.light,
      ];

      for (final ThemeData theme in themes) {
        expect(theme.shadowColor, Colors.transparent);
        expect(theme.cardTheme.elevation, 0.0);
        expect(theme.cardTheme.shadowColor, Colors.transparent);
        expect(theme.appBarTheme.elevation, 0.0);
        expect(theme.appBarTheme.scrolledUnderElevation, 0.0);
        expect(theme.appBarTheme.shadowColor, Colors.transparent);
        expect(theme.dialogTheme.elevation, 0.0);
        expect(theme.dialogTheme.shadowColor, Colors.transparent);
        expect(theme.bottomSheetTheme.elevation, 0.0);
        expect(theme.bottomSheetTheme.modalElevation, 0.0);
        expect(theme.bottomSheetTheme.shadowColor, Colors.transparent);
        expect(theme.snackBarTheme.elevation, 0.0);

        final ButtonStyle? elevatedStyle = theme.elevatedButtonTheme.style;
        if (elevatedStyle?.elevation != null) {
          expect(
            elevatedStyle!.elevation!.resolve(<WidgetState>{}),
            0.0,
          );
        }
        if (elevatedStyle?.shadowColor != null) {
          expect(
            elevatedStyle!.shadowColor!.resolve(<WidgetState>{}),
            Colors.transparent,
          );
        }

        // Verify AppPalette extension is installed
        final AppPalette? ext = theme.extension<AppPalette>();
        expect(ext, isNotNull);
      }
    });

    testWidgets('AppPaletteContext extension resolves correctly in Widget tree', (
      WidgetTester tester,
    ) async {
      late AppPalette capturedPalette;
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.light,
          darkTheme: AppTheme.dark,
          themeMode: ThemeMode.dark,
          home: Builder(
            builder: (BuildContext context) {
              capturedPalette = context.palette;
              return const SizedBox();
            },
          ),
        ),
      );

      expect(capturedPalette, AppPalette.dark);
    });
  });

  group('ARB Localizations & ICU Plurals', () {
    test('English localizations support ICU plurals correctly', () {
      final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
      expect(en.appTitle, 'Gungnir VPN');
      expect(en.statusConnected, 'VPN connected');

      // daysRemaining plural
      expect(en.daysRemaining(0), 'Subscription expired');
      expect(en.daysRemaining(1), '1 day remaining');
      expect(en.daysRemaining(5), '5 days remaining');

      // serversCount plural
      expect(en.serversCount(0), 'No servers');
      expect(en.serversCount(1), '1 server');
      expect(en.serversCount(12), '12 servers');

      // devicesCount plural
      expect(en.devicesCount(0), 'No devices');
      expect(en.devicesCount(1), '1 device');
      expect(en.devicesCount(3), '3 devices');
    });

    test('Russian localizations support honest copy and ICU plurals correctly', () {
      final AppLocalizations ru = lookupAppLocalizations(const Locale('ru'));
      expect(ru.appTitle, 'Gungnir VPN');
      expect(ru.statusConnected, 'VPN включён'); // Honest copy in v1

      // daysRemaining plural
      expect(ru.daysRemaining(0), 'Срок истёк');
      expect(ru.daysRemaining(1), 'Остался 1 день');
      expect(ru.daysRemaining(2), 'Осталось 2 дня');
      expect(ru.daysRemaining(5), 'Осталось 5 дней');
      expect(ru.daysRemaining(21), 'Остался 21 день');

      // serversCount plural
      expect(ru.serversCount(0), 'Нет серверов');
      expect(ru.serversCount(1), '1 сервер');
      expect(ru.serversCount(3), '3 сервера');
      expect(ru.serversCount(10), '10 серверов');

      // devicesCount plural
      expect(ru.devicesCount(0), 'Нет устройств');
      expect(ru.devicesCount(1), '1 устройство');
      expect(ru.devicesCount(2), '2 устройства');
      expect(ru.devicesCount(5), '5 устройств');
    });
  });
}
