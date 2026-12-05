# Plugins in the order antidote loaded them. Pinned ones ship in overdrive-zsh; the rest are
# Arch packages (zsh-completions installs to site-functions, already on fpath).
_od=/usr/share/overdrive/zsh
_pk=/usr/share/zsh/plugins

fpath+=($_od/ez-compinit)
source $_od/ez-compinit/ez-compinit.plugin.zsh
fpath+=($_od/zsh-utils/completion/functions)
builtin autoload -Uz $fpath[-1]/*(N.:t)
compstyle_zshzoo_setup
fpath+=($_od/zsh-utils/editor)
source $_od/zsh-utils/editor/editor.plugin.zsh
fpath+=($_od/fzf-tab)
source $_od/fzf-tab/fzf-tab.plugin.zsh
fpath+=($_od/zsh-utils/history)
source $_od/zsh-utils/history/history.plugin.zsh
fpath+=($_od/zsh-utils/utility)
source $_od/zsh-utils/utility/utility.plugin.zsh
fpath+=($_od/fast-syntax-highlighting)
source $_od/fast-syntax-highlighting/fast-syntax-highlighting.plugin.zsh
source $_pk/zsh-autosuggestions/zsh-autosuggestions.zsh
source $_pk/zsh-history-substring-search/zsh-history-substring-search.zsh

unset _od _pk
