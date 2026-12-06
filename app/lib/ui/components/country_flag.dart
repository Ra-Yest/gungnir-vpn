import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../core/theme/tokens.dart';

const int _riStart = 0x1F1E6;
const int _riEnd = 0x1F1FF;

bool _isRegionalIndicator(int rune) => rune >= _riStart && rune <= _riEnd;

bool _isAsciiAlpha(int unit) => unit >= 0x41 && unit <= 0x5A;

/// Result of extracting a country code and stripping Regional Indicator emojis
/// from a raw server remark string.
@immutable
class ParsedCountryText {
  const ParsedCountryText({
    required this.countryCode,
    required this.cleanText,
  });

  final String? countryCode;
  final String cleanText;
}

/// Validates and normalizes an ISO 3166-1 alpha-2 (or `EU`) code.
/// Returns `null` if [raw] is not a 2-letter ASCII code.
String? normalizeCountryCode(String? raw) {
  if (raw == null) {
    return null;
  }
  final String clean = raw.trim().toUpperCase();
  if (clean.length != 2) {
    return null;
  }
  if (_isAsciiAlpha(clean.codeUnitAt(0)) &&
      _isAsciiAlpha(clean.codeUnitAt(1))) {
    return clean;
  }
  return null;
}

/// Parses the first Regional Indicator emoji pair (`U+1F1E6..U+1F1FF`) from
/// [raw] into an uppercase 2-letter code (e.g. `🇪🇺` -> `EU`, `🇩🇪` -> `DE`)
/// and returns [cleanText] with all Regional Indicator emojis and redundant
/// whitespace removed.
ParsedCountryText parseCountryFromText(String raw) {
  if (raw.isEmpty) {
    return const ParsedCountryText(countryCode: null, cleanText: '');
  }

  final List<int> runes = raw.runes.toList(growable: false);
  final StringBuffer out = StringBuffer();
  String? extractedCode;

  int i = 0;
  while (i < runes.length) {
    final int r = runes[i];
    if (_isRegionalIndicator(r) &&
        i + 1 < runes.length &&
        _isRegionalIndicator(runes[i + 1])) {
      extractedCode ??= String.fromCharCodes(<int>[
        r - _riStart + 0x41,
        runes[i + 1] - _riStart + 0x41,
      ]);
      i += 2;
      while (i < runes.length &&
          (runes[i] == 0xFE0F || runes[i] == 0x200D)) {
        i++;
      }
      // Insert a space boundary if flanked by non-whitespace characters so
      // `"DE🇩🇪Berlin"` doesn't glue together.
      if (out.isNotEmpty && i < runes.length && runes[i] > 0x20) {
        out.writeCharCode(0x20);
      }
      continue;
    }
    out.writeCharCode(r);
    i++;
  }

  final String cleaned = out
      .toString()
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();

  return ParsedCountryText(
    countryCode: extractedCode,
    cleanText: cleaned,
  );
}

/// Removes Regional Indicator flag emojis and extra whitespace from [raw].
String stripFlagEmojis(String raw) => parseCountryFromText(raw).cleanText;

/// Resolves an effective 2-letter country code from explicit [countryCode],
/// [countryFlag] (either 2-letter code or emoji), or [remarks].
String? resolveCountryCode({
  String? countryCode,
  String? countryFlag,
  String? remarks,
}) {
  final String? fromCode = normalizeCountryCode(countryCode);
  if (fromCode != null) {
    return fromCode;
  }
  if (countryFlag != null && countryFlag.trim().isNotEmpty) {
    final String? asCode = normalizeCountryCode(countryFlag);
    if (asCode != null) {
      return asCode;
    }
    final String? fromEmoji = parseCountryFromText(countryFlag).countryCode;
    if (fromEmoji != null) {
      return fromEmoji;
    }
  }
  if (remarks != null && remarks.isNotEmpty) {
    return parseCountryFromText(remarks).countryCode;
  }
  return null;
}

