// git-age — Branch age report. Shows last commit date, author, and days stale for every branch.
//
// Copyright (c) 2026 S-Tech Solutions — https://stech-sol.com
// SPDX-License-Identifier: MIT
// https://github.com/s-tech-labs/git-age · https://labs.stech-sol.com/tools/git-age

// Command git-age lists the branches of a git repository with the date and
// author of their last commit and how many days they have been stale.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

const (
	toolName    = "git-age"
	description = "Branch age report. Shows last commit date, author, and days stale for every branch."
)

// Version is the release version; the banner and help are built from it.
var Version = "v0.1.1"

type BranchInfo struct {
	Name         string
	RelativeDate string
	ISODate      string
	Author       string
	Current      bool
}

// refFormat asks git for-each-ref for one NUL-separated record per ref. NUL
// cannot appear in a ref name, so names containing "|" or spaces parse safely.
const refFormat = "%(HEAD)%00%(symref)%00%(refname:short)%00%(committerdate:relative)%00%(committerdate:iso8601)%00%(authorname)"

const (
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorGreen  = "\033[32m"
	colorReset  = "\033[0m"
)

type options struct {
	showVersion bool
	path        string
	all         bool
	staleDays   int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now()))
}

func run(args []string, stdout, stderr io.Writer, now time.Time) int {
	opts, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(stdout)
		return 0
	}
	if err != nil {
		return usageError(stderr, "%v", err)
	}

	if opts.showVersion {
		printVersion(stdout)
		return 0
	}

	if _, err := exec.LookPath("git"); err != nil {
		fmt.Fprintln(stderr, "Error: git was not found in PATH")
		return 1
	}

	dir := "."
	if opts.path != "" {
		dir = opts.path
	}

	// Verify we're in a git repo
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "Error: not a git repository (or path not found): %s\n", cleanText(dir))
		return 1
	}

	branches, err := listBranches(dir, opts.all)
	if err != nil {
		fmt.Fprintf(stderr, "Error running git for-each-ref: %s\n", cleanText(err.Error()))
		return 1
	}

	render(stdout, branches, opts, now, useColor(stdout))
	return 0
}

// parseArgs reads the command line. It returns flag.ErrHelp for -h/--help
// and a usage error, ready to print, for anything else that is wrong.
func parseArgs(args []string) (options, error) {
	var opts options
	fs := flag.NewFlagSet(toolName, flag.ContinueOnError)
	// run prints help and errors itself, in the house format.
	fs.SetOutput(io.Discard)
	fs.BoolVar(&opts.showVersion, "version", false, "Show version")
	fs.BoolVar(&opts.showVersion, "V", false, "Show version (shorthand)")
	fs.StringVar(&opts.path, "path", "", "Path to git repository (default: current directory)")
	fs.BoolVar(&opts.all, "all", false, "Include remote branches")
	fs.BoolVar(&opts.all, "a", false, "Include remote branches (shorthand)")
	fs.IntVar(&opts.staleDays, "stale", 0, "Only show branches older than N days")
	fs.IntVar(&opts.staleDays, "s", 0, "Only show branches older than N days (shorthand)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, err
		}
		return opts, errors.New(flagMessage(err))
	}
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q (use --path to choose a repository)", fs.Arg(0))
	}
	if opts.staleDays < 0 {
		return opts, fmt.Errorf("--stale must be 0 or more, got %d", opts.staleDays)
	}
	return opts, nil
}

func printVersion(w io.Writer) {
	fmt.Fprintf(w, "==> S-Tech Labs / %s %s <==\n\n", toolName, Version)
	fmt.Fprintf(w, "  Description:  %s\n", description)
	fmt.Fprintf(w, "  Repo:         https://github.com/s-tech-labs/%s\n", toolName)
	fmt.Fprintln(w, "  License:      MIT")
	fmt.Fprintln(w, "  Copyright:    (c) 2026 S-Tech Solutions — https://stech-sol.com")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  Part of S-Tech Labs — https://labs.stech-sol.com")
}

// helpText is printed by --help after the "git-age vX.Y.Z — ..." line.
const helpText = `
Usage:
  git-age [options]

Options:
  -a, --all            Include remote-tracking branches
  -s, --stale <DAYS>   Only show branches older than DAYS days
      --path <DIR>     Path to the git repository (default: current directory)
  -h, --help           Show this help and exit
  -V, --version        Show version and licence and exit

Examples:
  git-age
  git-age --stale 60 --all
  git-age --path ~/src/project -s 30
  git-age -a

Notes:
  Rows are green up to 30 days stale, yellow after 30 days and red after 90.
  Colour is used only when stdout is a terminal and NO_COLOR is not set.

Exit status:
  0  Report printed
  1  git was not found, or the path is not a git repository
  2  Usage error (bad option or argument)

Manual: https://labs.stech-sol.com/tools/git-age
`

func printHelp(w io.Writer) {
	fmt.Fprintf(w, "%s %s — %s\n", toolName, Version, description)
	_, _ = io.WriteString(w, helpText)
}

// usageError reports a mistake on the command line and returns exit status 2.
func usageError(w io.Writer, format string, a ...any) int {
	fmt.Fprintf(w, "%s: %s\n", toolName, fmt.Sprintf(format, a...))
	fmt.Fprintf(w, "Run '%s --help' for usage.\n", toolName)
	return 2
}

