function soto
    # A completion request never changes directory.
    if string match -q '__complete*' -- $argv[1]
        command soto $argv
        return
    end

    set -l tmp /tmp
    if set -q TMPDIR
        set tmp $TMPDIR
    end

    set -l cd_file (command mktemp $tmp/soto-cd.XXXXXX)
    or return 1

    SOTO_CD_FILE=$cd_file command soto $argv
    set -l soto_status $status

    # The program writes the file when create or switch succeeds, and when remove
    # deletes the current directory, also if the command then fails.
    if test -s $cd_file
        builtin cd -- (command cat $cd_file)
        or set soto_status $status
    end

    command rm -f -- $cd_file
    return $soto_status
end
