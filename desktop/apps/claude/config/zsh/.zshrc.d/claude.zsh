# `claude` runs on the account this directory has, and claude-<account> on that one. The rules are
# Overdrive's: `overdrive agent list`, `overdrive agent which`.

_claude-run() {
  local rc
  {
    command overdrive agent run --mark "$@"
    rc=$?
  } always {
    # undo --mark
    if [[ -t 2 ]]; then
      print -n -- "\e]111\a" >&2
      [[ $TERM_PROGRAM == WezTerm ]] && print -n -- "\e]1337;SetUserVar=claude_account=\a" >&2
    fi
  }
  return $rc
}

claude() { _claude-run ${CLAUDE_ACCOUNT:+--account=$CLAUDE_ACCOUNT} claude "$@" }
claude-which() { command overdrive agent which "$@" }

() {
  local file=${XDG_CONFIG_HOME:-$HOME/.config}/overdrive/agents.toml line name
  [[ -r $file ]] || return 0
  for line in ${(f)"$(<$file)"}; do
    [[ $line == '[accounts.'[a-z0-9]*']' ]] || continue
    name=${${line#'[accounts.'}%']'}
    [[ $name == which || $name == *[^a-z0-9_-]* ]] && continue
    functions[claude-$name]="_claude-run --account=$name claude \"\$@\""
    (( $+functions[compdef] && ${+_comps[claude]} )) && compdef claude-$name=claude
  done
}
