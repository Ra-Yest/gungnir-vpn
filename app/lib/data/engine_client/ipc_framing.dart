import 'dart:typed_data';

import 'package:gungnir_api/gungnir_api.dart' as pb;

/// Maximum permitted binary Protobuf IPC payload size (256 KiB, ADR-006).
const int kMaxIpcFrameBytes = 262144;

/// Canonical wire protocol version verified in `Hello`.
const int kIpcProtocolVersion = 1;

/// Canonical Windows Named Pipe endpoint.
const String kDefaultPipeName = r'\\.\pipe\gungnir-vpn-engine';

/// Exception thrown when IPC binary length-prefixed framing fails validation.
class IpcFramingException implements Exception {
  const IpcFramingException(
    this.code,
    this.message, {
    this.declaredLength,
  });

  final pb.ErrorCode code;
  final String message;
  final int? declaredLength;

  @override
  String toString() =>
      'IpcFramingException(${code.name}, len=$declaredLength): $message';
}

/// Encodes [payload] with a 4-byte unsigned big-endian length prefix.
///
/// Rejects empty payloads (`== 0`) and payloads exceeding [kMaxIpcFrameBytes]
/// (`> 262144` bytes).
Uint8List encodeIpcFrame(Uint8List payload) {
  final int length = payload.length;
  if (length == 0) {
    throw const IpcFramingException(
      pb.ErrorCode.ERROR_CODE_EMPTY_FRAME,
      'zero-length IPC frame is forbidden',
      declaredLength: 0,
    );
  }
  if (length > kMaxIpcFrameBytes) {
    throw IpcFramingException(
      pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE,
      'IPC frame $length bytes exceeds $kMaxIpcFrameBytes limit',
      declaredLength: length,
    );
  }

  final Uint8List framed = Uint8List(4 + length);
  final ByteData hdr = ByteData.sublistView(framed, 0, 4);
  hdr.setUint32(0, length, Endian.big);
  framed.setRange(4, 4 + length, payload);
  return framed;
}

/// Incremental 4-byte big-endian length-prefixed frame decoder.
///
/// Validates the 4-byte length prefix BEFORE allocating the payload buffer so
/// malicious or corrupt headers (`0` or `> 262144`) never trigger large
/// allocations (`C-IPC-WIRE` `[WIRE-1]`).
class IpcFrameDecoder {
  final Uint8List _headerBuf = Uint8List(4);
  int _headerOffset = 0;

  Uint8List? _payloadBuf;
  int _payloadOffset = 0;

  bool _poisoned = false;

  /// Feeds [chunk] into the decoder and returns zero or more complete frames.
  ///
  /// Throws [IpcFramingException] immediately upon reading an invalid 4-byte
  /// length header (`0` or `> 262144`) without allocating any payload buffer.
  List<Uint8List> addChunk(Uint8List chunk) {
    if (_poisoned) {
      throw const IpcFramingException(
        pb.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        'decoder is in poisoned state after framing error',
      );
    }

    final List<Uint8List> frames = <Uint8List>[];
    int cursor = 0;

    while (cursor < chunk.length) {
      if (_payloadBuf == null) {
        final int needed = 4 - _headerOffset;
        final int take =
            (chunk.length - cursor) < needed ? (chunk.length - cursor) : needed;
        _headerBuf.setRange(_headerOffset, _headerOffset + take, chunk, cursor);
        _headerOffset += take;
        cursor += take;

        if (_headerOffset < 4) {
          break;
        }

        final int length =
            ByteData.sublistView(_headerBuf, 0, 4).getUint32(0, Endian.big);
        _headerOffset = 0;

        if (length == 0) {
          _poisoned = true;
          throw const IpcFramingException(
            pb.ErrorCode.ERROR_CODE_EMPTY_FRAME,
            'received zero-length IPC frame (0x00000000)',
            declaredLength: 0,
          );
        }
        if (length > kMaxIpcFrameBytes) {
          _poisoned = true;
          throw IpcFramingException(
            pb.ErrorCode.ERROR_CODE_FRAME_TOO_LARGE,
            'declared IPC frame length $length exceeds $kMaxIpcFrameBytes bytes',
            declaredLength: length,
          );
        }

        // Only allocate payload buffer AFTER length passes bounds checks.
        _payloadBuf = Uint8List(length);
        _payloadOffset = 0;
      }

      final Uint8List target = _payloadBuf!;
      final int remaining = target.length - _payloadOffset;
      final int take = (chunk.length - cursor) < remaining
          ? (chunk.length - cursor)
          : remaining;
      target.setRange(_payloadOffset, _payloadOffset + take, chunk, cursor);
      _payloadOffset += take;
      cursor += take;

      if (_payloadOffset == target.length) {
        frames.add(target);
        _payloadBuf = null;
        _payloadOffset = 0;
      }
    }

    return frames;
  }

  /// Resets decoder state for reuse.
  void reset() {
    _headerOffset = 0;
    _payloadBuf = null;
    _payloadOffset = 0;
    _poisoned = false;
  }
}
