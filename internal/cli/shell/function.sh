soto() {
  # A completion request never changes directory.
  case "${1-}" in
    __complete*)
      command soto "$@"
      return
      ;;
  esac

  local soto_cd_file soto_status soto_dest
  soto_cd_file="$(command mktemp "${TMPDIR:-/tmp}/soto-cd.XXXXXX")" || return 1

  SOTO_CD_FILE="$soto_cd_file" command soto "$@"
  soto_status=$?

  # The program writes the file when create or switch succeeds, and when remove
  # deletes the current directory, also if the command then fails.
  if [ -s "$soto_cd_file" ]; then
    soto_dest="$(command cat "$soto_cd_file")"
    builtin cd -- "$soto_dest" || soto_status=$?
  fi

  command rm -f -- "$soto_cd_file"
  return "$soto_status"
}
