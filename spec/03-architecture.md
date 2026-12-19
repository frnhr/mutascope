# Architecture

## Shape

One core library, two thin front ends.

```
            +-----------+      +-----------+
            |    CLI    |      |    UI     |
            +-----+-----+      +-----+-----+
                  |                  |
                  +--------+---------+
                           |
                    +------+------+
                    |    core     |
                    +------+------+
                           |
              +------------+------------+
              |                         |
      +-------+--------+        +-------+-------+
      | Mutagen daemon |        |  filesystem   |
      +----------------+        +---------------+
```

All logic lives in the core. The CLI and the UI format its results and pass on commands; neither holds behavior of its own.

## Core modules

- **Daemon client.** Reads session state and issues session commands.
- **Analyzer.** Walks a folder and produces counts, sizes, suggestions and warnings. Pure filesystem work; needs no daemon.
- **Ignore engine.** Evaluates Mutagen ignore rules against paths. Must match Mutagen's own semantics exactly.
- **Conflict resolver.** Reads both sides of a conflict and applies a resolution.
- **Watcher.** Samples session state over time and keeps a short history. Diagnosis and the timeline are built on it.
- **Diagnoser.** Turns watcher history into findings.

## Talking to Mutagen

Two candidate interfaces, to be decided (see [open questions](05-open-questions.md)):

- The `mutagen` CLI with `--template` output. Stable and documented, but polling only.
- The daemon's own API over its local socket. Richer and event-driven, but it must be confirmed as usable by third parties and stable across versions.

The daemon client hides the choice from the rest of the core.

## State

The watcher's history is the only state Mutascope owns. Everything else is read from Mutagen on demand. Mutascope never becomes a second source of truth for sessions.

## Testing

- Analyzer and ignore engine: unit tests on fixture folders.
- Conflict resolver, watcher, diagnoser: integration tests against a real Mutagen daemon syncing two local folders, with conflicts and failures provoked deliberately.
- Ignore engine: checked against Mutagen itself on the same fixtures, so the two cannot drift apart unnoticed.
