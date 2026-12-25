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

The core and the CLI are one Go module. The UI is a second module in `ui/` that imports the core, so that the UI toolkit's dependencies never reach the CLI.

## Language

Go. Two reasons decide it:

- **Mutagen is written in Go.** Its ignore, scan and daemon-client code are importable packages (`pkg/synchronization/core/ignore`, `pkg/service/synchronization`), so Mutascope can reuse the real implementation instead of imitating it.
- **Distribution.** The CLI is one static binary per platform for macOS, Windows and Linux, with no runtime to install. Mutagen ships the same way. The UI is a separate application; see [UI](06-ui.md).

Mutascope is MIT-licensed, as is Mutagen's code except its `sspl` directory, which is under the Server Side Public License. Mutascope must not import anything from `sspl`. CI checks this.

One consequence: Mutascope does not use Mutagen's own validation of session data. Without the SSPL code, that validation rejects every session that uses an SSPL-only feature, such as Zstandard compression.

## Core modules

- **Daemon client.** Reads session state and issues session commands.
- **Analyzer.** Walks a folder and produces counts, sizes, suggestions and warnings. Pure filesystem work; needs no daemon.
- **Ignore engine.** Evaluates Mutagen ignore rules against paths. A thin wrapper around Mutagen's own ignore packages, so the semantics match by construction.
- **Conflict resolver.** Reads both sides of a conflict and applies a resolution.
- **Watcher.** Samples session state over time and keeps a short history. Diagnosis and the timeline are built on it.
- **Diagnoser.** Turns watcher history into findings.

## Talking to Mutagen

Mutascope uses the daemon's gRPC API over its local socket, with the Go client that ships with Mutagen. `List` can wait for a state change instead of polling. The alternative was the `mutagen` CLI with `--template` output, which `mutagen sync monitor` can also stream. It is stable and documented, but every call is a second process, and its data arrives as text to parse.

The daemon client hides this from the rest of the core.

Mutascope never starts the daemon. It observes; starting is Mutagen's job.

A daemon client is one connection and never reconnects by itself. When the daemon goes away, the caller connects again, which repeats the version check. A request for the current state fails after 10 seconds without an answer. A watch that sees no change for a minute asks for the current state, so a daemon that hangs is noticed.

The gRPC client requires the daemon to be the exact Mutagen version Mutascope was built against, and fails with both version numbers otherwise. Mutagen's own CLI applies the same rule. So each Mutagen release, patch releases included, needs a Mutascope release before Mutascope works with it.

## State

The watcher's history is the only state Mutascope owns. Everything else is read from Mutagen on demand. Mutascope never becomes a second source of truth for sessions.

## Servers

The user's SSH configuration is the only list of servers. Mutagen connects with the system's `ssh`, so a list of our own could only disagree with it.

A session can name its server by address. `ssh -G` says where a name leads to, and a server goes by the first name that leads to the same machine. Jump hosts count: the same private address behind another one is another machine.

## Testing

- Analyzer and ignore engine: unit tests on fixture folders.
- Conflict resolver, watcher, diagnoser: integration tests against a real Mutagen daemon syncing two local folders, with conflicts and failures provoked deliberately.
- Ignore engine: checked against a real Mutagen session on the same fixtures, which catches a mismatch between the imported packages and the installed Mutagen.
- All tests run in CI on macOS, Windows and Linux.

A test daemon is a child process (`mutagen daemon run`) with its own `MUTAGEN_DATA_DIRECTORY`. Tests never call `mutagen daemon start` or `stop`: where the daemon is registered with the system, those commands act on the user's daemon regardless of the data directory.
