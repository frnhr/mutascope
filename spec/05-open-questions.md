# Open questions

Decisions not yet made. Each blocks part of the design.

## 1. UI technology

The language is decided: Go (see [architecture](03-architecture.md)). The UI technology is not. It must run on macOS, Windows and Linux and ship inside the same binary as the CLI. Candidates:

- A web page embedded in the binary and served on localhost.
- A native-webview shell around the same page, which also gives a tray or menu-bar icon.
- A terminal UI.

## 2. Daemon interface

The daemon's gRPC API is the first choice, because Mutagen's Go packages include the client. Still to verify:

- Is the API intended for third-party clients, or internal to Mutagen?
- How stable is it between Mutagen versions? If the protocol changes between releases, a compiled-in client ties each Mutascope build to one Mutagen release.

If either answer is bad, the alternative is the `mutagen` CLI with `--template` output.

## 3. Ignore semantics across versions

The ignore engine reuses Mutagen's own packages, so it matches the Mutagen version it was built against. Open: what to do when the installed Mutagen is a different version with different ignore behavior.

## 4. Reading the remote side of a conflict

Showing and diffing the beta side of a conflict needs access to the remote endpoint. Through the same transport Mutagen uses (SSH, Docker), or only when the user provides access?

## 5. Supported Mutagen versions

Which versions to support, given that Mutagen's release cadence is slow and its stable line is old.
