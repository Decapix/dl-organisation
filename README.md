# dl

Directory bookmarks with notes. `dl` saves a directory into a numbered slot,
lets you jump back with four keystrokes, and — the part that makes it more than
a bookmark manager — prints the note you left there when you arrive.

The notes are pages of a notes vault (`~/notes`), a tree you can grow a project
into — the project, its steps, their details — kept in sync between machines
with git. And for each project, `dl` lists the Claude Code sessions working on
it, step by step, and opens one in a new window with one key.

```
$ dl                                 # the browser
$ cd ~/work/scraper
$ dl -s 12 -n scraping -m "pagination stops at p.4, fix the retry loop"
slot 12 -> ~/work/scraper

$ dl -l
1 slot

  * 12  scraping  ~/work/scraper

$ cd /
$ dl scraping
pagination stops at p.4, fix the retry loop
$ pwd
/home/you/work/scraper
```

## Install

```sh
go install github.com/Decapix/dl-organisation/cmd/dl@latest
```

Then add the shell integration, which is what lets `dl` actually move your
shell:

| shell | line to add | file |
|-------|-------------|------|
| zsh | `eval "$(dl init zsh)"` | `~/.zshrc` |
| bash | `eval "$(dl init bash)"` | `~/.bashrc` |
| fish | `dl init fish \| source` | `~/.config/fish/config.fish` |

**Put it after your `PATH` setup**, near the end of the file. The line runs the
`dl` binary, so if it comes before the export that puts `go install`'s output
directory on your `PATH`, your shell reports `command not found: dl` at startup
and the integration is silently never installed.

Without the integration, `dl 7` prints the path and a hint instead of taking
you there.

To update later, run `dl --upgrade`: it rebuilds `dl` from the `main` branch
and replaces the binary in place (Go must be installed).

## Usage

```
dl — directory bookmarks with notes

USAGE
  dl                      open the interactive browser
  dl <ref>                cd into a slot          ref: 7 | exam42 | ex
  dl <group>              list a group's slots    group: a | b | c
  dl -s [ref]             save the current directory
  dl -l                   list every slot

ACTIONS
  -c, --cd     <ref>      cd into a slot
  -a, --about  <ref>      show a slot's name, path and note, without moving
  -s, --set    [ref]      save $PWD into a slot (default: lowest free slot)
  -l, --list              list every slot
  -e, --edit   <ref>      edit a slot's note (its page) in $EDITOR
  -r, --reset  <ref>      clear a slot's name and detach its page, keep the path
  -d, --delete <ref>      remove a slot entirely (its page stays)
  -p, --path   <ref>      print a slot's path only
  -n, --name   <ref> <name>   rename a slot
  -m, --note   <ref> <text>   add a line at the end of a slot's note

NOTES AND SESSIONS
      --page <ref> [page] print a slot's notes page, or point it at another
      --page-of <dir>     print the page of the slot a directory is in
      --sessions <ref>    list the Claude sessions of a slot's project
  sync                    commit, pull and push the notes vault

OTHER
      --move <ref> <to>   move a slot to another number
      --compact           renumber the slots to close the gaps
      --upgrade           update dl to the latest version on GitHub
  doctor                  report slots whose path is gone
  init <shell>            print the shell integration (zsh, bash, fish)
  -h, --help              this page; -h after an action for its details
      --version

A slot's note is a page of the notes vault, $DL_NOTES (default ~/notes):
a directory holding a note.md, with sub-pages for the project's steps.
```

Every action has its own help page with its options and real examples:
`dl -s --help`, `dl -l --help`, and so on.

## The browser

`dl` with no arguments opens an interactive browser: the list on the left, the
selected slot's note in full on the right, and under it the Claude sessions of
that project.

