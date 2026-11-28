package main

// A write that stops part way, because the process dies or the disk fills,
// must leave the old file. These tests stop it with a limit on file size.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// limited runs the program so that no file it writes can pass 1 KB at most
// (two blocks of 512 bytes, or of 1 KB in some shells).
func (b *box) limited(stdin string, args ...string) (int, string) {
	b.t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", `ulimit -f 2; exec "$0" "$@"`, program(b.t)}, args...)...)
	cmd.Dir = b.repo
	cmd.Env = []string{"HOME=" + b.home, "PATH=" + os.Getenv("PATH")}
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 1, string(out)
	}
	return 0, string(out)
}

func mcpInput(tool string, args map[string]any) string {
	var in strings.Builder
	for i, m := range []map[string]any{
		{"method": "initialize", "params": map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t", "version": "1"}}},
		{"method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}},
	} {
		m["jsonrpc"], m["id"] = "2.0", i+1
		line, _ := json.Marshal(m)
		in.Write(append(line, '\n'))
	}
	return in.String()
}

var long = strings.Repeat("a line of text that someone wrote\n", 200) // about 7 KB

func TestStoppedWriteKeepsAgentsFile(t *testing.T) {
	b := newBox(t)
	b.save("seed")
	path := filepath.Join(b.repo, "AGENTS.md")
	writeString(t, path, "# Mine\n\n"+long)
	b.limited(mcpInput("memgraph_admin", map[string]any{"command": "setup", "args": map[string]any{"sync_dir": "/x"}}), "mcp")
	if got := readString(t, path); got != "# Mine\n\n"+long {
		t.Errorf("AGENTS.md now has %d bytes, had %d", len(got), len(long)+8)
	}
}

func TestStoppedWriteKeepsGraph(t *testing.T) {
	b := newBox(t)
	skills := skillDir(t, "alpha", "beta", "gamma", "delta", "epsilon", "zeta")
	target := t.TempDir()
	if code, out := b.run("graph-from-dir", skills, "--memory-dir", target); code != 0 {
		t.Fatal(out)
	}
	path := filepath.Join(target, "graph.json")
	before := readString(t, path)
	b.limited("", "graph-from-dir", skills, "--memory-dir", target)
	if got := readString(t, path); !json.Valid([]byte(got)) {
		t.Errorf("graph.json is cut off at %d of %d bytes", len(got), len(before))
	}
}

func TestStoppedWriteLeavesNoPartialConfig(t *testing.T) {
	b := newBox(t)
	cmd := exec.Command("sh", "-c", `ulimit -f 0; exec "$0" status`, program(t))
	cmd.Dir, cmd.Env = b.repo, []string{"HOME=" + b.home, "PATH=" + os.Getenv("PATH")}
	_, _ = cmd.CombinedOutput()
	if data, err := os.ReadFile(filepath.Join(b.home, ".memgraph", "config.json")); err == nil && !json.Valid(data) {
		t.Errorf("config.json left with %d bytes", len(data))
	}
}

// delete writes the ledger first. When that fails, the memory must stay and the
// ledger must not keep a broken line.
func TestFullDiskDuringDeleteKeepsMemoryAndLedger(t *testing.T) {
	b := newBox(t)
	first := b.save(strings.Repeat("x", 100))
	b.run("delete", first)
	id := b.save("keep me " + long)
	path := b.file(id)
	ledger := filepath.Join(filepath.Dir(path), "ledger.jsonl")
	before, memory := readString(t, ledger), readString(t, path)
	if code, out := b.limited("", "delete", id); code == 0 {
		t.Errorf("delete succeeded: %s", out)
	}
	if !has(path) || readString(t, path) != memory {
		t.Error("the memory changed")
	}
	if got := readString(t, ledger); got != before {
		t.Errorf("the ledger went from %d to %d bytes", len(before), len(got))
	}
}

// A line cut short by a crash must not swallow the next entry.
func TestLedgerAfterACutLine(t *testing.T) {
	b := newBox(t)
	id := b.save("the one to delete")
	ledger := filepath.Join(filepath.Dir(b.file(id)), "ledger.jsonl")
	writeString(t, ledger, `{"ts":"2026-01-01T00:00:00Z","action":"del`)
	b.run("delete", id)
	if _, out := b.run("ledger", "--json"); !strings.Contains(out, "the one to delete") {
		t.Errorf("the new entry cannot be read: %s", out)
	}
}

func TestFullDiskDuringSupersedeChangesNothing(t *testing.T) {
	for name, text := range map[string]string{"new memory does not fit": long, "ledger does not fit": "short"} {
		b := newBox(t)
		id := b.save("old " + long)
		before := b.state()
		if code, out := b.limited("", "supersede", id, "--text", text); code == 0 {
			t.Errorf("%s: succeeded: %s", name, out)
		}
		if got := b.state(); got != before {
			t.Errorf("%s: files changed:\n%s\nbefore:\n%s", name, got, before)
		}
		// Over MCP the server must also answer, not exit.
		_, out := b.limited(mcpInput("memgraph_supersede", map[string]any{"id": id, "text": text}), "mcp")
		if !strings.Contains(out, `"id":2`) {
			t.Errorf("%s: the MCP server gave no answer: %s", name, out)
		}
		if got := b.state(); got != before {
			t.Errorf("%s over MCP: files changed", name)
		}
	}
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestWritesKeepLinksAndModes(t *testing.T) {
	b := newBox(t)
	id := b.save("in a linked file")
	path := b.file(id)
	elsewhere := filepath.Join(t.TempDir(), "real.md")
	writeString(t, elsewhere, readString(t, path))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	link(t, elsewhere, path)
	if code, out := b.run("edit", id, "edited through the link"); code != 0 {
		t.Fatal(out)
	}
	if !isLink(path) || !strings.Contains(readString(t, elsewhere), "edited through the link") {
		t.Error("the linked memory file was replaced")
	}

	// AGENTS.md pointing to CLAUDE.md, through a relative link, kept private.
	claude := filepath.Join(b.repo, "CLAUDE.md")
	writeString(t, claude, "# Mine\n")
	if err := os.Chmod(claude, 0600); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(b.repo, "AGENTS.md")
	link(t, "CLAUDE.md", agents)
	b.mcp("memgraph_admin", map[string]any{"command": "setup", "args": map[string]any{"sync_dir": "/x"}})
	if got := readString(t, claude); !isLink(agents) || !strings.Contains(got, "# Mine") || !strings.Contains(got, "memgraph recommend") {
		t.Errorf("link=%v content:\n%s", isLink(agents), got)
	}
	if info, err := os.Stat(claude); err != nil || info.Mode().Perm() != 0600 {
		t.Errorf("mode %v %v", info.Mode().Perm(), err)
	}

	registry := filepath.Join(b.home, ".memgraph", "projects.json")
	moved := filepath.Join(t.TempDir(), "projects.json")
	b.run("attach", "one")
	writeString(t, moved, readString(t, registry))
	if err := os.Remove(registry); err != nil {
		t.Fatal(err)
	}
	link(t, moved, registry)
	b.run("attach", "two")
	if !isLink(registry) || !strings.Contains(readString(t, moved), `"two"`) {
		t.Error("the linked registry was replaced")
	}
}

func TestReadOnlyFileIsNotReplaced(t *testing.T) {
	b := newBox(t)
	b.save("seed")
	path := filepath.Join(b.repo, "AGENTS.md")
	writeString(t, path, "locked\n")
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	b.mcp("memgraph_admin", map[string]any{"command": "setup", "args": map[string]any{"sync_dir": "/x"}})
	if got := readString(t, path); got != "locked\n" {
		t.Errorf("replaced: %q", got)
	}
}

// A link where a generated file would go is someone's, even if what it points
// to looks generated: writing would reach outside the folder.
func TestGraphBuildDoesNotFollowLinks(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.md")
	content := "---\nname: n\nsession: graph-from-dir\n---\n\nMINE\n"
	writeString(t, outside, content)
	target := t.TempDir()
	link(t, outside, filepath.Join(target, "memory_alpha.md"))
	_, _, _, _ = ingestMultiDir([]string{skillDir(t, "alpha")}, target, nil)
	if got := readString(t, outside); got != content {
		t.Errorf("written through the link: %q", got)
	}
}

func TestLinkedMemoryFolderWorks(t *testing.T) {
	b := newBox(t)
	real := t.TempDir()
	dir := filepath.Join(b.home, "linked")
	link(t, real, dir)
	for _, args := range [][]string{{"init"}, {"remember", "through a linked folder"}} {
		if code, out := b.run(append(args, "--memory-dir", dir)...); code != 0 {
			t.Fatal(out)
		}
	}
	if _, out := b.run("recall", "linked", "--memory-dir", dir); !strings.Contains(out, "through a linked folder") || !isLink(dir) {
		t.Error(out)
	}
}

// os.WriteFile empties a file and then fills it. The program writes files with
// replaceFile or createFile.
func TestNoWriteInPlace(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range sources {
		if !strings.HasSuffix(source, "_test.go") && strings.Contains(readString(t, source), "os.WriteFile(") {
			t.Errorf("%s uses os.WriteFile", source)
		}
	}
}
