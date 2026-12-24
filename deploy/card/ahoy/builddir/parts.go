//go:build parts

// Package parts keeps the versions of everything on the card in go.mod. Nothing is built from it.
package parts

import (
	_ "github.com/gokrazy/firmware"
	_ "github.com/gokrazy/gokrazy/cmd/dhcp"
	_ "github.com/gokrazy/gokrazy/cmd/ntp"
	_ "github.com/gokrazy/gokrazy/cmd/randomd"
	_ "github.com/gokrazy/kernel"
	_ "github.com/gokrazy/tools/cmd/gok"
	_ "github.com/gokrazy/wifi" // only for its files: what Raspberry Pi's Wi-Fi chips run

	_ "github.com/Fox-Hill-AI/ahoy/cmd/ahoy"
	_ "github.com/Fox-Hill-AI/ahoy/deploy/card/keeper"
	_ "github.com/Fox-Hill-AI/ahoy/deploy/card/mooring"
)
