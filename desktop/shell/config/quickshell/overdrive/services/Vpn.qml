pragma Singleton
// VPN providers from settings (WireGuard, Cloudflare WARP, Tailscale, NetBird or custom commands), plus
// NetworkManager VPN connections. A provider is up while its network interface exists.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    // NetworkManager VPN and WireGuard connections: [{ name, type, active }]
    property var connections: []
    // network interfaces present right now
    property var ifaces: []
    // preset tools found on PATH
    property var installed: []
    // provider id -> the last error, with a hint when one is known
    property var errors: ({})
    // id of the provider whose command is running
    property string busy: ""

    // built-in providers and their commands; custom ones bring their own commands
    readonly property var presets: ({
            wireguard: { label: "WIREGUARD", tool: "wg-quick", iface: "", up: i => ["pkexec", "wg-quick", "up", i], down: i => ["pkexec", "wg-quick", "down", i] },
            warp: { label: "CLOUDFLARE WARP", tool: "warp-cli", iface: "CloudflareWARP", up: () => ["warp-cli", "connect"], down: () => ["warp-cli", "disconnect"] },
            tailscale: { label: "TAILSCALE", tool: "tailscale", iface: "tailscale0", up: () => ["tailscale", "up"], down: () => ["tailscale", "down"] },
            netbird: { label: "NETBIRD", tool: "netbird", iface: "wt0", up: () => ["netbird", "up", "--no-browser"], down: () => ["netbird", "down"] },
            custom: { label: "CUSTOM", tool: "", iface: "" }
        })
    readonly property var presetNames: ["wireguard", "warp", "tailscale", "netbird", "custom"]

    // [{ id, preset, name, iface, up, down }]; up and down are shell commands, empty for the preset's own
    readonly property var providers: Config.vpn.providers || []
    readonly property var defaultProvider: providers.find(p => p.id === Config.vpn.selected) ?? providers[0] ?? null
    readonly property var upProvider: providers.find(p => connected(p)) ?? null
    readonly property var nmActive: connections.find(c => c.active) ?? null
    // what Controls shows: the provider or NetworkManager VPN that is up
    readonly property var active: upProvider ? { name: displayName(upProvider) } : nmActive

    function ifaceOf(p) {
        return p.iface || (presets[p.preset] ? presets[p.preset].iface : "");
    }

    function displayName(p) {
        return p.name || (presets[p.preset] ? presets[p.preset].label : "VPN");
    }

    function connected(p) {
        const i = ifaceOf(p);
        return i !== "" && ifaces.includes(i);
    }

    function command(p, up) {
        const custom = up ? p.up : p.down;
        if (custom)
            return ["sh", "-c", custom];
        const preset = presets[p.preset];
        const make = preset ? (up ? preset.up : preset.down) : null;
        return make ? make(ifaceOf(p)) : null;
    }

    function missingTool(p) {
        const preset = presets[p.preset];
        return preset && preset.tool && !(p.up && p.down) && !installed.includes(preset.tool) ? preset.tool : "";
    }

    function toggleProvider(p) {
        const cmd = command(p, !connected(p));
        if (!cmd || busy !== "")
            return;
        errors = Object.assign({}, errors, { [p.id]: "" });
        busy = p.id;
        run.provider = p;
        run.command = cmd;
        run.running = true;
    }

    // set by toggle() while it waits for fresh NetworkManager and interface lists
    property bool toggleQueued: false
    property int listsPending: 0

    // the Controls quick toggle and IPC: decide on fresh state, since the lists only refresh quickly while viewed
    function toggle() {
        toggleQueued = true;
        listsPending = 2;
        refresh();
    }

    function listDone() {
        if (!toggleQueued || --listsPending > 0)
            return;
        toggleQueued = false;
        toggleNow();
    }

    // the default provider, else the first NetworkManager VPN
    function toggleNow() {
        if (defaultProvider) {
            run.announce = busy === "";
            toggleProvider(defaultProvider);
            return;
        }
        const target = nmActive ?? connections[0];
        if (!target)
            return;
        Jobs.act("VPN " + target.name, ["nmcli", "connection", nmActive ? "down" : "up", "id", target.name]);
        refreshSoon.restart();
    }

    function save(entry) {
        const list = providers.slice();
        const i = list.findIndex(p => p.id === entry.id);
        if (i >= 0)
            list[i] = entry;
        else
            list.push(entry);
        Config.vpn.providers = list;
        if (!Config.vpn.selected)
            Config.vpn.selected = entry.id;
    }

    function remove(id) {
        Config.vpn.providers = providers.filter(p => p.id !== id);
        if (Config.vpn.selected === id)
            Config.vpn.selected = "";
    }

    function newId() {
        return "vpn-" + Date.now().toString(36);
    }

    // known failures get the command that fixes them
    function hint(p, error) {
        if (p.preset === "wireguard" && /Unknown device type|Protocol not supported/.test(error))
            return "WIREGUARD MODULE NOT LOADED. RUN: sudo modprobe wireguard";
        if (p.preset === "tailscale" && /Access denied|checkprefs access denied/.test(error))
            return "PERMISSION DENIED. RUN IN A TERMINAL: sudo tailscale set --operator=$USER";
        return "";
    }

    Process {
        id: run

        property var provider: null
        // started away from the Network page, where the error would show
        property bool announce: false

        stderr: StdioCollector { id: runErr }
        onExited: code => {
            if (code !== 0 && provider) {
                const lines = runErr.text.trim().split("\n");
                root.errors = Object.assign({}, root.errors, { [provider.id]: root.hint(provider, runErr.text) || lines[lines.length - 1] || "FAILED WITH CODE " + code });
                if (announce)
                    Jobs.notify("VPN " + root.displayName(provider), root.errors[provider.id]);
            }
            announce = false;
            root.busy = "";
            refreshSoon.restart();
        }
    }

    Process {
        id: listNm
        command: ["nmcli", "-t", "-f", "NAME,TYPE,ACTIVE", "connection", "show"]
        stdout: StdioCollector {
            onStreamFinished: {
                // nmcli -t escapes ":" in names as "\:"
                root.connections = text.trim().split("\n").filter(l => l).map(l => {
                    const f = l.replace(/\\:/g, "\u0001").split(":").map(s => s.replace(/\u0001/g, ":"));
                    return { name: f[0], type: f[1], active: f[2] === "yes" };
                }).filter(c => c.type === "vpn" || c.type === "wireguard");
                root.listDone();
            }
        }
    }

    Process {
        id: listIfaces
        command: ["ls", "/sys/class/net"]
        stdout: StdioCollector {
            onStreamFinished: {
                root.ifaces = text.trim().split("\n");
                root.listDone();
            }
        }
    }

    Process {
        id: listTools
        command: ["sh", "-c", "for t in wg-quick warp-cli tailscale netbird; do command -v $t >/dev/null && echo $t; done; true"]
        stdout: StdioCollector {
            onStreamFinished: root.installed = text.trim().split("\n").filter(t => t)
        }
    }

    function refresh() {
        listNm.running = true;
        listIfaces.running = true;
    }

    onViewersChanged: if (viewers > 0) listTools.running = true

    // quick while a panel shows VPN state; slow otherwise, so IPC status is never far behind
    Timer {
        interval: root.viewers > 0 ? 3000 : 20000
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: root.refresh()
    }

    // qs ipc call vpn toggle | status
    IpcHandler {
        target: "vpn"
        function toggle(): void { root.toggle(); }
        function status(): string {
            return JSON.stringify({ up: root.active ? root.active.name : "", busy: root.busy, errors: root.errors });
        }
    }

    Timer {
        id: refreshSoon
        interval: 1500
        onTriggered: root.refresh()
    }
}
