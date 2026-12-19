# Features

Ordered by priority. The first three are the core of the project.

## 1. Pre-flight analysis

Scan a local folder before a session is created.

- File count and total size, overall and per subfolder, after applying a proposed ignore list.
- Suggested ignore rules from known patterns: dependency folders, caches, build output, platform-specific binaries.
- Warnings: very high file counts, absolute symlinks, nested Git repositories, a `.git` folder with worktrees that point outside the folder.
- An estimate of the initial transfer size.

## 2. Conflict resolution

- List conflicts per session, with both sides' state: content, size, modification time.
- Show a diff for text files.
- Resolve per file or in bulk: keep alpha, keep beta, or keep both under different names.
- Every resolution is previewed before it is applied.

## 3. Session diagnosis

- Detect a session that changes state repeatedly without making progress, such as a scan and reconnect loop.
- Detect a session that has been disconnected, halted or staging without progress for longer than a threshold.
- Report the probable cause and a concrete next step.

## 4. Ignore-rule testing

- For a path, report which rule matches it and whether it is synced.
- For a proposed rule change, list what would be added to or removed from the session.

## 5. Session editing

Mutagen cannot change a session's ignore rules or modes after creation. Mutascope performs the terminate and recreate with the changed settings, after showing the difference.

## 6. Dashboard

- All sessions at once, live: state, staging progress, transfer rate, last completed sync.
- Grouping and bulk actions by label or host.
- A single summary state for a menu-bar icon: idle, syncing, or problem.

## 7. History and notifications

- A timeline of completed sync cycles, conflicts, disconnects and halts.
- Notifications for conflicts, halts and stuck sessions.

## Later

- Forwarding sessions.
- Remote disk space.
- Session templates for common project types.
