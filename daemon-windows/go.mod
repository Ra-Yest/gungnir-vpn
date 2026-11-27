module github.com/gungnir-vpn/gungnir-vpn/daemon-windows

go 1.26.0

require (
	github.com/gungnir-vpn/gungnir-vpn/api v0.0.0
	github.com/gungnir-vpn/gungnir-vpn/engine v0.0.0
	golang.org/x/sys v0.49.0
	google.golang.org/protobuf v1.36.12
)

replace (
	github.com/gungnir-vpn/gungnir-vpn/api => ../api
	github.com/gungnir-vpn/gungnir-vpn/engine => ../engine
)
