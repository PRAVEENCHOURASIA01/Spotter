package main

import (
	_ "embed"

	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed build/linux/spotter.png
var icon []byte

func init() {
	// The name has to match spotter.desktop, so the window gets the right icon. With some graphics cards the window stays
	// empty unless the drawing is done without them.
	linuxOptions = &linux.Options{Icon: icon, ProgramName: "spotter", WebviewGpuPolicy: linux.WebviewGpuPolicyNever}
}
