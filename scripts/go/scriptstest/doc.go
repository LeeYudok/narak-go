// Package scriptstest holds the Go tests for the non-Go tools under scripts/
// (scripts/commit-msg.sh and every bun/JS/TS script in the repository), so that
// go test ./... — and therefore buildcheck and CI — runs them too.
//
// The tests skip themselves when the interpreter they need (sh, git, bun) is
// not on PATH.
package scriptstest
