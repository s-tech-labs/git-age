// Tests for git-age: command line, help and version output, branch listing, stale filters, colours and escaping in temporary repositories.
//
// Copyright (c) 2026 S-Tech Solutions — https://stech-sol.com
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// now is the fixed "today" used by every test, so ages are deterministic.
var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// isolateGit makes git ignore the user's own configuration (signing keys,
// hooks, default branch names) for the duration of a test.
func isolateGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_EMAIL", "dev@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Committer")
	t.Setenv("GIT_COMMITTER_EMAIL", "dev@example.com")
	t.Setenv("NO_COLOR", "")
}

func gitCmd(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// branchAt creates (or moves) a ref to a new empty commit by author at date.
func branchAt(t *testing.T, dir, ref, author, date string) string {
	t.Helper()
	tree := gitCmd(t, dir, nil, "mktree")
	sha := gitCmd(t, dir, []string{"GIT_AUTHOR_NAME=" + author, "GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date},
		"commit-tree", tree, "-m", "work on "+ref)
	gitCmd(t, dir, nil, "update-ref", ref, sha)
	return sha
}

// newFixtureRepo builds a repository whose branches cover every case:
//
//	main              2 days   Alice        (current branch)
//	fix-HEAD-parsing  1 day    Dave         ("HEAD" inside a branch name)
//	fix|pipe          47 days  Carol | QA   ("|" in the name and the author)
//	feature/old       151 days Bob          (tagged v1.0)
//	author/escape     12 days  an author name holding terminal escape codes
//	origin/main, origin/ancient (182 days) and the symbolic ref origin/HEAD
func newFixtureRepo(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	gitCmd(t, dir, nil, "init", "-q", "-b", "main")

	mainSHA := branchAt(t, dir, "refs/heads/main", "Alice", "2026-05-30T12:00:00Z")
	branchAt(t, dir, "refs/heads/fix-HEAD-parsing", "Dave", "2026-05-31T12:00:00Z")
	branchAt(t, dir, "refs/heads/fix|pipe", "Carol | QA", "2026-04-15T12:00:00Z")
	oldSHA := branchAt(t, dir, "refs/heads/feature/old", "Bob", "2026-01-01T12:00:00Z")
	branchAt(t, dir, "refs/heads/author/escape", "Eve\x1b]0;pwned\x07X", "2026-05-20T12:00:00Z")

	gitCmd(t, dir, nil, "tag", "-a", "v1.0", "-m", "release", oldSHA)
	gitCmd(t, dir, nil, "update-ref", "refs/remotes/origin/main", mainSHA)
	branchAt(t, dir, "refs/remotes/origin/ancient", "Bob", "2025-12-01T12:00:00Z")
	gitCmd(t, dir, nil, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	return dir
}

func runGitAge(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, now)
	return code, stdout.String(), stderr.String()
}

// rows returns the table rows keyed by branch name (marker stripped).
func rows(out string) map[string][]string {
	result := map[string][]string{}
	split := regexp.MustCompile(` {3,}`)
	for _, line := range strings.Split(out, "\n")[2:] {
		if line == "" {
			break
		}
		cols := split.Split(strings.TrimRight(line, " "), -1)
		result[strings.TrimLeft(cols[0], " *")] = cols
	}
	return result
}

// wantBanner is the exact output of git-age --version.
const wantBanner = `==> S-Tech Labs / git-age v0.1.1 <==

  Description:  Branch age report. Shows last commit date, author, and days stale for every branch.
  Repo:         https://github.com/s-tech-labs/git-age
  License:      MIT
  Copyright:    (c) 2026 S-Tech Solutions — https://stech-sol.com

  Part of S-Tech Labs — https://labs.stech-sol.com
`

// git-age --version (or -V) prints the licence banner and exits 0.
func TestVersionFlags(t *testing.T) {
	if Version != "v0.1.1" {
		t.Fatalf("Version = %q, want v0.1.1", Version)
	}
	for _, flag := range []string{"--version", "-V"} {
		code, out, errOut := runGitAge(t, flag)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit code = %d, stderr = %q; want 0 and no stderr", flag, code, errOut)
		}
		if out != wantBanner {
			t.Errorf("%s printed:\n%s\nwant:\n%s", flag, out, wantBanner)
		}
	}
}

// git-age --help (or -h) lists every option with its short form, the examples
// from the website and the exit codes, in the house layout.
func TestHelpFlags(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		code, out, errOut := runGitAge(t, flag)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit code = %d, stderr = %q; want 0 and no stderr", flag, code, errOut)
		}
		first := "git-age v0.1.1 — Branch age report. Shows last commit date, author, and days stale for every branch.\n\n"
		if !strings.HasPrefix(out, first) {
			t.Errorf("%s: help does not start with %q:\n%s", flag, first, out)
		}
		for _, want := range []string{
			"\nUsage:\n  ",
			"\nOptions:\n",
			"\n  -V, --version ",
			"\n  -a, --all ",
			"\n  -s, --stale ",
			"\n      --path ",
			"\n  -h, --help ",
			"\nExamples:\n",
			"\n  git-age\n",
			"\n  git-age --stale 60 --all\n",
			"\nExit status:\n",
			"\n  2  Usage error (bad option or argument)\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: help does not contain %q:\n%s", flag, want, out)
			}
		}
		last := 0
		for _, section := range []string{"\nUsage:\n", "\nOptions:\n", "\nExamples:\n", "\nExit status:\n", "\nManual: "} {
			i := strings.Index(out, section)
			if i < last {
				t.Errorf("%s: section %q is missing or out of order", flag, strings.TrimSpace(section))
			}
			last = i
		}
		if !strings.HasSuffix(out, "\n\nManual: https://labs.stech-sol.com/tools/git-age\n") {
			t.Errorf("%s: help does not end with the Manual line:\n%s", flag, out)
		}
	}
}