// flagMessage restates an error from the flag package with the option
// spelt the way it is documented ("--long" or "-x").
func flagMessage(err error) string {
	msg := err.Error()
	if name, ok := strings.CutPrefix(msg, "flag provided but not defined: -"); ok {
		return "unknown option " + optionName(name)
	}
	if name, ok := strings.CutPrefix(msg, "flag needs an argument: -"); ok {
		return "option " + optionName(name) + " needs a value"
	}
	if arg, ok := strings.CutPrefix(msg, "bad flag syntax: "); ok {
		return "invalid option " + arg
	}
	// The flag package words a rejected value in one of two ways:
	//   invalid value "x" for flag -name: detail
	//   invalid boolean value "x" for -name: detail
	for _, prefix := range []string{"invalid value ", "invalid boolean value "} {
		rest, ok := strings.CutPrefix(msg, prefix)
		if !ok {
			continue
		}
		value, qerr := strconv.QuotedPrefix(rest)
		if qerr != nil {
			break
		}
		rest, ok = strings.CutPrefix(rest[len(value):], " for ")
		if !ok {
			break
		}
		rest = strings.TrimPrefix(strings.TrimPrefix(rest, "flag "), "-")
		name, detail, ok := strings.Cut(rest, ": ")
		if !ok {
			break
		}
		msg = "invalid value " + value + " for " + optionName(name)
		if detail != "parse error" {
			msg += ": " + detail
		}
		return msg
	}
	return msg
}

func optionName(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

// listBranches returns local branches, plus remote-tracking branches when all
// is set. Tags, stashes and symbolic refs such as origin/HEAD are left out.
// git is run directly (no shell) with fixed arguments; ref names are only
// ever read from its output, never passed back to it.
func listBranches(dir string, all bool) ([]BranchInfo, error) {
	args := []string{"for-each-ref", "--format=" + refFormat, "refs/heads/"}
	if all {
		args = append(args, "refs/remotes/")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%v: %s", err, msg)
		}
		return nil, err
	}
	return parseRefs(string(output)), nil
}

func parseRefs(output string) []BranchInfo {
	var branches []BranchInfo
	for _, line := range strings.Split(output, "\n") {
		parts := strings.SplitN(line, "\x00", 6)
		if len(parts) < 6 {
			continue
		}
		if parts[1] != "" {
			// Symbolic ref (for example origin/HEAD), not a branch.
			continue
		}
		branches = append(branches, BranchInfo{
			Current:      parts[0] == "*",
			Name:         parts[2],
			RelativeDate: parts[3],
			ISODate:      parts[4],
			Author:       parts[5],
		})
	}
	return branches
}

// render prints the branch table. Colour is applied to whole rows after the
// columns are aligned, so escape codes never upset the alignment.
func render(w io.Writer, branches []BranchInfo, opts options, now time.Time, color bool) {
	if len(branches) == 0 {
		fmt.Fprintln(w, "No branches found.")
		return
	}

	var table bytes.Buffer
	tw := tabwriter.NewWriter(&table, 0, 0, 3, ' ', 0)
	fmt.Fprintf(tw, "Branch\tLast Commit\tAuthor\tDays Stale\n")
	fmt.Fprintf(tw, "------\t-----------\t------\t----------\n")

	var rowColors []string
	for _, b := range branches {
		daysStale := parseDaysStale(b.ISODate, now)
		if opts.staleDays > 0 && daysStale <= opts.staleDays {
			continue
		}

		marker := " "
		if b.Current {
			marker = "*"
		}
		daysStr := fmt.Sprintf("%d", daysStale)
		if daysStale == 0 {
			daysStr = "<1"
		}

		fmt.Fprintf(tw, "%s%s\t%s\t%s\t%s\n",
			marker, cleanText(b.Name), cleanText(b.RelativeDate), cleanText(b.Author), daysStr)
		rowColors = append(rowColors, staleColor(daysStale))
	}
	_ = tw.Flush()

	if len(rowColors) == 0 {
		fmt.Fprintf(w, "No branches older than %d days.\n", opts.staleDays)
		return
	}

	lines := strings.SplitAfter(table.String(), "\n")
	for i, line := range lines {
		row := i - 2 // the first two lines are the header
		if !color || row < 0 || row >= len(rowColors) {
			io.WriteString(w, line)
			continue
		}
		fmt.Fprintf(w, "%s%s%s\n", rowColors[row], strings.TrimSuffix(line, "\n"), colorReset)
	}

	fmt.Fprintf(w, "\n* = current branch\n")
	if opts.all {
		fmt.Fprintln(w, "Showing local and remote branches")
	}
}

// staleColor is green for recent branches, yellow past 30 days and red past 90.
func staleColor(days int) string {
	switch {
	case days > 90:
		return colorRed
	case days > 30:
		return colorYellow
	default:
		return colorGreen
	}
}

func parseDaysStale(isoDate string, now time.Time) int {
	t, err := time.Parse("2006-01-02 15:04:05 -0700", isoDate)
	if err != nil {
		// Try alternate format without timezone
		t, err = time.Parse("2006-01-02 15:04:05", isoDate)
		if err != nil {
			return 0
		}
	}
	days := int(now.Sub(t).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

// cleanText shows control characters (C0, DEL, C1), bidirectional overrides
// and invalid UTF-8 as escape sequences. Author names and ref names come from
// the repository, which may be untrusted, so they must not drive the terminal.
func cleanText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case (r >= 0x80 && r <= 0x9f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// useColor reports whether w is a terminal and NO_COLOR is unset, so colour
// codes are never written into a pipe or file.
func useColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