```
 dl                                                          5 slots

    1  coloriage    ~/…/coloriage/svg          │ slot 3 is empty
  * 2  cpp08        ~/…/code/cpp/cpp08         │
 ▸  3  empty                                   │ press a to save the
  * 4  ir-landing   ~/…/new-landing-ir         │ current directory here
    ⋯  5–6 empty                               │
  * 7  exam42       ~/…/exam5/s4/level1        │
   40  far          ~/…/somewhere/far          │

 ↑↓  ⏎ cd  / find  e edit  n name  o organize  a add  d del  s sessions  ? help
```

Deleted slots stay on screen as empty rows, because the numbers are the
interface: seeing that 3 is free is what tells you the number is available.
Press `a` on one to save the current directory into exactly that slot. A run
of three or more free numbers collapses to one row, so a store using slots 1
and 500 does not become 498 blank lines. The list stops at the last occupied
slot.

| Key | Action |
|-----|--------|
| `↑` `↓` `j` `k` `g` `G` | move |
| `⏎` | cd into the slot and quit |
| `/` | filter by name, path **or note text** (the page) |
| `e` | edit the note — its page — in `$EDITOR` |
| `n` | rename in place |
| `a` | save the current directory to the lowest free slot |
| `d` `r` | delete / clear the name and detach the page — both ask first |
| `c` | renumber every slot to close the gaps — asks first |
| `o` | edit mode until `esc`: space picks a slot up and drops it, `v` … `g` makes a group, `u` dissolves one, `d` deletes a slot or a group, `n` / `e` name it / edit its note |
| `ctrl-d` `ctrl-u` | scroll a long note |
| `s` `tab` | move into the slot's Claude sessions; `esc` goes back |
| `⏎` on a session | open it in a new terminal window; the browser stays open |
| `p` on a session | move it to another step of the project |
| `R` | fetch the sessions again and pull the notes |
| `?` | every key |
| `q` `ctrl-c` | quit without moving |

Paths are elided in the middle, keeping the end, because the end is what tells
you which project a row is. Below 80 columns the note moves under the list;
below 60 it is dropped. A browser left open holds no lock, and neither does an
editor opened with `e` or `dl -e`, so `dl -s` in another shell never waits on
either.

## Slots, names and notes

A slot holds three things:

- **a path**, the directory it points at
- **a name**, optional and short, which is also a way to address the slot:
  once slot 7 is named `exam42`, `dl 7`, `dl exam42` and `dl ex` all reach it.
  An unnamed slot displays as its directory's base name, so no row is ever
  unlabelled.
