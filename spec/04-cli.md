# CLI

The command is `mutascope`. It adds to `mutagen`; it does not replace it.

## Principles

- Every command supports `--json` for agents and scripts.
- Commands that change anything show what they will do first and need `--yes` to proceed without a prompt.
- Exit codes are meaningful. See [exit codes](#exit-codes).
- Sessions are addressed the way Mutagen addresses them: by name, identifier or label selector.

## Commands

| Command | Purpose |
|---|---|
| `mutascope analyze <path>` | Pre-flight report for a folder: counts, sizes, suggested ignores, warnings |
| `mutascope status` | All sessions at once, with one summary state |
| `mutascope watch` | Live view of all sessions |
| `mutascope doctor [session]` | Diagnose stuck, looping, halted or disconnected sessions |
| `mutascope conflicts <session>` | List conflicts with both sides' state |
| `mutascope resolve <session> [path]` | Resolve conflicts: `--keep alpha`, `--keep beta` or `--keep both` |
| `mutascope ignore-test <session> <path>` | Which rule matches a path, and whether it is synced |
| `mutascope edit <session>` | Change ignores or modes by terminate and recreate, after showing the difference |
| `mutascope history [session]` | Timeline of sync cycles, conflicts and failures |

## Session state

Each session has one state.

| State | When |
|---|---|
| `paused` | Paused by the user |
| `problem` | Halted, last error set, conflicts, or scan or transition problems |
| `connecting` | Disconnected or connecting, with no error reported |
| `idle` | Watching for changes |
| `syncing` | Any other status, such as scanning, reconciling or staging |

The first matching row wins.

`status` and `watch` reduce all sessions to one summary: the first of `problem`, `connecting`, `syncing`, `idle` that any session is in, else `none`. Paused sessions do not affect the summary, so with only paused sessions it is `none`, as without sessions.

A session that reconnects after a failure is a `problem`. Its detail shows both facts: `connecting-beta; last error: ...`. It is not `connecting`, because Mutagen reconnects after every failed synchronization, not only after a lost connection. When a large session fails every time, reconnecting can be the only moment that its error is visible.

Mutagen does not report why a first connection fails. A session whose endpoint is unreachable when the daemon starts therefore stays `connecting`, not `problem`. Session diagnosis will flag a session that stays there too long.

A session in Mutagen's no-watch mode on both endpoints synchronizes only when flushed, not even once on its own. Between flushes it is `idle`, with the detail `manual sync`.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success, nothing wrong |
| `1` | Findings exist, such as a session in `problem` |
| `2` | The command failed, such as no running daemon |

## `status`

```
$ mutascope status
STATE    SESSION  ALPHA       BETA            DETAIL
problem  web      /work/web   host:/srv/web   1 conflict; 2 problems
syncing  api      /work/api   host:/srv/api   staging-beta 7/20 files
idle     docs     /work/docs  host:/srv/docs

problem: 1 problem, 1 syncing, 1 idle
```

Sessions are listed worst first. `mutascope status [session...]` and `--label-selector` narrow the list, as in `mutagen sync list`.

## `watch`

`mutascope watch` shows the `status` table and redraws it when a session changes, until interrupted. It takes the same session selection.

- In a terminal the table is redrawn in place and cut to the screen, also after a resize. A table too wide for the screen leaves out `ALPHA` and `BETA` first, so that `DETAIL` stays visible. If it is still too wide, long session names are cut.
- Piped, and for now on Windows, each changed table is printed below the previous one.
- With `--json`, each change is one line of JSON in the form of `status --json`.

The view shows the latest state at most four times a second. Changes closer together are merged, so a state that lasted less than that may never be shown.

`watch` exits `0` when interrupted, whatever the state of the sessions, and `2` when the daemon goes away or stops answering.

In tables, characters that are not printable are shown as escapes such as `\n` or `\x1b`. JSON output keeps the original text.

## Not provided

Create, pause, resume, flush, reset and terminate stay with `mutagen sync`. Mutascope does not alias them.

## Example

```
$ mutascope analyze /Volumes/Projects/example
Files     1,132,340   (28 GB)
  backend/media     904,946 files   3.5 GB   WARNING: very high file count
  .tmp/worktrees     64,203 files   9.6 GB   contains Git worktrees
  ...
Suggested ignores: .venv, node_modules, __pycache__, backend/media
With suggestions applied: 226,945 files (17 GB)
```
