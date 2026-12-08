//go:build windows

// Package zapret implements the Windows Zapret (Flowseal/zapret-discord-youtube
// v1.10.4+) backend for Gungnir VPN: SHA-256 verified downloader with Zone.Identifier
// removal and atomic backup/rollback preserving lists/*-user.txt, manifest-only
// strategy selection (general, ALT..ALT13, FAKE TLS AUTO), 3-mode GameFilter
// (Off / RTMP-safe 1024-1934,1936-65535 / Full 1024-65535), ipset modes,
// C-HYBRID-LISTS coordination, Windows Job Object binding for winws.exe, and
// cancellable strategy auto-probe streaming StepProgress events over IPC.
package zapret

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

const (
	// DefaultRepo is the canonical upstream Flowseal Zapret repository.
	DefaultRepo = "Flowseal/zapret-discord-youtube"
	// DefaultVersion is the minimum pinned Flowseal Zapret release version.
	DefaultVersion = "v1.10.4"
	// DefaultStrategyID is the default balanced strategy from the Flowseal manifest.
	DefaultStrategyID = "general-alt"
	// ManifestFileName is the optional JSON strategy manifest stored inside the Zapret directory.
	ManifestFileName = "manifest.json"
	// WinwsRelPath is the canonical relative path to winws.exe inside an installed Flowseal v1 bundle.
	WinwsRelPath = "bin/winws.exe"
	// Winws2RelPath is the canonical relative path to winws2.exe inside an installed Flowseal v2 bundle.
	Winws2RelPath = "bin/winws2.exe"

	// GameFilterRTMPSafeRange excludes RTMP port 1935 to prevent OBS/streaming breakage.
	GameFilterRTMPSafeRange = "1024-1934,1936-65535"
	// GameFilterFullRange covers the full unprivileged UDP/TCP port range.
	GameFilterFullRange = "1024-65535"
)

