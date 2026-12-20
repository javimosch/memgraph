package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the handler in a subprocess so invalid arguments can exit with code 85.
func TestRecallCLI(t *testing.T) {
	if dir := os.Getenv("MEMGRAPH_TEST_RECALL_DIR"); dir != "" {
		os.Args = append([]string{"memgraph", "recall"}, os.Args[3:]...)
		jsonOutput = true
		handleRecall(&Config{MemoryDir: dir})
		os.Exit(0)
	}

	dir := t.TempDir()
	for i, id := range []string{"2", "1"} {
		m := Memory{ID: id, Name: "example", Content: "alpha", Type: "feedback", Created: time.Unix(int64(i), 0).UTC()}
		if err := createFile(filepath.Join(dir, "memory_"+id+".md"), []byte(formatMemoryFile(m)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	type reply struct {
		Error   ErrorDetail
		Mode    string
		Format  string
		Count   int
		Results []struct {
			ID    string `json:"memory_id"`
			Score json.RawMessage
		}
	}
	run := func(wantExit int, args ...string) reply {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestRecallCLI$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "MEMGRAPH_TEST_RECALL_DIR="+dir)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantExit {
			t.Errorf("recall %q: want exit %d, got %v: %s", args, wantExit, err, out)
		}
		var response reply
		if err := json.Unmarshal(out, &response); err != nil {
			t.Fatalf("recall %q: %v: %s", args, err, out)
		}
		return response
	}

	for _, args := range [][]string{{""}, {"--query="}, {"   "}, {"the and of to in is"}, {"!!!"}} {
		response := run(85, args...)
		if response.Error.Type != "invalid_argument" || response.Error.Code != 85 || len(response.Results) != 0 {
			t.Errorf("recall %q: expected invalid_argument, got %v", args, response)
		}
	}
	for _, format := range []string{"full", "index", "paths"} {
		response := run(0, "--format", format, "--limit", "1")
		if response.Mode != "recent" || response.Count != 1 || len(response.Results) != 1 {
			t.Errorf("expected one recent memory, got %v", response)
			continue
		}
		if format != "full" && response.Format != format {
			t.Errorf("expected format %s, got %q", format, response.Format)
		}
		latest := response.Results[0]
		if latest.Score != nil || latest.ID != "1" {
			t.Errorf("expected newest memory without a score, got %v", latest)
		}
	}
	for _, query := range []string{"the alpha", "type:feedback", "-absent", "al*", `"alpha"`} {
		response := run(0, query)
		if len(response.Results) != 2 || response.Results[0].Score == nil {
			t.Errorf("expected scored matches for %q, got %v", query, response)
		}
	}
	if response := run(0, "zxqvbnm asdfgh"); response.Count != 0 || response.Results == nil {
		t.Errorf("expected an empty search result, got %v", response)
	}
}

func TestMCPRecallStopwords(t *testing.T) {
	got := mcpRecall(&Config{MemoryDir: t.TempDir()}, map[string]any{"query": "the and of to in is"})
	if !strings.HasPrefix(got, "Error:") {
		t.Errorf("expected a query error, got %q", got)
	}
}
