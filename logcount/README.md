# logcount

[![CI](https://github.com/nidhi-jpg/logcount/actions/workflows/ci.yml/badge.svg)](https://github.com/nidhi-jpg/logcount/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.24-00ADD8) ![deps](https://img.shields.io/badge/dependencies-none-brightgreen)

A small Go CLI that reads logs, counts lines per severity and **groups similar errors**, so 400 lines of
`request 4411 timed out after 31s` collapse into one row with a count. It uses only the standard library and
ships as a single static binary.

```
$ logcount -top 3 testdata/sample.log
lines scanned: 12
  FATAL 1
  ERROR 5
  WARN  2
  INFO  3
  DEBUG 1

top errors:
     3x  ERROR request <N> timed out after <N>s
     1x  CRITICAL out of memory, killing worker <N>
     1x  ERR upstream returned <N>
```

## Install
```bash
go install github.com/nidhi-jpg/logcount@latest
```
Prebuilt Linux, macOS and Windows binaries are attached to every CI run (**Actions → latest run → Artifacts**).

## Usage
```bash
logcount app.log other.log           # one or more files
journalctl -u nginx | logcount       # stdin
logcount -top 5 app.log              # show 5 error groups (default 10)
logcount -json app.log               # machine-readable output
logcount -fail-over 0 build.log      # exit 1 if there is any ERROR/FATAL: use as a CI gate
```

Exit codes: `0` ok, `1` error count over `-fail-over`, `2` bad input or flags.

## How it works
- **Severity detection.** A case-insensitive whole-word match on `FATAL`, `CRIT[ICAL]`, `ERR[OR]`, `WARN[ING]`,
  `INFO` and `DEBUG`. Aliases map to five levels, so `errorless` doesn't count as an error but `level=err` does.
- **Grouping.** Each error line is normalised: leading ISO or syslog timestamps are stripped, and numbers, hex
  values and UUIDs become `<N>`. Identical normalised lines are counted together and sorted by frequency.
- **Streaming.** Input is read line by line with a 4 MB line limit, so big files don't load into memory.

## Use it in CI
```yaml
- run: ./run-integration-tests.sh 2>&1 | tee test.log
- run: logcount -fail-over 0 test.log
```

## Development
```bash
go vet ./... && go test -race -cover ./...
```
Table-driven tests cover level detection, grouping, JSON output and exit codes.

---
Part of a DevOps portfolio. See also [cjson-cve-backport](https://github.com/nidhi-jpg/cjson-cve-backport)
and [ai-bug-triage](https://github.com/nidhi-jpg/ai-bug-triage).