// Mistakes on the command line print "git-age: <message>" and a hint on
// stderr, nothing on stdout, and exit 2.
func TestUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--bogus"}, "unknown option --bogus"},
		{[]string{"-x"}, "unknown option -x"},
		{[]string{"-s"}, "option -s needs a value"},
		{[]string{"--path"}, "option --path needs a value"},
		{[]string{"--stale", "abc"}, `invalid value "abc" for --stale`},
		{[]string{"--stale", "-1"}, "--stale must be 0 or more, got -1"},
		{[]string{"some/path"}, `unexpected argument "some/path" (use --path to choose a repository)`},
	} {
		code, out, errOut := runGitAge(t, tc.args...)
		if code != 2 {
			t.Errorf("%q: exit code = %d, want 2", tc.args, code)
		}
		if out != "" {
			t.Errorf("%q: unexpected stdout %q", tc.args, out)
		}
		want := "git-age: " + tc.want
		if !strings.HasPrefix(errOut, want) || !strings.HasSuffix(errOut, "\nRun 'git-age --help' for usage.\n") {
			t.Errorf("%q: stderr = %q, want %q and the --help hint", tc.args, errOut, want)
		}
	}
}

// flagMessage words the flag package's errors with the documented spelling.
func TestFlagMessage(t *testing.T) {
	for in, want := range map[string]string{
		"flag provided but not defined: -nope":                 "unknown option --nope",
		"flag provided but not defined: -n":                    "unknown option -n",
		"flag needs an argument: -x":                           "option -x needs a value",
		"bad flag syntax: ---x":                                "invalid option ---x",
		`invalid value "x" for flag -count: parse error`:       `invalid value "x" for --count`,
		`invalid value "9e99" for flag -n: value out of range`: `invalid value "9e99" for -n: value out of range`,
		`invalid boolean value "2" for -q: parse error`:        `invalid value "2" for -q`,
		`invalid value "a: for flag -b" for flag -c: bad`:      `invalid value "a: for flag -b" for -c: bad`,
		"something else":                                       "something else",
	} {
		if got := flagMessage(errors.New(in)); got != want {
			t.Errorf("flagMessage(%q) = %q, want %q", in, got, want)
		}
	}
}

// Example: git-age (run inside a repository: local branches only)
func TestLocalBranches(t *testing.T) {
	repo := newFixtureRepo(t)
	t.Chdir(repo)
	code, out, errOut := runGitAge(t)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	got := rows(out)
	want := map[string][2]string{ // branch -> author, days stale
		"main":             {"Alice", "2"},
		"fix-HEAD-parsing": {"Dave", "1"},
		"fix|pipe":         {"Carol | QA", "47"},
		"feature/old":      {"Bob", "151"},
		"author/escape":    {`Eve\x1b]0;pwned\x07X`, "12"},
	}
	if len(got) != len(want) {
		t.Errorf("got %d rows, want %d:\n%s", len(got), len(want), out)
	}
	for name, w := range want {
		cols, ok := got[name]
		if !ok {
			t.Errorf("branch %q missing:\n%s", name, out)
			continue
		}
		if cols[2] != w[0] || cols[3] != w[1] {
			t.Errorf("%s: author %q, days %q; want %q, %q", name, cols[2], cols[3], w[0], w[1])
		}
	}
	if !strings.Contains(out, "\n*main ") {
		t.Errorf("current branch not marked:\n%s", out)
	}
	if strings.Contains(out, "origin") || strings.Contains(out, "v1.0") {
		t.Errorf("remote branches or tags listed without --all:\n%s", out)
	}
	if strings.Contains(out, "Showing local and remote branches") {
		t.Errorf("unexpected --all footer:\n%s", out)
	}
}

