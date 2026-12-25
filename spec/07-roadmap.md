# Roadmap

Each step is one small pull request.

## Milestone 1: see sessions

1. Go module, `mutascope version`, CI on macOS, Windows and Linux.
2. Session model and its state rules.
3. Daemon client.
4. `mutascope status`.
5. `mutascope watch`.
6. A session follower that reconnects when the daemon restarts.
7. Tray icon and dropdown.

The daemon client comes early on purpose: it tests the riskiest assumption, that Mutagen's gRPC packages can be reused.

## Milestone 2: a window to work in

1. The window, read-only: servers, syncs, and a page per sync.
2. Packages to install: macOS first, later Windows and Linux. Signing can wait for a public release. "Install CLI tool" fits here.
3. New sync: pick a server and a folder, see what would be synced, create. This is the pre-flight analysis of [features](02-features.md). Also adding and editing servers.
4. Templates, each with one or more parts.

## Milestone 3: when something is wrong

Session diagnosis with a history, then conflict resolution.
