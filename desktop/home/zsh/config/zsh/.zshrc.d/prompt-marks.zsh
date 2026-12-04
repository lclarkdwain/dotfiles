# OSC 133 prompt marks, so terminals can jump between prompts
_mark_prompt() { printf '\e]133;A\e\\' }
autoload -Uz add-zsh-hook
add-zsh-hook precmd _mark_prompt
