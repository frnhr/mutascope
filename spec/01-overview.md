# Overview and goals

## Problem

Mutagen is a capable sync engine with a CLI built for session lifecycle. Three kinds of work fall outside it:

1. **Before a session exists.** Nothing reports how many files a folder holds, how large they are, or which subfolders should be ignored. The first sign of a bad choice is a session that never finishes.
2. **When a session misbehaves.** A session that cycles between scanning and reconnecting shows a normal status at any single moment. Seeing the loop takes repeated manual checks.
3. **When both sides changed.** Mutagen lists conflicting paths and stops. Resolving means deleting one side by hand.

## Goals

- Cover the gaps above.
- Set up and control syncs, from templates where they help. This started as a non-goal, but a template is of no use without a way to apply it.
- Serve people and agents equally: every capability is available from the CLI with machine-readable output, and the UI is a second front end on the same core.
- Keep the logic testable against a real Mutagen daemon.

## Non-goals

- Replacing Mutagen or its daemon.
- Sync engines other than Mutagen.

## Terms

- A **session** is Mutagen's: one folder or file, kept the same in two places.
- A **sync** is what a user sets up. It has one or more sessions, for example a folder, and a subfolder of it that goes in one direction only. The sessions of a sync share a Mutagen label, `mutascope.sync`. A session without it is a sync of its own.

## Users

- A developer who syncs project folders to a remote machine and wants to see state at a glance.
- A coding agent that sets up or repairs sync sessions and needs facts, not a UI.

## Name

*Muta-* from Latin *mutare*, "to change", as in Mutagen; *-scope* from Greek *skopein*, "to look at".