/// Formats a pool server title, stripping flag emojis and avoiding duplicate
/// `"Авто · "` prefixes when [remarks] already contains `"авто"` / `"авто-выбор"`.
String formatPoolTitle(String remarks, {required String autoLabel}) {
  final String clean = stripFlagEmojis(remarks);
  if (clean.isEmpty) {
    return autoLabel;
  }
  if (clean.toLowerCase().contains('авто')) {
    return clean;
  }
  return '$autoLabel · $clean';
}

/// Crisp vector country flag widget for Windows (where `Segoe UI Emoji` renders
/// Regional Indicator letters like `EU`/`DE` instead of colored flags).
///
/// Supports ISO 3166-1 alpha-2 codes + `EU`, a clean 2-letter badge fallback for
/// less-common valid codes, and an optional globe/icon fallback when no code
/// is present.
class CountryFlag extends StatelessWidget {
  const CountryFlag({
    super.key,
    this.countryCode,
    this.countryFlag,
    this.size = 20,
    this.fallbackIcon = Icons.public,
    this.showFallbackIcon = true,
  });

  final String? countryCode;
  final String? countryFlag;
  final double size;
  final IconData fallbackIcon;
  final bool showFallbackIcon;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final String? code = resolveCountryCode(
      countryCode: countryCode,
      countryFlag: countryFlag,
    );

    if (code == null) {
      if (!showFallbackIcon) {
        return const SizedBox.shrink();
      }
      return Icon(
        fallbackIcon,
        size: size,
        color: palette.textDim,
      );
    }

    final double height = (size * 0.72).roundToDouble();
    final _FlagPainter? painter = _buildFlagPainter(code);

