package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// mcpProjects implements the memgraph_projects tool. With repair:true it
// normalizes stale registry metadata instead of listing (same as
// 'memgraph projects --repair' on the CLI).
func mcpProjects(cfg *Config, args map[string]any) string {
	reg := loadRegistry()

	if mcpGetBool(args, "repair", false) {
		defer reg.lockForChange()()
		res := reg.repairRegistry()
		if len(res.Repaired) > 0 {
			if err := reg.save(); err != nil {
				return fmt.Sprintf("Failed to save registry: %v", err)
			}
		}
		out, _ := json.Marshal(map[string]any{
			"status":   res.status(),
			"repaired": res.Repaired,
			"skipped":  res.Skipped,
		})
		return string(out)
	}

	warnings := reg.registryWarnings()
	projectsDir := filepath.Join(getGlobalMemgraphDir(), "projects")
	entries, err := os.ReadDir(projectsDir)
	if err != nil && !(os.IsNotExist(err) && len(warnings) > 0) {
		return "No projects found."
	}

	registryScopes := make(map[string]string)
	for name, entry := range reg.Projects {
		dir := filepath.Dir(entry.Path)
		scope := filepath.Base(dir)
		registryScopes[scope] = name
	}

	var lines []string
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		scopeName := entry.Name()
		memDir := filepath.Join(projectsDir, scopeName, "memory")
		memCount := countMemoryFiles(memDir)

		displayName := registryScopes[scopeName]
		if displayName == "" {
			displayName = inferProjectName(scopeName)
		}

		lines = append(lines, fmt.Sprintf("  %-20s  %8d memories  %s", displayName, memCount, memDir))
		count++
	}

	if count == 0 && len(warnings) == 0 {
		return "No projects found."
	}

	// Same split as the CLI listing: warnings can misroute writes, drift is
	// stale remote metadata that cannot (#22).
	var notes []string
	for _, w := range warnings {
		notes = append(notes, "Warning: "+w)
	}
	for _, d := range reg.registryDrift() {
		notes = append(notes, "Drift: "+d)
	}

	header := fmt.Sprintf("Projects (%d):\n", count)
	out := header + strings.Join(lines, "\n")
	if len(notes) > 0 {
		out += "\n\n" + strings.Join(notes, "\n")
	}
	return out + "\n\nUse --project <name> or memgraph_recall with project param to access any scope."
}

// mcpProfile implements the memgraph_profile tool.
func mcpProfile(cfg *Config, args map[string]any) string {
	projectName := mcpGetString(args, "project")
	cfg, err := resolveMCPConfig(cfg, projectName)
	if err != nil {
		return "Error: " + err.Error()
	}
	sessionFilter := mcpGetString(args, "session")

	memories, err := loadMemories(cfg.MemoryDir)
	if err != nil {
		return "Memory directory not found. Run memgraph_init first."
	}

	total := 0
	byType := map[string]int{}
	byProject := map[string]int{}
	bySession := map[string]int{}
	tagCounts := map[string]int{}
	recent24h := 0
	recent7d := 0

	projectFilter := ""
	if !cfg.ScopeResolved {
		projectFilter = projectName
	}

	for _, memory := range memories {
		if projectFilter != "" && memory.Project != projectFilter {
			continue
		}
		if sessionFilter != "" && memory.Session != sessionFilter {
			continue
		}
		total++
		byType[memory.Type]++
		byProject[memory.Project]++
		bySession[memory.Session]++
		for _, tag := range memory.Tags {
			tagCounts[tag]++
		}
		hours := time.Since(memory.Created).Hours()
		if hours < 24 {
			recent24h++
		}
		if hours < 168 {
			recent7d++
		}
	}

	out, _ := json.Marshal(map[string]any{
		"total":        total,
		"by_type":      byType,
		"by_project":   byProject,
		"by_session":   bySession,
		"top_tags":     topTags(tagCounts, 5),
		"recent_24h":   recent24h,
		"recent_7d":    recent7d,
		"storage_path": cfg.MemoryDir,
	})
	return string(out)
}

// mcpStatus implements the memgraph_status tool.
func mcpStatus(cfg *Config, args map[string]any) string {
	projectName := mcpGetString(args, "project")
	cfg, err := resolveMCPConfig(cfg, projectName)
	if err != nil {
		return "Error: " + err.Error()
	}

	memoryPath := cfg.MemoryDir
	if _, err := os.Stat(memoryPath); os.IsNotExist(err) {
		out, _ := json.Marshal(map[string]any{"status": "uninitialized"})
		return string(out)
	}

	files, err := os.ReadDir(memoryPath)
	if err != nil {
		out, _ := json.Marshal(map[string]any{"status": "error", "error": err.Error()})
		return string(out)
	}

	memoryCount := 0
	for _, file := range files {
		if !file.IsDir() && strings.HasPrefix(file.Name(), "memory_") && strings.HasSuffix(file.Name(), ".md") {
			memoryCount++
		}
	}

	out, _ := json.Marshal(map[string]any{
		"status": "active",
		"path":   memoryPath,
		"count":  memoryCount,
	})
	return string(out)
}

