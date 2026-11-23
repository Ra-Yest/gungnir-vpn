import 'package:flutter/material.dart';

/// Design tokens and palettes for Gungnir VPN.
///
/// Implements exact TDD v3.4 §6.3 design tokens, spacing, radii, typography,
/// motion durations, and Dark/Light themes with zero BoxShadow.

@immutable
class AppPalette extends ThemeExtension<AppPalette> {
  const AppPalette({
    required this.bg,
    required this.surface,
    required this.surfaceHi,
    required this.outline,
    required this.text,
    required this.textDim,
    required this.accent,
    required this.accentFill,
    required this.accentFillText,
    required this.accentText,
    required this.warn,
    required this.warnText,
    required this.danger,
    required this.dangerText,
    required this.info,
  });

  /// Main screen background.
  final Color bg;

  /// Card and panel surfaces.
  final Color surface;

  /// Highlighted surfaces, hover/pressed state.
  final Color surfaceHi;

  /// Card outline border (1 px).
  final Color outline;

  /// Primary text color.
  final Color text;

  /// Secondary text and hints.
  final Color textDim;

  /// Active VPN indicator (graphics and icons only).
  final Color accent;

  /// Fill for accent buttons (contrast >= 5.3:1).
  final Color accentFill;

  /// Text on accent fill buttons.
  final Color accentFillText;

  /// Accent text on bg/surface (contrast >= 4.5:1).
  final Color accentText;

  /// Warning indicator (graphics/rings for Degraded).
  final Color warn;

  /// Warning text on surface (contrast >= 5.9:1).
  final Color warnText;

  /// Error/attention graphics and rings.
  final Color danger;

  /// Error text on surface/bg (contrast >= 4.5:1 per TDD-v3.4-delta.md).
  final Color dangerText;

  /// Informational accents.
  final Color info;

  /// Dark theme palette (TDD §6.3 default).
  static const AppPalette dark = AppPalette(
    bg: Color(0xFF0D1117),
    surface: Color(0xFF151B23),
    surfaceHi: Color(0xFF1C2430),
    outline: Color(0xFF2A3441),
    text: Color(0xFFE6EDF3),
    textDim: Color(0xFF8B98A9),
    accent: Color(0xFF22C79A),
    accentFill: Color(0xFF22C79A),
    accentFillText: Color(0xFF0D1117),
    accentText: Color(0xFF22C79A),
    warn: Color(0xFFF5B83D),
    warnText: Color(0xFFF5B83D),
    danger: Color(0xFFF26D6D),
    dangerText: Color(0xFFF26D6D),
    info: Color(0xFF5AA2FF),
  );

  /// Light theme palette (TDD §6.3 + dangerText #C53030 per TDD-v3.4-delta.md).
  static const AppPalette light = AppPalette(
    bg: Color(0xFFF6F8FA),
    surface: Color(0xFFFFFFFF),
    surfaceHi: Color(0xFFEEF2F6),
    outline: Color(0xFFD5DCE4),
    text: Color(0xFF14202B),
    textDim: Color(0xFF5B6877),
    accent: Color(0xFF0E9F7A),
    accentFill: Color(0xFF0A7A5E),
    accentFillText: Color(0xFFFFFFFF),
    accentText: Color(0xFF0A7A5E),
    warn: Color(0xFFB7791F),
    warnText: Color(0xFF8A5A00),
    danger: Color(0xFFD64545),
    dangerText: Color(0xFFC53030),
    info: Color(0xFF2563C9),
  );

  @override
  AppPalette copyWith({
    Color? bg,
    Color? surface,
    Color? surfaceHi,
    Color? outline,
    Color? text,
    Color? textDim,
    Color? accent,
    Color? accentFill,
    Color? accentFillText,
    Color? accentText,
    Color? warn,
    Color? warnText,
    Color? danger,
    Color? dangerText,
    Color? info,
  }) {
    return AppPalette(
      bg: bg ?? this.bg,
      surface: surface ?? this.surface,
      surfaceHi: surfaceHi ?? this.surfaceHi,
      outline: outline ?? this.outline,
      text: text ?? this.text,
      textDim: textDim ?? this.textDim,
      accent: accent ?? this.accent,
      accentFill: accentFill ?? this.accentFill,
      accentFillText: accentFillText ?? this.accentFillText,
      accentText: accentText ?? this.accentText,
      warn: warn ?? this.warn,
      warnText: warnText ?? this.warnText,
      danger: danger ?? this.danger,
      dangerText: dangerText ?? this.dangerText,
      info: info ?? this.info,
    );
  }

