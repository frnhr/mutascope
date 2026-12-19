# CLI

The command is `mutascope`. It adds to `mutagen`; it does not replace it.

## Principles

- Every command supports `--json` for agents and scripts.
- Commands that change anything show what they will do first and need `--yes` to proceed without a prompt.
- Exit codes are meaningful: `0` for success or "nothing wrong", non-zero when findings exist or an action failed.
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
