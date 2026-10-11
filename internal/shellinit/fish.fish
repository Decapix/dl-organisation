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

# Tab completion: `dl <TAB>` offers the groups, then the slots, with their
# names as descriptions; `dl a <TAB>` offers group a's slots. --complete
# prints word, zsh display and description; fish wants the first and last.
function __dl_complete
    set -l toks (commandline -opc)
    switch (count $toks)
        case 1
            command dl --complete 2>/dev/null | cut -f1,3
        case 2
            command dl --complete $toks[2] 2>/dev/null | cut -f1,3
    end
end
complete -c dl -f -k -a '(__dl_complete)'
