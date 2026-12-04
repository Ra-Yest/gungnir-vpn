//go:build windows

package diag

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestExportDiagnosticsWithPopulatedSubscriptionsDoesNotDeadlock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "gungnir.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}
	vault, err := store.NewVault(st)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	const (
		subID        = "sub-deadlock-repro"
		secretSubURL = "https://panel.example.invalid/sub/very-secret-sub-token-9988"
		secretHWID   = "WIN-secret11-hwid2233-XYZ9"
		secretUUID   = "123e4567-e89b-12d3-a456-426614174077"
	)

	if err := vault.PutSecret(ctx, "sub:"+subID, []byte(secretSubURL)); err != nil {
		t.Fatalf("vault.PutSecret: %v", err)
	}

	fake := libxray.NewFakeAdapter()
	parser := subscription.NewParser(fake)
	parsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID:        subID,
		StatusCode:            200,
		Headers:               http.Header{"Profile-Title": {"DeadlockReproSub"}},
		Body:                  []byte(`[{"remarks":"DE-1","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"de.example.invalid","port":443,"users":[{"id":"` + secretUUID + `"}]}]}}]}]`),
		FallbackServerNowUnix: 1795608000,
	})
	if err != nil {
		t.Fatalf("parser.Parse: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           subID,
		Title:        "DeadlockReproSub",
		URLSecretRef: "sub:" + subID,
		XHWID:        secretHWID,
	}, parsed); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(subStore),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	xrayPath := filepath.Join(binDir, "xray.exe")
	_ = os.WriteFile(xrayPath, []byte("MZ-xray"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "wintun.dll"), []byte("MZ-wintun"), 0o644)

	logRing := NewLogRing(32)
	logPath := filepath.Join(tmp, "logs", "gungnir-daemon.log")
	lw := NewMaskedLogWriter(logPath, logRing, nil, 0)
	defer func() { _ = lw.Close() }()
	_, _ = lw.Write([]byte("fetching sub url=" + secretSubURL + " hwid=" + secretHWID + "\n"))

	runner := NewRunner(RunnerConfig{
		Actor:       actor,
		Store:       st,
		SubStore:    subStore,
		Vault:       vault,
		Adapter:     fake,
		XrayBinPath: xrayPath,
		ExportDir:   filepath.Join(tmp, "diagnostics"),
		LogFilePath: logPath,
		LogBuffer:   logRing,
	})
	defer runner.Close()

	resp, err := runner.ExportDiagnostics(ctx, &enginev1.ExportDiagnosticsRequest{IncludeLogs: true})
	if err != nil {
		t.Fatalf("ExportDiagnostics failed (deadlock regression): %v", err)
	}
	if !resp.GetSecretsMasked() || resp.GetOutputPath() == "" {
		t.Fatalf("unexpected ExportDiagnosticsResponse: %+v", resp)
	}

	raw, err := os.ReadFile(resp.GetOutputPath())
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	body := string(raw)
	for _, forbidden := range []string{secretSubURL, secretHWID, secretUUID} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("exported diagnostics leaked %q:\n%s", forbidden, body)
		}
	}
	var parsedOut map[string]any
	if err := json.Unmarshal(raw, &parsedOut); err != nil {
		t.Fatalf("invalid exported JSON: %v", err)
	}
}

func TestMaskedLogWriterMasksSecretsAndRotates(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "logs", "gungnir-daemon.log")
	ring := NewLogRing(16)

	w := NewMaskedLogWriter(logPath, ring, nil, 90)
	defer func() { _ = w.Close() }()

	lines := []string{
		"line1 uuid=123e4567-e89b-12d3-a456-426614174011 pbk=SecretPubKey123456\n",
		"line2 Authorization: Bearer secret_jwt_token_value_123456\n",
		"line3 https://panel.example.invalid/sub/opaque-secret-token-abcdef\n",
		"line4 normal status event idle -> starting\n",
	}
	for _, ln := range lines {
		if _, err := w.Write([]byte(ln)); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}

	curBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read primary log: %v", err)
	}
	backupBytes, err := os.ReadFile(logPath + ".1")
	if err != nil {
		t.Fatalf("expected rotated backup log %s.1: %v", logPath, err)
	}
	combined := string(curBytes) + "\n" + string(backupBytes) + "\n" + strings.Join(ring.Lines(), "\n")
	for _, secret := range []string{
		"123e4567-e89b-12d3-a456-426614174011",
		"SecretPubKey123456",
		"secret_jwt_token_value_123456",
		"opaque-secret-token-abcdef",
	} {
		if strings.Contains(combined, secret) {
			t.Fatalf("log writer leaked secret %q in:\n%s", secret, combined)
		}
	}
}