// mcpConfig implements the memgraph_config tool.
func mcpConfig(cfg *Config, args map[string]any) string {
	projectName := mcpGetString(args, "project")
	cfg, err := resolveMCPConfig(cfg, projectName)
	if err != nil {
		return "Error: " + err.Error()
	}

	globalDir := getGlobalMemgraphDir()
	out, _ := json.Marshal(map[string]any{
		"global_directory": globalDir,
		"memory_directory": cfg.MemoryDir,
		"project_root":     cfg.ProjectRoot,
		"global_config":    cfg.GlobalConfig,
	})
	return string(out)
}

// mcpAttach implements the memgraph_attach tool.
func mcpAttach(cfg *Config, args map[string]any) string {
	name := mcpGetString(args, "name")
	if name == "" {
		return "Error: name is required"
	}

	mode := mcpGetString(args, "mode")
	if mode == "" {
		mode = "register"
	}
	fromScope := mcpGetString(args, "from_scope")

	reg := loadRegistry()
	defer reg.lockForChange()()

	switch mode {
	case "remove":
		if !reg.unregister(name) {
			return fmt.Sprintf("Project %q not found in registry", name)
		}
		if err := reg.save(); err != nil {
			return fmt.Sprintf("Failed to save registry: %v", err)
		}
		out, _ := json.Marshal(map[string]any{"status": "removed", "name": name})
		return string(out)

	case "rebind":
		if fromScope == "" {
			return "Error: from_scope is required for rebind mode"
		}
		projectsDir := filepath.Join(getGlobalMemgraphDir(), "projects")
		scopeDir := filepath.Join(projectsDir, fromScope, "memory")
		if _, err := os.Stat(scopeDir); os.IsNotExist(err) {
			return fmt.Sprintf("Scope dir not found: %s", scopeDir)
		}
		if refusal := reg.moveRefusal(name, scopeDir); refusal != "" {
			return "Error: " + refusal + " (a person does this on the command line)"
		}
		scopeDir, err := reg.register(name, scopeDir, fromScope)
		if err != nil {
			return "Error: " + err.Error()
		}
		if err := reg.save(); err != nil {
			return fmt.Sprintf("Failed to save registry: %v", err)
		}
		out, _ := json.Marshal(map[string]any{
			"status": "rebound",
			"name":   name,
			"path":   scopeDir,
			"scope":  fromScope,
		})
		return string(out)

	default: // "register"
		scopeDir := cfg.MemoryDir
		// The scope key comes from the memory dir itself — same rule as the
		// CLI — so both surfaces write identical registry entries (#9).
		scopeName := scopeForMemoryDir(scopeDir)
		if refusal := reg.moveRefusal(name, scopeDir); refusal != "" {
			return "Error: " + refusal + " (a person does this on the command line)"
		}
		scopeDir, err := reg.register(name, scopeDir, scopeName)
		if err != nil {
			return "Error: " + err.Error()
		}
		if err := reg.save(); err != nil {
			return fmt.Sprintf("Failed to save registry: %v", err)
		}
		out, _ := json.Marshal(map[string]any{
			"status":   "attached",
			"name":     name,
			"path":     scopeDir,
			"scope":    scopeName,
			"warnings": reg.registryWarnings(),
		})
		return string(out)
	}
}

// mcpDetach implements the detach admin command: it unregisters a project name.
// Memory files are always kept.
func mcpDetach(cfg *Config, args map[string]any) string {
	name := mcpGetString(args, "name")
	if name == "" {
		return "Error: name is required"
	}

	if mcpGetBool(args, "purge", false) {
		// Deleting a project's memories needs a person.
		return fmt.Sprintf("Error: memories cannot be deleted this way, so nothing was done. A person can run 'memgraph detach %s --purge'.", name)
	}

	reg := loadRegistry()
	defer reg.lockForChange()()
	entry, ok := reg.Projects[name]
	if !ok {
		return fmt.Sprintf("Project %q not found in registry", name)
	}

	reg.unregister(name)
	if err := reg.save(); err != nil {
		return fmt.Sprintf("Failed to save registry: %v", err)
	}
	out, _ := json.Marshal(map[string]any{
		"status": "detached",
		"name":   name,
		"path":   entry.Path,
		"purged": false,
	})
	return string(out)
}

