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

# Tab completion: `dl <TAB>` offers slot numbers with their names, not
# the files of the current directory. _describe needs the completion
# system, which is loaded here if the rc files have not loaded it already.
if [[ -o interactive ]]; then
  if (( ! $+functions[compdef] )); then
    autoload -Uz compinit
    compinit
  fi
  # The menu keeps the store's order (1, 2, ... 13). Left to itself zsh
  # sorts the matches alphabetically, which interleaves 10-13 with 1-9.
  zstyle ':completion:*:*:dl:*' sort false
  _dl() {
    local -a entries list
    entries=("${(f)$(command dl --complete 2>/dev/null)}")
    local e
    for e in "${entries[@]}"; do
      list+=("${e%% *}:${e#* }")
    done
    _describe -t dl-slots 'slot' list
  }
  compdef _dl dl
fi
