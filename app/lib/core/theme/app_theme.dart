import 'package:flutter/material.dart';

import 'tokens.dart';

/// Builds flat, outline-framed Material [ThemeData] backed strictly by [AppPalette].
abstract final class AppTheme {
  /// Returns the v1.0 Dark [ThemeData].
  static ThemeData dark() => fromPalette(AppPalette.dark);

  /// Returns the v1.1 Light [ThemeData].
  static ThemeData light() => fromPalette(AppPalette.light);

  /// Builds a [ThemeData] from any [AppPalette] (Dark v1.0 / Light v1.1).
  static ThemeData fromPalette(AppPalette palette) {
    final ColorScheme colorScheme = ColorScheme(
      brightness: palette.brightness,
      primary: palette.accentFill,
      onPrimary: palette.bg,
      secondary: palette.info,
      onSecondary: palette.bg,
      error: palette.danger,
      onError: palette.bg,
      surface: palette.surface,
      onSurface: palette.text,
      surfaceContainerHighest: palette.surfaceHi,
      onSurfaceVariant: palette.textDim,
      outline: palette.outline,
    );

    final TextTheme baseText = TextTheme(
      headlineSmall: TextStyle(
        fontSize: 22,
        fontWeight: FontWeight.w600,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      titleLarge: TextStyle(
        fontSize: 18,
        fontWeight: FontWeight.w600,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      titleMedium: TextStyle(
        fontSize: 16,
        fontWeight: FontWeight.w600,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      bodyLarge: TextStyle(
        fontSize: 15,
        fontWeight: FontWeight.w400,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      bodyMedium: TextStyle(
        fontSize: 14,
        fontWeight: FontWeight.w400,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      bodySmall: TextStyle(
        fontSize: 12,
        fontWeight: FontWeight.w400,
        color: palette.textDim,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      labelLarge: TextStyle(
        fontSize: 14,
        fontWeight: FontWeight.w600,
        color: palette.text,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
      labelMedium: TextStyle(
        fontSize: 12,
        fontWeight: FontWeight.w500,
        color: palette.textDim,
        fontFamilyFallback: AppTokens.systemFontFallback,
      ),
    );

    final RoundedRectangleBorder cardShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(AppTokens.radiusCard),
      side: BorderSide(
        color: palette.outline,
        width: AppTokens.outlineWidth,
      ),
    );

    return ThemeData(
      useMaterial3: true,
      brightness: palette.brightness,
      colorScheme: colorScheme,
      scaffoldBackgroundColor: palette.bg,
      canvasColor: palette.bg,
      cardColor: palette.surface,
      dividerColor: palette.outline,
      shadowColor: Colors.transparent,
      textTheme: baseText,
      cardTheme: CardThemeData(
        color: palette.surface,
        elevation: 0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        shape: cardShape,
        margin: EdgeInsets.zero,
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: palette.surface,
        surfaceTintColor: Colors.transparent,
        elevation: 0,
        shape: RoundedRectangleBorder(
          borderRadius: const BorderRadius.vertical(
            top: Radius.circular(AppTokens.radiusSheet),
          ),
          side: BorderSide(
            color: palette.outline,
            width: AppTokens.outlineWidth,
          ),
        ),
      ),
      dividerTheme: DividerThemeData(
        color: palette.outline,
        thickness: AppTokens.outlineWidth,
        space: AppTokens.outlineWidth,
      ),
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: palette.surface,
        elevation: 0,
        indicatorColor: palette.surfaceHi,
        selectedIconTheme: IconThemeData(color: palette.accent),
        unselectedIconTheme: IconThemeData(color: palette.textDim),
        selectedLabelTextStyle: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: palette.text,
          fontFamilyFallback: AppTokens.systemFontFallback,
        ),
        unselectedLabelTextStyle: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w500,
          color: palette.textDim,
          fontFamilyFallback: AppTokens.systemFontFallback,
        ),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: palette.accentFill,
          foregroundColor: palette.bg,
          elevation: 0,
          shadowColor: Colors.transparent,
          minimumSize: const Size(
            AppTokens.minTouchTarget,
            AppTokens.minTouchTarget,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: AppTokens.space16,
            vertical: AppTokens.space12,
          ),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(AppTokens.radiusFull),
          ),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: palette.text,
          elevation: 0,
          shadowColor: Colors.transparent,
          minimumSize: const Size(
            AppTokens.minTouchTarget,
            AppTokens.minTouchTarget,
          ),
          side: BorderSide(
            color: palette.outline,
            width: AppTokens.outlineWidth,
          ),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(AppTokens.radiusFull),
          ),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: palette.accentText,
          minimumSize: const Size(
            AppTokens.minTouchTarget,
            AppTokens.minTouchTarget,
          ),
        ),
      ),
      extensions: <ThemeExtension<dynamic>>[palette],
    );
  }
}
