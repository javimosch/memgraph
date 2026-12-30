package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestListBreaksCreationTimeTiesBeforeLimit(t *testing.T) {
	b := newBox(t)
	dir := filepath.Dir(b.file(b.save("outside the test session")))
	stamp := time.Unix(1700000000, 0)
	for _, id := range []string{"300", "200", "100", "400"} {
		m := Memory{ID: id, Name: id, Created: stamp, Session: "sample"}
		if id == "400" {
			m.Created = stamp.Add(time.Second)
		}
		path := filepath.Join(dir, "memory_"+id+".md")
		if err := createFile(path, []byte(formatMemoryFile(m)), 0644); err != nil {
			t.Fatal(err)
		}
	}

	check := func(out string) {
		t.Helper()
		var list struct{ Results []Memory }
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			t.Fatal(err, out)
		}
		if len(list.Results) != 2 || list.Results[0].ID != "400" || list.Results[1].ID != "100" {
			t.Fatalf("want newest first, then lowest ID among ties: %s", out)
		}
	}
	for range 2 {
		_, out := b.run("list", "--session", "sample", "--limit", "2", "--json")
		check(out)
	}
	check(mcpList(&Config{MemoryDir: dir}, map[string]any{"session": "sample", "limit": float64(2)}))
}