    if (painter != null) {
      return Semantics(
        label: code,
        child: Container(
          width: size,
          height: height,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(3),
            border: Border.all(
              color: palette.outline,
              width: 0.75,
            ),
          ),
          clipBehavior: Clip.antiAlias,
          child: CustomPaint(
            painter: painter,
          ),
        ),
      );
    }

    // Clean ISO code badge fallback for uncommon valid 2-letter codes.
    return Semantics(
      label: code,
      child: Container(
        width: size,
        height: height,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: palette.surfaceHi,
          borderRadius: BorderRadius.circular(3),
          border: Border.all(
            color: palette.outline,
            width: 0.75,
          ),
        ),
        child: FittedBox(
          fit: BoxFit.scaleDown,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 2),
            child: Text(
              code,
              style: TextStyle(
                fontSize: (height * 0.58).clamp(8.0, 12.0),
                fontWeight: FontWeight.w700,
                height: 1.0,
                color: palette.text,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

_FlagPainter? _buildFlagPainter(String code) {
  switch (code) {
    case 'EU':
      return const _EuFlagPainter();
    case 'DE':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFF111111),
        Color(0xFFDD0000),
        Color(0xFFFFCE00),
      ]);
    case 'NL':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFAE1C28),
        Color(0xFFFFFFFF),
        Color(0xFF21468B),
      ]);
    case 'RU':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFFFFFF),
        Color(0xFF0039A6),
        Color(0xFFD52B1E),
      ]);
    case 'UA':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFF0057B7),
        Color(0xFFFFD700),
      ]);
    case 'PL':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFFFFFF),
        Color(0xFFDC143C),
      ]);
    case 'ID':
    case 'MC':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFCE1126),
        Color(0xFFFFFFFF),
      ]);
    case 'AT':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFED2939),
        Color(0xFFFFFFFF),
        Color(0xFFED2939),
      ]);
    case 'BG':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFFFFFF),
        Color(0xFF00966E),
        Color(0xFFD62612),
      ]);
    case 'HU':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFCD2A3E),
        Color(0xFFFFFFFF),
        Color(0xFF436F4D),
      ]);
    case 'EE':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFF0072CE),
        Color(0xFF111111),
        Color(0xFFFFFFFF),
      ]);
    case 'LV':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFF9E3039),
        Color(0xFF9E3039),
        Color(0xFFFFFFFF),
        Color(0xFF9E3039),
        Color(0xFF9E3039),
      ]);
    case 'LT':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFDB913),
        Color(0xFF006A44),
        Color(0xFFC1272D),
      ]);
    case 'LU':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFED2939),
        Color(0xFFFFFFFF),
        Color(0xFF00A1DE),
      ]);
    case 'AM':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFD90012),
        Color(0xFF0033A0),
        Color(0xFFF2A800),
      ]);
    case 'AZ':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFF00B5E2),
        Color(0xFFEF3340),
        Color(0xFF509E2F),
      ]);
    case 'ES':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFAA151B),
        Color(0xFFF1BF00),
        Color(0xFFF1BF00),
        Color(0xFFAA151B),
      ]);
    case 'TH':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFA51931),
        Color(0xFFF4F5F8),
        Color(0xFF2D2A4A),
        Color(0xFF2D2A4A),
        Color(0xFFF4F5F8),
        Color(0xFFA51931),
      ]);
    case 'FR':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF0055A4),
        Color(0xFFFFFFFF),
        Color(0xFFEF4135),
      ]);
    case 'IT':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF009246),
        Color(0xFFFFFFFF),
        Color(0xFFCE2B37),
      ]);
    case 'BE':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF111111),
        Color(0xFFFDDA24),
        Color(0xFFEF3340),
      ]);
    case 'IE':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF169B62),
        Color(0xFFFFFFFF),
        Color(0xFFFF883E),
      ]);
    case 'RO':
    case 'MD':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF002B7F),
        Color(0xFFFCD116),
        Color(0xFFCE1126),
      ]);
    case 'FI':
      return const _NordicCrossPainter(
        bg: Color(0xFFFFFFFF),
        cross: Color(0xFF003580),
      );
    case 'SE':
      return const _NordicCrossPainter(
        bg: Color(0xFF006AA7),
        cross: Color(0xFFFECC00),
      );
    case 'DK':
      return const _NordicCrossPainter(
        bg: Color(0xFFC8102E),
        cross: Color(0xFFFFFFFF),
      );
    case 'NO':
      return const _NordicCrossPainter(
        bg: Color(0xFFBA0C2F),
        cross: Color(0xFF00205B),
        fimbriation: Color(0xFFFFFFFF),
      );
    case 'IS':
      return const _NordicCrossPainter(
        bg: Color(0xFF02529C),
        cross: Color(0xFFDC1E35),
        fimbriation: Color(0xFFFFFFFF),
      );
    case 'CH':
      return const _SwissPainter();
    case 'JP':
      return const _CenterDiscPainter(
        bg: Color(0xFFFFFFFF),
        disc: Color(0xFFBC002D),
      );
    case 'KR':
      return const _CenterDiscPainter(
        bg: Color(0xFFFFFFFF),
        disc: Color(0xFFCD2E3A),
        bottomHalf: Color(0xFF0047A0),
      );
    case 'TR':
      return const _TurkeyPainter();
    case 'US':
      return const _UsPainter();
    case 'GB':
    case 'UK':
      return const _UkPainter();
    case 'CA':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFFFF0000),
        Color(0xFFFFFFFF),
        Color(0xFFFFFFFF),
        Color(0xFFFF0000),
      ], centerDot: Color(0xFFFF0000));
    case 'CZ':
      return const _CzPainter();
    case 'BR':
      return const _BrPainter();
    case 'SG':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFEF3340),
        Color(0xFFFFFFFF),
      ]);
    case 'KZ':
      return const _CenterDiscPainter(
        bg: Color(0xFF00AFCA),
        disc: Color(0xFFFEC50C),
      );
    case 'AE':
      return const _AePainter();
    case 'GE':
      return const _SwissPainter(invert: true);
    case 'GR':
      return const _UsPainter(
        stripeA: Color(0xFF0D5EAF),
        stripeB: Color(0xFFFFFFFF),
        canton: Color(0xFF0D5EAF),
        cantonAccent: Color(0xFFFFFFFF),
      );
    case 'AU':
      return const _CantonFlagPainter(
        bg: Color(0xFF00008B),
        canton: Color(0xFFC8102E),
        dot: Color(0xFFFFFFFF),
      );
    case 'TW':
      return const _CantonFlagPainter(
        bg: Color(0xFFFE0000),
        canton: Color(0xFF000095),
        dot: Color(0xFFFFFFFF),
      );
    case 'HK':
      return const _CenterDiscPainter(
        bg: Color(0xFFDE2910),
        disc: Color(0xFFFFFFFF),
      );
    case 'VN':
    case 'CN':
      return const _CenterDiscPainter(
        bg: Color(0xFFDA251D),
        disc: Color(0xFFFFFF00),
      );
    case 'IN':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFF9933),
        Color(0xFFFFFFFF),
        Color(0xFF138808),
      ], centerDot: Color(0xFF000080));
    case 'PT':
      return const _VerticalStripesPainter(<Color>[
        Color(0xFF006600),
        Color(0xFFFF0000),
        Color(0xFFFF0000),
      ]);
    case 'IL':
      return const _HorizontalStripesPainter(<Color>[
        Color(0xFFFFFFFF),
        Color(0xFF0038B8),
        Color(0xFFFFFFFF),
        Color(0xFFFFFFFF),
        Color(0xFF0038B8),
        Color(0xFFFFFFFF),
      ], centerDot: Color(0xFF0038B8));
    default:
      return null;
  }
}

