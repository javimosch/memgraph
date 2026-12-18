package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestInvalidFlagValuesAreRejected pins that a bad value for a flag is a typed
// 85 error naming the flag, the value and the valid set, instead of being
// silently ignored and producing plausible success.
func TestInvalidFlagValuesAreRejected(t *testing.T) {
	b := newBox(t)
	b.save("deploy notes for the service")

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "limit zero",
			args: []string{"recall", "deploy", "--limit", "0", "--json"},
			want: []string{"--limit", "0", "positive integer"},
		},
		{
			name: "limit negative",
			args: []string{"recall", "deploy", "--limit", "-1", "--json"},
			want: []string{"--limit", "-1", "positive integer"},
		},
		{
			name: "limit not a number",
			args: []string{"recall", "deploy", "--limit", "abc", "--json"},
			want: []string{"--limit", "abc", "positive integer"},
		},
		{
			name: "weights not json",
			args: []string{"recall", "deploy", "--weights", "{oops", "--json"},
			want: []string{"--weights", "{oops", "tfidf"},
		},
		{
			name: "weights unknown key",
			args: []string{"recall", "deploy", "--weights", `{"banana":5}`, "--json"},
			want: []string{"--weights", "banana", "tfidf"},
		},
		{
			name: "format unknown",
			args: []string{"recall", "deploy", "--format", "banana", "--json"},
			want: []string{"--format", "banana", "index, full, paths"},
		},
		{
			name: "type unknown",
			args: []string{"remember", "typed memory", "--type", "banana", "--json"},
			want: []string{"--type", "banana", "user, feedback, project, reference"},
		},
		{
			name: "tags only separators",
			args: []string{"remember", "tagged", "--tags", ",,,", "--json"},
			want: []string{"--tags", ",,,", "tag"},
		},
		{
			name: "blank content",
			args: []string{"remember", "   ", "--json"},
			want: []string{"Content"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := len(b.files())
			code, out := b.run(tc.args...)
			if code != 85 {
				t.Fatalf("exit code = %d, want 85; output: %s", code, out)
			}
			if !strings.Contains(out, `"invalid_argument"`) {
				t.Errorf("output missing invalid_argument type: %s", out)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q: %s", w, out)
				}
			}
			if got := len(b.files()); got != before {
				t.Errorf("invalid command wrote a memory: %d files before, %d after", before, got)
			}
		})
	}
}

// TestFeedbackContextFlagIsNotValidatedAsMemoryFlag verifies that feedback's
// independent parser receives -context verbatim even when it looks like a
// memory flag, instead of being rejected before submission.
func TestFeedbackContextFlagIsNotValidatedAsMemoryFlag(t *testing.T) {
	home := t.TempDir()
	cmd := exec.Command(program(t), "feedback", "format failed", "-context", "--format=banana", "--json")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "FEEDBACK_RELAY=off"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("feedback -context failed: %v; output: %s", err, out)
	}
	if strings.Contains(string(out), "invalid_argument") || !strings.Contains(string(out), `"ok":true`) {
		t.Fatalf("unexpected feedback output: %s", out)
	}
}

// TestCloudLimitPassesChildFlagsToProgram verifies that flags meant for the
// child program are not validated as memory flags by main().
func TestCloudLimitPassesChildFlagsToProgram(t *testing.T) {
	b := newBox(t)
	code, out := b.run("cloud", "limit", "20", "sh", "-c", `printf '%s' "$1"`, "sh", "--format=%(refname)")
	if code != 0 || out != "--format=%(refname)" {
		t.Fatalf("cloud limit child flag: exit=%d output=%q", code, out)
	}
}

// TestValidFlagValuesStillWork guards the accepted values.
func TestValidFlagValuesStillWork(t *testing.T) {
	b := newBox(t)
	b.save("deploy notes for the service")

	if code, out := b.run("remember", "typed memory", "--type", "feedback", "--tags", "a,b", "--json"); code != 0 {
		t.Fatalf("valid remember failed: %d %s", code, out)
	}
	if code, out := b.run("recall", "deploy", "--limit", "1", "--format", "index", "--weights", `{"tfidf":2}`, "--json"); code != 0 {
		t.Fatalf("valid recall failed: %d %s", code, out)
	}
}