  @override
  AppPalette lerp(ThemeExtension<AppPalette>? other, double t) {
    if (other is! AppPalette) {
      return this;
    }
    return AppPalette(
      bg: Color.lerp(bg, other.bg, t)!,
      surface: Color.lerp(surface, other.surface, t)!,
      surfaceHi: Color.lerp(surfaceHi, other.surfaceHi, t)!,
      outline: Color.lerp(outline, other.outline, t)!,
      text: Color.lerp(text, other.text, t)!,
      textDim: Color.lerp(textDim, other.textDim, t)!,
      accent: Color.lerp(accent, other.accent, t)!,
      accentFill: Color.lerp(accentFill, other.accentFill, t)!,
      accentFillText: Color.lerp(accentFillText, other.accentFillText, t)!,
      accentText: Color.lerp(accentText, other.accentText, t)!,
      warn: Color.lerp(warn, other.warn, t)!,
      warnText: Color.lerp(warnText, other.warnText, t)!,
      danger: Color.lerp(danger, other.danger, t)!,
      dangerText: Color.lerp(dangerText, other.dangerText, t)!,
      info: Color.lerp(info, other.info, t)!,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is AppPalette &&
          runtimeType == other.runtimeType &&
          bg == other.bg &&
          surface == other.surface &&
          surfaceHi == other.surfaceHi &&
          outline == other.outline &&
          text == other.text &&
          textDim == other.textDim &&
          accent == other.accent &&
          accentFill == other.accentFill &&
          accentFillText == other.accentFillText &&
          accentText == other.accentText &&
          warn == other.warn &&
          warnText == other.warnText &&
          danger == other.danger &&
          dangerText == other.dangerText &&
          info == other.info;

  @override
  int get hashCode => Object.hashAll(<Object?>[
        bg,
        surface,
        surfaceHi,
        outline,
        text,
        textDim,
        accent,
        accentFill,
        accentFillText,
        accentText,
        warn,
        warnText,
        danger,
        dangerText,
        info,
      ]);
}

/// Spacing scale based on 4 px grid (TDD §6.3: 4, 8, 12, 16, 24, 32).
abstract final class AppSpacing {
  static const double baseStep = 4.0;

  static const double s4 = 4.0;
  static const double s8 = 8.0;
  static const double s12 = 12.0;
  static const double s16 = 16.0;
  static const double s24 = 24.0;
  static const double s32 = 32.0;

  static const EdgeInsets edgeInsets4 = EdgeInsets.all(s4);
  static const EdgeInsets edgeInsets8 = EdgeInsets.all(s8);
  static const EdgeInsets edgeInsets12 = EdgeInsets.all(s12);
  static const EdgeInsets edgeInsets16 = EdgeInsets.all(s16);
  static const EdgeInsets edgeInsets24 = EdgeInsets.all(s24);
  static const EdgeInsets edgeInsets32 = EdgeInsets.all(s32);

  static const EdgeInsets horizontal4 = EdgeInsets.symmetric(horizontal: s4);
  static const EdgeInsets horizontal8 = EdgeInsets.symmetric(horizontal: s8);
  static const EdgeInsets horizontal12 = EdgeInsets.symmetric(horizontal: s12);
  static const EdgeInsets horizontal16 = EdgeInsets.symmetric(horizontal: s16);
  static const EdgeInsets horizontal24 = EdgeInsets.symmetric(horizontal: s24);
  static const EdgeInsets horizontal32 = EdgeInsets.symmetric(horizontal: s32);

  static const EdgeInsets vertical4 = EdgeInsets.symmetric(vertical: s4);
  static const EdgeInsets vertical8 = EdgeInsets.symmetric(vertical: s8);
  static const EdgeInsets vertical12 = EdgeInsets.symmetric(vertical: s12);
  static const EdgeInsets vertical16 = EdgeInsets.symmetric(vertical: s16);
  static const EdgeInsets vertical24 = EdgeInsets.symmetric(vertical: s24);
  static const EdgeInsets vertical32 = EdgeInsets.symmetric(vertical: s32);
}

/// Radii scale (TDD §6.3: cards 16, bottom sheets 24, chips/orb full circle).
abstract final class AppRadii {
  static const double card = 16.0;
  static const double sheet = 24.0;
  static const double circle = 9999.0;

  static const Radius cardRadius = Radius.circular(card);
  static const Radius sheetRadius = Radius.circular(sheet);
  static const Radius circleRadius = Radius.circular(circle);

  static const BorderRadius cardBorder = BorderRadius.all(cardRadius);
  static const BorderRadius sheetBorder = BorderRadius.vertical(top: sheetRadius);
  static const BorderRadius circleBorder = BorderRadius.all(circleRadius);
}

/// Typography scale (TDD §6.3: display 32/40 w600, title 20/28 w600, body 15/22 w400, caption 12/16 w500).
abstract final class AppTypography {
  static const TextStyle display = TextStyle(
    fontSize: 32.0,
    height: 40.0 / 32.0,
    fontWeight: FontWeight.w600,
    letterSpacing: -0.5,
  );

  static const TextStyle title = TextStyle(
    fontSize: 20.0,
    height: 28.0 / 20.0,
    fontWeight: FontWeight.w600,
    letterSpacing: -0.2,
  );

  static const TextStyle body = TextStyle(
    fontSize: 15.0,
    height: 22.0 / 15.0,
    fontWeight: FontWeight.w400,
    letterSpacing: 0.0,
  );

  static const TextStyle caption = TextStyle(
    fontSize: 12.0,
    height: 16.0 / 12.0,
    fontWeight: FontWeight.w500,
    letterSpacing: 0.1,
  );

  /// Tabular figures feature list for stable numeric readout of speed and ping.
  static const List<FontFeature> tabularFigures = <FontFeature>[
    FontFeature.tabularFigures(),
  ];

  static TextStyle withTabularFigures(TextStyle style) {
    return style.copyWith(
      fontFeatures: <FontFeature>[
        ...?style.fontFeatures,
        const FontFeature.tabularFigures(),
      ],
    );
  }

  static TextTheme buildTextTheme(AppPalette palette) {
    return TextTheme(
      displayLarge: display.copyWith(color: palette.text),
      displayMedium: display.copyWith(color: palette.text),
      displaySmall: title.copyWith(color: palette.text),
      headlineMedium: title.copyWith(color: palette.text),
      titleLarge: title.copyWith(color: palette.text),
      titleMedium: body.copyWith(color: palette.text, fontWeight: FontWeight.w600),
      titleSmall: caption.copyWith(color: palette.text, fontWeight: FontWeight.w600),
      bodyLarge: body.copyWith(color: palette.text),
      bodyMedium: body.copyWith(color: palette.textDim),
      bodySmall: caption.copyWith(color: palette.textDim),
      labelLarge: body.copyWith(color: palette.text, fontWeight: FontWeight.w600),
      labelMedium: caption.copyWith(color: palette.text),
      labelSmall: caption.copyWith(color: palette.textDim),
    );
  }
}

/// Motion durations and curves (TDD §6.3: fast 150ms, base 250ms, slow 400ms, easeOutCubic).
abstract final class AppDurations {
  static const Duration fast = Duration(milliseconds: 150);
  static const Duration base = Duration(milliseconds: 250);
  static const Duration slow = Duration(milliseconds: 400);

  /// Returns Duration.zero if reduced motion is requested, else [duration].
  static Duration motionDuration(BuildContext context, Duration duration) {
    if (MediaQuery.maybeOf(context)?.disableAnimations ?? false) {
      return Duration.zero;
    }
    return duration;
  }
}

abstract final class AppCurves {
  static const Curve easeOutCubic = Curves.easeOutCubic;
}

/// Build Dark and Light ThemeData strictly from tokens with ZERO BoxShadow.
abstract final class AppTheme {
  static ThemeData buildTheme(AppPalette palette, Brightness brightness) {
    final ColorScheme colorScheme = ColorScheme(
      brightness: brightness,
      primary: palette.accent,
      onPrimary: palette.accentFillText,
      secondary: palette.accent,
      onSecondary: palette.accentFillText,
      error: palette.danger,
      onError: palette.accentFillText,
      surface: palette.surface,
      onSurface: palette.text,
      outline: palette.outline,
    );

    final TextTheme textTheme = AppTypography.buildTextTheme(palette);

    return ThemeData(
      useMaterial3: true,
      brightness: brightness,
      colorScheme: colorScheme,
      scaffoldBackgroundColor: palette.bg,
      canvasColor: palette.surface,
      cardColor: palette.surface,
      shadowColor: Colors.transparent,
      textTheme: textTheme,
      cardTheme: CardThemeData(
        color: palette.surface,
        elevation: 0.0,
        margin: EdgeInsets.zero,
        shadowColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: AppRadii.cardBorder,
          side: BorderSide(
            color: palette.outline,
            width: 1.0,
          ),
        ),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: palette.bg,
        foregroundColor: palette.text,
        elevation: 0.0,
        scrolledUnderElevation: 0.0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        centerTitle: false,
        titleTextStyle: AppTypography.title.copyWith(color: palette.text),
      ),
      elevatedButtonTheme: ElevatedButtonThemeData(
        style: ElevatedButton.styleFrom(
          elevation: 0.0,
          shadowColor: Colors.transparent,
          backgroundColor: palette.accentFill,
          foregroundColor: palette.accentFillText,
          shape: const RoundedRectangleBorder(
            borderRadius: AppRadii.circleBorder,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: AppSpacing.s24,
            vertical: AppSpacing.s12,
          ),
          textStyle: AppTypography.body.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          elevation: 0.0,
          shadowColor: Colors.transparent,
          foregroundColor: palette.text,
          side: BorderSide(
            color: palette.outline,
            width: 1.0,
          ),
          shape: const RoundedRectangleBorder(
            borderRadius: AppRadii.circleBorder,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: AppSpacing.s24,
            vertical: AppSpacing.s12,
          ),
          textStyle: AppTypography.body.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          elevation: 0.0,
          shadowColor: Colors.transparent,
          foregroundColor: palette.accentText,
          shape: const RoundedRectangleBorder(
            borderRadius: AppRadii.circleBorder,
          ),
          textStyle: AppTypography.body.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: palette.surface,
        elevation: 0.0,
        shadowColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: AppRadii.cardBorder,
          side: BorderSide(
            color: palette.outline,
            width: 1.0,
          ),
        ),
        titleTextStyle: AppTypography.title.copyWith(color: palette.text),
        contentTextStyle: AppTypography.body.copyWith(color: palette.textDim),
      ),
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: Colors.transparent,
        modalBackgroundColor: Colors.transparent,
        elevation: 0.0,
        modalElevation: 0.0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: AppRadii.sheetBorder,
        ),
      ),
      popupMenuTheme: PopupMenuThemeData(
        color: palette.surface,
        elevation: 0.0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: AppRadii.cardBorder,
          side: BorderSide(
            color: palette.outline,
            width: 1.0,
          ),
        ),
        textStyle: AppTypography.body.copyWith(color: palette.text),
      ),
      dividerTheme: DividerThemeData(
        color: palette.outline,
        thickness: 1.0,
        space: 1.0,
      ),
      snackBarTheme: SnackBarThemeData(
        backgroundColor: palette.surfaceHi,
        contentTextStyle: AppTypography.body.copyWith(color: palette.text),
        elevation: 0.0,
        shape: RoundedRectangleBorder(
          borderRadius: AppRadii.cardBorder,
          side: BorderSide(
            color: palette.outline,
            width: 1.0,
          ),
        ),
      ),
      extensions: <ThemeExtension<dynamic>>[
        palette,
      ],
    );
  }

  static ThemeData get dark => buildTheme(AppPalette.dark, Brightness.dark);
  static ThemeData get light => buildTheme(AppPalette.light, Brightness.light);
}

/// Convenience extension on BuildContext to access AppPalette.
extension AppPaletteContext on BuildContext {
  AppPalette get palette =>
      Theme.of(this).extension<AppPalette>() ??
      (Theme.of(this).brightness == Brightness.dark
          ? AppPalette.dark
          : AppPalette.light);
}
