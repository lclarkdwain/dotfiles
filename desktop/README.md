# desktop

User-scope modules, one directory per tool: `shell/`, `hyprland/`, `session/`, `theme/`,
`apps/<tool>/` and `home/<tool>/`. Each holds a `module.toml` and the files it deploys under
`config/`, `home/`, `data/`, `bin/`, `units/` and `theme/`. Filled module by module during
the cutover; until then the live config is still under `.config/`.
