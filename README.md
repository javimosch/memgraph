# memgraph 🧠📊

[![CI](https://github.com/javimosch/memgraph/actions/workflows/ci.yml/badge.svg)](https://github.com/javimosch/memgraph/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/javimosch/memgraph?display_name=release)](https://github.com/javimosch/memgraph/releases)
[![license](https://img.shields.io/github/license/javimosch/memgraph)](LICENSE)

**Memgraph CLI** — Knowledge graph and memory system for AI coding agents.

It keeps memories as plain Markdown files on your machine, searches them from the
command line or over MCP, and builds a graph of your agent skills that it can rank
for a task and show in a web view.

CI builds the program and runs its tests with the race detector on every pull request
and push to `master`. See [CHANGELOG.md](CHANGELOG.md) for what changed in each version.

## Integrations

### [planning-with-files](https://github.com/OthmanAdi/planning-with-files) — cross-session memory for your plans

[![planning-with-files](https://img.shields.io/github/stars/OthmanAdi/planning-with-files?style=flat&label=planning-with-files&color=yellow)](https://github.com/OthmanAdi/planning-with-files)

[planning-with-files](https://github.com/OthmanAdi/planning-with-files) (26k stars) keeps `task_plan.md`, `findings.md`, and `progress.md` on disk so agent work survives context loss, `/clear`, and crashes. memgraph indexes those files as graph nodes — turning single-session plans into **cross-session memory**.

**Separately:**
- planning-with-files → your plan survives `/clear` within a session
- memgraph → you find the right skill before starting work

**Together:**
- memgraph → "last time you fixed a websocket bug, you used `audit-website` and here's what your `task_plan.md` said worked and what failed"

```
┌─────────────────────┐     ┌─────────────────────┐
│ planning-with-files │     │      memgraph       │
│                     │     │                     │
│  task_plan.md       │────▶│  type: "plan" node  │
│  findings.md        │────▶│  in knowledge graph │
│  progress.md        │────▶│                     │
│                     │     │  recommend --include-plans
│  survives /clear    │     │  returns skills +   │
│  within a session   │     │  past plans together │
└─────────────────────┘     └─────────────────────┘
         ▲                           │
         │    "what did I try        │
         └────last time?─────────────┘
```

```bash
# Index your skills and the planning files under your project folders
# (see "Plan File Discovery" for which folders)
memgraph graph-from-dir --include-plans

# Ask for recommendations — get skills AND past plans
memgraph recommend "fix websocket vulnerability" --include-plans
```

memgraph also discovers plans from **any** framework — `TODO.md`, `PLAN.md`, `ROADMAP.md`, `docs/plans/*.md`, or auto-detected by structure. See [Plan File Discovery](#4-plan-file-discovery) below.

## Features

- **Plain files, no search index**: each memory is a Markdown file. Search reads the files, so edits made by hand, `git` or `rsync` show up at once.
- **MCP server**: `memgraph mcp` offers 9 tools to save, search, read and manage memories and to recommend skills, plus one `memgraph_admin` tool for less common commands. A call with an argument a tool does not take, or a value of the wrong type, is refused.
- **Galaxy Visualization**: Interactive Via Lactea star map (`memgraph serve`) — spiral arm layout, draggable stars, search, edge toggles.
- **Agent-First CLI**: `memgraph guide`, `memgraph help-json`, `memgraph query`, `memgraph related`, `memgraph recommend` — learn the tool, discover commands, search the graph, and get skill recommendations with JSON output for agent consumption.
- **Copy Visible Paths**: Filter skills (e.g. search "rbm20"), hit `ENTER`, then copy all visible file paths to share directly with your agent.
- **Auto-Sync**: `--sync-dir` monitors any directory and updates the knowledge graph in real-time. Comma-separated multiple directories supported.
- **Watch Mode**: `memgraph watch` monitors skill directories and auto-rebuilds the graph on file changes — no more stale graphs. Polls every 4 seconds by default.
- **Graph-From-Dir**: Ingest any directory of `SKILL.md` or `.md` files into a relational knowledge graph (`references`, `similar`, `shared-keyword`).
- **Plan File Discovery**: Index task plans, TODOs, and roadmaps from any planning framework — not just [planning-with-files](https://github.com/OthmanAdi/planning-with-files). Built-in patterns cover `task_plan.md`, `TODO.md`, `PLAN.md`, `ROADMAP.md`, `docs/plan/*.md`, `docs/plans/*.md`. Auto-detect heuristic catches any `.md` file with phase/checkbox structure. Custom patterns via `~/.memgraph/plan-patterns.json`. `memgraph recommend --include-plans` returns relevant past plans alongside skills.
- **Staleness Checking**: `memgraph verify` resolves the paths, URLs, and repos a memory asserts and reports which no longer hold. Offline and report-only by default — `--net` reaches the network, `--mark` writes the flag. Exits `90` when anything is stale, so it works as a cron gate.
- **Supersession + Ledger**: `memgraph supersede` replaces a memory that has gone out of date **without destroying what was believed** — the old memory keeps its content, gains a forward pointer, and drops out of recall. Every supersede and delete is recorded in an append-only `ledger.jsonl` with a snapshot, so a memory stays readable after the memory is gone (`memgraph ledger`).
- **Centralized Storage**: All memories stored in `~/.memgraph/` with git-based project scoping.
- **Agent Integration**: Works seamlessly with Claude Code, OpenCode, Copilot, and SuperCLI.

## Agent guide

Start with the embedded manual—no repository checkout or network is required:

```bash
memgraph guide                 # structured JSON mental model
memgraph guide --human         # readable Markdown rendering
memgraph help-json             # machine-readable command catalog
curl -s http://127.0.0.1:8080/guide
curl -s http://127.0.0.1:8080/llms.txt
```

The guide explains the memory/graph model, canonical workflow, command groups,
examples, and operational gotchas. `help-json` is the catalog; `guide` is the
mental model.

## Installation

### One-line install (Linux x86_64)

```bash
mkdir -p ~/.local/bin
curl -fL https://github.com/javimosch/memgraph/releases/latest/download/memgraph -o ~/.local/bin/memgraph && chmod +x ~/.local/bin/memgraph
```

The published binary needs glibc, so it does not run on Alpine as it is. Release
pages also have `memgraph.sha256`.

### From Source

Needs Go 1.26 or later.

```bash
git clone https://github.com/javimosch/memgraph.git
cd memgraph
go build -o memgraph .
cp memgraph ~/.local/bin/
```

### Upgrading

Keep a copy of the old binary if you may want to go back. Restart any running
`memgraph mcp`, `serve` or `watch` process afterwards. Since 1.12.0 there is no
`search_index.json`: it is removed when a memory directory is next read, and the
`auto_index` setting does nothing.

### MCP

```bash
claude mcp add memgraph -s user -- ~/.local/bin/memgraph mcp
```

## Quickstart

### 1. Ingest Skills & Explore Knowledge Graph

```bash
# Ingest all your global agent skills into a graph
memgraph graph-from-dir ~/.agents/skills

# Start the web UI server with auto-sync enabled
memgraph serve --auto-sync --port 8080
```

Open `http://localhost:8080` to explore your agent skills constellation!

> **`serve` has no login**, so it only listens on this machine (`127.0.0.1`). To
> reach it from elsewhere, pass `--host`, for example `--host 0.0.0.0` for every
> network interface. Then anyone who can reach the port can read the skills and
> memories it shows, and can ask it to sync again. Before 1.12.1 it listened on
> every interface by default.

### 2. Standard Memory Usage

```bash
# Initialize memory system for current project
memgraph init

# Save a memory
memgraph remember "Use real database instances in tests, not mocks" --type feedback

# Recall memories
memgraph recall "database" --json

# List newest first, breaking ties by ID (ascending) before applying --limit
memgraph list
```

A memory saved without `--project` goes to the current git repository's scope.

**Sections.** A `[slug]` at the start of a line begins a section that can be read on
its own:

```bash
memgraph remember "$(printf '[deploy] Use systemd timers\n[backup] rsync to /backup')"

# A compact list of the matching sections, instead of whole memories
memgraph recall "backup" --format index

# Then read one section
memgraph read <id>/backup
```

`recall` prints whole memories by default; the MCP `memgraph_recall` tool returns the
compact list by default.

**Writing needs an exact target.** IDs are given in full. A command that writes
stops if `--project` names no known project (the current repository's own name is
fine), and refuses flags it does not take; put `--` before text that starts with a
dash. `attach` needs `--force` to move a name, and `detach --purge` deletes only a
folder that is one project's own.

**Search syntax.** Words must all match; if no memory has them all, partial matches
are returned. Also: `"an exact phrase"`, `-excluded`, `prefix*`, and the filters
`tags:`, `type:`, `project:`, `session:`, `id:`. With the same score, the newest ID
comes first. Every search reads every memory file in the project, so use `--limit`
on large projects; it also keeps memory use low.

### 2b. Keeping Memories Honest

A memory written eight months ago reads exactly like one written today. Two commands fix that.

```bash
# What no longer holds? Offline, report-only, nothing is written.
memgraph verify --project myapp

# Also check URLs and repositories, and record the verdict in frontmatter.
memgraph verify --project myapp --net --mark

# Exit code 90 means "stale memories found" — usable directly in cron.
memgraph verify --json || test $? -eq 90
```

`verify` claims staleness only on positive evidence: a file missing from a
directory that does exist **under your own home**, a 404, a repository that is
gone. A timeout, an unreachable host, a `/etc` path, or a memory that mentions
`ssh`/`rcx`/an IP is reported as `unknown` — it describes a machine this process
cannot see. A network blip never demotes a true memory.

When a fact has *changed*, supersede it instead of editing it. Editing destroys
the record of what was believed and when; superseding keeps both.

```bash
# Replace a memory, keeping the old belief readable
memgraph supersede 1788507903 --text "stampd retired; became comptoir product sdlt" \
                              --reason "merged into comptoir 2026-07-29"

# Point at a memory that already exists instead
memgraph supersede 1788507903 --with 1788507904 --reason "duplicate"

# Recall hides superseded memories; ask for them explicitly
memgraph recall stampd --include-superseded

# Read the append-only trail of supersedes and deletes
memgraph ledger --since 30d
```

`delete` also writes to the ledger, snapshotting the memory first — so a deleted
memory is still readable in `memgraph ledger --json`.

### 3. Agent Bridges

Generate instruction files for your AI agents (`.claude/CLAUDE.md`,
`.opencode/memory.json`, `.copilot/settings.json`). A file that already exists with
other content is **left unchanged**, and the command exits with 92.

`memgraph setup` indexes your skill directories, adds or updates one section of
`AGENTS.md`, writes `.devin/skills/memgraph-usage/SKILL.md` if it is missing, and
creates the bridge files that are missing for the agent folders it finds.

```bash
memgraph bridge claude-code
memgraph bridge opencode
memgraph bridge copilot
```

### 4. Plan File Discovery

memgraph indexes task plans, TODOs, and roadmaps from any planning framework — not just [planning-with-files](https://github.com/OthmanAdi/planning-with-files). Three discovery layers:

**Where it looks.** Without a directory argument, plans are searched under `~/ai`,
`~/projets`, `~/projects`, `~/repos` and `~/pr`, not just the current folder. With
`memgraph graph-from-dir <dir> --include-plans`, `<dir>` is searched too.

**Built-in patterns** (no config needed):

| Pattern | Trigger file | Content files | Framework |
|---|---|---|---|
| planning-with-files | `task_plan.md` | `findings.md`, `progress.md` | [OthmanAdi/planning-with-files](https://github.com/OthmanAdi/planning-with-files) |
| todo-md | `TODO.md` | — | Common convention |
| plan-md | `PLAN.md` | — | Common convention |
| roadmap-md | `ROADMAP.md` | — | Common convention |
| docs-plan | `docs/plan/*.md` | — | Repo-specific |
| docs-plans | `docs/plans/*.md` | — | Repo-specific |

**Auto-detect heuristic**: any `.md` file with phase headings (`## Phase`, `## Step`, `## Sprint`, `## Milestone`) AND checkboxes (`- [ ]`, `- [x]`) is scored as a potential plan. Threshold of 4+ avoids false positives on regular documentation.

**Custom patterns** via `~/.memgraph/plan-patterns.json`:

```json
[
  {
    "name": "my-sprints",
    "trigger": "SPRINT.md",
    "content_files": ["NOTES.md"],
    "subdirs": ""
  }
]
```

```bash
# Index skills + plan files together
memgraph graph-from-dir --include-plans

# Get recommendations that include past plans
memgraph recommend "fix websocket vulnerability" --include-plans

# List all indexed plans
memgraph plans
```

When you ask "fix websocket vulnerability", memgraph returns not just the `audit-website` skill but also any past plan from a similar task — what you tried, what worked, what failed. This turns any planning framework into cross-session memory.

### 5. Watch Mode

Keep the graph always fresh without manual rebuilds:

```bash
# Watch standard skill directories (auto-discovers ~/.agents/skills, etc.)
memgraph watch

# Watch custom directories with a custom poll interval
memgraph watch --sync-dir ~/my-skills --poll-interval 2

# JSON output for daemon mode
memgraph watch --json
```

## Cloud sync (experimental, paused)

Opt-in, manual sync of one project between your own machines. It shipped in 1.12.0,
is **not under active development**, and the server is **not ready for real
memories**. Sync contacts a server only when you run a `cloud` command. See
[docs/cloud-sync.md](docs/cloud-sync.md) for the client and
[docs/cloud-server.md](docs/cloud-server.md) for hosting it.

## Maintainer

Jarancibia — [@javimosch](https://github.com/javimosch) · [intrane.fr](https://intrane.fr)

Issues and PRs welcome on [GitHub](https://github.com/javimosch/memgraph).

## License

MIT
