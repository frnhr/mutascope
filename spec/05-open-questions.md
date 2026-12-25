# Open questions

Decisions not yet made. Each blocks part of the design.

## 1. Daemon interface

The daemon's gRPC API is the first choice, because Mutagen's Go packages include the client. Still to verify:

- Is the API intended for third-party clients, or internal to Mutagen?
- How stable is it between Mutagen versions? If the protocol changes between releases, a compiled-in client ties each Mutascope build to one Mutagen release.

If either answer is bad, the alternative is the `mutagen` CLI with `--template` output.

## 2. Ignore semantics across versions

The ignore engine reuses Mutagen's own packages, so it matches the Mutagen version it was built against. Open: what to do when the installed Mutagen is a different version with different ignore behavior.

## 3. Reading the remote side of a conflict

Showing and diffing the beta side of a conflict needs access to the remote endpoint. Through the same transport Mutagen uses (SSH, Docker), or only when the user provides access?

## 4. Supported Mutagen versions

Which versions to support, given that Mutagen's release cadence is slow and its stable line is old.
