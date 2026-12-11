package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	"poe2filter/internal/app"
	"poe2filter/internal/datapack"
	"poe2filter/internal/localmcp"
	"poe2filter/internal/platform"
	"poe2filter/internal/pob"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.1.1"

//go:embed all:frontend/dist
var frontend embed.FS

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--pob-worker" {
		datapack.LoadWorker(os.Getenv("OPENPOE2_WORKER_PACK"))
		if pob.Worker(os.Args[2], os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	dataDir := flag.String("data", app.DefaultDataDir(), "settings and data folder")
	outPath := flag.String("out", "", "write the filter here instead of the game folder (testing)")
	headless := flag.Bool("headless", false, "update once without a window and exit")
	show := flag.Bool("show", false, "show the panel on start")
	showCraft := flag.Bool("craft", false, "show theoretical craft on start")
	debugPort := flag.Int("debug-port", 0, "WebView2 remote debugging port (development)")
	applyUpdate := flag.String("apply-update", "", "replace this executable after it exits (internal)")
	waitPID := flag.Int("wait-pid", 0, "wait for this process before applying an update (internal)")
	cleanupUpdate := flag.String("cleanup-update", "", "remove staged updater after a successful start (internal)")
	mcpMode := flag.Bool("mcp", false, "connect an MCP stdio client to the running overlay")
	enableStartup := flag.Bool("enable-startup", false, "enable startup for this installation")
	gameData := flag.String("gamedata", "", "read craft data and the campaign guide from this folder instead of downloading them (testing)")
	flag.Parse()
	if *enableStartup {
		st, err := platform.Startup(enableStartup)
		if err != nil || !st.Enabled {
			os.Exit(1)
		}
		return
	}
	if *mcpMode {
		if err := localmcp.Relay(*dataDir, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, localmcp.ErrUnavailable)
			os.Exit(1)
		}
		return
	}
	app.Run(app.Options{
		Version: version, Frontend: frontend,
		DataDir: *dataDir, OutPath: *outPath,
		Headless: *headless, Show: *show, ShowCraft: *showCraft,
		DebugPort: *debugPort, ApplyUpdate: *applyUpdate,
		WaitPID: *waitPID, CleanupUpdate: *cleanupUpdate, GameDataDir: *gameData,
	})
}
