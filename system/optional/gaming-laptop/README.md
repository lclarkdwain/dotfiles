# optional/gaming-laptop

Stops GameMode switching the CPU governor to `performance` in games, which runs a laptop
hotter. GameMode cannot detect the governor itself, so `desiredgov` is fixed at `powersave`,
which is what the old script picked on this laptop (intel_pstate offers only powersave and
performance).
