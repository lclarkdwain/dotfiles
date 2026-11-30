#!/usr/bin/env zsh

# Hide the % marker after output without a trailing newline.
PROMPT_EOL_MARK=''

ZFUNCDIR=${ZDOTDIR:-$HOME}/.zfunctions
fpath=($ZFUNCDIR $fpath)
autoload -Uz $ZFUNCDIR/*(.:t)

[[ ! -f ${ZDOTDIR:-$HOME}/.zstyles ]] || source ${ZDOTDIR:-$HOME}/.zstyles

# Fetch antidote if necessary. Test for the script, not the directory: in the
# dotfiles repo .antidote is a git submodule, and a clone made without
# --recursive leaves it as an empty directory. Initialise the submodule there
# rather than cloning over it; clone only outside the repo.
if [[ ! -e ${ZDOTDIR:-$HOME}/.antidote/antidote.zsh ]]; then
  git -C ${ZDOTDIR:-$HOME} submodule update --init .antidote 2>/dev/null ||
    git clone https://github.com/mattmc3/antidote ${ZDOTDIR:-$HOME}/.antidote
fi

source ${ZDOTDIR}/.antidote/antidote.zsh
antidote load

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
