// Package rpc implements the binary length-prefixed Protobuf IPC server,
// extensible handler registry, monotonic event bus with Speed throttling and
// EventGap overflow detection, and protojson logging helpers per TDD v3.5 ADR-006.
package rpc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	// MaxFrameBytes enforces the 256 KiB IPC payload limit (TDD v3.5 ADR-006).
	MaxFrameBytes uint32 = 262144
	// DefaultPipeName is the canonical Windows Named Pipe path.
	DefaultPipeName = `\\.\pipe\gungnir-vpn-engine`
)

var (
	ErrFrameTooLarge = errors.New("rpc: frame exceeds 256 KiB maximum")
	ErrEmptyFrame    = errors.New("rpc: zero-length frame rejected")
)

// ReadFrame reads a 4-byte big-endian length-prefixed binary frame from r.
// Zero-length frames and frames exceeding MaxFrameBytes (262144) are rejected
// BEFORE allocating the payload buffer.
func ReadFrame(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(hdr[:])
	if length == 0 {
		return nil, ErrEmptyFrame
	}
	if length > MaxFrameBytes {
		return nil, fmt.Errorf("%w: %d > %d", ErrFrameTooLarge, length, MaxFrameBytes)
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteFrame writes a 4-byte big-endian length prefix followed by payload to w.
func WriteFrame(w io.Writer, payload []byte) error {
	if w == nil {
		return io.ErrClosedPipe
	}
	n := len(payload)
	if n == 0 {
		return ErrEmptyFrame
	}
	if uint32(n) > MaxFrameBytes {
		return fmt.Errorf("%w: %d > %d", ErrFrameTooLarge, n, MaxFrameBytes)
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(n))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadEnvelope reads and unmarshals a length-prefixed EngineEnvelope from r.
func ReadEnvelope(r io.Reader) (*enginev1.EngineEnvelope, error) {
	frame, err := ReadFrame(r)
	if err != nil {
		return nil, err
	}
	var env enginev1.EngineEnvelope
	if err := proto.Unmarshal(frame, &env); err != nil {
		return nil, fmt.Errorf("rpc: unmarshal envelope: %w", err)
	}
	return &env, nil
}

// WriteEnvelope marshals and writes a length-prefixed EngineEnvelope to w.
func WriteEnvelope(w io.Writer, env *enginev1.EngineEnvelope) error {
	if env == nil {
		return ErrEmptyFrame
	}
	wire, err := proto.Marshal(env)
	if err != nil {
		return fmt.Errorf("rpc: marshal envelope: %w", err)
	}
	return WriteFrame(w, wire)
}

// FormatProtoJSON formats any Protobuf message via protojson for structured logs
// and vpnctl --json output per TDD v3.5 ADR-006.
func FormatProtoJSON(msg proto.Message) (string, error) {
	if msg == nil {
		return "{}", nil
	}
	b, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
