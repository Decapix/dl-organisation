# dl — notes as pages, with the project's Claude sessions

Design spec, 2026-12-03. Implemented on branch `notes-projets`.

Decisions taken during implementation, beyond the brief, are marked
**[decision]**.

**Update 2026-12-03: git sync removed at the user's request.** The first
version also kept the vault in step between machines with git (pull before
reading, commit and background push after writing, `dl sync`). The user does
not want the notes synchronised between machines, so the feature was removed
entirely, not just disabled: `notes.Syncer`, the `Git` interface, the
`NoteSync` seam, every pull/commit/push call, the browser's background pull
and `dl sync` are gone. The vault is a plain local directory; dl never runs
git on it. Section 6 records what was removed.

## 1. Why

The user works all day on a server (fugax) inside tmux sessions running Claude
Code, reached from a laptop (saevissima) over mosh, and starts the day with
`dl`. A slot's note was one free-text blob in `slots.json`. Wanted:

1. Notion-like notes: a tree of pages (project → steps → …), edited in Vim.
2. In dl, per project, its Claude/tmux sessions, organised by step.
3. One key to open a new terminal window attached to a session.
4. ~~The same notes on both machines.~~ Dropped: see the update above.

## 2. Notes vault

- Vault: `$DL_NOTES`, else `$NOTES_DIR` **[decision: the Vim plugin's
  variable, so one setting covers both]**, else `~/notes`.
- Format (shared with `memoire` and the Vim plugin): a page is a directory
  with a `note.md`; `[[name]]` / `[[name|text]]` links to the direct
  sub-page `name`. dl creates, appends and reads; it never rewrites or deletes
  a page.
- Package `internal/notes`: `Vault` (File, Read, Load, SubPages, Ensure,
  Append, Import, Link, FreshPage), `CleanPage`, `HasContent`, `Body`.
- Sub-pages = direct subdirectories holding a `note.md`, hidden ones excluded.
  **[decision]** Order: the page's own links first, in link order, then the
  unlinked ones sorted.
- **[decision]** `HasContent`: a page holding only its `# title` line is *no
  note* (no `*` marker, nothing printed on `dl 7`). Otherwise opening and
  closing the editor would mark every slot as noted.
- **[decision]** `Body`: the `# title` line is dropped wherever dl prints a
  page — the slot's name is already on screen.
- `Ensure` creates missing pages and parents with `# title` and links each
  new page from its parent. **[decision]** An existing page is never
  re-linked (a link the user removed stays removed); only the first-run
  import ensures the root links every imported project.
- A zero `Vault` refuses to write (guards against writing into the cwd).

## 3. Slot → page

- `Slot.Page` (`json:"page,omitempty"`): page path relative to the vault.
- Default page: name, else directory base name, `/` → `-`, leading dots
  stripped, `slot-<n>` if nothing is left.
- **[decision]** `Store.Pages()` makes defaults unique *down the list*: a slot
  whose default is already taken by a lower-numbered slot gets
  `<default>-<n>`, so two unnamed `src` slots don't share a note by accident.
  Explicit pages are not pushed aside, so `--page 9 total` really shares.
- Pages are fixed (written into `Slot.Page`) lazily: on the first write (`-e`,
  `-m`, `-s -m`, `-s -e`), and **[decision]** by `-n` and by `-s` over an
  existing slot when the current default page already exists on disk — a
  rename or a move must not leave the note behind.
- `--page <ref> [page]`: print, set (validated by `CleanPage`: no `.`/`..`,
  no leading dot, no empty), or `""` back to the default; says which other
  slots share the page.
- `--page-of <dir>`: deepest slot whose path is `dir` or an ancestor;
  relative dirs resolve against the cwd; none → exit 1 with no output
  (`actions.ErrSilent`).

## 4. Commands

- `dl <ref>`, `-a`, `-l -v`: print the page (without title), then
  `sub-pages: a · b`. `-a` adds a `page <path>  <file>` line.
- `-e` and browser `e`: open `$EDITOR <vault>/<page>/note.md` in place (new
  `Editor.EditFile`); the page is fixed under the lock *before* the editor,
  which runs lock-free. The temp-file round trip stays for group notes.
- `-m`: append a line; an empty text is an error pointing at `-e`
  **[decision: it used to clear the note]**.
- `-r` / `-s -r`: name cleared, `Page=""`. **[decision]** If the default
  page would lead straight back to the detached page (unnamed slot: same
  base name), the slot gets a fresh `<page>-2`, `-3`…, so a reset really
  starts on an empty page.
