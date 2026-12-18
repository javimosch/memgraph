package main

import (
	"fmt"
	"os"
	"strings"
)

var (
	jsonOutput    bool
	noInteractive bool
	memoryDir     string
)

// valueFlags are the global flags that consume the following argument.
// The command scanner must skip their values so a value is never mistaken
// for the command. Keep in sync with the value-taking cases in
// parseCommandArgs (utils.go).
var valueFlags = map[string]bool{
	"--attach-name":   true,
	"--data":          true,
	"--listen":        true,
	"--format":        true,
	"--from-scope":    true,
	"--host":          true,
	"--limit":         true,
	"--memory-dir":    true,
	"--poll-interval": true,
	"--port":          true,
	"--project":       true,
	"--query":         true,
	"--reason":        true,
	"--server":        true,
	"--remove":        true,
	"--session":       true,
	"--since":         true,
	"--sync-dir":      true,
	"--tags":          true,
	"--text":          true,
	"--type":          true,
	"--weights":       true,
	"--with":          true,
}

// findCommand returns the first argument that is neither a flag nor a
// flag's value — the command — and its index in args. A leading
// --help/-h/--version/-v counts as the command so `memgraph --help` works.
// A value flag consumes the next arg only when it doesn't look like
// another flag, matching parseCommandArgs.
func findCommand(args []string) (string, int) {
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			return arg, i
		}
		if arg == "--help" || arg == "-h" || arg == "--version" || arg == "-v" {
			return arg, i
		}
		if valueFlags[arg] && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			i++
		}
	}
	return "", -1
}

