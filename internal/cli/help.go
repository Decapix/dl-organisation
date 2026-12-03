package cli

// Help returns the help page for an action. ActionTUI means the global
// overview, which is deliberately short: it is a page you re-read, not a
// manual you read once.
func Help(a Action) string {
	if page, ok := helpPages[a]; ok {
		return page
	}
	return helpPages[ActionTUI]
}

var helpPages = map[Action]string{
	ActionTUI: `dl — directory bookmarks with notes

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

Groups (runs of neighbouring slots, lettered a, b, c from the top) are
made in the browser: dl, then o, v, g.

Run "dl -s --help" (or -c, -l, -e ...) for an action's own options.
`,

	ActionCD: `dl -c, --cd <ref> — cd into a slot

  <ref> is a slot number, a slot name, or a unique prefix of a name.
  The bare form "dl <ref>" does the same thing and is shorter.
  Arriving at a slot prints its note, so you land on where you left off,
  followed by the names of its sub-pages. The note is the slot's page in
  the notes vault; when the vault is a git repository with a remote, dl
  pulls first (three seconds at most) so you read the latest version.

  This needs the shell integration to actually move your shell:
  add   eval "$(dl init zsh)"   to your shell rc file.

  A single letter naming a group lists that group's slots instead of
  moving you: "dl a" shows what is in group a, then "dl 2" goes there.
  A group letter wins over a slot name that starts with that letter.
  "dl a 7" goes to slot 7 and checks it is in group a: it is what tab
  completion builds when you pick a group, then one of its slots.

EXAMPLES
  dl 7                    by number
  dl exam42               by name
  dl ex                   by unique prefix
  dl a                    list group a
  dl a 7                  cd into slot 7, which must be in group a
  dl -c 7                 explicit, for scripts
`,

	ActionAbout: `dl -a, --about <ref> — show a slot without going there

  Prints one line with the slot's number, name and path, the page its
  note lives in, then the whole note and its sub-pages. Nothing else
  happens: your shell stays where it is. "dl <ref>" prints the note only
  once you have arrived; -a is for reading it from wherever you are, or
  for checking what a slot is before you jump.

  A slot with no note says so and points at dl -e to write one. It works
  on a directory that no longer exists, as --path does.

EXAMPLES
  dl -a 7
  dl 7 -a                 same thing
  dl -a scraping          by name
`,

	ActionSet: `dl -s, --set [ref] — save the current directory into a slot

  ref is optional: with no ref, dl picks the lowest free slot.
  An occupied slot is overwritten directly. The name and the note's
  page are kept unless you pass -r.

OPTIONS
  -n, --name <name>   set the slot's short name
  -m, --note <text>   add a line at the end of the note
  -e, --edit          open the note in $EDITOR after saving
  -r, --reset         clear the name and detach the page

EXAMPLES
  dl -s                          save here, lowest free slot
  dl -s 7                        save here into slot 7
  dl -s 7 -n exam42              save and name it
  dl -s 7 -n exam42 -e           save, name it, then write the note
  dl -s 7 -m "waiting on the API fix"
  dl -s 7 -r -n scraping         reuse slot 7 for something else
`,

	ActionSee: `dl -l, --list — list every slot

  Slots are listed in number order. A leading marker shows the state:
    *   the slot has a note
    x   the path no longer exists
  Slots that belong to a group are drawn under its letter.

OPTIONS
  -v, --long    print each note in full under its slot (pulls the
                notes vault first, like dl <ref>)
  -q, --quiet   print paths only, one per line, for piping

  -v and -q cannot be combined.

EXAMPLES
  dl -l
  dl -l -v
  dl -l -q | fzf
`,

	ActionEdit: `dl -e, --edit <ref> — edit a slot's note

  A slot's note is its page in the notes vault: <vault>/<page>/note.md.
  dl opens that file itself in $DL_EDITOR, $VISUAL, $EDITOR, or vi, in
  that order, so the editor can follow its [[links]] to sub-pages. A
  page that does not exist yet is created with a title line first, and
  linked from its parent page.

  When the vault is a git repository, dl pulls before opening the page
  and, once the editor exits, commits and pushes in the background.
  "dl --page" says which page a slot uses.

EXAMPLES
  dl -e 7
  dl -e exam42
`,

	ActionReset: `dl -r, --reset <ref> — clear a slot's name and detach its page

  The path is kept. The page is detached, not deleted: it stays in the
  notes vault, and the slot gets a fresh, empty page of its own. To
  clear the whole slot use --delete.
  As a modifier of --set, -r saves the current directory and starts clean.

EXAMPLES
  dl -r 7                 slot 7 starts over: no name, a new page
  dl -s 7 -r              save here into slot 7, starting clean
`,

	ActionDelete: `dl -d, --delete <ref> — remove a slot entirely

  The path and the name go. The slot's note is a page of the notes
  vault, and stays there: dl never deletes a page. This is the only
  command that removes a slot; --set never does.

EXAMPLES
  dl -d 7
  dl -d exam42
`,

	ActionPath: `dl -p, --path <ref> — print a slot's path

  Prints the path and nothing else, so it composes with other commands.

EXAMPLES
  dl -p 7
  cp report.pdf "$(dl -p 7)"
  ls "$(dl -p exam42)"
`,

	ActionRename: `dl -n, --name <ref> <name> — rename a slot

  The name is a second way to address a slot: once slot 7 is named
  exam42, "dl exam42" and "dl ex" both reach it.
  Pass an empty name to remove it: dl -n 7 ""

EXAMPLES
  dl -n 7 exam42
  dl -n 12 scraping
  dl -n 7 ""              drop the name
`,

	ActionSetNote: `dl -m, --note <ref> <text> — add a line to a slot's note

  The text is added as a new line at the end of the slot's page. It
  never replaces anything: the page may hold links to its sub-pages.
  To change or remove text, use --edit.

EXAMPLES
  dl -m 7 "waiting on the API fix"
  dl -m exam42 "- [ ] rerun the benchmarks"
`,

	ActionMove: `dl --move <ref> <to> — move a slot to another number

  If <to> is free, the slot simply takes it and nothing else changes.
  If <to> is in use, the slot takes that position and the ones in
  between shift by one to fill the hole it left. Either way the set of
  numbers in use stays the same: a move rearranges, it does not close
  gaps. Use --compact for that.

  The browser does this with o (organize): space picks a slot up, you
  move, space drops it.

  Groups are positions, not labels: a slot that lands inside a group's
  run of numbers joins it, and one moved out of it leaves.

EXAMPLES
  dl --move 7 2           put slot 7 second, shifting 2..6 down
  dl --move 2 7           put it back
  dl --move 9 5           if 5 is free, 9 simply becomes 5
`,

	ActionCompact: `dl --compact — renumber the slots to close the gaps

  Deleting slot 2 out of 1, 2, 3 leaves a hole. --compact slides the
  rest down so the numbers run 1, 2, 3 again, in the same order and
  with every name and note carried across.

  It changes numbers you may have memorised, so the moves are printed.
  There is no undo; the paths and notes are untouched either way.

EXAMPLES
  dl --compact
  dl -l                   check the new numbers
`,

	ActionPage: `dl --page <ref> [page] — show or set a slot's notes page

  With a ref only, prints the slot's page: its path in the notes vault,
  e.g. "total" for <vault>/total/note.md.

  With a page, points the slot at it. Two slots can share a page — on
  one machine, or a laptop slot and a server slot whose directories
  differ — and a slot can point at a step of a project, "total/étape 2".
  An empty page puts the slot back on its default.

  Until set, a slot's page is its name, or its directory's base name.
  The first note written fixes it, so renaming the slot afterwards does
  not lose the note.

EXAMPLES
  dl --page 7
  dl --page 7 total
  dl --page api "total/étape 2"
  dl --page 7 ""          back to the default page
`,

	ActionPageOf: `dl --page-of <dir> — print the page of the project a directory is in

  Finds the slot whose path is <dir> or its closest parent, and prints
  that slot's page. Prints nothing and exits 1 when no slot contains
  <dir>. claude-session uses it to file a new session under the right
  project.

EXAMPLES
  dl --page-of "$PWD"
  dl --page-of ~/work/total/src
`,

	ActionSessions: `dl --sessions <ref> — list the Claude sessions of a slot's project

  Prints the project's sessions grouped by page: the ones on the
  project's page first, then one heading per sub-page — every sub-page,
  with or without sessions — so the project's steps are visible too.
  ● is running, ○ stopped (claude-session go resumes it).

  The sessions come from "claude-session ls --tsv": over ssh from
  $DL_SESSIONS_HOST when it is set and names another machine, locally
  otherwise. Locally, plain tmux sessions are listed too. A session
  belongs to the project when its page is the project's page or under
  it, or — locally, when it has no page — when its directory is the
  slot's or under it.

  In the browser, s (or tab) moves into the same list, and enter opens
  the session in a new window.

EXAMPLES
  dl --sessions total
  DL_SESSIONS_HOST=fugax dl --sessions 7
`,

	ActionSync: `dl sync — commit, pull and push the notes vault

  Commits every change in the vault ("dl sync"), pulls with rebase and
  pushes, saying what it does. dl already pulls before showing a note
  and pushes after writing one, in the background and without waiting;
  sync is for the rest: pages edited by other tools, a push that failed
  while the other machine was out of reach, or just checking.

  The vault must be a git repository with a remote; dl does not set
  one up.

EXAMPLES
  dl sync
`,

	ActionDoctor: `dl doctor — report slots whose path is gone

  Lists every slot pointing at a directory that no longer exists, so you
  can repoint it with --set or drop it with --delete. It changes nothing
  on its own.

EXAMPLES
  dl doctor
`,

	ActionInit: `dl init <shell> — print the shell integration

  A program cannot change its parent shell's directory, so dl ships a
  small function that does the cd for you. Add this to your rc file:

    zsh    eval "$(dl init zsh)"      in ~/.zshrc
    bash   eval "$(dl init bash)"     in ~/.bashrc
    fish   dl init fish | source      in ~/.config/fish/config.fish

  Without it, "dl 7" prints the path instead of moving you.
`,

	ActionUpgrade: `dl --upgrade — update dl to the latest version

  Rebuilds dl from the main branch on GitHub with "go install" and
  replaces the binary you are running, wherever it lives. It needs Go:
  the go on your PATH, or /usr/local/go/bin/go.

  The source is fetched straight from GitHub rather than through the Go
  module proxy, so a commit pushed a minute ago is picked up at once.
  Slots and notes are untouched.

EXAMPLES
  dl --upgrade
  dl --version            check what you now run
`,
}