- `-d`: never deletes the page; says it stays.

## 5. First-run migration

`slots.NeedsPageMigration` (one read) → `slots.MigratePages`:
backup `slots.json.bak-pages` once (a second migration never overwrites it),
compute all pages first, then per slot with a note: `Vault.Import` (new page:
`# <display name>\n\n<note>\n`; existing page: append
`\n## Importé de <host> le <YYYY-MM-DD>\n\n<note>\n`), link the top component
from the root (`# Notes\n\n` created if needed), set Page, clear Note, save
after each slot so a failure never re-imports a moved note. The
`## Importé de <host>` section covers a page that already exists — written by
hand, or copied from the other machine.

## 6. Sync — removed

Removed on 2026-12-03 at the user's request; dl never runs git on the vault.
Gone: `internal/notes/sync.go` (`Syncer`, `Git`, `OSGit`, `ErrNotARepo`) and
its tests, including the real-git integration test; `actions.NoteSync`,
`Env.Sync`/`Session.Sync`, `Env.pull`/`Env.commit`, `Session.SyncNotes`, the
`noPull` wrapper; the browser's background pull (`notesSyncedMsg`); the
migration's pull and commit; `cli.ActionSync` with its parser, help page and
tests. `dl sync` is now an ordinary bare reference (a slot named `sync`).

What stays from that work: processes (`internal/proc`) still run in their own
session (`Setsid`), so ssh cannot prompt into the browser, and a timeout kills
the whole process group; sessions and the opener use it.

## 7. Sessions (`internal/sessions`)

- Source: `$DL_SESSIONS_HOST` set and ≠ short hostname (compared without
  `user@` and domain) → `ssh -o BatchMode=yes -o ConnectTimeout=3 HOST
  .local/bin/claude-session ls --tsv`, 4 s; failure → "sessions: HOST
  unreachable". Else local `claude-session ls --tsv` (PATH, then
  `~/.local/bin`) plus `tmux list-sessions -F '#{session_name}\t#{session_path}'`
  for sessions the registry does not know. No claude-session / no tmux
  server = no sessions, not an error.
- TSV parsing is tolerant: lines with fewer than 6 fields are skipped; the
  description keeps any extra tabs; trailing `/` trimmed from pages.
- Belongs: page == slot page or under `slotpage/`; page empty → (local only)
  dir == slot path or below. A page always wins over the directory.
- `ForSlot` groups: project page first (+ dir-matched), then one group per
  sub-page — all of them, even empty — then **[decision]** steps known only
  from a session's page. Deeper pages go with their step and show `[rest]`.
  **[decision]** Running sessions first within a group, registry order
  otherwise.
- `SetPage`: `claude-session page <name> <page>`, locally or over the same
  ssh with shell-quoted arguments.
- `Opener`: `$DL_OPEN_CMD` via `sh -c` (`%s` → shell-quoted name; appended if
  there is no `%s`), else `open-session <name>` (PATH, then `~/.local/bin`);
  started detached, reaped in a goroutine; dl stays open.
- `dl --sessions <ref>` prints the grouped list.

## 8. Browser

- `Session` interface gains `Pages`, `ListSessions`, `OpenSession`,
  `SetSessionPage`. `Init` = reload + background session listing; listing
  cached for the browser's lifetime.
- Pane: group head (as before), page body, blank line, `sessions [on HOST]`,
  project sessions, then each step as a sub-heading (`—` when empty).
  "loading…" until the listing arrives; the error with "R retries".
- Keys: `s`/`tab` into the sessions (refused with a reason on an empty row,
  below 60 columns, while loading, on error, or with no session); `↑↓ j k`
  pick (the pane scrolls to keep the selection visible); `⏎` open; `p` pick a
  page among the project and its steps (`←→`, `⏎`, `esc`), run in the
  background then refetch; `R` refetch + re-read the pages;
  `esc`/`tab`/`s`/`q` back.
- `/` matches the page text instead of `Slot.Note`.
- **[decision]** Footer: `s sessions` replaces `c compact` to stay under 80
  columns; compact remains on `?`. The `?` page gains a CLAUDE SESSIONS
  section.
- `internal/tui/style.go` is untouched (an uncommitted user change lives
  there on main).

## 9. Out of scope

Group notes stay in `slots.json`. No synchronisation of the vault between
machines (removed, see section 6). Sessions are not created from dl.
