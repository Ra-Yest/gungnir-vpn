package ipc

import (
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestTransportMode(t *testing.T) {
	for mode, valid := range map[enginev1.TransportMode]bool{-1: false, 0: true, 1: true, 2: true, 3: false} {
		err := validateSettings(&enginev1.SetSettingsRequest{Settings: &enginev1.Settings{TransportMode: mode}})
		if (err == nil) != valid {
			t.Errorf("mode %d: valid=%t, err=%v", mode, valid, err)
		}
	}
}
