# dl shell integration for fish. See the zsh version for why a temp file is
# Install with:  dl init fish | source   in config.fish, AFTER your PATH setup
# (it runs the dl binary, so dl must already be on $PATH).
# used instead of capturing stdout.
function dl
    set -l cdfile (mktemp)
    DL_CD_FILE=$cdfile command dl $argv
    set -l rc $status
    if test -s $cdfile
        builtin cd (cat $cdfile); or set rc $status
    end
    command rm -f $cdfile
    return $rc
end

# Tab completion: `dl <TAB>` offers slot numbers with their names as
# descriptions, not the files of the current directory.
function __dl_slots
    command dl --complete 2>/dev/null | sed 's/ /\t/'
end
complete -c dl -f -a '(__dl_slots)'
