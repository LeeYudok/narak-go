package scriptstest

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	aiEmail    = "claude-ai@example.com"
	humanEmail = "dev@example.com"
)

// hookEnv returns the environment without inherited git/hook settings, plus
// an isolated git config and the given author.
func hookEnv(email string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_") || strings.HasPrefix(kv, "YD_TRIVIAL=") || strings.HasPrefix(kv, "EMAIL=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL="+email,
	)
	return append(env, extra...)
}

func TestCommitMsgHook(t *testing.T) {
	for _, bin := range []string{"sh", "git"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
	hook, err := filepath.Abs(filepath.Join("..", "..", "commit-msg.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hook); err != nil {
		t.Fatalf("hook: %v", err)
	}

	tests := []struct {
		name    string
		email   string
		msg     string
		env     []string
		wantErr string // substring of stderr; empty means the hook must pass
	}{
		// Human authors.
		{name: "human without tag", email: humanEmail, msg: "feat: add a thing\n"},
		{name: "human free-form subject", email: humanEmail, msg: "quick fix\n"},
		{name: "human human co-author", email: humanEmail,
			msg: "fix: x\n\nCo-Authored-By: Jane Doe <jane@example.com>\n"},
		{name: "human with model tag", email: humanEmail, msg: "[Claude Opus 5.5] feat: add x (#18)\n",
			wantErr: "model tag present but author is " + humanEmail},

		// Attribution lines, for every author.
		{name: "Co-Authored-By Claude", email: humanEmail,
			msg:     "fix: x\n\nCo-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>\n",
			wantErr: "remove the Claude co-author"},
		{name: "co-authored-by anthropic lower case", email: humanEmail,
			msg:     "fix: x\n\nco-authored-by: Someone <noreply@anthropic.com>\n",
			wantErr: "remove the Claude co-author"},
		{name: "Generated with Claude Code link", email: humanEmail,
			msg:     "fix: x\n\nGenerated with [Claude Code](https://claude.com/claude-code)\n",
			wantErr: "remove the Claude co-author"},
		{name: "generated with claude code plain", email: aiEmail,
			msg:     "[Claude Opus 5.5] fix: x (#1)\n\ngenerated with claude code\n",
			wantErr: "remove the Claude co-author"},
		{name: "attribution in a comment line is ignored", email: humanEmail,
			msg: "fix: x\n# Co-Authored-By: Claude <noreply@anthropic.com>\n"},
		{name: "attribution beats a merge subject", email: humanEmail,
			msg:     "Merge branch 'x'\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n",
			wantErr: "remove the Claude co-author"},

		// Subjects exempt from the format rules.
		{name: "merge by AI author", email: aiEmail, msg: "Merge branch 'batch/x' into 'main'\n"},
		{name: "revert by AI author", email: aiEmail, msg: "Revert \"feat: add x\"\n\nThis reverts commit abc.\n"},
		{name: "fixup by AI author", email: aiEmail, msg: "fixup! [Claude] feat: x (#1)\n"},
		{name: "squash by AI author", email: aiEmail, msg: "squash! feat: x\n"},
		{name: "amend by AI author", email: aiEmail, msg: "amend! feat: x\n"},

		// AI authors.
		{name: "AI proper subject", email: aiEmail, msg: "[Claude Opus 5.5] feat: add x (#18)\n\nBody.\n"},
		{name: "AI scope and breaking marker", email: aiEmail, msg: "[Codex] refactor(scripts)!: split run (#7)\n"},
		{name: "AI subject after comments and blank lines", email: aiEmail,
			msg: "# Please enter the commit message\n\n   \n[Claude Opus 5.5] test: add tests (#18)\n"},
		{name: "AI without tag", email: aiEmail, msg: "feat: add x (#18)\n",
			wantErr: "AI commit needs a leading model tag"},
		{name: "AI unknown type", email: aiEmail, msg: "[Claude Opus 5.5] wip: add x (#18)\n",
			wantErr: "type must be one of"},
		{name: "AI missing description", email: aiEmail, msg: "[Claude Opus 5.5] feat: \n",
			wantErr: "type must be one of"},
		{name: "AI without issue number", email: aiEmail, msg: "[Claude Opus 5.5] docs: fix typo\n",
			wantErr: `subject must end with the issue number " (#N)"`},
		{name: "AI issue number not at the end", email: aiEmail, msg: "[Claude Opus 5.5] docs: fix (#3) typo\n",
			wantErr: `subject must end with the issue number " (#N)"`},
		{name: "AI trivial without issue number", email: aiEmail, msg: "[Claude Opus 5.5] docs: fix typo\n",
			env: []string{"YD_TRIVIAL=1"}},
		{name: "AI YD_TRIVIAL=0 still needs issue", email: aiEmail, msg: "[Claude Opus 5.5] docs: fix typo\n",
			env:     []string{"YD_TRIVIAL=0"},
			wantErr: `subject must end with the issue number " (#N)"`},
		{name: "AI trivial does not waive the tag", email: aiEmail, msg: "docs: fix typo\n",
			env:     []string{"YD_TRIVIAL=1"},
			wantErr: "AI commit needs a leading model tag"},
		{name: "other agent AI account", email: "codex-ai@example.com", msg: "fix: x (#2)\n",
			wantErr: "AI commit needs a leading model tag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			msgFile := filepath.Join(dir, "COMMIT_EDITMSG")
			if err := os.WriteFile(msgFile, []byte(tt.msg), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", hook, msgFile)
			cmd.Dir = dir
			cmd.Env = hookEnv(tt.email, tt.env...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			err := cmd.Run()

			var exitErr *exec.ExitError
			if err != nil && !errors.As(err, &exitErr) {
				t.Fatalf("run hook: %v", err)
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("hook rejected the message (%v):\n%s", err, stderr.String())
				}
				return
			}
			if err == nil {
				t.Fatalf("hook accepted the message, want rejection containing %q", tt.wantErr)
			}
			if code := exitErr.ExitCode(); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !strings.Contains(stderr.String(), tt.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantErr)
			}
		})
	}
}