// Examples: git-age --all, git-age -a --path <repo>
func TestAllIncludesRemoteBranches(t *testing.T) {
	repo := newFixtureRepo(t)
	for _, flagName := range []string{"--all", "-a"} {
		code, out, errOut := runGitAge(t, flagName, "--path", repo)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", flagName, code, errOut)
		}
		got := rows(out)
		for _, name := range []string{"main", "origin/main", "origin/ancient"} {
			if _, ok := got[name]; !ok {
				t.Errorf("%s: branch %q missing:\n%s", flagName, name, out)
			}
		}
		// origin/HEAD is a pointer, not a branch; tags are not branches.
		for _, name := range []string{"origin", "origin/HEAD", "v1.0"} {
			if _, ok := got[name]; ok {
				t.Errorf("%s: %q should not be listed:\n%s", flagName, name, out)
			}
		}
		if len(got) != 7 {
			t.Errorf("%s: got %d rows, want 7:\n%s", flagName, len(got), out)
		}
		if !strings.Contains(out, "Showing local and remote branches") {
			t.Errorf("%s: footer missing:\n%s", flagName, out)
		}
	}
}

// Examples: git-age --stale 30, git-age -s 30
func TestStaleFilter(t *testing.T) {
	repo := newFixtureRepo(t)
	for _, args := range [][]string{{"--stale", "30"}, {"-s", "30"}, {"--stale=30"}} {
		code, out, _ := runGitAge(t, append(args, "--path", repo)...)
		if code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		got := rows(out)
		if len(got) != 2 || got["fix|pipe"] == nil || got["feature/old"] == nil {
			t.Errorf("%v: want only fix|pipe and feature/old:\n%s", args, out)
		}
	}

	// "Older than N days" is strict: a branch exactly 47 days old is left out.
	_, out, _ := runGitAge(t, "--stale", "47", "--path", repo)
	if got := rows(out); len(got) != 1 || got["feature/old"] == nil {
		t.Errorf("--stale 47: want only feature/old:\n%s", out)
	}
}

// Example from the website: git-age --stale 60 --all
func TestStaleAndAll(t *testing.T) {
	repo := newFixtureRepo(t)
	code, out, _ := runGitAge(t, "--stale", "60", "--all", "--path", repo)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	got := rows(out)
	if len(got) != 2 || got["feature/old"] == nil || got["origin/ancient"] == nil {
		t.Errorf("want only feature/old and origin/ancient:\n%s", out)
	}
}

func TestStaleFilterWithNoMatches(t *testing.T) {
	repo := newFixtureRepo(t)
	_, out, _ := runGitAge(t, "--stale", "1000", "--path", repo)
	if out != "No branches older than 1000 days.\n" {
		t.Errorf("got %q", out)
	}
}

func TestNotAGitRepository(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	code, _, errOut := runGitAge(t, "--path", dir)
	if code != 1 || !strings.Contains(errOut, "not a git repository") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	code, _, errOut = runGitAge(t, "--path", filepath.Join(dir, "missing"))
	if code != 1 || !strings.Contains(errOut, "not a git repository") {
		t.Errorf("missing path: exit %d, stderr %q", code, errOut)
	}
}

func TestEmptyRepository(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	gitCmd(t, dir, nil, "init", "-q")
	code, out, _ := runGitAge(t, "--path", dir)
	if code != 0 || out != "No branches found.\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestNoColourWhenNotATerminal(t *testing.T) {
	repo := newFixtureRepo(t)
	_, out, _ := runGitAge(t, "--path", repo)
	if strings.Contains(out, "\033") {
		t.Errorf("escape codes written to a non-terminal:\n%q", out)
	}
}

