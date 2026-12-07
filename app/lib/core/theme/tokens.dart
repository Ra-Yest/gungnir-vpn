import 'package:flutter/material.dart';

/// Canonical design tokens for Gungnir VPN (Dark v1.0 & Light v1.1).
///
/// Colors are declared as top-level static constants so automated WCAG 2.1
/// verification (`build/scripts/check_wcag.py`) can parse and audit every
/// foreground/surface contrast pair directly from source for both palettes.
abstract final class AppTokens {
  // --- Dark v1.0 Color Palette (TDD v3.5 §6.3) ---

  /// Primary screen background (`#0D1117`).
  static const Color bg = Color(0xFF0D1117);

  /// Card and panel surface (`#151B23`).
  static const Color surface = Color(0xFF151B23);

  /// Elevated / hovered / pressed surface (`#1C2430`).
  static const Color surfaceHi = Color(0xFF1C2430);

  /// 1 px card and divider outline (`#2A3441`).
  static const Color outline = Color(0xFF2A3441);

  /// Primary text (`#E6EDF3`).
  static const Color text = Color(0xFFE6EDF3);

  /// Secondary text and captions (`#8B98A9`).
  static const Color textDim = Color(0xFF8B98A9);

  /// Active VPN indicator for graphics and icons (`#22C79A`).
  static const Color accent = Color(0xFF22C79A);

  /// Accent button fill (`#22C79A`, paired with `bg` text >= 5.3:1).
  static const Color accentFill = Color(0xFF22C79A);

  /// Accent text on `bg`/`surface` (>= 4.5:1) (`#22C79A`).
  static const Color accentText = Color(0xFF22C79A);

  /// Warning / Degraded indicator (`#F5B83D`).
  static const Color warn = Color(0xFFF5B83D);

  /// Warning text on `bg`/`surface` (`#F5B83D`).
  static const Color warnText = Color(0xFFF5B83D);

  /// Error / Attention / Fault indicator and text (`#F26D6D`).
  static const Color danger = Color(0xFFF26D6D);

  /// Informational accent (`#5AA2FF`).
  static const Color info = Color(0xFF5AA2FF);

  // --- Light v1.1 Color Palette ---

  /// Primary screen background (`#F6F8FA`).
  static const Color lightBg = Color(0xFFF6F8FA);

  /// Card and panel surface (`#FFFFFF`).
  static const Color lightSurface = Color(0xFFFFFFFF);

  /// Elevated / hovered / pressed surface (`#EEF2F6`).
  static const Color lightSurfaceHi = Color(0xFFEEF2F6);

  /// 1 px card and divider outline (`#D0D7DE`).
  static const Color lightOutline = Color(0xFFD0D7DE);

  /// Primary text (`#111827`).
  static const Color lightText = Color(0xFF111827);

  /// Secondary text and captions (`#526071`).
  static const Color lightTextDim = Color(0xFF526071);

  /// Active VPN indicator for graphics and icons (`#0D9470`, >= 3.4:1 on surfaces).
  static const Color lightAccent = Color(0xFF0D9470);

  /// Accent button fill (`#0A7A5A`, paired with `lightBg` text = 5.0:1).
  static const Color lightAccentFill = Color(0xFF0A7A5A);

  /// Accent text on light surfaces (>= 4.7:1) (`#0A7A5A`).
  static const Color lightAccentText = Color(0xFF0A7A5A);

  /// Warning / Degraded indicator for graphics and icons (`#B86E00`, >= 3.5:1).
  static const Color lightWarn = Color(0xFFB86E00);

  /// Warning text on light surfaces (>= 5.5:1) (`#8F5200`).
  static const Color lightWarnText = Color(0xFF8F5200);

  /// Error / Attention / Fault indicator and text (`#C62828`, >= 5.0:1).
  static const Color lightDanger = Color(0xFFC62828);

  /// Informational accent and text (`#1B64C8`, >= 5.0:1).
  static const Color lightInfo = Color(0xFF1B64C8);

  // --- 4 px Grid & Spacing ---

  static const double grid = 4.0;
  static const double space4 = 4.0;
  static const double space8 = 8.0;
  static const double space12 = 12.0;
  static const double space16 = 16.0;
  static const double space24 = 24.0;
  static const double space32 = 32.0;

  // --- Radii, Outlines & Flat Elevation (No BoxShadow) ---

  static const double radiusCard = 16.0;
  static const double radiusSheet = 24.0;
  static const double radiusFull = 9999.0;
  static const double outlineWidth = 1.0;
  static const List<BoxShadow> noShadows = <BoxShadow>[];

  // --- Accessibility & Desktop Layout Breakpoints ---

  static const double minTouchTarget = 48.0;
  static const double wideBreakpoint = 900.0;
  static const double navRailWidth = 88.0;
  static const double wideSplitPanelWidth = 360.0;
  static const Size defaultWindowSize = Size(420, 760);
  static const Size minWindowSize = Size(380, 640);
  static const Size flyoutWindowSize = Size(320, 420);
  static const double flyoutScreenMargin = 10.0;

  // --- Motion & Reduce-Motion Helpers ---

  static const Duration durationFast = Duration(milliseconds: 150);
  static const Duration durationMedium = Duration(milliseconds: 250);
  static const Duration durationSlow = Duration(milliseconds: 400);
  static const Curve curveDefault = Curves.easeOutCubic;

  /// Returns [Duration.zero] when [reduceMotion] is true, otherwise [duration].
  static Duration motionDuration(
    Duration duration, {
    bool reduceMotion = false,
  }) {
    return reduceMotion ? Duration.zero : duration;
  }

