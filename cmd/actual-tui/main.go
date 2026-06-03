package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/cli"
)

// version is injected at build time via -ldflags (GoReleaser sets -X main.version).
// Falls back to module build info (for `go install`), then "dev".
var version string

func versionString() string {
	v := version
	if v == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			if mv := info.Main.Version; mv != "" && mv != "(devel)" {
				v = mv
			}
		}
	}
	if v == "" {
		v = "dev"
	}
	return fmt.Sprintf("actual-tui %s (built with %s)", v, runtime.Version())
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println(versionString())
		return
	}

	if err := cli.NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
