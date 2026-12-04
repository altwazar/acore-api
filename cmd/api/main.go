// Command api is a REST API over the databases of an AzerothCore WotLK server.
//
// Data comes from the acore_auth, acore_characters, acore_playerbots and acore_world
// schemas plus the reference aowow database. Stage 1 provides configuration, the HTTP
// server and the service GET /healthz; the remaining routes are added stage by stage.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
)

// version is injected at build time (make build, -ldflags -X main.version=...);
// under go run it stays dev.
var version = "dev"

func main() {
	// os.Args is passed as is: urfave/cli expects the program name as the first element.
	if err := run(context.Background(), os.Args, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

// run is the entry point, extracted so that --help output and flag parsing can be
// tested. It only assembles the command and hands control over to urfave/cli: help,
// version and usage errors are printed by the library itself.
func run(ctx context.Context, osArgs []string, stdout, stderr io.Writer) error {
	return newApp(version, stdout, stderr).Run(ctx, osArgs)
}
