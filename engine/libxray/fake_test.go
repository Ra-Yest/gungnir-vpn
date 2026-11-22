package libxray

import "testing"

func TestFakeAdapterContractAndLifecycleLock(t *testing.T) {
	a := NewFakeAdapter()

	ports, err := a.GetFreePorts(3, []int{20001})
	if err != nil || len(ports) != 3 {
		t.Fatalf("GetFreePorts() = %v, %v", ports, err)
	}
	for _, p := range ports {
		if p == 20001 {
			t.Fatalf("GetFreePorts returned excluded port 20001: %v", ports)
		}
	}

	plain, err := a.DecodeSubscriptionText(`[{"outbounds":[]}]`, "")
	if err != nil || plain != `[{"outbounds":[]}]` {
		t.Fatalf("DecodeSubscriptionText passthrough = %q, %v", plain, err)
	}

	if err := a.TestXray(`{"outbounds":[]}`); err != nil {
		t.Fatalf("TestXray while stopped error = %v", err)
	}

	if err := a.RunXray(`{"outbounds":[]}`); err != nil {
		t.Fatalf("RunXray error = %v", err)
	}
	if running, err := a.GetXrayState(); err != nil || !running {
		t.Fatalf("GetXrayState = (%v, %v), want (true, nil)", running, err)
	}
	if err := a.TestXray(`{"outbounds":[]}`); err == nil {
		t.Fatal("TestXray while running = nil, want lifecycle-lock error")
	}
	if _, err := a.PingBatch(PingBatchRequest{Configs: []PingBatchItem{{XrayJSON: "{}"}}}); err == nil {
		t.Fatal("PingBatch while running = nil, want lifecycle-lock error")
	}
	if err := a.StopXray(); err != nil {
		t.Fatalf("StopXray error = %v", err)
	}
}
