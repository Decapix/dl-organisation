# dl shell integration for bash. See the zsh version for why a temp file is
# Install with:  eval "$(dl init bash)"   in ~/.bashrc, AFTER your PATH exports
# (the eval runs the dl binary, so dl must already be on $PATH).
# used instead of capturing stdout.
dl() {
  local cdfile rc
  cdfile="$(mktemp "${TMPDIR:-/tmp}/dl-cd.XXXXXX")" || return 1
  DL_CD_FILE="$cdfile" command dl "$@"
  rc=$?
  if [ -s "$cdfile" ]; then
    builtin cd -- "$(cat "$cdfile")" || rc=$?
  fi
  command rm -f "$cdfile"
  return $rc
}

# Tab completion: `dl <TAB>` offers slot numbers, not files. bash's menu
# cannot show descriptions, so only the number is offered; `dl -s` lists
# the names.
if [[ ${BASH_VERSINFO[0]} -ge 4 ]]; then
  _dl() {
    local cur nums
    cur="${COMP_WORDS[COMP_CWORD]}"
    nums=$(command dl --complete 2>/dev/null | cut -d' ' -f1)
    COMPREPLY=($(compgen -W "$nums" -- "$cur"))
  }
  complete -F _dl dl
fi