- **a note**, free-form and multi-line. It is printed when you jump in, which
  is the point: you come back to a project three weeks later and the first
  thing you read is where you stopped. The note is a page of the notes vault —
  see [Notes](#notes).

`dl -l` marks a slot with `*` when it has a note and `x` when its directory is
gone. `dl -l -v` prints the notes in full; `dl doctor` lists only the broken
ones.

Nothing is ever destroyed implicitly. Saving over an occupied slot replaces the
path and **keeps** the name and the note — you have to type `-r` to clear them
or `-d` to remove the slot. And neither ever deletes a page: `-r` detaches it,
`-d` leaves it in the vault.

## Notes

A slot's note is a page in the notes vault, `$DL_NOTES` (default `~/notes`; the
Vim plugin's `$NOTES_DIR` is read too). A page is a directory holding a
`note.md`, and its sub-pages are the directories under it:

```
~/notes/note.md                  the root page: an index of the projects
~/notes/total/note.md            page "total"
~/notes/total/étape 2/note.md    page "total/étape 2", a step of total
```

In a page, `[[name]]` or `[[name|text]]` links to the direct sub-page `name`.
This is the format the `memoire` tool and the notes Vim plugin use, so a page
can be opened, followed and written by any of them — and by an agent.

- `dl -e 7` (and `e` in the browser) opens the page's `note.md` itself, so the
  editor can follow its links down into the steps. A new page is created with
  a `# title` line and linked from its parent.
- `dl -m 7 "text"` adds a line at the end of the page. It never replaces: the
  page may hold the links to its steps.
- `dl 7`, `dl -a 7` and `dl -l -v` print the page, then its sub-pages:
  `sub-pages: étape 1 · étape 2`. A page holding only its title counts as no
  note.

**Which page.** A slot's page is its name, or its directory's base name, until
something is written to it; from then on it is fixed, so renaming the slot
does not lose the note. `dl --page 7` prints it; `dl --page 7 total` points the
slot at another page — two slots, or a laptop slot and a server slot whose
directories differ, can share one, and a slot can point at a step,
`total/étape 2`. `dl --page-of <dir>` prints the page of the slot a directory
lies in (the deepest one), and exits 1 silently when there is none.

**First run.** The notes used to live in `slots.json`. The first run of this
version moves each one into its page and keeps the old store as
`slots.json.bak-pages`. A page that already exists — the other machine got
there first — keeps its text and gets this machine's note under
`## Importé de <host> le <date>`.

### Sync

The vault is meant to be a git repository, cloned on each machine from one
remote (for instance a bare `~/notes.git` on the server). `dl` keeps it in step,
best effort, and never fails a command over it:

- before showing a note (`dl 7`, `-a`, `-l -v`, `-e`, the browser) it runs
  `git pull --rebase --autostash`, giving up after three seconds and showing
  the local copy;
- after writing one (`-e`, `-m`, the first-run import) it commits everything
  pending and pushes in the background, so the prompt comes back at once;
- `dl sync` does it all in the foreground — commit, pull, push — and says what
  happened. It is also how pages written by other tools get committed.

A vault that is not a git repository, or has no remote, is simply local. `dl`
never creates or configures the repository.

### Sessions

`dl` lists the Claude Code sessions of a project, as recorded by the
`claude-session` script (`claude-session ls --tsv`). A session belongs to a
slot when its page is the slot's page or one of its steps, or — when it has no
page, and only for sessions on this machine — when its directory is the slot's
or below it. Plain tmux sessions the script does not know are listed too,
matched by directory.

With `$DL_SESSIONS_HOST` set to another machine, the sessions come from there,
over `ssh -o BatchMode=yes` (four seconds at most, once per browser; `R`
refreshes). Set it to the server's name on both machines: on the server itself
it is ignored.

In the browser the sessions sit under the note, grouped by step — every step,
including the ones nobody is working on, so the project's structure shows:

```
 the plan for total…

 sessions on fugax
   ● nightly  fix the nightly build
   étape 1
     —
   étape 2
   ▸ ○ api    rewrite the API client
```

`●` is running, `○` stopped (its conversation can be resumed). `s` or `tab`
moves into the list, `⏎` opens the session in a new terminal window — with
`$DL_OPEN_CMD` (`%s` is the session name, shell-quoted) or the `open-session`
script — and `p` files it under another step. `dl --sessions 7` prints the
same list.

### Environment

| variable | meaning |
|----------|---------|
| `DL_DIR` | where `slots.json` lives (default `~/.config/dl`) |
| `DL_NOTES` | the notes vault (default `$NOTES_DIR`, then `~/notes`) |
| `DL_SESSIONS_HOST` | the machine to list Claude sessions from, over ssh |
| `DL_OPEN_CMD` | how to open a session: a shell command, `%s` is its name |
| `DL_EDITOR` | the editor, before `$VISUAL`, `$EDITOR` and `vi` |

## Reordering

Press `o` in the browser to enter edit mode; it stays on until `esc` (or `o`
again), so you can move several slots in a row. Space picks the slot under the
cursor up. Move wherever you like — the held slot is marked `↕` and the footer says what you
are carrying — and press space again to put it down there.

```
    1  coloriage   ~/work/coloriage-app/svg
  * 2  cpp08       ~/42/code/cpp/cpp08
    3  ir-landing  ~/style-site/new-landing-ir
 ▸↕ 4  exam42      ~/42/exams/exam5/s4/level1

 moving slot 4 — space drops it here, esc cancels
```

Dropping it on slot 2 makes it slot 2 and shifts 2 and 3 down by one. Dropping
it on a free number just gives it that number. Either way the set of numbers in
use is unchanged: a move rearranges, it never closes gaps behind your back.

From the command line the same thing is `dl --move <ref> <to>`:

```
$ dl --move 4 2
4 -> 2
2 -> 3
3 -> 4
```

## Groups

A group is a run of neighbouring slots — `1, 2, 3` or `7, 8, 9, 10` — under a
letter. Groups are lettered `a`, `b`, `c` from the top of the list, so the
letters always read in order; making a group above an existing one shifts the
letters below it. A slot does not have to be in a group.

Groups are made in the browser only. In edit mode (`o`), press `v` on the first
slot, move to the last, and press `g`. `u` dissolves the group under the
cursor; the slots stay where they are. Grouping over an existing group
replaces it, which is how you grow, shrink or merge one.

Each group has its own line in the browser, above its slots and further left,
showing its letter, its name and the first line of its description. Like a
slot, a group can have a **name** and a **note**: on the group's line (or
anywhere inside it in edit mode), `n` names it and `e` opens its note in
`$EDITOR`; `d` there deletes the group, keeping its slots. `dl 7` into a
grouped slot prints the group's name and note first, then the slot's. The name
is a second way to reach it (`dl work` as well as `dl a`); the note is printed
under the list and shown at the top of the browser's note pane. Both stay with
the group when it is moved, compacted or resized.