var (
	// ErrInvalidStrategy is returned when a strategy ID is malformed or absent from the manifest.
	ErrInvalidStrategy = errors.New("zapret: strategy_id is not in Flowseal manifest")
	strategyIDPattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

// StrategySpec describes one manifest-defined Flowseal strategy and its safe daemon-side CLI template.
type StrategySpec struct {
	ID                       string   `json:"id"`
	DisplayName              string   `json:"display_name"`
	Description              string   `json:"description"`
	Recommended              bool     `json:"recommended"`
	DesyncArgs               []string `json:"desync_args,omitempty"`
	LuaDesyncArgs            []string `json:"lua_desync_args,omitempty"`
	YoutubeLuaDesyncArgs     []string `json:"youtube_lua_desync_args,omitempty"`
	GooglevideoLuaDesyncArgs []string `json:"googlevideo_lua_desync_args,omitempty"`
	DiscordMediaLuaDesyncArgs []string `json:"discord_media_lua_desync_args,omitempty"`
	QuicLuaDesyncArgs        []string `json:"quic_lua_desync_args,omitempty"`
}

// CanonicalStrategies returns the built-in Flowseal v1.10.4+ / v2.0.0+ manifest catalog
// (general, ALT..ALT13, FAKE TLS AUTO, MGTS, Simple Fake).
func CanonicalStrategies() []StrategySpec {
	return []StrategySpec{
		{
			ID:          "general",
			DisplayName: "General",
			Description: "Базовая стратегия Flowseal для обхода DPI",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
		},
		{
			ID:          "general-alt",
			DisplayName: "ALT",
			Description: "Сбалансированная стратегия для большинства провайдеров",
			Recommended: true,
			DesyncArgs:  []string{"--dpi-desync=fake,fakedsplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=stun2:tcp_ts=-600000:repeats=6",
				"--lua-desync=fake:blob=tls_google2:tcp_ts=-600000:repeats=6",
				"--lua-desync=fakedsplit:tcp_ts=-600000:repeats=6",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=6",
				"--lua-desync=fakedsplit:tcp_ts=-600000:repeats=6",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=6",
				"--lua-desync=fakedsplit:pos=1,sld+1,midsld+1:tcp_ts=-600000:seqovl=620:nofake4:ip_id=zero:repeats=5",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=5",
				"--lua-desync=fakedsplit:pos=1,sld+1,midsld+1:tcp_ts=-600000:nofake4:ip_id=zero:repeats=5",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=4",
				"--lua-desync=fake:blob=quic_google3:repeats=1",
				"--lua-desync=send:repeats=1:dir=out",
			},
		},
		{
			ID:          "general-alt2",
			DisplayName: "ALT2",
			Description: "Альтернативный профиль с multidisorder для HTTP/TLS",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-seqovl=652", "--dpi-desync-split-pos=2"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google",
			},
		},
		{
			ID:          "general-alt3",
			DisplayName: "ALT3",
			Description: "Профиль с hostfakesplit для строгой фильтрации SNI",
			DesyncArgs:  []string{"--dpi-desync=hostfakesplit", "--dpi-desync-repeats=4", "--dpi-desync-fooling=ts,md5sig"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=ya.ru:tcp_ts=-600000",
				"--lua-desync=hostfakesplit:host=ya.ru:tcp_ts=-600000",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000",
				"--lua-desync=hostfakesplit:host=ya.ru:tcp_ts=-600000",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:ip_id=zero",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000",
			},
		},
		{
			ID:          "general-alt4",
			DisplayName: "ALT4",
			Description: "Комбинированный fake + multisplit для TLS/QUIC",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-split-pos=1,midsld", "--dpi-desync-fooling=badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=stun:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:repeats=6",
				"--lua-desync=fake:blob=tls_google:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:repeats=6",
				"--lua-desync=multisplit",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:repeats=6",
				"--lua-desync=multisplit",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:ip_id=zero:repeats=11",
				"--lua-desync=fake:blob=tls_google3:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:ip_id=zero:repeats=6",
				"--lua-desync=multisplit:pos=1,sld,sld+3,endhost-1:seqovl=600:seqovl_pattern=tls_google3:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_seq=1000:tcp_ack=-66000:tcp_ts_up:repeats=6",
				"--lua-desync=multisplit",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=2",
				"--lua-desync=fake:blob=quic_google3:repeats=1",
				"--lua-desync=udplen:increment=32:min=1200:max=1300",
			},
		},
		{
			ID:          "general-alt5",
			DisplayName: "ALT5",
			Description: "Профиль с syndata и fake-пакетами",
			DesyncArgs:  []string{"--dpi-desync=syndata,multidisorder", "--dpi-desync-repeats=6", "--dpi-desync-fooling=badseq"},
			LuaDesyncArgs: []string{
				"--lua-desync=syndata",
				"--payload=tls_client_hello,http_req",
				"--lua-desync=fake:blob=tls_google3:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=7",
				"--lua-desync=fake:blob=stun2:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=3",
				"--lua-desync=multidisorder:pos=1,midsld:ip_id=zero",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=5",
				"--lua-desync=fake:blob=quic_google3:repeats=1",
				"--lua-desync=udplen:increment=32:min=1200:max=1300",
			},
		},
		{
			ID:          "general-alt6",
			DisplayName: "ALT6",
			Description: "Облегчённый профиль с коротким TTL/split",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-seqovl=681", "--dpi-desync-split-pos=1"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
		},
		{
			ID:          "general-alt7",
			DisplayName: "ALT7",
			Description: "Профиль ALT7 с расширенным TLS fake-шаблоном",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=8", "--dpi-desync-fooling=badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=multisplit:pos=2,sld+2,midsld+2,endhost-3:seqovl=600:seqovl_pattern=tls_google3",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=2,sld+2,midsld+2,endhost-3:seqovl=600:seqovl_pattern=tls_google3:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=multisplit:pos=2,sld+2,midsld+2,endhost-3:seqovl=600:seqovl_pattern=tls_google3",
			},
		},
		{
			ID:          "general-alt8",
			DisplayName: "ALT8",
			Description: "Профиль ALT8 для ТСПУ с фрагментацией ClientHello",
			DesyncArgs:  []string{"--dpi-desync=fake,multidisorder", "--dpi-desync-split-pos=1,sniext+1", "--dpi-desync-fooling=ts"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tcp_seq=2:tcp_ack=-66000:tcp_ts_up:repeats=6",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_seq=2:tcp_ack=-66000:tcp_ts_up:repeats=6",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tcp_seq=2:tcp_ack=-66000:tcp_ts_up:ip_id=zero:repeats=6",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tcp_seq=2:tcp_ack=-66000:tcp_ts_up:repeats=6",
			},
		},
		{
			ID:          "general-alt9",
			DisplayName: "ALT9",
			Description: "Профиль ALT9 с hostfakesplit и badseq",
			DesyncArgs:  []string{"--dpi-desync=hostfakesplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=hostfakesplit:host=ozon.ru:tcp_ts=-600000:tcp_md5:repeats=4",
			},
			GooglevideoLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_ts=-600000:ip_id=zero:repeats=11",
				"--lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=4",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:repeats=4",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=4:ip_id=zero",
				"--lua-desync=fake:blob=quic_google3:repeats=1:ip_id=zero",
				"--lua-desync=send:repeats=1:dir=out:ip_id=zero",
			},
		},
		{
			ID:          "general-alt10",
			DisplayName: "ALT10",
			Description: "Профиль ALT10 с двойным split по midsld",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-pos=2,midsld", "--dpi-desync-split-seqovl=308"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=stun:tcp_ts=-600000:repeats=6",
				"--lua-desync=fake:blob=tls_4pda:tcp_ts=-600000:repeats=6",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=6",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:ip_id=zero:repeats=6",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=6",
			},
		},
		{
			ID:          "general-alt11",
			DisplayName: "ALT11",
			Description: "Профиль ALT11 для нестабильных мобильных и проводных сетей",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=md5sig,ts"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=stun2:tcp_ts=-600000:repeats=8",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=661:seqovl_pattern=tls_sferum",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=661:seqovl_pattern=tls_sferum",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=7",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=6",
				"--lua-desync=multisplit:pos=sld,sld+3,endhost-1:seqovl=600:seqovl_pattern=tls_google3:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=4",
				"--lua-desync=fake:blob=quic_google3:repeats=1",
				"--lua-desync=udplen:increment=32:min=1200:max=1300",
			},
		},
		{
			ID:          "general-alt12",
			DisplayName: "ALT12",
			Description: "Профиль ALT12 с агрессивной десинхронизацией QUIC/TLS",
			DesyncArgs:  []string{"--dpi-desync=fake,fakedsplit", "--dpi-desync-repeats=10", "--dpi-desync-fooling=ts,badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=stun:tcp_ts=-600000:repeats=8",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=661:seqovl_pattern=tls_sferum",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=661:seqovl_pattern=tls_sferum",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=8",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google:repeats=11",
			},
		},
		{
			ID:          "general-alt13",
			DisplayName: "ALT13",
			Description: "Профиль ALT13 (Flowseal v1.10.4+) для усиленного DPI",
			DesyncArgs:  []string{"--dpi-desync=fake,hostfakesplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=ts,badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_sochi_park:tcp_ts=-600000:repeats=5",
				"--lua-desync=fake:blob=stun2:tcp_ts=-600000:repeats=5",
				"--lua-desync=hostfakesplit:host=mail.ru:tcp_ts=-600000:repeats=5",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sochi_park:tcp_ts=-600000:repeats=5",
				"--lua-desync=hostfakesplit:host=mail.ru:tcp_ts=-600000:repeats=5",
			},
			GooglevideoLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_ts=-600000:ip_id=zero:repeats=11",
				"--lua-desync=fake:blob=tls_sochi_park:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:repeats=4",
				"--lua-desync=multisplit:pos=1,sld+2,midsld+2,endhost-3:seqovl=717:seqovl_pattern=tls_google2:ip_id=zero",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=hostfakesplit:host=www.google.com:midhost=midsld-1:tcp_ts=-600000:ip_id=zero:repeats=4",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=7",
				"--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google:repeats=5",
				"--lua-desync=quic_upgrade",
			},
		},
		{
			ID:          "general-fake-tls-auto",
			DisplayName: "FAKE TLS AUTO",
			Description: "Автоматический fake TLS ClientHello для обхода DPI",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts", "--dpi-desync-autottl=2"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_seq=-10000:tcp_ack=-66000:repeats=11",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=-10000:tcp_ack=-66000:repeats=11",
				"--lua-desync=multidisorder:pos=1,midsld",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_seq=-10000:tcp_ack=-66000:repeats=11",
				"--lua-desync=multidisorder:pos=1,midsld",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=11",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=11",
				"--lua-desync=multidisorder:pos=1,midsld:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=zero4:tcp_seq=-10000:tcp_ack=-66000:repeats=11",
				"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_seq=-10000:tcp_ack=-66000:repeats=11",
				"--lua-desync=multidisorder:pos=1,midsld",
			},
			QuicLuaDesyncArgs: []string{
				"--payload=quic_initial",
				"--lua-desync=fake:blob=quic_google2:repeats=2",
				"--lua-desync=fake:blob=quic_google3:repeats=1",
				"--lua-desync=udplen:increment=32:pattern=zero4:min=1200:max=1300",
			},
		},
		{
			ID:          "general-mgts",
			DisplayName: "MGTS",
			Description: "Специализированный профиль для сетей МГТС/МТС",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=badseq"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello,http_req",
				"--lua-desync=fake:blob=fake_default_tls:tcp_seq=-10000:tcp_ack=-66000:repeats=8",
				"--lua-desync=multisplit:pos=1",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=fake_default_tls:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=8",
				"--lua-desync=multisplit:pos=1:ip_id=zero",
			},
		},
		{
			ID:          "general-simple-fake",
			DisplayName: "Simple Fake",
			Description: "Минималистичный профиль fake-пакетов",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=4", "--dpi-desync-fooling=ts"},
			LuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=6",
				"--payload=http_req",
				"--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=6",
			},
			YoutubeLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero",
			},
			DiscordMediaLuaDesyncArgs: []string{
				"--payload=tls_client_hello",
				"--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=6",
			},
		},
	}
}

