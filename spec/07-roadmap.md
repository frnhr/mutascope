# Roadmap

Each step is one small pull request.

## Milestone 1: see sessions

1. Go module, `mutascope version`, CI on macOS, Windows and Linux.
2. Session model and its state rules.
3. Daemon client.
4. `mutascope status`.
5. `mutascope watch`.
6. A session follower that reconnects when the daemon restarts.
7. The session widget: tray icon and session list.
8. "Install CLI tool" in the UI. Needs published releases first.

The daemon client comes early on purpose: it tests the riskiest assumption, that Mutagen's gRPC packages can be reused.

## Milestone 2: the core features

In the order of [features](02-features.md): pre-flight analysis, conflict resolution, session diagnosis.