`dl <letter>` lists a group instead of moving you:

```
$ dl a
1   -- Tocument
2   -- SERVER
3   -- inside-code-style
```

`dl <TAB>` offers the groups first, then every slot with the groups drawn as
a tree beside the numbers. Picking a slot line inserts the slot, even the one
that carries its group's letter:

```
a  -- stylist-samples, samples, SERVER, bot-reseau
   1  -- Tocument
   ...
a  7  -- stylist-samples
│  8  -- samples
│  9  -- SERVER
└  10 -- bot-reseau
   13 -- freelance-bergens
```

Picking the group inserts `dl a`; tab again then offers only that group's
slots, and `dl a 7` goes to slot 7 (refusing one that is not in group `a`).

A group follows its slots. A slot dropped between two members of a group joins
it, one moved out of it leaves it, and `--compact` and `--move` carry the
groups to the new numbers. A single letter that names a group wins over a slot
name starting with that letter; such a slot is still reachable by its number
or a longer prefix of its name.

## Closing the gaps

Deleting slots leaves holes: `1, 4, 9`. `dl --compact` slides everything down
to `1, 2, 3`, in the same order, carrying every name and note across. It
prints what moved, because the numbers are what you type:

```
$ dl --compact
compacted 3 slots
  4 -> 2
  9 -> 3
```

`c` does the same from the browser.

## Coming from stl / cdl / seedl

| old | new |
|-----|-----|
| `cdl7` | `dl 7` |
| `stl7` | `dl -s 7` |
| `stl7 -c "text"` | `dl -s 7 -m "text"` |
| `stl7 -d` | `dl -s 7 -e` |
| `cdl7 -d` | `dl -e 7` |
| `cdl7 -sd` | `dl -l -v` |
| `seedl` | `dl -l` or `dl` |

The first run imports `~/.cdl` automatically: each slot keeps its number and
path, and the old comment and `descriptions/<N>.txt` file are merged into one
note. The old directory is renamed to `~/.cdl.bak` rather than deleted.

## How the cd works

A program cannot change its parent shell's directory. `dl init <shell>` emits a
small function that runs the binary with `$DL_CD_FILE` pointing at a temp file;
the binary writes the target path there, and the function performs the `cd`.

The temp file is used instead of capturing stdout — the approach zoxide takes —
because capturing stdout would break the interactive browser, which needs the
real terminal.

## Storage

One file, `~/.config/dl/slots.json`, for the slots and the groups (a group's
note stays there). The slots' notes live in the notes vault. Set `$DL_DIR` to
move the store.
Writes are atomic (temp file plus rename) and serialised with an `flock`, so
two shells saving at the same time cannot clobber each other.

## Licence

MIT.
