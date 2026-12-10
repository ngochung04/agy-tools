package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"

	"agy-composer/internal/config"
	"agy-composer/internal/daemon"
	"agy-composer/internal/injected"
	"agy-composer/internal/installer"
)

func printHelp() {
	fmt.Printf(`agy-composer (%s) — Antigravity Desktop Composer Telemetry & Glow (Go)

Usage:
  agy-composer install [--port <n>] [--systemd]      Install Antigravity Plugin + Go Sidecar (or --systemd)
  agy-composer uninstall                             Remove plugin/service & restore original launchers
  agy-composer start                                 Start background daemon
  agy-composer stop                                  Stop background daemon
  agy-composer status                                Show launcher, daemon & CDP status
  agy-composer run                                   Run daemon in foreground (for systemd)
  agy-composer config [key] [value]                  View or update ~/.config/agy-composer/config.json

Examples:
  agy-composer install
  agy-composer config showExactOnBar true
  agy-composer config glowMode active
  agy-composer config features.hideMissingProjects false
  agy-composer config features.pixelCompanions false
  agy-composer config modelLimits.gemini-4-neon-* 1000000
`, injected.Version)
}

func main() {
	args := os.Args[1:]
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
	}
	paths := installer.DefaultPaths()

	switch cmd {
	case "help", "--help", "-h":
		printHelp()

	case "install":
		port := 0
		useSystemd := false
		for i := 1; i < len(args); i++ {
			if args[i] == "--port" && i+1 < len(args) {
				i++
				port, _ = strconv.Atoi(args[i])
			} else if args[i] == "--systemd" {
				useSystemd = true
			}
		}
		res, err := installer.InstallAll(port, useSystemd, paths)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		desktopMsg := "already patched"
		if res.Desktop.Skipped {
			desktopMsg = "not found (skipped)"
		} else if res.Desktop.Changed {
			desktopMsg = "patched (backup saved)"
		}
		binMsg := "already installed"
		if res.BinSkipped {
			binMsg = "not found (skipped)"
		} else if res.BinChanged {
			binMsg = "installed (backup saved)"
		}
		launcherLabel := ".desktop"
		if runtime.GOOS == "windows" {
			launcherLabel = "shortcuts"
		} else if runtime.GOOS == "darwin" {
			launcherLabel = "app bundle"
		}
		fmt.Printf("Installed agy-composer %s (CDP port 127.0.0.1:%d):\n", injected.Version, res.CDPPort)
		if res.PluginDir != "" {
			fmt.Printf("  plugin dir  : %s\n", res.PluginDir)
		}
		fmt.Printf("  CLI path    : %s\n", res.CLILinkPath)
		if runtime.GOOS != "darwin" {
			fmt.Printf("  %-11s : %s\n", launcherLabel, desktopMsg)
		}
		fmt.Printf("  bin wrapper : %s\n", binMsg)
		fmt.Printf("  mode        : %s\n", res.DaemonMode)

		st := installer.GetInstallStatus(paths)
		if !st.CDPReachable {
			if runtime.GOOS == "darwin" {
				fmt.Printf("\nNote: Quit Antigravity Desktop and launch it via 'antigravity' (or: open -a Antigravity --args --remote-debugging-port=%d --remote-debugging-address=127.0.0.1).\n", res.CDPPort)
			} else {
				fmt.Println("\nNote: Restart Antigravity Desktop once so it launches with the CDP flag.")
			}
		} else {
			fmt.Printf("  CDP live    : connected (%d workbench window(s))\n", st.WorkbenchTargets)
		}

	case "uninstall":
		desk, bin, plug := installer.UninstallAll(paths)
		fmt.Println("Uninstalled agy-composer:")
		if plug {
			fmt.Println("  plugin dir  : removed")
		} else {
			fmt.Println("  plugin dir  : not installed")
		}
		if desk {
			fmt.Println("  .desktop    : restored from backup")
		} else {
			fmt.Println("  .desktop    : no backup found")
		}
		if bin {
			fmt.Println("  bin wrapper : restored original launcher")
		} else {
			fmt.Println("  bin wrapper : no backup found")
		}
		fmt.Println("  daemon      : stopped & removed")

	case "start":
		mode, pid, err := installer.StartDaemonBackground(paths, true)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if pid > 0 {
			fmt.Printf("Daemon started (%s pid=%d).\n", mode, pid)
		} else {
			fmt.Printf("Daemon started (%s).\n", mode)
		}

	case "stop":
		installer.StopDaemonBackground(paths)
		fmt.Println("Daemon stopped.")

	case "status":
		st := installer.GetInstallStatus(paths)
		yesNo := func(b bool) string {
			if b {
				return "yes"
			}
			return "no"
		}
		fmt.Printf("agy-composer status %s (127.0.0.1:%d):\n", injected.Version, st.CDPPort)
		fmt.Printf("  plugin installed : %s (%s)\n", yesNo(st.PluginInstalled), st.PluginDir)
		fmt.Printf("  .desktop patched : %s\n", yesNo(st.DesktopPatched))
		fmt.Printf("  bin wrapped      : %s\n", yesNo(st.BinPatched))
		if st.ServiceActive {
			fmt.Printf("  daemon           : running (%s)\n", st.ServiceMode)
		} else {
			fmt.Println("  daemon           : stopped")
		}
		if st.CDPReachable {
			fmt.Printf("  CDP reachable    : yes (%d workbench window(s))\n", st.WorkbenchTargets)
		} else {
			fmt.Println("  CDP reachable    : no (restart Antigravity Desktop to activate)")
		}
		fmt.Printf("  config path      : %s\n", st.ConfigPath)

	case "config":
		cfg := config.Load(paths.ConfigDir)
		if len(args) == 1 {
			b, _ := json.MarshalIndent(cfg, "", "  ")
			fmt.Println(string(b))
			return
		}
		if len(args) == 3 {
			if err := config.SetKey(&cfg, args[1], args[2]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			saved, err := config.Save(cfg, paths.ConfigDir)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			b, _ := json.MarshalIndent(saved, "", "  ")
			fmt.Println(string(b))
			return
		}
		fmt.Fprintln(os.Stderr, "Usage: agy-composer config [key value]")
		os.Exit(1)

	case "run":
		// Keep threads and resident memory tightly bounded
		runtime.GOMAXPROCS(2)
		debug.SetGCPercent(25)
		debug.SetMemoryLimit(12 << 20)

		d := daemon.New(daemon.Options{ConfigDir: paths.ConfigDir})
		sigCh := make(chan os.Signal, 2)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		d.Start()
		<-sigCh
		d.Stop()

	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		printHelp()
		os.Exit(1)
	}
}
