package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type CommandOptions struct {
	MemoryType   string
	Project      string
	ProjectSet   bool
	Tags         []string
	TagsSet      bool
	TagOnly      bool
	WeightsJSON  string
	Limit        int
	Port         int
	Host         string
	Text         string
	TextSet      bool
	Query        string
	QuerySet     bool
	Session      string
	SessionSet   bool
	SyncDir      string
	AutoSync     bool
	PollInterval int
	IncludePlans bool
	Format       string
	FormatSet    bool
	FromScope    string
	RemoveAttach bool
	AttachName   string
	Purge        bool
	Force        bool
	Repair       bool

	Net               bool
	Mark              bool
	With              string
	Reason            string
	Since             string
	IncludeSuperseded bool

	// Invalid holds the first flag value that was rejected, so the command
	// fails before it reads or writes anything.
	Invalid error
}

var validMemoryTypes = []string{"user", "feedback", "project", "reference"}
var validRecallFormats = []string{"index", "full", "paths"}
var validWeightKeys = []string{"tfidf", "phrase", "exact", "recency24h", "recency7d", "type", "tag"}

func invalidFlagValue(flag, value, valid string) error {
	return fmt.Errorf("%s %q is not valid: use %s", flag, value, valid)
}

func parseCommandArgs(args []string) ([]string, CommandOptions) {
	var positional []string
	var opts CommandOptions
	setInvalid := func(err error) {
		if opts.Invalid == nil {
			opts.Invalid = err
		}
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return append(positional, args[i+1:]...), opts
		case arg == "--force":
			opts.Force = true
			continue
		case arg == "--json" || arg == "-j" || arg == "--no-interactive" || arg == "-y":
			continue
		case arg == "--memory-dir":
			if i+1 < len(args) {
				i++
			}
			continue
		case strings.HasPrefix(arg, "--memory-dir="):
			continue
		case arg == "--type":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.MemoryType = args[i+1]
				i++
			}
			if !slices.Contains(validMemoryTypes, opts.MemoryType) {
				setInvalid(invalidFlagValue("--type", opts.MemoryType, "one of "+strings.Join(validMemoryTypes, ", ")))
			}
			continue
		case strings.HasPrefix(arg, "--type="):
			opts.MemoryType = strings.TrimPrefix(arg, "--type=")
			if !slices.Contains(validMemoryTypes, opts.MemoryType) {
				setInvalid(invalidFlagValue("--type", opts.MemoryType, "one of "+strings.Join(validMemoryTypes, ", ")))
			}
			continue
		case arg == "--project":
			opts.ProjectSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Project = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--project="):
			opts.ProjectSet = true
			opts.Project = strings.TrimPrefix(arg, "--project=")
			continue
		case arg == "--tags":
			opts.TagsSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				raw := args[i+1]
				opts.Tags = parseTagsValue(raw)
				i++
				if raw != "" && len(opts.Tags) == 0 {
					setInvalid(invalidFlagValue("--tags", raw, "at least one non-empty tag"))
				}
			} else {
				setInvalid(fmt.Errorf("--tags needs a value: use comma-separated tags"))
			}
			continue
		case strings.HasPrefix(arg, "--tags="):
			opts.TagsSet = true
			raw := strings.TrimPrefix(arg, "--tags=")
			opts.Tags = parseTagsValue(raw)
			if raw != "" && len(opts.Tags) == 0 {
				setInvalid(invalidFlagValue("--tags", raw, "at least one non-empty tag"))
			}
			continue
		case arg == "--limit":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				raw := args[i+1]
				i++
				if n, err := strconv.Atoi(raw); err == nil && n > 0 {
					opts.Limit = n
				} else {
					setInvalid(invalidFlagValue("--limit", raw, "a positive integer"))
				}
			} else {
				setInvalid(fmt.Errorf("--limit needs a value: use a positive integer"))
			}
			continue
		case strings.HasPrefix(arg, "--limit="):
			raw := strings.TrimPrefix(arg, "--limit=")
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				opts.Limit = n
			} else {
				setInvalid(invalidFlagValue("--limit", raw, "a positive integer"))
			}
			continue
		case arg == "--host":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Host = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--host="):
			opts.Host = strings.TrimPrefix(arg, "--host=")
			continue
		case arg == "--port":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
					opts.Port = n
				}
				i++
			}
			continue
		case strings.HasPrefix(arg, "--port="):
			if n, err := strconv.Atoi(strings.TrimPrefix(arg, "--port=")); err == nil && n > 0 {
				opts.Port = n
			}
			continue
		case arg == "--text":
			opts.TextSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Text = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--text="):
			opts.TextSet = true
			opts.Text = strings.TrimPrefix(arg, "--text=")
			continue
		case arg == "--query":
			opts.QuerySet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Query = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--query="):
			opts.QuerySet = true
			opts.Query = strings.TrimPrefix(arg, "--query=")
			continue
		case arg == "--session":
			opts.SessionSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Session = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--session="):
			opts.SessionSet = true
			opts.Session = strings.TrimPrefix(arg, "--session=")
			continue
		case arg == "--sync-dir":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.SyncDir = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--sync-dir="):
			opts.SyncDir = strings.TrimPrefix(arg, "--sync-dir=")
			continue
		case arg == "--auto-sync":
			opts.AutoSync = true
			continue
		case arg == "--poll-interval":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				fmt.Sscanf(args[i+1], "%d", &opts.PollInterval)
				i++
			}
			continue
		case strings.HasPrefix(arg, "--poll-interval="):
			fmt.Sscanf(strings.TrimPrefix(arg, "--poll-interval="), "%d", &opts.PollInterval)
			continue
		case arg == "--include-plans":
			opts.IncludePlans = true
			continue
		case arg == "--format":
			opts.FormatSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Format = args[i+1]
				i++
			}
			if !slices.Contains(validRecallFormats, opts.Format) {
				setInvalid(invalidFlagValue("--format", opts.Format, "one of "+strings.Join(validRecallFormats, ", ")))
			}
			continue
		case strings.HasPrefix(arg, "--format="):
			opts.FormatSet = true
			opts.Format = strings.TrimPrefix(arg, "--format=")
			if !slices.Contains(validRecallFormats, opts.Format) {
				setInvalid(invalidFlagValue("--format", opts.Format, "one of "+strings.Join(validRecallFormats, ", ")))
			}
			continue
		case arg == "--tag-only":
			opts.TagOnly = true
			continue
		case arg == "--weights":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.WeightsJSON = args[i+1]
				i++
				if _, err := parseSearchWeightsJSON(opts.WeightsJSON); err != nil {
					setInvalid(invalidFlagValue("--weights", opts.WeightsJSON, "a JSON object with keys "+strings.Join(validWeightKeys, ", ")))
				}
			} else {
				setInvalid(fmt.Errorf("--weights needs a value: use a JSON object with keys %s", strings.Join(validWeightKeys, ", ")))
			}
			continue
		case strings.HasPrefix(arg, "--weights="):
			opts.WeightsJSON = strings.TrimPrefix(arg, "--weights=")
			if _, err := parseSearchWeightsJSON(opts.WeightsJSON); err != nil {
				setInvalid(invalidFlagValue("--weights", opts.WeightsJSON, "a JSON object with keys "+strings.Join(validWeightKeys, ", ")))
			}
			continue
		case arg == "--from-scope":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.FromScope = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--from-scope="):
			opts.FromScope = strings.TrimPrefix(arg, "--from-scope=")
			continue
		case arg == "--remove":
			opts.RemoveAttach = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.AttachName = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--remove="):
			opts.RemoveAttach = true
			opts.AttachName = strings.TrimPrefix(arg, "--remove=")
			continue
		case arg == "--purge":
			opts.Purge = true
			continue
		case arg == "--repair":
			opts.Repair = true
			continue
		case arg == "--net":
			opts.Net = true
			continue
		case arg == "--mark":
			opts.Mark = true
			continue
		case arg == "--include-superseded":
			opts.IncludeSuperseded = true
			continue
		case arg == "--with":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.With = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--with="):
			opts.With = strings.TrimPrefix(arg, "--with=")
			continue
		case arg == "--reason":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Reason = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--reason="):
			opts.Reason = strings.TrimPrefix(arg, "--reason=")
			continue
		case arg == "--since":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.Since = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--since="):
			opts.Since = strings.TrimPrefix(arg, "--since=")
			continue
		case arg == "--attach-name":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				opts.AttachName = args[i+1]
				i++
			}
			continue
		case strings.HasPrefix(arg, "--attach-name="):
			opts.AttachName = strings.TrimPrefix(arg, "--attach-name=")
			continue
		}
		positional = append(positional, arg)
	}
	return positional, opts
}

