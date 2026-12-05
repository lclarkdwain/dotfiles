# system

System-scope modules: `core/` (every machine), `hardware/` (chosen by detection) and
`optional/` (opt-in). Their files go under `root/`, only into drop-in directories, and reach
the machine only through the `overdrive-<module>` package, never as links into this checkout.