abstract class _FlagPainter extends CustomPainter {
  const _FlagPainter();

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

class _HorizontalStripesPainter extends _FlagPainter {
  const _HorizontalStripesPainter(this.colors, {this.centerDot});

  final List<Color> colors;
  final Color? centerDot;

  @override
  void paint(Canvas canvas, Size size) {
    final double h = size.height / colors.length;
    final Paint p = Paint();
    for (int i = 0; i < colors.length; i++) {
      p.color = colors[i];
      canvas.drawRect(
        Rect.fromLTWH(0, i * h, size.width, h + 0.5),
        p,
      );
    }
    if (centerDot != null) {
      p.color = centerDot!;
      canvas.drawCircle(
        Offset(size.width / 2, size.height / 2),
        size.height * 0.13,
        p,
      );
    }
  }
}

class _VerticalStripesPainter extends _FlagPainter {
  const _VerticalStripesPainter(this.colors, {this.centerDot});

  final List<Color> colors;
  final Color? centerDot;

  @override
  void paint(Canvas canvas, Size size) {
    final double w = size.width / colors.length;
    final Paint p = Paint();
    for (int i = 0; i < colors.length; i++) {
      p.color = colors[i];
      canvas.drawRect(
        Rect.fromLTWH(i * w, 0, w + 0.5, size.height),
        p,
      );
    }
    if (centerDot != null) {
      p.color = centerDot!;
      canvas.drawCircle(
        Offset(size.width / 2, size.height / 2),
        size.height * 0.18,
        p,
      );
    }
  }
}

class _NordicCrossPainter extends _FlagPainter {
  const _NordicCrossPainter({
    required this.bg,
    required this.cross,
    this.fimbriation,
  });

  final Color bg;
  final Color cross;
  final Color? fimbriation;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = bg;
    canvas.drawRect(Offset.zero & size, p);

    final double cx = size.width * 0.36;
    final double cy = size.height * 0.5;
    if (fimbriation != null) {
      p.color = fimbriation!;
      final double fw = size.height * 0.28;
      canvas.drawRect(Rect.fromLTWH(cx - fw / 2, 0, fw, size.height), p);
      canvas.drawRect(Rect.fromLTWH(0, cy - fw / 2, size.width, fw), p);
    }

    p.color = cross;
    final double cw = fimbriation != null
        ? size.height * 0.16
        : size.height * 0.24;
    canvas.drawRect(Rect.fromLTWH(cx - cw / 2, 0, cw, size.height), p);
    canvas.drawRect(Rect.fromLTWH(0, cy - cw / 2, size.width, cw), p);
  }
}

class _EuFlagPainter extends _FlagPainter {
  const _EuFlagPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = const Color(0xFF003399);
    canvas.drawRect(Offset.zero & size, p);