// Untrusted author names must never reach the terminal as escape codes.
func TestUntrustedTextIsEscaped(t *testing.T) {
	repo := newFixtureRepo(t)
	_, out, _ := runGitAge(t, "--path", repo)
	if strings.ContainsAny(out, "\x1b\x07") {
		t.Errorf("raw control characters in output:\n%q", out)
	}
	if !strings.Contains(out, `Eve\x1b]0;pwned\x07X`) {
		t.Errorf("escaped author missing:\n%s", out)
	}
}

func TestColourCoding(t *testing.T) {
	branches := []BranchInfo{
		{Name: "main", Current: true, RelativeDate: "2 days ago", ISODate: "2026-05-30 12:00:00 +0000", Author: "Alice"},
		{Name: "fix|pipe", RelativeDate: "7 weeks ago", ISODate: "2026-04-15 12:00:00 +0000", Author: "Carol"},
		{Name: "feature/old", RelativeDate: "5 months ago", ISODate: "2026-01-01 12:00:00 +0000", Author: "Bob"},
	}
	var plain, colored bytes.Buffer
	render(&plain, branches, options{}, now, false)
	render(&colored, branches, options{}, now, true)

	lines := strings.Split(colored.String(), "\n")
	if strings.Contains(lines[0]+lines[1], "\033") {
		t.Errorf("header should not be coloured: %q", lines[:2])
	}
	for i, color := range []string{colorGreen, colorYellow, colorRed} {
		line := lines[2+i]
		if !strings.HasPrefix(line, color) || !strings.HasSuffix(line, colorReset) {
			t.Errorf("row %d = %q, want it wrapped in %q", i, line, color)
		}
	}
	// Colour codes must not change the column alignment.
	stripped := regexp.MustCompile("\033\\[[0-9;]*m").ReplaceAllString(colored.String(), "")
	if stripped != plain.String() {
		t.Errorf("coloured table differs from plain table:\n%s\n---\n%s", stripped, plain.String())
	}
}

func TestStaleColorThresholds(t *testing.T) {
	cases := map[int]string{0: colorGreen, 30: colorGreen, 31: colorYellow, 90: colorYellow, 91: colorRed, 400: colorRed}
	for days, want := range cases {
		if got := staleColor(days); got != want {
			t.Errorf("staleColor(%d) = %q, want %q", days, got, want)
		}
	}
}

func TestParseRefs(t *testing.T) {
	out := "*\x00\x00main\x002 days ago\x002026-05-30 12:00:00 +0000\x00Alice\n" +
		" \x00\x00a|b\x001 day ago\x002026-05-31 12:00:00 +0000\x00Carol | QA\n" +
		" \x00refs/remotes/origin/main\x00origin\x002 days ago\x002026-05-30 12:00:00 +0000\x00Alice\n" +
		"garbage line\n"
	got := parseRefs(out)
	if len(got) != 2 {
		t.Fatalf("got %d branches, want 2: %+v", len(got), got)
	}
	if !got[0].Current || got[0].Name != "main" || got[0].Author != "Alice" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Current || got[1].Name != "a|b" || got[1].Author != "Carol | QA" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestParseDaysStale(t *testing.T) {
	tests := []struct {
		name     string
		isoDate  string
		expected int
	}{
		{"today", "2026-06-01 10:00:00 +0000", 0},
		{"three days ago", "2026-05-29 10:00:00 +0000", 3},
		{"30 days ago", "2026-05-02 10:00:00 +0000", 30},
		{"other time zone", "2026-05-29 12:00:00 +0200", 3},
		{"future date (should clamp to 0)", "2026-07-01 10:00:00 +0000", 0},
		{"without time zone", "2026-05-25 10:00:00", 7},
		{"invalid", "not-a-date", 0},
		{"empty", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if days := parseDaysStale(tt.isoDate, now); days != tt.expected {
				t.Errorf("parseDaysStale(%q) = %d, expected %d", tt.isoDate, days, tt.expected)
			}
		})
	}
}

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"feature/login":   "feature/login",
		"Zoë Ångström":    "Zoë Ångström",
		"a\x1b[31mb":      `a\x1b[31mb`,
		"tab\there\x7f":   `tab\x09here\x7f`,
		"c1\u009bx":       `c1\u009bx`,
		"bidi\u202etxt":   `bidi\u202etxt`,
		"bad\xffbytes":    `bad\xffbytes`,
		"title\x1b]0;x\a": `title\x1b]0;x\x07`,
	}
	for in, want := range cases {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}
