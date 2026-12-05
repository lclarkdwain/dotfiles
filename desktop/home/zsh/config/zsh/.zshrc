#!/usr/bin/env zsh

# Hide the % marker after output without a trailing newline.
PROMPT_EOL_MARK=''

ZFUNCDIR=${ZDOTDIR:-$HOME}/.zfunctions
fpath=($ZFUNCDIR $fpath)
autoload -Uz $ZFUNCDIR/*(N.:t)

[[ ! -f ${ZDOTDIR:-$HOME}/.zstyles ]] || source ${ZDOTDIR:-$HOME}/.zstyles

source ${ZDOTDIR:-$HOME}/plugins.zsh

for _rc in ${ZDOTDIR:-$HOME}/.zshrc.d/*.zsh; do
  if [[ $_rc:t != '~'* ]]; then
    source "$_rc"
  fi
done
unset _rc

if type starship &> /dev/null; then
  eval "$(starship init zsh)"
fi

export PATH="$HOME/.opencode/bin:$PATH"