    p.color = const Color(0xFFFFCC00);
    final Offset center = Offset(size.width / 2, size.height / 2);
    final double radius = size.height * 0.32;
    final double dotR = (size.height * 0.055).clamp(0.7, 1.5);
    for (int i = 0; i < 12; i++) {
      final double angle = (i * math.pi * 2) / 12;
      canvas.drawCircle(
        Offset(
          center.dx + math.cos(angle) * radius,
          center.dy + math.sin(angle) * radius,
        ),
        dotR,
        p,
      );
    }
  }
}

class _SwissPainter extends _FlagPainter {
  const _SwissPainter({this.invert = false});

  final bool invert;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()
      ..color = invert ? const Color(0xFFFFFFFF) : const Color(0xFFD52B1E);
    canvas.drawRect(Offset.zero & size, p);

    p.color = invert ? const Color(0xFFFF0000) : const Color(0xFFFFFFFF);
    final double t = size.height * 0.2;
    final double l = size.height * 0.56;
    final double cx = size.width / 2;
    final double cy = size.height / 2;
    canvas.drawRect(Rect.fromCenter(center: Offset(cx, cy), width: t, height: l), p);
    canvas.drawRect(Rect.fromCenter(center: Offset(cx, cy), width: l, height: t), p);
  }
}

class _CenterDiscPainter extends _FlagPainter {
  const _CenterDiscPainter({
    required this.bg,
    required this.disc,
    this.bottomHalf,
  });

  final Color bg;
  final Color disc;
  final Color? bottomHalf;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = bg;
    canvas.drawRect(Offset.zero & size, p);
    final Offset c = Offset(size.width / 2, size.height / 2);
    final double r = size.height * 0.26;
    if (bottomHalf != null) {
      p.color = bottomHalf!;
      canvas.drawArc(
        Rect.fromCircle(center: c, radius: r),
        0,
        math.pi,
        true,
        p,
      );
      p.color = disc;
      canvas.drawArc(
        Rect.fromCircle(center: c, radius: r),
        math.pi,
        math.pi,
        true,
        p,
      );
    } else {
      p.color = disc;
      canvas.drawCircle(c, r, p);
    }
  }
}

class _TurkeyPainter extends _FlagPainter {
  const _TurkeyPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = const Color(0xFFE30A17);
    canvas.drawRect(Offset.zero & size, p);

    p.color = const Color(0xFFFFFFFF);
    canvas.drawCircle(
      Offset(size.width * 0.40, size.height * 0.5),
      size.height * 0.24,
      p,
    );
    p.color = const Color(0xFFE30A17);
    canvas.drawCircle(
      Offset(size.width * 0.46, size.height * 0.5),
      size.height * 0.19,
      p,
    );
    p.color = const Color(0xFFFFFFFF);
    canvas.drawCircle(
      Offset(size.width * 0.64, size.height * 0.5),
      size.height * 0.08,
      p,
    );
  }
}

class _UsPainter extends _FlagPainter {
  const _UsPainter({
    this.stripeA = const Color(0xFFB22234),
    this.stripeB = const Color(0xFFFFFFFF),
    this.canton = const Color(0xFF3C3B6E),
    this.cantonAccent,
  });

  final Color stripeA;
  final Color stripeB;
  final Color canton;
  final Color? cantonAccent;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint();
    const int stripes = 7;
    final double h = size.height / stripes;
    for (int i = 0; i < stripes; i++) {
      p.color = i.isEven ? stripeA : stripeB;
      canvas.drawRect(Rect.fromLTWH(0, i * h, size.width, h + 0.5), p);
    }
    p.color = canton;
    final double cw = size.width * 0.44;
    final double ch = h * 4;
    canvas.drawRect(Rect.fromLTWH(0, 0, cw, ch), p);
    if (cantonAccent != null) {
      p.color = cantonAccent!;
      final double t = ch * 0.24;
      canvas.drawRect(Rect.fromLTWH(cw / 2 - t / 2, 0, t, ch), p);
      canvas.drawRect(Rect.fromLTWH(0, ch / 2 - t / 2, cw, t), p);
    }
  }
}

class _UkPainter extends _FlagPainter {
  const _UkPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = const Color(0xFF012169);
    canvas.drawRect(Offset.zero & size, p);