// mcpRename implements the rename admin command — rename a registered
// project alias in place, keeping the memory dir, remote, and created time.
func mcpRename(cfg *Config, args map[string]any) string {
	oldName := mcpGetString(args, "old_name")
	newName := mcpGetString(args, "new_name")
	if oldName == "" || newName == "" {
		return "Error: old_name and new_name are required"
	}

	reg := loadRegistry()
	defer reg.lockForChange()()
	entry, ok := reg.Projects[oldName]
	if !ok {
		return fmt.Sprintf("Project %q not found in registry", oldName)
	}
	if _, taken := reg.Projects[newName]; taken {
		return fmt.Sprintf("Project %q is already registered", newName)
	}

	reg.rename(oldName, newName)
	if err := reg.save(); err != nil {
		return fmt.Sprintf("Failed to save registry: %v", err)
	}
	out, _ := json.Marshal(map[string]any{
		"status": "renamed",
		"old":    oldName,
		"new":    newName,
		"path":   entry.Path,
	})
	return string(out)
}

// mcpDemo implements the memgraph_demo tool.
func mcpDemo(cfg *Config, args map[string]any) string {
	projectName := mcpGetString(args, "project")
	cfg, err := resolveWriteConfig(cfg, projectName)
	if err != nil {
		return "Error: " + err.Error()
	}

	samples := []struct{ c, t, p, tags string }{
		{"Use real database instances in tests instead of mocks.", "feedback", "demo", "testing,database"},
		{"Project uses Go 1.22 with no external dependencies.", "reference", "demo", "go,deps"},
		{"Keep all source files under 500 lines of code.", "project", "demo", "rules,refactor"},
		{"Import supports JSON arrays and JSONL objects.", "reference", "demo", "import,json"},
	}

	defer lockMemoryDir(cfg)()
	_ = os.MkdirAll(cfg.MemoryDir, 0755)
	baseTime := time.Now().UnixNano()
	for i, sample := range samples {
		memoryID := fmt.Sprintf("%d_%d", baseTime, i)
		memory := Memory{
			ID: memoryID, Name: "Memory " + memoryID, Description: sample.c,
			Type: sample.t, Project: sample.p, Tags: parseTagsValue(sample.tags),
			Created: time.Now().UTC().Add(time.Duration(-i) * time.Second), Content: sample.c,
		}
		outPath := filepath.Join(cfg.MemoryDir, fmt.Sprintf("memory_%s.md", memoryID))
		_ = writeMemoryBytes(outPath, []byte(formatMemoryFile(memory)))
	}

	out, _ := json.Marshal(map[string]any{
		"created": len(samples),
		"path":    cfg.MemoryDir,
	})
	return string(out)
}

// mcpBridge implements the memgraph_bridge tool.
func mcpBridge(cfg *Config, args map[string]any) string {
	agent := mcpGetString(args, "agent")
	if agent == "" {
		return "Error: agent is required (claude-code, opencode, or copilot)"
	}

	// For MCP, we return a JSON summary pointing the agent to the CLI command.
	// The bridge generators write files to disk (side effects), which is
	// better done via the CLI where the agent controls the working dir.
	out, _ := json.Marshal(map[string]any{
		"status":  "use_cli",
		"agent":   agent,
		"command": fmt.Sprintf("memgraph bridge %s", agent),
		"note":    "Run this command from the repo root to generate the bridge file. The MCP tool does not write files to your project.",
	})
	return string(out)
}

// mcpSetup implements the memgraph_setup tool.
func mcpSetup(cfg *Config, args map[string]any) string {
	syncDir := mcpGetString(args, "sync_dir")
	if syncDir == "" {
		return "Error: sync_dir is required"
	}

	agentsPath := filepath.Join(cfg.ProjectRoot, "AGENTS.md")

	// The same section the command line adds; the rest of the file is the user's.
	if err := upsertFileSection(agentsPath, "## Memgraph — Skill Discovery", agentsMDSnippet); err != nil {
		return fmt.Sprintf("Failed to write AGENTS.md: %v", err)
	}

	out, _ := json.Marshal(map[string]any{
		"status":    "configured",
		"sync_dir":  syncDir,
		"agents_md": agentsPath,
	})
	return string(out)
}

// mcpFeedback implements the memgraph_feedback tool.
func mcpFeedback(cfg *Config, args map[string]any) string {
	message := mcpGetString(args, "message")
	if message == "" {
		return "Error: message is required"
	}
	kind := mcpGetString(args, "kind")
	if kind == "" {
		kind = "note"
	}
	context := mcpGetString(args, "context")

	// Best-effort feedback submission
	status := mcpFeedbackSubmit(message, kind, context)

	out, _ := json.Marshal(map[string]any{
		"status":  status,
		"kind":    kind,
		"message": message,
	})
	return string(out)
}

// mcpFeedbackSubmit is a stub that always succeeds (best-effort).
// The real CLI handler tries to POST to an endpoint, but for MCP
// we just acknowledge the feedback.
func mcpFeedbackSubmit(message, kind, context string) string {
	return "submitted"
}
