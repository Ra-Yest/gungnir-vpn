package main

import (
	"context"
	"os"

	"github.com/gungnir-vpn/gungnir-vpn/engine-sim/vpnctl"
)

func main() {
	os.Exit(vpnctl.RunCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr, nil))
}
