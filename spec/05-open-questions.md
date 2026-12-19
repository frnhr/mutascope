# Open questions

Decisions not yet made. Each blocks part of the design.

## 1. Language and UI technology

Not chosen. The choice decides whether the core can be shared in-process by the CLI and the UI, and whether the UI is macOS only.

- A native macOS menu-bar app gives the best at-a-glance experience but limits the platform.
- A cross-platform toolkit covers Linux and Windows, where Mutagen also runs.

## 2. Daemon interface

CLI with `--template`, or the daemon's own API over its local socket? To verify before deciding:

- Is the daemon API intended for third-party clients?
- How stable is it between Mutagen versions?
- Does it deliver events, or is polling needed either way?

## 3. Ignore semantics

The ignore engine must behave exactly like Mutagen's, including its two syntaxes (`mutagen` and `docker`). Re-implement and test against Mutagen, or reuse Mutagen's own code?

## 4. Reading the remote side of a conflict

Showing and diffing the beta side of a conflict needs access to the remote endpoint. Through the same transport Mutagen uses (SSH, Docker), or only when the user provides access?

## 5. Supported Mutagen versions

Which versions to support, given that Mutagen's release cadence is slow and its stable line is old.

## 6. Licence

Not chosen.
