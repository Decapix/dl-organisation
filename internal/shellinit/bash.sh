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

# Tab completion: `dl <TAB>` offers group letters and slot numbers, not
# files; `dl a <TAB>` offers group a's slots. bash's menu cannot show descriptions, so only the words are
# offered; `dl -l` lists the names.
if [[ ${BASH_VERSINFO[0]} -ge 4 ]]; then
  _dl() {
    local cur words
    cur="${COMP_WORDS[COMP_CWORD]}"
    case $COMP_CWORD in
      1) words=$(command dl --complete 2>/dev/null | cut -f1) ;;
      2) words=$(command dl --complete "${COMP_WORDS[1]}" 2>/dev/null | cut -f1) ;;
      *) return ;;
    esac
    COMPREPLY=($(compgen -W "$words" -- "$cur"))
  }
  complete -F _dl dl
fi
