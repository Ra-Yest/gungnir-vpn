import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:gungnir_vpn/core/theme/app_theme.dart';
import 'package:gungnir_vpn/core/theme/tokens.dart';
import 'package:gungnir_vpn/l10n/app_localizations.dart';

double _relativeLuminance(Color color) {
  final List<double> channels = <double>[color.r, color.g, color.b]
      .map(
        (double c) => c <= 0.03928
            ? c / 12.92
            : math.pow((c + 0.055) / 1.055, 2.4).toDouble(),
      )
      .toList(growable: false);
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2];
}

double _contrastRatio(Color a, Color b) {
  final double l1 = _relativeLuminance(a);
  final double l2 = _relativeLuminance(b);
  final double lighter = math.max(l1, l2);
  final double darker = math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

void main() {
  group('AppTokens TDD v3.5 §6.3', () {
    test('matches exact Dark v1.0 hex palette', () {
      expect(AppTokens.bg, const Color(0xFF0D1117));
      expect(AppTokens.surface, const Color(0xFF151B23));
      expect(AppTokens.surfaceHi, const Color(0xFF1C2430));
      expect(AppTokens.outline, const Color(0xFF2A3441));
      expect(AppTokens.text, const Color(0xFFE6EDF3));
      expect(AppTokens.textDim, const Color(0xFF8B98A9));
      expect(AppTokens.accent, const Color(0xFF22C79A));
      expect(AppTokens.accentFill, const Color(0xFF22C79A));
      expect(AppTokens.accentText, const Color(0xFF22C79A));
      expect(AppTokens.warn, const Color(0xFFF5B83D));
      expect(AppTokens.warnText, const Color(0xFFF5B83D));
      expect(AppTokens.danger, const Color(0xFFF26D6D));
      expect(AppTokens.info, const Color(0xFF5AA2FF));
    });

    test('passes WCAG 2.1 contrast thresholds on all surfaces', () {
      const List<Color> surfaces = <Color>[
        AppTokens.bg,
        AppTokens.surface,
        AppTokens.surfaceHi,
      ];
      const List<Color> normalText = <Color>[
        AppTokens.text,
        AppTokens.textDim,
        AppTokens.accentText,
        AppTokens.warnText,
        AppTokens.danger,
        AppTokens.info,
      ];
      const List<Color> iconLarge = <Color>[
        AppTokens.accent,
        AppTokens.warn,
        AppTokens.danger,
        AppTokens.info,
      ];

      for (final Color fg in normalText) {
        for (final Color bg in surfaces) {
          expect(_contrastRatio(fg, bg), greaterThanOrEqualTo(4.5));
        }
      }
      expect(
        _contrastRatio(AppTokens.bg, AppTokens.accentFill),
        greaterThanOrEqualTo(4.5),
      );
      for (final Color fg in iconLarge) {
        for (final Color bg in surfaces) {
          expect(_contrastRatio(fg, bg), greaterThanOrEqualTo(3.0));
        }
      }
    });

    test('matches exact Light v1.1 hex palette and passes WCAG 2.1 contrast thresholds', () {
      expect(AppTokens.lightBg, const Color(0xFFF6F8FA));
      expect(AppTokens.lightSurface, const Color(0xFFFFFFFF));
      expect(AppTokens.lightSurfaceHi, const Color(0xFFEEF2F6));
      expect(AppTokens.lightOutline, const Color(0xFFD0D7DE));
      expect(AppTokens.lightText, const Color(0xFF111827));
      expect(AppTokens.lightTextDim, const Color(0xFF526071));
      expect(AppTokens.lightAccent, const Color(0xFF0D9470));
      expect(AppTokens.lightAccentFill, const Color(0xFF0A7A5A));
      expect(AppTokens.lightAccentText, const Color(0xFF0A7A5A));
      expect(AppTokens.lightWarn, const Color(0xFFB86E00));
      expect(AppTokens.lightWarnText, const Color(0xFF8F5200));
      expect(AppTokens.lightDanger, const Color(0xFFC62828));
      expect(AppTokens.lightInfo, const Color(0xFF1B64C8));

      const List<Color> surfaces = <Color>[
        AppTokens.lightBg,
        AppTokens.lightSurface,
        AppTokens.lightSurfaceHi,
      ];
      const List<Color> normalText = <Color>[
        AppTokens.lightText,
        AppTokens.lightTextDim,
        AppTokens.lightAccentText,
        AppTokens.lightWarnText,
        AppTokens.lightDanger,
        AppTokens.lightInfo,
      ];
      const List<Color> iconLarge = <Color>[
        AppTokens.lightAccent,
        AppTokens.lightWarn,
        AppTokens.lightDanger,
        AppTokens.lightInfo,
      ];

      for (final Color fg in normalText) {
        for (final Color bg in surfaces) {
          expect(_contrastRatio(fg, bg), greaterThanOrEqualTo(4.5));
        }
      }
      expect(
        _contrastRatio(AppTokens.lightBg, AppTokens.lightAccentFill),
        greaterThanOrEqualTo(4.5),
      );
      for (final Color fg in iconLarge) {
        for (final Color bg in surfaces) {
          expect(_contrastRatio(fg, bg), greaterThanOrEqualTo(3.0));
        }
      }
    });

    test('defines 4px grid, radii 16/24, zero shadows, tabularFigures, and motion helpers', () {
      expect(AppTokens.grid, 4.0);
      expect(AppTokens.space4, 4.0);
      expect(AppTokens.space8, 8.0);
      expect(AppTokens.space12, 12.0);
      expect(AppTokens.space16, 16.0);
      expect(AppTokens.space24, 24.0);
      expect(AppTokens.space32, 32.0);
      expect(AppTokens.radiusCard, 16.0);
      expect(AppTokens.radiusSheet, 24.0);
      expect(AppTokens.noShadows, isEmpty);

      final TextStyle styled = AppTokens.tabularFigures(const TextStyle(fontSize: 14));
      expect(styled.fontFeatures, contains(const FontFeature.tabularFigures()));

      expect(
        AppTokens.motionDuration(AppTokens.durationMedium, reduceMotion: false),
        const Duration(milliseconds: 250),
      );
      expect(
        AppTokens.motionDuration(AppTokens.durationMedium, reduceMotion: true),
        Duration.zero,
      );
    });

    testWidgets('resolveMotionDuration honors MediaQuery disableAnimations', (WidgetTester tester) async {
      late Duration resolved;
      await tester.pumpWidget(
        MediaQuery(
          data: const MediaQueryData(disableAnimations: true),
          child: Builder(
            builder: (BuildContext context) {
              resolved = AppTokens.resolveMotionDuration(
                context,
                AppTokens.durationSlow,
              );
              return const SizedBox.shrink();
            },
          ),
        ),
      );
      expect(resolved, Duration.zero);
    });
  });

  group('AppTheme & AppPalette', () {
    test('dark theme uses exact palette with zero elevation and supports palette extension', () {
      final ThemeData theme = AppTheme.dark();
      expect(theme.brightness, Brightness.dark);
      expect(theme.scaffoldBackgroundColor, AppTokens.bg);
      expect(theme.cardTheme.elevation, 0);
      expect(theme.cardTheme.color, AppTokens.surface);

      final AppPalette? ext = theme.extension<AppPalette>();
      expect(ext, isNotNull);
      expect(ext!.bg, AppTokens.bg);

      final AppPalette lightCandidate = ext.copyWith(
        brightness: Brightness.light,
        bg: const Color(0xFFFFFFFF),
      );
      expect(lightCandidate.brightness, Brightness.light);
      expect(ext.lerp(lightCandidate, 1.0).brightness, Brightness.light);
    });

    test('light theme uses exact Light palette with zero elevation', () {
      final ThemeData theme = AppTheme.light();
      expect(theme.brightness, Brightness.light);
      expect(theme.scaffoldBackgroundColor, AppTokens.lightBg);
      expect(theme.cardTheme.elevation, 0);
      expect(theme.cardTheme.color, AppTokens.lightSurface);
      expect(theme.shadowColor, Colors.transparent);

      final AppPalette? ext = theme.extension<AppPalette>();
      expect(ext, isNotNull);
      expect(ext!.brightness, Brightness.light);
      expect(ext.bg, AppTokens.lightBg);
      expect(ext.surface, AppTokens.lightSurface);
      expect(ext.surfaceHi, AppTokens.lightSurfaceHi);
      expect(ext.outline, AppTokens.lightOutline);
      expect(ext.text, AppTokens.lightText);
      expect(ext.textDim, AppTokens.lightTextDim);
      expect(ext.accentText, AppTokens.lightAccentText);
      expect(ext.warnText, AppTokens.lightWarnText);
    });
  });

  group('Russian ARB localization & ICU plurals', () {
    testWidgets('formats Russian ICU plural rules accurately', (WidgetTester tester) async {
      late AppLocalizations l10n;
      await tester.pumpWidget(
        MaterialApp(
          locale: const Locale('ru'),
          supportedLocales: AppLocalizations.supportedLocales,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          home: Builder(
            builder: (BuildContext context) {
              l10n = AppLocalizations.of(context);
              return const SizedBox.shrink();
            },
          ),
        ),
      );

      expect(l10n.daysRemaining(0), 'Истекает сегодня');
      expect(l10n.daysRemaining(1), 'Остался 1 день');
      expect(l10n.daysRemaining(2), 'Осталось 2 дня');
      expect(l10n.daysRemaining(5), 'Осталось 5 дней');
      expect(l10n.daysRemaining(21), 'Остался 21 день');

      expect(l10n.serversCount(0), 'Нет серверов');
      expect(l10n.serversCount(1), '1 сервер');
      expect(l10n.serversCount(3), '3 сервера');
      expect(l10n.serversCount(11), '11 серверов');

      expect(l10n.failoverProgress(1, 5), 'Проверен 1 из 5');
      expect(l10n.failoverProgress(2, 5), 'Проверено 2 из 5');
      expect(l10n.secondsCount(1), '1 секунда');
      expect(l10n.secondsCount(4), '4 секунды');
      expect(l10n.secondsCount(15), '15 секунд');
    });
  });
}