func parseTagsValue(value string) []string {
	if value == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	var tags []string
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

func parseSearchWeightsJSON(s string) (SearchWeights, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return SearchWeights{}, err
	}
	if raw == nil {
		return SearchWeights{}, fmt.Errorf("weights must be a JSON object")
	}
	var w SearchWeights
	for key, value := range raw {
		var f float64
		if err := json.Unmarshal(value, &f); err != nil {
			return SearchWeights{}, fmt.Errorf("weight %q must be a number", key)
		}
		switch key {
		case "tfidf":
			w.TFIDF = f
		case "phrase":
			w.Phrase = f
		case "exact":
			w.Exact = f
		case "recency24h":
			w.Recency24h = f
		case "recency7d":
			w.Recency7d = f
		case "type":
			w.Type = f
		case "tag":
			w.Tag = f
		default:
			return SearchWeights{}, fmt.Errorf("unknown weight %q", key)
		}
	}
	return w, nil
}

func mergeSearchWeights(base, override SearchWeights) SearchWeights {
	if override.TFIDF != 0 {
		base.TFIDF = override.TFIDF
	}
	if override.Phrase != 0 {
		base.Phrase = override.Phrase
	}
	if override.Exact != 0 {
		base.Exact = override.Exact
	}
	if override.Recency24h != 0 {
		base.Recency24h = override.Recency24h
	}
	if override.Recency7d != 0 {
		base.Recency7d = override.Recency7d
	}
	if override.Type != 0 {
		base.Type = override.Type
	}
	if override.Tag != 0 {
		base.Tag = override.Tag
	}
	return base
}