// GameFilterPortRange returns the %GameFilter% TCP/UDP port range for mode.
func GameFilterPortRange(mode enginev1.ZapretGameFilterMode) string {
	switch mode {
	case enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE:
		return GameFilterRTMPSafeRange
	case enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL:
		return GameFilterFullRange
	default:
		return ""
	}
}

// StrategyCatalog holds an immutable-on-read set of validated Flowseal manifest strategies.
type StrategyCatalog struct {
	ordered []StrategySpec
	byID    map[string]StrategySpec
}

// NewStrategyCatalog constructs a StrategyCatalog from specs (or CanonicalStrategies if empty).
func NewStrategyCatalog(specs []StrategySpec) *StrategyCatalog {
	if len(specs) == 0 {
		specs = CanonicalStrategies()
	}
	byID := make(map[string]StrategySpec, len(specs))
	ordered := make([]StrategySpec, 0, len(specs))
	for _, s := range specs {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		if _, dup := byID[id]; dup {
			continue
		}
		cp := s
		cp.ID = id
		cp.DesyncArgs = append([]string(nil), s.DesyncArgs...)
		cp.LuaDesyncArgs = append([]string(nil), s.LuaDesyncArgs...)
		cp.YoutubeLuaDesyncArgs = append([]string(nil), s.YoutubeLuaDesyncArgs...)
		cp.GooglevideoLuaDesyncArgs = append([]string(nil), s.GooglevideoLuaDesyncArgs...)
		cp.DiscordMediaLuaDesyncArgs = append([]string(nil), s.DiscordMediaLuaDesyncArgs...)
		cp.QuicLuaDesyncArgs = append([]string(nil), s.QuicLuaDesyncArgs...)
		byID[id] = cp
		ordered = append(ordered, cp)
	}
	return &StrategyCatalog{
		ordered: ordered,
		byID:    byID,
	}
}

