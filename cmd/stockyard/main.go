package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/stockyard-dev/stockyard-cli/internal/cli"
)

const version = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "install":
		cmdInstall(args)
	case "uninstall", "remove":
		cmdUninstall(args)
	case "start":
		cmdStart(args)
	case "stop":
		cmdStop(args)
	case "restart":
		cmdRestart(args)
	case "status", "ps":
		cmdStatus(args)
	case "update", "upgrade":
		cmdUpdate(args)
	case "list", "ls":
		cmdList(args)
	case "search":
		cmdSearch(args)
	case "logs", "log":
		cmdLogs(args)
	case "license":
		cmdLicense(args)
	case "config":
		cmdConfig(args)
	case "version", "--version", "-v":
		fmt.Printf("stockyard %s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`
  ┌─────────────────────────────────────┐
  │  Stockyard CLI                      │
  │  Wrangle your stack.                │
  └─────────────────────────────────────┘

  Usage: stockyard <command> [args]

  Tool Management:
    install <tool...>       Install one or more tools
    install --all           Install all 150 tools
    uninstall <tool>        Remove a tool
    update <tool>           Update to latest version
    update --all            Update all installed tools

  Process Control:
    start <tool>            Start a tool
    start --all             Start all installed tools
    stop <tool>             Stop a running tool
    stop --all              Stop all running tools
    restart <tool>          Restart a tool

  Monitoring:
    status                  Show all installed tools + status
    status <tool>           Show detailed status for one tool
    logs <tool>             Show recent logs for a tool

  Discovery:
    list                    List all 150 available tools
    list --installed        List installed tools only
    list --running          List running tools only
    search <query>          Search tools by name or description

  Configuration:
    license set <key>       Set your license key
    license show            Show current license
    config show             Show current configuration

  Other:
    version                 Show CLI version
    help                    Show this help

  Examples:
    stockyard install corral paddock saltlick
    stockyard start corral
    stockyard status
    stockyard license set SY-xxxxx

  Docs: https://stockyard.dev/docs/
  Hub:  https://stockyard.dev/hub/

`)
}

func cmdInstall(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard install <tool...> or stockyard install --all")
		os.Exit(1)
	}

	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	if err := cli.EnsureDirs(); err != nil {
		fatal("setup: %v", err)
	}

	if args[0] == "--all" {
		catalog := cli.GetCatalog()
		fmt.Printf("Installing all %d tools...\n\n", len(catalog))
		var failed []string
		for _, t := range catalog {
			if err := cli.Install(t.Slug, cfg); err != nil {
				fmt.Printf("  ✗ %s: %v\n", t.Slug, err)
				failed = append(failed, t.Slug)
			}
			// Reload config after each install
			cfg, _ = cli.LoadConfig()
		}
		fmt.Printf("\nDone. Installed %d/%d tools.\n", len(catalog)-len(failed), len(catalog))
		if len(failed) > 0 {
			fmt.Printf("Failed: %s\n", strings.Join(failed, ", "))
		}
		return
	}

	for _, slug := range args {
		if err := cli.Install(slug, cfg); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
		cfg, _ = cli.LoadConfig()
	}
}

func cmdUninstall(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard uninstall <tool>")
		os.Exit(1)
	}

	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	for _, slug := range args {
		if err := cli.Uninstall(slug, cfg); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
	}
}

func cmdStart(args []string) {
	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	if len(args) == 0 || args[0] == "--all" {
		installed, err := cli.InstalledTools()
		if err != nil {
			fatal("listing tools: %v", err)
		}
		if len(installed) == 0 {
			fmt.Println("No tools installed. Use 'stockyard install <tool>' first.")
			return
		}
		fmt.Printf("Starting %d tools...\n\n", len(installed))
		for _, meta := range installed {
			if err := cli.Start(meta.Slug, cfg); err != nil {
				fmt.Printf("  ✗ %s: %v\n", meta.Slug, err)
			}
		}
		return
	}

	for _, slug := range args {
		if err := cli.Start(slug, cfg); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
	}
}

func cmdStop(args []string) {
	if len(args) == 0 || args[0] == "--all" {
		installed, err := cli.InstalledTools()
		if err != nil {
			fatal("listing tools: %v", err)
		}
		for _, meta := range installed {
			if cli.IsRunning(meta.Slug) {
				if err := cli.Stop(meta.Slug); err != nil {
					fmt.Printf("  ✗ %s: %v\n", meta.Slug, err)
				}
			}
		}
		return
	}

	for _, slug := range args {
		if err := cli.Stop(slug); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
	}
}

func cmdRestart(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard restart <tool>")
		os.Exit(1)
	}

	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	for _, slug := range args {
		if err := cli.Restart(slug, cfg); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
	}
}

func cmdStatus(args []string) {
	if len(args) > 0 && args[0] != "--all" {
		// Detailed status for one tool
		slug := args[0]
		st, err := cli.GetStatus(slug)
		if err != nil {
			fatal("%v", err)
		}

		statusIcon := "○"
		statusColor := ""
		switch st.Status {
		case "running":
			statusIcon = "●"
			statusColor = "\033[32m"
		case "unhealthy":
			statusIcon = "●"
			statusColor = "\033[33m"
		default:
			statusColor = "\033[90m"
		}
		reset := "\033[0m"

		fmt.Printf("\n  %s%s %s%s\n", statusColor, statusIcon, st.Name, reset)
		fmt.Printf("  %-14s %s\n", "Slug:", st.Slug)
		fmt.Printf("  %-14s %s\n", "Version:", st.Version)
		fmt.Printf("  %-14s %d\n", "Port:", st.Port)
		fmt.Printf("  %-14s %s\n", "Status:", st.Status)
		if st.PID > 0 {
			fmt.Printf("  %-14s %d\n", "PID:", st.PID)
		}
		if st.Uptime != "" {
			fmt.Printf("  %-14s %s\n", "Uptime:", st.Uptime)
		}
		fmt.Printf("  %-14s %s\n", "Category:", st.Category)

		if st.Status == "running" {
			health, err := cli.GetHealthDetail(st.Port)
			if err == nil {
				fmt.Printf("  %-14s %s\n", "Health:", health.Status)
			}
		}
		fmt.Println()
		return
	}

	// Show all installed tools
	statuses, err := cli.GetAllStatus()
	if err != nil {
		fatal("getting status: %v", err)
	}

	if len(statuses) == 0 {
		fmt.Println("\n  No tools installed. Use 'stockyard install <tool>' to get started.\n")
		fmt.Println("  Popular tools:")
		fmt.Println("    stockyard install corral      # Event tracking")
		fmt.Println("    stockyard install paddock      # Incident management")
		fmt.Println("    stockyard install saltlick     # Feature flags")
		fmt.Println("    stockyard install seismograph  # Error tracking")
		fmt.Println()
		return
	}

	running := 0
	stopped := 0
	for _, s := range statuses {
		if s.Status == "running" || s.Status == "unhealthy" {
			running++
		} else {
			stopped++
		}
	}

	fmt.Printf("\n  Stockyard — %d installed, %d running, %d stopped\n\n", len(statuses), running, stopped)

	// Sort: running first, then alphabetical
	sort.Slice(statuses, func(i, j int) bool {
		if statuses[i].Status != statuses[j].Status {
			if statuses[i].Status == "running" {
				return true
			}
			if statuses[j].Status == "running" {
				return false
			}
		}
		return statuses[i].Slug < statuses[j].Slug
	})

	for _, s := range statuses {
		icon := "○"
		switch s.Status {
		case "running":
			icon = "\033[32m●\033[0m"
		case "unhealthy":
			icon = "\033[33m●\033[0m"
		default:
			icon = "\033[90m○\033[0m"
		}

		uptime := ""
		if s.Uptime != "" {
			uptime = fmt.Sprintf("▲ %s", s.Uptime)
		}

		fmt.Printf("  %s %-18s :%d   %-12s %s\n", icon, s.Name, s.Port, s.Status, uptime)
	}
	fmt.Println()
}

func cmdUpdate(args []string) {
	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	if len(args) == 0 || args[0] == "--all" {
		installed, err := cli.InstalledTools()
		if err != nil {
			fatal("listing tools: %v", err)
		}
		if len(installed) == 0 {
			fmt.Println("No tools installed.")
			return
		}
		fmt.Printf("Updating %d tools...\n\n", len(installed))
		for _, meta := range installed {
			if err := cli.Update(meta.Slug, cfg); err != nil {
				fmt.Printf("  ✗ %s: %v\n", meta.Slug, err)
			}
		}
		return
	}

	for _, slug := range args {
		if err := cli.Update(slug, cfg); err != nil {
			fmt.Printf("  ✗ %s: %v\n", slug, err)
		}
	}
}

func cmdList(args []string) {
	// Flags
	installedOnly := false
	runningOnly := false
	category := ""
	for _, a := range args {
		switch a {
		case "--installed", "-i":
			installedOnly = true
		case "--running", "-r":
			runningOnly = true
		default:
			if strings.HasPrefix(a, "--category=") {
				category = strings.TrimPrefix(a, "--category=")
			}
		}
	}

	if installedOnly || runningOnly {
		statuses, err := cli.GetAllStatus()
		if err != nil {
			fatal("getting status: %v", err)
		}

		if runningOnly {
			var filtered []cli.ToolStatus
			for _, s := range statuses {
				if s.Status == "running" || s.Status == "unhealthy" {
					filtered = append(filtered, s)
				}
			}
			statuses = filtered
		}

		if len(statuses) == 0 {
			if runningOnly {
				fmt.Println("No running tools.")
			} else {
				fmt.Println("No installed tools.")
			}
			return
		}

		for _, s := range statuses {
			fmt.Printf("  %-18s %-10s :%d  %s\n", s.Slug, s.Status, s.Port, s.Version)
		}
		return
	}

	// List all available tools
	catalog := cli.GetCatalog()
	byCat := cli.CatalogByCategory()
	cats := cli.CatalogCategories()

	fmt.Printf("\n  150 tools available — https://stockyard.dev/tools/\n\n")

	if category != "" {
		tools, ok := byCat[category]
		if !ok {
			fmt.Printf("  Unknown category: %s\n  Available: %s\n", category, strings.Join(cats, ", "))
			return
		}
		printToolList(tools)
		return
	}

	for _, cat := range cats {
		tools := byCat[cat]
		fmt.Printf("  %s (%d)\n", strings.ToUpper(cat), len(tools))
		for _, t := range tools {
			installed := ""
			if cli.IsInstalled(t.Slug) {
				installed = " [installed]"
			}
			fmt.Printf("    %-18s %s%s\n", t.Slug, truncate(t.Description, 55), installed)
		}
		fmt.Println()
	}

	_ = catalog
	fmt.Printf("  Install: stockyard install <tool>\n")
	fmt.Printf("  Search:  stockyard search <query>\n\n")
}

func cmdSearch(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard search <query>")
		os.Exit(1)
	}

	query := strings.Join(args, " ")
	results := cli.SearchCatalog(query)

	if len(results) == 0 {
		fmt.Printf("  No tools matching '%s'\n", query)
		return
	}

	fmt.Printf("  %d tools matching '%s':\n\n", len(results), query)
	printToolList(results)
}

func cmdLogs(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard logs <tool>")
		os.Exit(1)
	}

	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	slug := args[0]
	lines := 50
	// Check for --lines or -n flag
	for i, a := range args {
		if (a == "--lines" || a == "-n") && i+1 < len(args) {
			fmt.Sscanf(args[i+1], "%d", &lines)
		}
	}

	output, err := cli.GetLogs(slug, cfg, lines)
	if err != nil {
		fatal("reading logs: %v", err)
	}
	fmt.Println(output)
}

func cmdLicense(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: stockyard license set <key> | stockyard license show")
		os.Exit(1)
	}

	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	switch args[0] {
	case "set":
		if len(args) < 2 {
			fmt.Println("Usage: stockyard license set <key>")
			os.Exit(1)
		}
		cfg.LicenseKey = args[1]
		if err := cli.SaveConfig(cfg); err != nil {
			fatal("saving config: %v", err)
		}
		fmt.Printf("  ✓ License key saved.\n")
		fmt.Printf("  Restart running tools to apply: stockyard restart --all\n")

	case "show":
		if cfg.LicenseKey == "" {
			fmt.Println("  No license key set. Use 'stockyard license set <key>' to add one.")
			fmt.Println("  Get a key at https://stockyard.dev/pricing/")
		} else {
			masked := cfg.LicenseKey[:6] + strings.Repeat("*", len(cfg.LicenseKey)-6)
			fmt.Printf("  License: %s\n", masked)
		}

	default:
		fmt.Println("Usage: stockyard license set <key> | stockyard license show")
	}
}

func cmdConfig(args []string) {
	cfg, err := cli.LoadConfig()
	if err != nil {
		fatal("loading config: %v", err)
	}

	fmt.Printf("\n  Config: %s\n\n", cli.ConfigPath())
	fmt.Printf("  %-14s %s\n", "Data dir:", cfg.DataDir)
	fmt.Printf("  %-14s %s\n", "Log dir:", cfg.LogDir)
	fmt.Printf("  %-14s %s\n", "Bin dir:", cfg.BinDir)
	fmt.Printf("  %-14s %d\n", "Port start:", cfg.PortStart)

	if cfg.LicenseKey != "" {
		masked := cfg.LicenseKey[:6] + strings.Repeat("*", len(cfg.LicenseKey)-6)
		fmt.Printf("  %-14s %s\n", "License:", masked)
	} else {
		fmt.Printf("  %-14s (not set)\n", "License:")
	}

	fmt.Printf("  %-14s %d\n", "Tools:", len(cfg.Tools))
	fmt.Println()
}

func printToolList(tools []cli.ToolInfo) {
	for _, t := range tools {
		installed := ""
		if cli.IsInstalled(t.Slug) {
			installed = " ✓"
		}
		fmt.Printf("  %-18s :%d  %s%s\n", t.Slug, t.DefaultPort, truncate(t.Description, 50), installed)
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}