    p
      ..color = const Color(0xFFFFFFFF)
      ..strokeWidth = size.height * 0.16;
    canvas.drawLine(Offset.zero, Offset(size.width, size.height), p);
    canvas.drawLine(Offset(size.width, 0), Offset(0, size.height), p);

    p
      ..color = const Color(0xFFC8102E)
      ..strokeWidth = size.height * 0.08;
    canvas.drawLine(Offset.zero, Offset(size.width, size.height), p);
    canvas.drawLine(Offset(size.width, 0), Offset(0, size.height), p);

    p.style = PaintingStyle.fill;
    p.color = const Color(0xFFFFFFFF);
    final double wT = size.height * 0.28;
    canvas.drawRect(
      Rect.fromLTWH(size.width / 2 - wT / 2, 0, wT, size.height),
      p,
    );
    canvas.drawRect(
      Rect.fromLTWH(0, size.height / 2 - wT / 2, size.width, wT),
      p,
    );

    p.color = const Color(0xFFC8102E);
    final double rT = size.height * 0.16;
    canvas.drawRect(
      Rect.fromLTWH(size.width / 2 - rT / 2, 0, rT, size.height),
      p,
    );
    canvas.drawRect(
      Rect.fromLTWH(0, size.height / 2 - rT / 2, size.width, rT),
      p,
    );
  }
}

class _CzPainter extends _FlagPainter {
  const _CzPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = const Color(0xFFFFFFFF);
    canvas.drawRect(Rect.fromLTWH(0, 0, size.width, size.height / 2), p);
    p.color = const Color(0xFFD7141A);
    canvas.drawRect(
      Rect.fromLTWH(0, size.height / 2, size.width, size.height / 2),
      p,
    );
    final Path tri = Path()
      ..moveTo(0, 0)
      ..lineTo(size.width * 0.5, size.height * 0.5)
      ..lineTo(0, size.height)
      ..close();
    p.color = const Color(0xFF11457E);
    canvas.drawPath(tri, p);
  }
}

class _BrPainter extends _FlagPainter {
  const _BrPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = const Color(0xFF009C3B);
    canvas.drawRect(Offset.zero & size, p);
    final Path diamond = Path()
      ..moveTo(size.width / 2, size.height * 0.14)
      ..lineTo(size.width * 0.86, size.height / 2)
      ..lineTo(size.width / 2, size.height * 0.86)
      ..lineTo(size.width * 0.14, size.height / 2)
      ..close();
    p.color = const Color(0xFFFFDF00);
    canvas.drawPath(diamond, p);
    p.color = const Color(0xFF002776);
    canvas.drawCircle(
      Offset(size.width / 2, size.height / 2),
      size.height * 0.18,
      p,
    );
  }
}

class _AePainter extends _FlagPainter {
  const _AePainter();

  @override
  void paint(Canvas canvas, Size size) {
    final double h = size.height / 3;
    final Paint p = Paint();
    p.color = const Color(0xFF00732F);
    canvas.drawRect(Rect.fromLTWH(0, 0, size.width, h), p);
    p.color = const Color(0xFFFFFFFF);
    canvas.drawRect(Rect.fromLTWH(0, h, size.width, h), p);
    p.color = const Color(0xFF111111);
    canvas.drawRect(Rect.fromLTWH(0, h * 2, size.width, h), p);
    p.color = const Color(0xFFFF0000);
    canvas.drawRect(Rect.fromLTWH(0, 0, size.width * 0.25, size.height), p);
  }
}

class _CantonFlagPainter extends _FlagPainter {
  const _CantonFlagPainter({
    required this.bg,
    required this.canton,
    required this.dot,
  });

  final Color bg;
  final Color canton;
  final Color dot;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()..color = bg;
    canvas.drawRect(Offset.zero & size, p);
    p.color = canton;
    canvas.drawRect(
      Rect.fromLTWH(0, 0, size.width * 0.45, size.height * 0.5),
      p,
    );
    p.color = dot;
    canvas.drawCircle(
      Offset(size.width * 0.72, size.height * 0.5),
      size.height * 0.12,
      p,
    );
  }
}