func main() {
	// Scan ALL args for global flags first, so jsonOutput is set
	// before any command dispatch or error handling.
	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		switch {
		case arg == "--json" || arg == "-j":
			jsonOutput = true
		case arg == "--no-interactive" || arg == "-y":
			noInteractive = true
		case arg == "--memory-dir":
			if i+1 < len(os.Args) {
				memoryDir = os.Args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--memory-dir="):
			memoryDir = strings.TrimPrefix(arg, "--memory-dir=")
		}
	}

	// Find the first non-flag argument as the command
	command, cmdIdx := findCommand(os.Args)

	if command == "" {
		if jsonOutput {
			errorResponse(85, "missing_command", "No command provided. Run 'memgraph --help' for available commands.", false)
		} else {
			printHelp()
		}
		os.Exit(85)
	}

	// Normalize argv so the command always sits at index 1: handlers that
	// parse os.Args[2:] or commandTail would otherwise lose any global
	// flags that precede the command (`memgraph --project x recall`).
	if cmdIdx > 1 {
		normalized := []string{os.Args[0], command}
		normalized = append(normalized, os.Args[1:cmdIdx]...)
		normalized = append(normalized, os.Args[cmdIdx+1:]...)
		os.Args = normalized
	}

	if command == "--help" || command == "-h" || command == "help" {
		printHelp()
		return
	}
	if command == "--version" || command == "-v" || command == "version" {
		handleVersion()
		return
	}
	if command == "guide" {
		handleGuide(commandTail(os.Args, command))
		return
	}
	if command == "help-json" {
		handleHelpJSON()
		return
	}

	// Intercept --help/-h after the command (e.g. "memgraph recall --help")
	// so it doesn't get treated as a query or memory ID. The command is at
	// index 1 after normalization, so the tail is everything past it.
	for _, arg := range os.Args[2:] {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-h" {
			printHelp()
			return
		}
	}

	// Server-side cloud commands run before local flag validation: arguments
	// after `cloud limit` belong to the child program (git), not to us.
	if command == "cloud" && isCloudServerCommand(os.Args[2:]) {
		handleCloudServer(os.Args[2:])
		return
	}

	// Before anything is read or written: a command that changes things must
	// not run when part of what was asked is not understood.
	if err := checkWriteFlags(command, os.Args[2:]); err != nil {
		errorResponse(85, "invalid_argument", err.Error(), false)
		os.Exit(85)
	}

	// A flag value that is not understood is an error, not something to
	// ignore: query, related, recommend and feedback parse their own flags.
	// In particular, feedback's -context value may itself look like a flag.
	if command != "query" && command != "related" && command != "recommend" && command != "feedback" {
		if _, opts := parseCommandArgs(os.Args[2:]); opts.Invalid != nil {
			errorResponse(85, "invalid_argument", opts.Invalid.Error(), false)
			os.Exit(85)
		}
	}

	cfg := Config{
		GlobalConfig: loadGlobalConfig(),
	}

	// Load the project registry (auto-imports existing scopes on first run)
	reg := loadRegistry()
	if reg.damaged != nil {
		fmt.Fprintf(os.Stderr, "memgraph: warning: %v\n", reg.damaged)
	}

	// Registry entries that can misroute --project writes (a live remote
	// scope competing with the registered path, or an alias shadowing a
	// same-named scope dir) get one summary line here; the full report
	// lives in 'memgraph projects'. Registry-management commands are
	// exempt — their output already carries the details. Stale remote
	// metadata that cannot misroute anything is drift and stays silent
	// outside the projects listing (#22).
	switch command {
	case "projects", "attach", "detach", "unregister", "rename":
	default:
		if n := len(reg.registryWarnings()); n > 0 {
			what := "entries need"
			if n == 1 {
				what = "entry needs"
			}
			fmt.Fprintf(os.Stderr, "memgraph: %d registry %s attention; run 'memgraph projects'\n", n, what)
		}
	}

	// Resolve memory directory. Priority:
	//   1. --memory-dir (explicit override)
	//   2. --project <name> via registry (global, works from any dir)
	//   3. Git-based scope (remote-based if remote exists, else path-based)
	//   4. Default .memgraph dir (no git repo)
	if memoryDir != "" {
		cfg.MemoryDir = memoryDir
	} else {
		// Check if --project was passed and resolve via registry
		_, opts := parseCommandArgs(os.Args[2:])
		if opts.ProjectSet && opts.Project != "" {
			if dir := resolveProjectName(&cfg, reg, opts.Project); dir != "" {
				cfg.MemoryDir = dir
				cfg.ScopeResolved = true
			} else {
				// Project not in registry — fall through to git scoping
				// (the --project flag will still filter within that scope)
				gitRoot, err := findGitRepositoryRoot()
				if err == nil {
					cfg.ProjectRoot = gitRoot
					cfg.MemoryDir = getProjectMemoryPath(gitRoot)
				} else {
					cfg.MemoryDir = getDefaultMemoryDir()
				}
			}
			// Reading there is harmless; writing to it is not what was asked.
			if writesMemories(command, opts) {
				if err := checkWriteProject(&cfg, reg, opts.Project); err != nil {
					errorResponse(92, "unknown_project", err.Error(), false)
					os.Exit(92)
				}
			}
		} else {
			gitRoot, err := findGitRepositoryRoot()
			if err == nil {
				cfg.ProjectRoot = gitRoot
				cfg.MemoryDir = getProjectMemoryPath(gitRoot)
			} else {
				cfg.MemoryDir = getDefaultMemoryDir()
			}
		}
	}

	switch command {
	case "init":
		handleInit(&cfg)
	case "remember", "keep", "save":
		handleRemember(&cfg)
	case "recall", "search":
		handleRecall(&cfg)
	case "read":
		handleRead(&cfg)
	case "list", "ls":
		handleList(&cfg)
	case "sessions":
		handleSessions(&cfg)
	case "edit":
		handleEdit(&cfg)
	case "delete", "forget":
		handleDelete(&cfg)
	case "verify":
		handleVerify(&cfg)
	case "supersede":
		handleSupersede(&cfg)
	case "ledger":
		handleLedger(&cfg)
	case "status":
		handleStatus(&cfg)
	case "config":
		handleConfig(&cfg)
	case "bridge":
		handleBridge(&cfg)
	case "profile":
		handleProfile(&cfg)
	case "projects":
		handleProjects(&cfg)
	case "attach":
		handleAttach(&cfg, reg, command)
	case "detach", "unregister":
		handleDetach(reg, command)
	case "rename":
		handleRename(reg, command)
	case "demo":
		handleDemo(&cfg)
	case "import":
		handleImport(&cfg)
	case "graph-from-dir":
		handleGraphFromDir(&cfg)
	case "query":
		handleQuery(&cfg)
	case "related":
		handleRelated(&cfg)
	case "recommend":
		handleRecommend(&cfg)
	case "setup":
		handleSetup(&cfg)
	case "serve":
		handleServe(&cfg)
	case "watch":
		handleWatch(&cfg)
	case "plans":
		handlePlansList(&cfg)
	case "feedback":
		handleFeedback(&cfg)
	case "mcp":
		handleMCP(&cfg)
	case "cloud":
		handleCloud(&cfg)
	default:
		if jsonOutput {
			errorResponse(85, "unknown_command", fmt.Sprintf("Unknown command: %s. Run 'memgraph --help' for available commands.", command), false)
		} else {
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
			printHelp()
		}
		os.Exit(85)
	}
}

func commandTail(args []string, command string) []string {
	for i, arg := range args {
		if arg == command {
			if i+1 >= len(args) {
				return nil
			}
			return args[i+1:]
		}
	}
	return nil
}
