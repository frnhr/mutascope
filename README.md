<img src="ui/build/appicon.png" alt="" width="96" align="right">

# Mutascope

A companion to [Mutagen](https://mutagen.io) file synchronization: a desktop UI and a CLI for the things Mutagen's own CLI does not do.

Mutagen creates, lists, pauses and terminates sync sessions well. It does not help you resolve a conflict, tell you that a folder with 900,000 files will stall a session before you create it, or notice that a session has been looping for two hours without transferring a byte. Mutascope covers that gap.

Mutascope is an independent project. It is not affiliated with Mutagen or Docker.

## Status

Early development. See the [roadmap](spec/07-roadmap.md).

Working today: `mutascope status`, `mutascope watch`, and a window and tray icon that show all syncs. They need a running Mutagen 0.18.1 daemon.

## What it will do

- **Analyze** a folder before syncing it: file counts and sizes per subfolder, suggested ignore rules, warnings.
- **Resolve** conflicts: show both sides, pick a winner per file or in bulk.
- **Diagnose** sessions: detect stuck and looping sessions and explain why.
- **Test ignore rules**: which rule matches a path, and what a rule change would add or remove.
- **Edit** a session's settings, which Mutagen can only do by terminate and recreate.
- **Show** all sessions at a glance, live, with history.

## Specification

- [Overview and goals](spec/01-overview.md)
- [Features](spec/02-features.md)
- [Architecture](spec/03-architecture.md)
- [CLI](spec/04-cli.md)
- [Open questions](spec/05-open-questions.md)
- [UI](spec/06-ui.md)
- [Roadmap](spec/07-roadmap.md)

## Development

Needs Go 1.26 or newer.

```
go test ./...
golangci-lint run
go build ./cmd/mutascope
```

The linter is [golangci-lint](https://golangci-lint.run) 2.16.

`scripts/check.sh` runs all checks at once, for both modules. With `--desktop` it runs the application too.

The integration test runs its own Mutagen daemon, apart from yours. It needs `mutagen` 0.18.1 on `PATH`:

```
go test -tags integration ./internal/daemon
```

The UI is its own Go module in `ui/`, so that its dependencies stay out of the CLI. It needs cgo and, on Linux, the GTK 4 and WebKitGTK 6.0 development packages (`libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian and Ubuntu):

```
cd ui
go test ./...
golangci-lint run
go run .
```

`frontend/index.html?preview` and `frontend/dropdown.html?preview` show the window and the dropdown with sample data in any browser.

The icon's only source is `frontend/favicon.svg`. After changing it, run `build/render-icon.sh` (macOS with ImageMagick).

Set `MUTASCOPE_DEBUG=1` to log every view the UI shows.

`build/macos/package.sh` builds `Mutascope.app`, with the CLI inside, into `dist/` in the root of the repository.

`go test -tags desktop -run TestDesktop .` builds the application and runs it on your desktop, against a Mutagen daemon of its own. CI does this on macOS, Windows and Linux, and keeps screenshots.

## Licence

[MIT](LICENSE).
