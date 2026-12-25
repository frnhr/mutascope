# Open questions

Decisions not yet made. Each blocks part of the design.

## 1. Ignore semantics across versions

The ignore engine reuses Mutagen's own packages, so it matches the Mutagen version it was built against. Open: what to do when the installed Mutagen is a different version with different ignore behavior.

## 2. Reading the remote side of a conflict

Showing and diffing the beta side of a conflict needs access to the remote endpoint. Through the same transport Mutagen uses (SSH, Docker), or only when the user provides access?

## 3. Conflicts beyond the first ten

The daemon reports at most 10 conflicts per session, and at most 10 scan and 10 transition problems per endpoint. It counts the rest, but does not name them, and its API cannot page through them. Conflict resolution must list and preview every conflict. Options:

- Resolve in batches of ten, listing again after each batch.
- Compute the conflicts as Mutagen does. That needs both endpoints' contents, the session's synchronization mode, and its ancestor, which Mutagen keeps in its data directory (`synchronization/archives`). The contents alone are not enough: the same two sides can be one conflict or none, depending on the ancestor.
- A change to Mutagen's API.

The resolver must also handle a conflict that changes between preview and resolution, a bulk resolution that fails part way, and a connection that drops during one.

## 4. Where the history lives

Diagnosis and `mutascope history` need session state over time. CLI commands are short-lived, so something long-running has to record it. Options:

- The UI records while it runs, to a file that the CLI reads.
- `doctor` samples for a few seconds before it reports.
- A separate background recorder.

A sample needs a time and a connection generation: after a daemon restart, state indexes start over, and counters such as successful cycles also reset on pause and resume. Samples are taken without the display's throttle, which merges quick changes.

## 5. The JSON contract

`--json` is for agents and scripts. Before others depend on it, decide on a schema version, which fields are stable, and how errors are reported: today they are text on standard error, even with `--json`.

## 6. Supported Mutagen versions

Which versions to support, given that Mutagen's release cadence is slow and its stable line is old.