  /// Resolves [duration] respecting the platform `disableAnimations` setting.
  static Duration resolveMotionDuration(
    BuildContext context,
    Duration duration,
  ) {
    return motionDuration(
      duration,
      reduceMotion: MediaQuery.disableAnimationsOf(context),
    );
  }

  // --- Typography Helpers ---

  static const List<String> systemFontFallback = <String>[
    'Segoe UI Variable',
    'Segoe UI',
    'Roboto',
    'sans-serif',
  ];

  /// Applies `FontFeature.tabularFigures()` for speed, ping, and quota digits.
  static TextStyle tabularFigures(TextStyle style) {
    return style.copyWith(
      fontFeatures: const <FontFeature>[FontFeature.tabularFigures()],
    );
  }
}

/// Theme-scoped color palette extension structured for v1.0 Dark and
/// future v1.1 Light theme support without changing widget call sites.
@immutable
class AppPalette extends ThemeExtension<AppPalette> {
  const AppPalette({
    required this.brightness,
    required this.bg,
    required this.surface,
    required this.surfaceHi,
    required this.outline,
    required this.text,
    required this.textDim,
    required this.accent,
    required this.accentFill,
    required this.accentText,
    required this.warn,
    required this.warnText,
    required this.danger,
    required this.info,
  });

  final Brightness brightness;
  final Color bg;
  final Color surface;
  final Color surfaceHi;
  final Color outline;
  final Color text;
  final Color textDim;
  final Color accent;
  final Color accentFill;
  final Color accentText;
  final Color warn;
  final Color warnText;
  final Color danger;
  final Color info;

  /// Canonical Dark palette for v1.0.
  static const AppPalette dark = AppPalette(
    brightness: Brightness.dark,
    bg: AppTokens.bg,
    surface: AppTokens.surface,
    surfaceHi: AppTokens.surfaceHi,
    outline: AppTokens.outline,
    text: AppTokens.text,
    textDim: AppTokens.textDim,
    accent: AppTokens.accent,
    accentFill: AppTokens.accentFill,
    accentText: AppTokens.accentText,
    warn: AppTokens.warn,
    warnText: AppTokens.warnText,
    danger: AppTokens.danger,
    info: AppTokens.info,
  );

  /// Canonical Light palette for v1.1.
  static const AppPalette light = AppPalette(
    brightness: Brightness.light,
    bg: AppTokens.lightBg,
    surface: AppTokens.lightSurface,
    surfaceHi: AppTokens.lightSurfaceHi,
    outline: AppTokens.lightOutline,
    text: AppTokens.lightText,
    textDim: AppTokens.lightTextDim,
    accent: AppTokens.lightAccent,
    accentFill: AppTokens.lightAccentFill,
    accentText: AppTokens.lightAccentText,
    warn: AppTokens.lightWarn,
    warnText: AppTokens.lightWarnText,
    danger: AppTokens.lightDanger,
    info: AppTokens.lightInfo,
  );

  /// Retrieves the active [AppPalette] from [BuildContext], defaulting to [dark].
  static AppPalette of(BuildContext context) {
    return Theme.of(context).extension<AppPalette>() ?? dark;
  }

  @override
  AppPalette copyWith({
    Brightness? brightness,
    Color? bg,
    Color? surface,
    Color? surfaceHi,
    Color? outline,
    Color? text,
    Color? textDim,
    Color? accent,
    Color? accentFill,
    Color? accentText,
    Color? warn,
    Color? warnText,
    Color? danger,
    Color? info,
  }) {
    return AppPalette(
      brightness: brightness ?? this.brightness,
      bg: bg ?? this.bg,
      surface: surface ?? this.surface,
      surfaceHi: surfaceHi ?? this.surfaceHi,
      outline: outline ?? this.outline,
      text: text ?? this.text,
      textDim: textDim ?? this.textDim,
      accent: accent ?? this.accent,
      accentFill: accentFill ?? this.accentFill,
      accentText: accentText ?? this.accentText,
      warn: warn ?? this.warn,
      warnText: warnText ?? this.warnText,
      danger: danger ?? this.danger,
      info: info ?? this.info,
    );
  }

  @override
  AppPalette lerp(covariant ThemeExtension<AppPalette>? other, double t) {
    if (other is! AppPalette) {
      return this;
    }
    return AppPalette(
      brightness: t < 0.5 ? brightness : other.brightness,
      bg: Color.lerp(bg, other.bg, t) ?? bg,
      surface: Color.lerp(surface, other.surface, t) ?? surface,
      surfaceHi: Color.lerp(surfaceHi, other.surfaceHi, t) ?? surfaceHi,
      outline: Color.lerp(outline, other.outline, t) ?? outline,
      text: Color.lerp(text, other.text, t) ?? text,
      textDim: Color.lerp(textDim, other.textDim, t) ?? textDim,
      accent: Color.lerp(accent, other.accent, t) ?? accent,
      accentFill: Color.lerp(accentFill, other.accentFill, t) ?? accentFill,
      accentText: Color.lerp(accentText, other.accentText, t) ?? accentText,
      warn: Color.lerp(warn, other.warn, t) ?? warn,
      warnText: Color.lerp(warnText, other.warnText, t) ?? warnText,
      danger: Color.lerp(danger, other.danger, t) ?? danger,
      info: Color.lerp(info, other.info, t) ?? info,
    );
  }
}
