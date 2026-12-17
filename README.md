# git-age

> Branch age report. Shows last commit date, author, and days stale for every branch.

Lists all git branches with their last commit date, author, and days since last update. Colour-coded
staleness: green for recent, yellow for >30 days stale, red for >90 days stale. Supports filtering
by staleness threshold and includes remote branches. Essential for repo hygiene — quickly identify
branches that can be cleaned up.

| Version | Language | Platform | Licence |
| --- | --- | --- | --- |
| 0.1.1 | Go | Linux x86-64 (static binary) | MIT |

Manual, downloads and checksums: <https://labs.stech-sol.com/tools/git-age>

## Features

- Colour-coded staleness: green recent, yellow >30d, red >90d
- Remote branch support with --all flag
- Staleness threshold filter with --stale N
- Author name display per branch
- Uses git for-each-ref for reliable branch listing

## Install

```sh
curl -LO https://labs.stech-sol.com/downloads/git-age/0.1.1/git-age_linux_amd64
chmod +x git-age_linux_amd64
sudo mv git-age_linux_amd64 /usr/local/bin/git-age
```

Check the download against the published SHA-256 checksums:

```sh
curl -LO https://labs.stech-sol.com/downloads/git-age/0.1.1/git-age_0.1.1_checksums.txt
sha256sum --check --ignore-missing git-age_0.1.1_checksums.txt
```

## Usage

```text
git-age v0.1.1 — Branch age report. Shows last commit date, author, and days stale for every branch.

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
```

## Requirements

- None for the binary. Building needs Go 1.24.4 or newer; no third-party modules.
- Dependencies: stdlib only — os/exec, strings, time, fmt

## Build from source

```sh
git clone https://github.com/s-tech-labs/git-age.git
cd git-age
CGO_ENABLED=0 go build -trimpath -o git-age .
./git-age --version
```

## Test

```sh
go test ./...
```

## Licence

MIT. Copyright (c) 2026 S-Tech Solutions. See [LICENSE](LICENSE).

---

Part of [S-Tech Labs](https://labs.stech-sol.com), the open source side of [S-Tech Solutions](https://stech-sol.com).
For work bigger than a small tool, [Corporate IO](https://corporate-io.com) is S-Tech's custom software house.