// LoadManifestFromDir reads manifest.json from zapretDir if present and merges/overrides
// valid entries while guaranteeing zero raw CLI injection from untrusted files.
func LoadManifestFromDir(zapretDir string) *StrategyCatalog {
	if strings.TrimSpace(zapretDir) == "" {
		return NewStrategyCatalog(nil)
	}
	p := filepath.Join(zapretDir, ManifestFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return NewStrategyCatalog(nil)
	}
	var doc struct {
		Strategies []StrategySpec `json:"strategies"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Strategies) == 0 {
		return NewStrategyCatalog(nil)
	}
	canonical := NewStrategyCatalog(nil)
	var sanitized []StrategySpec
	for _, s := range doc.Strategies {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		// Never trust arbitrary CLI args from disk unless they match canonical templates
		// or safe --dpi-desync-* / --lua-desync-* flag prefixes without shell metacharacters.
		s.DesyncArgs = filterSafeDesyncArgs(s.DesyncArgs)
		s.LuaDesyncArgs = filterSafeLuaDesyncArgs(s.LuaDesyncArgs)
		s.YoutubeLuaDesyncArgs = filterSafeLuaDesyncArgs(s.YoutubeLuaDesyncArgs)
		s.GooglevideoLuaDesyncArgs = filterSafeLuaDesyncArgs(s.GooglevideoLuaDesyncArgs)
		s.DiscordMediaLuaDesyncArgs = filterSafeLuaDesyncArgs(s.DiscordMediaLuaDesyncArgs)
		s.QuicLuaDesyncArgs = filterSafeLuaDesyncArgs(s.QuicLuaDesyncArgs)
		if base, ok := canonical.Lookup(id); ok {
			if len(s.DesyncArgs) == 0 {
				s.DesyncArgs = base.DesyncArgs
			}
			if len(s.LuaDesyncArgs) == 0 {
				s.LuaDesyncArgs = base.LuaDesyncArgs
			}
			if len(s.YoutubeLuaDesyncArgs) == 0 {
				s.YoutubeLuaDesyncArgs = base.YoutubeLuaDesyncArgs
			}
			if len(s.GooglevideoLuaDesyncArgs) == 0 {
				s.GooglevideoLuaDesyncArgs = base.GooglevideoLuaDesyncArgs
			}
			if len(s.DiscordMediaLuaDesyncArgs) == 0 {
				s.DiscordMediaLuaDesyncArgs = base.DiscordMediaLuaDesyncArgs
			}
			if len(s.QuicLuaDesyncArgs) == 0 {
				s.QuicLuaDesyncArgs = base.QuicLuaDesyncArgs
			}
			if s.DisplayName == "" {
				s.DisplayName = base.DisplayName
			}
			if s.Description == "" {
				s.Description = base.Description
			}
		}
		sanitized = append(sanitized, s)
	}
	if len(sanitized) == 0 {
		return canonical
	}
	return NewStrategyCatalog(sanitized)
}

// Lookup returns the StrategySpec for id if present in the manifest.
func (c *StrategyCatalog) Lookup(id string) (StrategySpec, bool) {
	if c == nil {
		return StrategySpec{}, false
	}
	spec, ok := c.byID[strings.TrimSpace(id)]
	return spec, ok
}

// IDs returns all allowed manifest strategy IDs in display order.
func (c *StrategyCatalog) IDs() []string {
	if c == nil {
		return nil
	}
	out := make([]string, len(c.ordered))
	for i, s := range c.ordered {
		out[i] = s.ID
	}
	return out
}

// ProtoStrategies returns the catalog serialized as Protobuf ZapretStrategy messages.
func (c *StrategyCatalog) ProtoStrategies() []*enginev1.ZapretStrategy {
	if c == nil {
		return nil
	}
	out := make([]*enginev1.ZapretStrategy, len(c.ordered))
	for i, s := range c.ordered {
		out[i] = &enginev1.ZapretStrategy{
			Id:          s.ID,
			DisplayName: s.DisplayName,
			Description: s.Description,
			Recommended: s.Recommended,
		}
	}
	return out
}

// WinwsArgsOptions configures optional mode-specific WinDivert filtering.
type WinwsArgsOptions struct {
	// HybridTunCIDR, when non-empty in Hybrid mode, excludes packets sourced
	// from the local Xray TUN subnet via winws2 --wf-raw-filter so WinDivert
	// does not desync traffic entering utun10 before Xray reads it.
	HybridTunCIDR string
}

// BuildHybridTunRawFilter returns a WinDivert --wf-raw-filter expression that
// excludes packets whose source IP falls within the TUN subnet (e.g. 172.19.0.0/30).
// Returns empty string if tunGatewayCIDR is empty or invalid.
func BuildHybridTunRawFilter(tunGatewayCIDR string) string {
	s := strings.TrimSpace(tunGatewayCIDR)
	if s == "" {
		return ""
	}
	var pfx netip.Prefix
	if parsed, err := netip.ParsePrefix(s); err == nil {
		pfx = parsed
	} else if addr, aErr := netip.ParseAddr(s); aErr == nil {
		unmapped := addr.Unmap()
		pfx = netip.PrefixFrom(unmapped, unmapped.BitLen())
	} else {
		return ""
	}
	if pfx.Addr().Is4In6() {
		unmapped := pfx.Addr().Unmap()
		bits := pfx.Bits() - 96
		if bits < 0 {
			bits = 0
		}
		pfx = netip.PrefixFrom(unmapped, bits)
	}
	pfx = pfx.Masked()
	start := pfx.Addr()
	if start.Is4() {
		if pfx.Bits() == 32 {
			return fmt.Sprintf("(!ip or ip.SrcAddr != %s)", start)
		}
		end := prefixLastAddr(pfx)
		return fmt.Sprintf("(!ip or ip.SrcAddr < %s or ip.SrcAddr > %s)", start, end)
	}
	if start.Is6() {
		if pfx.Bits() == 128 {
			return fmt.Sprintf("(!ipv6 or ipv6.SrcAddr != %s)", start)
		}
		end := prefixLastAddr(pfx)
		return fmt.Sprintf("(!ipv6 or ipv6.SrcAddr < %s or ipv6.SrcAddr > %s)", start, end)
	}
	return ""
}

func prefixLastAddr(pfx netip.Prefix) netip.Addr {
	pfx = pfx.Masked()
	addr := pfx.Addr()
	if addr.Is4() {
		b := addr.As4()
		u := binary.BigEndian.Uint32(b[:])
		hostBits := 32 - pfx.Bits()
		if hostBits > 0 {
			u |= uint32((uint64(1) << hostBits) - 1)
		}
		var out [4]byte
		binary.BigEndian.PutUint32(out[:], u)
		return netip.AddrFrom4(out)
	}
	b := addr.As16()
	hostBits := 128 - pfx.Bits()
	for i := 15; i >= 0 && hostBits > 0; i-- {
		if hostBits >= 8 {
			b[i] = 0xff
			hostBits -= 8
		} else {
			b[i] |= byte((1 << hostBits) - 1)
			hostBits = 0
		}
	}
	return netip.AddrFrom16(b)
}

// BuildWinwsArgs constructs deterministic winws.exe or winws2.exe command-line arguments
// strictly from a validated manifest strategy ID, GameFilter mode, and ipset mode.
func BuildWinwsArgs(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	return BuildWinwsArgsWithOptions(catalog, zapretDir, strategyID, gameFilter, ipsetMode, WinwsArgsOptions{})
}

// BuildWinwsArgsWithOptions constructs deterministic winws.exe or winws2.exe command-line
// arguments with optional Hybrid TUN WinDivert source-subnet exclusion.
func BuildWinwsArgsWithOptions(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {
	if isZapret2Dir(zapretDir) {
		return BuildWinws2ArgsWithOptions(catalog, zapretDir, strategyID, gameFilter, ipsetMode, opts)
	}
	return buildWinws1Args(catalog, zapretDir, strategyID, gameFilter, ipsetMode)
}

func resolveStrategySpec(catalog *StrategyCatalog, strategyID string) (StrategySpec, error) {
	if catalog == nil {
		catalog = NewStrategyCatalog(nil)
	}
	id := strings.TrimSpace(strategyID)
	if !isSafeStrategyID(id) {
		return StrategySpec{}, fmt.Errorf("%w: %q", ErrInvalidStrategy, strategyID)
	}
	spec, ok := catalog.Lookup(id)
	if !ok {
		return StrategySpec{}, fmt.Errorf("%w: %q", ErrInvalidStrategy, id)
	}
	return spec, nil
}

func isZapret2Dir(zapretDir string) bool {
	if strings.TrimSpace(zapretDir) == "" {
		return false
	}
	v1Path := filepath.Join(zapretDir, filepath.FromSlash(WinwsRelPath))
	if _, err := os.Stat(v1Path); err == nil {
		return false
	}
	v2Path := filepath.Join(zapretDir, filepath.FromSlash(Winws2RelPath))
	_, err := os.Stat(v2Path)
	return err == nil
}

type zapretListPaths struct {
	listGeneral      string
	listGoogle       string
	listGeneralUser  string
	listExclude      string
	listExcludeUser  string
	ipsetAll         string
	ipsetExclude     string
	ipsetExcludeUser string
}

func resolveZapretListPaths(zapretDir string) zapretListPaths {
	return zapretListPaths{
		listGeneral:      filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralRelPath)),
		listGoogle:       filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGoogleRelPath)),
		listGeneralUser:  filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath)),
		listExclude:      filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeRelPath)),
		listExcludeUser:  filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath)),
		ipsetAll:         filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetAllRelPath)),
		ipsetExclude:     filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeRelPath)),
		ipsetExcludeUser: filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath)),
	}
}

func buildWinws1Args(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	spec, err := resolveStrategySpec(catalog, strategyID)
	if err != nil {
		return nil, err
	}

	wfTCP := "80,443"
	wfUDP := "443,19294-19344,50000-50100"
	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		wfTCP += "," + gfRange
		wfUDP += "," + gfRange
	}

	lp := resolveZapretListPaths(zapretDir)

	args := []string{
		"--wf-tcp=" + wfTCP,
		"--wf-udp=" + wfUDP,
		"--filter-tcp=80,443",
		"--hostlist=" + lp.listGeneral,
		"--hostlist=" + lp.listGeneralUser,
		"--hostlist-exclude=" + lp.listExclude,
		"--hostlist-exclude=" + lp.listExcludeUser,
		"--ipset-exclude=" + lp.ipsetExclude,
		"--ipset-exclude=" + lp.ipsetExcludeUser,
	}
	args = append(args, spec.DesyncArgs...)

	if pathExists(lp.listGoogle) {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist="+lp.listGoogle,
			"--hostlist-exclude="+lp.listExclude,
			"--hostlist-exclude="+lp.listExcludeUser,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	}

	switch ipsetMode {
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset="+lp.ipsetAll,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	}

	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		args = append(args,
			"--new",
			"--filter-udp="+gfRange,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
			"--dpi-desync=fake",
			"--dpi-desync-autottl=2",
			"--dpi-desync-repeats=12",
			"--dpi-desync-any-protocol=1",
		)
	}

	return args, nil
}

// BuildWinws2Args constructs deterministic Flowseal v2.0.0+ (winws2.exe) command-line
// arguments using Lua anti-DPI profiles strictly from a validated manifest strategy ID.
func BuildWinws2Args(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	return BuildWinws2ArgsWithOptions(catalog, zapretDir, strategyID, gameFilter, ipsetMode, WinwsArgsOptions{})
}

// BuildWinws2ArgsWithOptions constructs deterministic Flowseal v2.0.0+ (winws2.exe)
// command-line arguments with optional Hybrid TUN WinDivert source-subnet exclusion.
func BuildWinws2ArgsWithOptions(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {
	spec, err := resolveStrategySpec(catalog, strategyID)
	if err != nil {
		return nil, err
	}

	wfTCP := "80,443,2053,2083,2087,2096,8443"
	wfUDP := "443,19294-19344,50000-50100"
	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		wfTCP += "," + gfRange
		wfUDP += "," + gfRange
	}

	lp := resolveZapretListPaths(zapretDir)
	luaDir := filepath.Join(zapretDir, "lua")

	luaArgs := spec.LuaDesyncArgs
	if len(luaArgs) == 0 {
		luaArgs = []string{
			"--payload=tls_client_hello,http_req",
			"--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda",
		}
	}
	youtubeArgs := spec.YoutubeLuaDesyncArgs
	if len(youtubeArgs) == 0 {
		youtubeArgs = luaArgs
	}
	discordMediaArgs := spec.DiscordMediaLuaDesyncArgs
	if len(discordMediaArgs) == 0 {
		discordMediaArgs = luaArgs
	}
	quicArgs := spec.QuicLuaDesyncArgs
	if len(quicArgs) == 0 {
		quicArgs = []string{
			"--payload=quic_initial",
			"--lua-desync=fake:blob=quic_google:repeats=6",
		}
	}

	wsCompensateLua := filepath.Join(luaDir, "wssize-compensate.lua")
	wsRetryLua := filepath.Join(luaDir, "wssize-retry.lua")
	hasYoutubeWS := pathExists(wsCompensateLua) && pathExists(wsRetryLua)
	hasListGoogle := pathExists(lp.listGoogle)
	// Never let GooglevideoWS intercept tls_client_hello ahead of strategy-specific
	// GooglevideoLuaDesyncArgs or list-google.txt (which already covers googlevideo.com).
	// Also wssize_first_retry drops the cold first connection with TCP RST, which would
	// break single-shot HEAD probes. Use GooglevideoWS only as a trailing fallback when
	// neither GooglevideoLuaDesyncArgs nor list-google.txt is present.
	useYoutubeWSFallback := hasYoutubeWS && len(spec.GooglevideoLuaDesyncArgs) == 0 && !hasListGoogle

	quicUpgradeLua := filepath.Join(luaDir, "quic-upgrade.lua")
	hasQuicUpgrade := pathExists(quicUpgradeLua)
	needQuicUpgrade := false
	for _, a := range quicArgs {
		if strings.Contains(a, "quic_upgrade") {
			needQuicUpgrade = true
			break
		}
	}
	if needQuicUpgrade && !hasQuicUpgrade {
		var filteredQuic []string
		for _, a := range quicArgs {
			if !strings.Contains(a, "quic_upgrade") {
				filteredQuic = append(filteredQuic, a)
			}
		}
		if len(filteredQuic) > 0 {
			quicArgs = filteredQuic
		}
	}

	args := []string{
		"--wf-tcp-out=" + wfTCP,
		"--wf-udp-out=" + wfUDP,
	}
	if rawFilter := BuildHybridTunRawFilter(opts.HybridTunCIDR); rawFilter != "" {
		args = append(args, "--wf-raw-filter="+rawFilter)
	}
	if useYoutubeWSFallback {
		args = append(args,
			"--wf-tcp-empty=1",
			"--ipcache-hostname=1",
		)
	}
	args = append(args,
		"--blob=zero4:0x00000000",
		"--lua-init=@"+filepath.Join(luaDir, "blobs.lua"),
		"--lua-init=@"+filepath.Join(luaDir, "zapret-lib.lua"),
		"--lua-init=@"+filepath.Join(luaDir, "zapret-antidpi.lua"),
	)
	if useYoutubeWSFallback {
		args = append(args,
			"--lua-init=@"+wsCompensateLua,
			"--lua-init=@"+wsRetryLua,
		)
	}
	if needQuicUpgrade && hasQuicUpgrade {
		args = append(args, "--lua-init=@"+quicUpgradeLua)
	}
	args = append(args,
		"--template=i",
		"--ipset-exclude="+lp.ipsetExclude,
		"--ipset-exclude="+lp.ipsetExcludeUser,
		"--new",
		"--template=h",
		"--hostlist-exclude="+lp.listExclude,
		"--hostlist-exclude="+lp.listExcludeUser,
		"--import=i",
	)
	args = append(args,
		"--new",
		"--filter-udp=443",
		"--hostlist="+lp.listGeneral,
		"--hostlist="+lp.listGeneralUser,
	)
	if hasListGoogle {
		args = append(args, "--hostlist="+lp.listGoogle)
	}
	args = append(args, "--import=h")
	args = append(args, quicArgs...)

	args = append(args,
		"--new",
		"--filter-udp=19294-19344,50000-50100",
		"--filter-l7=discord,stun",
		"--payload=discord_ip_discovery,stun",
		"--lua-desync=fake:blob=ACTIVE_DISCORD:repeats=6",
		"--new",
		"--filter-tcp=2053,2083,2087,2096,8443",
		"--hostlist-domains=discord.media",
	)
	args = append(args, discordMediaArgs...)

	if len(spec.GooglevideoLuaDesyncArgs) > 0 {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist-domains=googlevideo.com",
			"--import=h",
		)
		args = append(args, spec.GooglevideoLuaDesyncArgs...)
	}

	if hasListGoogle {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist="+lp.listGoogle,
			"--import=h",
		)
		args = append(args, youtubeArgs...)
	} else if useYoutubeWSFallback {
		args = append(args,
			"--new",
			"--name=GooglevideoWS",
			"--filter-tcp=443",
			"--hostlist-domains=googlevideo.com",
			"--import=h",
			"--payload=all",
			"--in-range=-s1",
			"--lua-desync=wssize_first_retry",
			"--lua-desync=wssize_compensate",
			"--in-range=x",
			"--lua-desync=wssize:wsize=1:scale=1",
		)
		args = append(args, youtubeArgs...)
	}

	args = append(args,
		"--new",
		"--filter-tcp=80,443",
		"--hostlist="+lp.listGeneral,
		"--hostlist="+lp.listGeneralUser,
		"--import=h",
	)
	args = append(args, luaArgs...)

	switch ipsetMode {
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST:
		args = append(args,
			"--new",
			"--filter-tcp=80,443,8443",
			"--ipset="+lp.ipsetAll,
			"--import=h",
		)
		args = append(args, luaArgs...)
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL:
		args = append(args,
			"--new",
			"--filter-tcp=80,443,8443",
			"--import=h",
		)
		args = append(args, luaArgs...)
	}

	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		args = append(args,
			"--new",
			"--filter-udp="+gfRange,
			"--import=i",
			"--out-range=-n3",
			"--payload=all",
			"--lua-desync=fake:blob=ACTIVE_GAME:repeats=12:payload=all",
		)
	}

	return args, nil
}

func isSafeStrategyID(id string) bool {
	if id == "" || strings.HasPrefix(id, "-") || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return false
	}
	return strategyIDPattern.MatchString(id)
}

func filterSafeDesyncArgs(args []string) []string {
	var out []string
	for _, a := range args {
		t := strings.TrimSpace(a)
		if strings.HasPrefix(t, "--dpi-desync") && !strings.ContainsAny(t, " \t\r\n\x00|&;<>`$\"'") {
			out = append(out, t)
		}
	}
	return out
}

func filterSafeLuaDesyncArgs(args []string) []string {
	var out []string
	for _, a := range args {
		t := strings.TrimSpace(a)
		if (strings.HasPrefix(t, "--lua-desync=") || strings.HasPrefix(t, "--payload=")) &&
			!strings.ContainsAny(t, " \t\r\n\x00|&;<>`$\"'") {
			out = append(out, t)
		}
	}
	return out
}
