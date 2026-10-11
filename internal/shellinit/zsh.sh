# dl shell integration for zsh.
# Install with:  eval "$(dl init zsh)"   in ~/.zshrc, AFTER your PATH exports
# (the eval runs the dl binary, so dl must already be on $PATH).
#
# A program cannot change its parent shell's directory, so dl writes the target
# path into the file named by $DL_CD_FILE and this function performs the cd.
# A temp file is used rather than capturing stdout because capturing stdout
# would break the interactive browser, which needs the real terminal.
dl() {
  local cdfile rc
  cdfile="$(mktemp "${TMPDIR:-/tmp}/dl-cd.XXXXXX")" || return 1
  DL_CD_FILE="$cdfile" command dl "$@"
  rc=$?
  if [[ -s "$cdfile" ]]; then
    builtin cd -- "$(<"$cdfile")" || rc=$?
  fi
  command rm -f "$cdfile"
  return $rc
}

# Tab completion. `dl <TAB>` offers the groups first, then every slot with
# the groups drawn as a tree; `dl a <TAB>` offers only group a's slots.
# `dl --complete [group]` prints "word<TAB>display<TAB>description" lines in
# menu order. compadd needs the completion system, which is loaded here if
# the rc files have not loaded it already.
if [[ -o interactive ]]; then
  if (( ! $+functions[compdef] )); then
    autoload -Uz compinit
    compinit
  fi
  _dl() {
    local -a displays lines
    local line rest
    case $CURRENT in
      2) lines=("${(f)$(command dl --complete 2>/dev/null)}") ;;
      3) lines=("${(f)$(command dl --complete "${words[2]}" 2>/dev/null)}") ;;
      *) return 1 ;;
    esac
    local -a cands
    for line in "${lines[@]}"; do
      [[ -z $line ]] && continue
      cands+=("${line%%$'\t'*}")
      rest=${line#*$'\t'}
      displays+=("${rest%%$'\t'*}")
    done
    (( $#cands )) || return 1
    # -V keeps dl's order: groups first, then slots 1, 2, ... 13. Left to
    # itself zsh sorts the matches, which breaks both.
    compadd -V dl -l -d displays -a cands
  }
  compdef _dl dl
fi
