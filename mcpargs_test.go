package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// state sums up every file a test box holds.
func (b *box) state() string {
	var lines []string
	err := filepath.WalkDir(b.home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if d.Name() != ".memgraph.lock" {
			lines = append(lines, fmt.Sprintf("%s %x", path, sha256.Sum256(data)))
		}
		return nil
	})
	if err != nil {
		b.t.Fatal(err)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

type mcpCall struct {
	tool string
	args map[string]any
}

func admin(command string, args map[string]any) mcpCall {
	return mcpCall{"memgraph_admin", map[string]any{"command": command, "args": args}}
}

// refused runs calls that must be turned down without changing anything.
func refused(t *testing.T, calls map[string]func(id, skills string) mcpCall) {
	t.Helper()
	b := newBox(t)
	id := b.save("keep me")
	b.run("attach", "mine")
	skills := skillDir(t, "alpha")
	writeString(t, filepath.Join(b.repo, "AGENTS.md"), "mine\n")
	before := b.state()
	for name, call := range calls {
		c := call(id, skills)
		reply := b.mcp(c.tool, c.args)
		if !strings.Contains(reply, `"isError":true`) || !strings.Contains(reply, "nothing was done") {
			t.Errorf("%s: not refused: %s", name, reply)
		}
		if after := b.state(); after != before {
			t.Fatalf("%s changed files", name)
		}
	}
}

// An argument a tool does not know may be a safety option the caller relies on.
func TestMCPRefusesUnknownArguments(t *testing.T) {
	with := func(tool string, args map[string]any) func(string, string) mcpCall {
		return func(id, _ string) mcpCall {
			if args["id"] == "ID" {
				args["id"] = id
			}
			args["dry_run"] = true
			return mcpCall{tool, args}
		}
	}
	adm := func(command string, args map[string]any) func(string, string) mcpCall {
		return func(_, skills string) mcpCall {
			if args["sync_dir"] == "SKILLS" {
				args["sync_dir"] = skills
			}
			if args["sync_dirs"] == "SKILLS" {
				args["sync_dirs"] = []any{skills}
			}
			args["dry_run"] = true
			return admin(command, args)
		}
	}
	refused(t, map[string]func(string, string) mcpCall{
		"delete":         with("memgraph_delete", map[string]any{"id": "ID"}),
		"edit":           with("memgraph_edit", map[string]any{"id": "ID", "text": "x"}),
		"supersede":      with("memgraph_supersede", map[string]any{"id": "ID", "text": "x"}),
		"save":           with("memgraph_save", map[string]any{"text": "x"}),
		"projects":       with("memgraph_projects", map[string]any{"repair": true}),
		"recall":         with("memgraph_recall", map[string]any{"query": "keep"}),
		"read":           with("memgraph_read", map[string]any{"id": "ID"}),
		"list":           with("memgraph_list", map[string]any{}),
		"recommend":      with("memgraph_recommend", map[string]any{"task": "x"}),
		"verify":         adm("verify", map[string]any{"mark": true}),
		"import":         adm("import", map[string]any{"data": `[{"text":"x"}]`}),
		"init":           adm("init", map[string]any{}),
		"demo":           adm("demo", map[string]any{}),
		"attach":         adm("attach", map[string]any{"name": "another"}),
		"detach":         adm("detach", map[string]any{"name": "mine"}),
		"rename":         adm("rename", map[string]any{"old_name": "mine", "new_name": "yours"}),
		"setup":          adm("setup", map[string]any{"sync_dir": "SKILLS"}),
		"graph_from_dir": adm("graph_from_dir", map[string]any{"sync_dirs": "SKILLS"}),
		"plans":          adm("plans", map[string]any{}),
		"outside args": func(string, string) mcpCall {
			return mcpCall{"memgraph_admin", map[string]any{"command": "demo", "dry_run": true}}
		},
	})
}

// A value of the wrong type used to count as absent: a project given as a
// number meant the current repository.
func TestMCPRefusesWrongValues(t *testing.T) {
	refused(t, map[string]func(string, string) mcpCall{
		"project as number": func(id, _ string) mcpCall {
			return mcpCall{"memgraph_delete", map[string]any{"id": id, "project": 123}}
		},
		"tags as string": func(id, _ string) mcpCall {
			return mcpCall{"memgraph_edit", map[string]any{"id": id, "text": "x", "tags": "a,b"}}
		},
		"mark as string": func(string, string) mcpCall { return admin("verify", map[string]any{"mark": "false"}) },
		"limit as string": func(string, string) mcpCall {
			return mcpCall{"memgraph_list", map[string]any{"limit": "5"}}
		},
		"args as string": func(string, string) mcpCall {
			return mcpCall{"memgraph_admin", map[string]any{"command": "demo", "args": `{"project":"mine"}`}}
		},
		"mistyped mode": func(string, string) mcpCall {
			return admin("attach", map[string]any{"name": "another", "mode": "remvoe"})
		},
		"scope without rebind": func(string, string) mcpCall {
			return admin("attach", map[string]any{"name": "another", "from_scope": "x"})
		},
	})
}

// The lists in mcpargs.go must match what the tools advertise and read, or a
// valid call would be refused.
func TestMCPArgumentListsMatchTheTools(t *testing.T) {
	for _, tool := range getMCPTools() {
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		advertised := slices.Sorted(maps.Keys(schema.Properties))
		listed := slices.Sorted(maps.Keys(mcpToolParams[tool.Name]))
		if !slices.Equal(advertised, listed) {
			t.Errorf("%s advertises %v, listed %v", tool.Name, advertised, listed)
		}
	}
	listed := map[string]bool{}
	for _, lists := range []map[string]mcpParams{mcpToolParams, mcpAdminParams} {
		for _, params := range lists {
			for name, kind := range params {
				listed[name+" "+string(kind)] = true
			}
		}
	}
	kinds := map[string]mcpType{"String": mcpString, "Bool": mcpBool, "Int": mcpInteger, "StringSlice": mcpStrings}
	sources, err := filepath.Glob("mcp*.go")
	if err != nil {
		t.Fatal(err)
	}
	read := regexp.MustCompile(`mcpGet(String|Bool|Int|StringSlice)\(\w*[aA]rgs, "(\w+)"`)
	for _, source := range sources {
		for _, m := range read.FindAllStringSubmatch(readString(t, source), -1) {
			if key := m[2] + " " + string(kinds[m[1]]); !listed[key] {
				t.Errorf("%s reads %q, which no list has", source, key)
			}
		}
	}
}

// Every listed argument, with a value of its type or null, is accepted.
func TestMCPAcceptsListedArguments(t *testing.T) {
	samples := map[mcpType]any{mcpString: "x", mcpBool: true, mcpInteger: float64(3), mcpStrings: []any{"a"}, mcpObject: map[string]any{}}
	fill := func(params mcpParams, null bool) map[string]any {
		args := map[string]any{}
		for name, kind := range params {
			if !null {
				args[name] = samples[kind]
			} else {
				args[name] = nil
			}
		}
		return args
	}
	allowed := func(args map[string]any) map[string]any {
		for name, values := range mcpValues {
			if args[name] != nil {
				args[name] = values[0]
			}
		}
		return args
	}
	for _, null := range []bool{false, true} {
		for tool, params := range mcpToolParams {
			if tool != "memgraph_admin" {
				args := allowed(fill(params, null))
				if tool == "memgraph_supersede" {
					// Either text, with what describes it, or with.
					delete(args, "with")
					if null {
						args["text"] = "x"
					}
				}
				if err := checkMCPCall(tool, args); err != nil {
					t.Error(err)
				}
			}
		}
		for command, params := range mcpAdminParams {
			args := allowed(fill(params, null))
			if command == "attach" && !null {
				args["mode"] = "rebind"
			}
			if err := checkMCPCall("memgraph_admin", map[string]any{"command": command, "args": args}); err != nil {
				t.Error(err)
			}
		}
	}
}

// A value outside the advertised list, or an empty string where it would mean
// something else, is not what the caller asked for.
func TestMCPWritesRefuseValuesOutsideTheLists(t *testing.T) {
	save := func(extra map[string]any) func(string, string) mcpCall {
		return func(string, string) mcpCall {
			args := map[string]any{"text": "x"}
			for k, v := range extra {
				args[k] = v
			}
			return mcpCall{"memgraph_save", args}
		}
	}
	onMemory := func(tool string, extra map[string]any) func(string, string) mcpCall {
		return func(id, _ string) mcpCall {
			args := map[string]any{"id": id}
			for k, v := range extra {
				args[k] = v
			}
			return mcpCall{tool, args}
		}
	}
	adm := func(command string, args map[string]any) func(string, string) mcpCall {
		return func(string, string) mcpCall { return admin(command, args) }
	}
	refused(t, map[string]func(string, string) mcpCall{
		"save, unknown type":       save(map[string]any{"type": "feedbak"}),
		"save, empty type":         save(map[string]any{"type": ""}),
		"save, empty project":      save(map[string]any{"project": ""}),
		"save, blank project":      save(map[string]any{"project": "  "}),
		"edit, unknown type":       onMemory("memgraph_edit", map[string]any{"text": "x", "type": "notes"}),
		"edit, empty project":      onMemory("memgraph_edit", map[string]any{"text": "x", "project": ""}),
		"edit, empty session":      onMemory("memgraph_edit", map[string]any{"text": "x", "session": ""}),
		"delete, empty project":    onMemory("memgraph_delete", map[string]any{"project": ""}),
		"supersede, unknown type":  onMemory("memgraph_supersede", map[string]any{"text": "x", "type": "x"}),
		"supersede, empty project": onMemory("memgraph_supersede", map[string]any{"text": "x", "project": ""}),
		"import, unknown type":     adm("import", map[string]any{"data": `[{"text":"x"}]`, "type": "x"}),
		"import, empty project":    adm("import", map[string]any{"data": `[{"text":"x"}]`, "project": ""}),
		"demo, empty project":      adm("demo", map[string]any{"project": ""}),
		"init, empty project":      adm("init", map[string]any{"project": ""}),
		"mark, empty project":      adm("verify", map[string]any{"mark": true, "project": ""}),
		"feedback, unknown kind":   adm("feedback", map[string]any{"message": "x", "kind": "rant"}),
	})
}

func TestMCPRefusesArgumentsThatDoNotGoTogether(t *testing.T) {
	supersede := func(extra map[string]any) func(string, string) mcpCall {
		return func(id, _ string) mcpCall {
			args := map[string]any{"id": id}
			for k, v := range extra {
				args[k] = v
			}
			return mcpCall{"memgraph_supersede", args}
		}
	}
	adm := func(command string, args map[string]any) func(string, string) mcpCall {
		return func(string, string) mcpCall { return admin(command, args) }
	}
	refused(t, map[string]func(string, string) mcpCall{
		"text and with":       supersede(map[string]any{"text": "x", "with": "1"}),
		"neither":             supersede(map[string]any{}),
		"empty text and with": supersede(map[string]any{"text": "", "with": "1"}),
		"with and type":       supersede(map[string]any{"with": "1", "type": "user"}),
		"with and tags":       supersede(map[string]any{"with": "1", "tags": []any{"a"}}),
		"rebind, no scope":    adm("attach", map[string]any{"name": "n", "mode": "rebind"}),
		"remove, with scope":  adm("attach", map[string]any{"name": "n", "mode": "remove", "from_scope": "s"}),
	})
}

// What a read accepts, and what a write still accepts, stays working.
func TestMCPStillAcceptsOrdinaryCalls(t *testing.T) {
	b := newBox(t)
	id := b.save("keep me", "--tags", "a,b")
	for name, call := range map[string]mcpCall{
		"read with empty project":     {"memgraph_recall", map[string]any{"query": "keep", "project": ""}},
		"verify without marking":      admin("verify", map[string]any{"project": ""}),
		"null project on a write":     {"memgraph_save", map[string]any{"text": "y", "project": nil}},
		"delete with an empty reason": {"memgraph_delete", map[string]any{"id": "1", "reason": ""}},
	} {
		if reply := b.mcp(call.tool, call.args); strings.Contains(reply, `"isError":true`) {
			t.Errorf("%s: %s", name, reply)
		}
	}
	// An empty list of tags clears them; it used to be ignored.
	b.mcp("memgraph_edit", map[string]any{"id": id, "text": "keep me", "tags": []any{}})
	if got := readString(t, b.file(id)); strings.Contains(got, "tags:") {
		t.Errorf("tags were not cleared:\n%s", got)
	}
}

// include_plans was echoed back as done and did nothing.
func TestMCPGraphFromDirIncludesPlans(t *testing.T) {
	b := newBox(t)
	skills := skillDir(t, "alpha")
	writeString(t, filepath.Join(b.home, "projects", "app", "task_plan.md"), "# Task Plan: websocket\n\n## Phase 1\n- [x] one\n- [ ] two\n")
	reply := b.mcp("memgraph_admin", map[string]any{"command": "graph_from_dir", "args": map[string]any{"sync_dirs": []any{skills}, "include_plans": true}})
	graph := readString(t, filepath.Join(b.home, ".memgraph", "skills-graph", "graph.json"))
	if !strings.Contains(graph, "Task Plan: websocket") {
		t.Errorf("no plan in the graph; reply: %s", reply)
	}
}

// The values checked are the ones the tools advertise.
func TestMCPValueListsMatchTheSchemas(t *testing.T) {
	for _, tool := range getMCPTools() {
		var schema struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		for name, property := range schema.Properties {
			if name != "command" && len(property.Enum) > 0 && !slices.Equal(property.Enum, mcpValues[name]) {
				t.Errorf("%s.%s advertises %v, checked %v", tool.Name, name, property.Enum, mcpValues[name])
			}
		}
	}
}
