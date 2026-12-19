//go:build windows

package zapret

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestLiveStrategyHealth(t *testing.T) {
	t.Setenv("GO_WANT_WINWS_HELPER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeBatFilesToDir(t, dir, sampleV1BatFiles())
	ctx := context.Background()
	var calls []string
	var winner string
	var blocked chan struct{}
	m, err := NewManager(Config{
		DataDir:        filepath.Join(dir, "data"),
		ZapretDir:      dir,
		ExecutablePath: exe,
		ArgsBuilder: func(string, string, enginev1.ZapretGameFilterMode, enginev1.ZapretIpsetMode) ([]string, error) {
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
		StrategyProber: func(ctx context.Context, id string, _ []string) (StrategyProbeResult, error) {
			calls = append(calls, id)
			if blocked != nil {
				close(blocked)
				<-ctx.Done()
				return StrategyProbeResult{}, ctx.Err()
			}
			return StrategyProbeResult{Passed: id == winner}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.StartForMode(ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatal(err)
	}
	pid := m.LastPID()
	winner = m.Status(ctx).GetActiveStrategyId()
	m.CheckStrategy()
	m.probeWG.Wait()
	if len(calls) != 1 || calls[0] != winner || m.LastPID() != pid || !m.IsRunning() {
		t.Fatalf("healthy strategy interrupted: calls=%v pid=%d", calls, m.LastPID())
	}
	ids := m.AllowedStrategyIDs()
	for _, id := range ids {
		if id != winner {
			winner = id
			break
		}
	}
	m.CheckStrategy()
	m.probeWG.Wait()
	if len(calls) != 2+len(ids) || calls[1] != calls[0] || m.Status(ctx).GetActiveStrategyId() != winner || !m.IsRunning() {
		t.Fatalf("expected full selection and restart: calls=%v winner=%s", calls, winner)
	}
	blocked = make(chan struct{})
	m.CheckStrategy()
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("missing live check")
	}
	m.CheckStrategy()
	if err := m.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	m.CheckStrategy()
	m.probeWG.Wait()
	if len(calls) != 3+len(ids) || m.IsRunning() {
		t.Fatalf("duplicate or stale check after stop: %v", calls)
	}
}
