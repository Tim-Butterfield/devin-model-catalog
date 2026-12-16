# Validation case study

What has been run against `devmodels`, where, what it showed, and what it does
not cover. Everything below was run on 2026-12-16 on macOS arm64 (Go 1.27.5)
unless it says otherwise. Figures are copied from that run's output. Data
figures describe the public sources on that date and will differ on yours.

## 1. The live workflow against the public sources

The quick start was run end to end with a throwaway database
(`DEVMODELS_DB`), with no account, token or credentials.

**The inventory.** `devmodels datasets refresh` listed three datasets:
Self-serve (305 model rows), Enterprise (ACUs) (305) and Legacy enterprise
(credits) (259), all selectable.

**Every dataset refreshes.** Each was selected and refreshed in turn. The
Self-serve result:

```
SOURCE  STATUS   PUBLISHED  ACCEPTED  EXCLUDED  REJECTED  UNMATCHED
devin   success  305        305       0         0         -
epoch   success  359        356       0         3         221
bfcl    success  109        109       0         0         109
```

Enterprise (ACUs) gave the same counts. For Legacy enterprise (credits), all
259 Devin rows were accepted and 226 Epoch AI data points were unmatched.
`devmodels status` then reported the catalog as usable.

**Every published row is accounted for.** Nothing is dropped silently:

- The 3 rejected Epoch AI rows are listed by `devmodels rejected` with their
  file, line and reason: each has an empty model version and an empty name,
  so its score cannot be attributed to any model.
- Unmatched data points are benchmark results for models the dataset does not
  offer, which is normal for a leaderboard. `devmodels unmatched` lists each
  one and, where a name is close, suggests an identity to confirm as an alias.
  On this date every BFCL row was unmatched, so no model in these datasets
  has a BFCL value.

**Coverage is sparse, and the catalog says so.** Of the 305 Self-serve
models, `devmodels metrics` reported benchmark values for 97 (DeepSWE), 41
(FrontierCode), 28 (Terminal-Bench) and 9 (SWE-bench Verified), and none for
BFCL. The standard price metrics covered 213–292 models and the long-context
prices 55–73. This is why every query criterion states what to do with a
missing value: `--where` excludes a model without one, `--where-or-missing`
keeps it, and neither treats it as zero.

**Weaker evidence is labelled.** Dated, trimmed output of a query and of one
model's details is in the [README](../README.md#what-the-output-looks-like).
It shows a value measured outside Devin marked as a proxy, a value for which
one harness published two different scores reported as a range with no value
chosen, and missing values listed as "No evidence".

## 2. Automated checks

| Check | Result |
|---|---|
| `go vet ./...` | clean |
| `go test ./...` (14 packages with tests) | pass |
| `go test -race ./...` | pass |
| `scripts/validate.sh`: gofmt, `go mod verify` and tidy check, vet, tests, race detector, cross-compile, tagged suites compile | passed |
| Cross-compile with `CGO_ENABLED=0` | darwin/arm64, darwin/amd64, linux/amd64, linux/arm64, windows/amd64, windows/arm64 all built |

The test suite needs no network after `go mod download`: every Devin, Epoch
AI and BFCL document it reads is synthesized in the published shape
(`internal/testfixtures`). Two tests run the whole workflow on those inputs and
check that the command line and the MCP server return exactly what the
service returns for the same request (see
[Verify it yourself](../README.md#verify-it-yourself)).

On GitHub, CI runs `scripts/validate.sh` on Linux and `go vet` and `go test` on
macOS and Windows for every push and pull request
([.github/workflows/ci.yml](../.github/workflows/ci.yml)). The most recent run
on `main`, on 2026-11-16, passed.

## 3. The Devin skill cannot drift from the server unnoticed

The skill in `devin/skills/recommend-model/` tells an agent how to use the
catalog. Its words are checked against the running server, not against a copy
of its vocabulary, by five tests in `internal/mcpserver/skill_test.go`, all of
which pass:

| Test | What it holds |
|---|---|
| `TestTheSkillOnlyNamesThingsTheServerHas` | The skill names no tool, metric, field or value the server does not have |
| `TestTheSkillNamesEveryToolItReliesOn` | Every tool the skill is written around still exists under that name |
| `TestTheSkillsExampleRequestsAreValid` | Every JSON example decodes into the request type the tool takes, with unknown fields refused |
| `TestTheSkillStatesNoCurrentFacts` | No price, score or model name is written into the skill; those come from the server at the moment of asking |
| `TestTheSkillIsAWellFormedDevinSkill` | The frontmatter Devin reads is present, and the skill's name matches its directory |

So a renamed tool, a removed metric or an invented field fails the test suite
instead of misleading an agent in a session.

## What this does not show

- **Other platforms, natively.** These runs were on macOS arm64. The other
  five targets were cross-compiled here, and CI tests on Linux, macOS and
  Windows runners, but they were not run natively for this page.
- **A real Devin session.** The skill is validated against the server; it was
  not executed inside Devin for this page.
- **Outcomes.** Nothing here measures whether the recommendations an agent
  makes with this catalog lead to better results, or how widely the tool is
  used.
- **Live MCP use.** The MCP server is covered by its tests; it was not driven
  by an MCP client against the live catalog for this page.

See [known limitations](known-limitations.md) for the limits of the data and
the runtime.
