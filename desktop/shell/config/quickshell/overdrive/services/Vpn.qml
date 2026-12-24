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
    readonly property string busy: disconnect.running ? disconnect.provider.id : connect.running ? connect.provider.id : ""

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
    // one that was told to connect and cannot be checked; never shown as a VPN that is up
    readonly property var unchecked: providers.find(p => maybeUp(p)) ?? null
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

    // a provider with no interface cannot be checked; all that is known is the last command that worked
    function tracked(p) {
        return ifaceOf(p) !== "";
    }

    function maybeUp(p) {
        return !tracked(p) && (state.sent.includes(p.id) || (connect.running && connect.provider.id === p.id));
    }

    function setSent(id, up) {
        state.sent = state.sent.filter(x => x !== id).concat(up ? [id] : []);
    }

    function setProvider(p, up, announce) {
        const cmd = command(p, up);
        // a connect command may stay in the foreground for as long as the VPN is up: it must not block the disconnect
        const cuts = !up && !disconnect.running && connect.running && connect.provider.id === p.id;
        if (!cmd || (busy !== "" && !cuts))
            return;
        errors = Object.assign({}, errors, { [p.id]: "" });
        connect.cut = cuts;
        const run = up ? connect : disconnect;
        run.provider = p;
        run.announce = announce === true;
        run.command = cmd;
        run.running = true;
    }

    function toggleProvider(p, announce) {
        setProvider(p, !(connected(p) || maybeUp(p)), announce);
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
            toggleProvider(defaultProvider, true);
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
        setSent(id, false);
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

    function ended(run, up, code, error) {
        const p = run.provider;
        const cut = up && connect.cut;
        if (code !== 0 && !cut) {
            const lines = error.trim().split("\n");
            errors = Object.assign({}, errors, { [p.id]: hint(p, error) || lines[lines.length - 1] || "FAILED WITH CODE " + code });
            if (run.announce)
                Jobs.notify("VPN " + displayName(p), errors[p.id]);
        }
        if (code === 0 && !cut)
            setSent(p.id, up);
        refreshSoon.restart();
    }

    Process {
        id: connect

        property var provider: null
        // started away from the Network page, where the error would show
        property bool announce: false
        // a disconnect was asked for while this still ran, so its exit is no failure
        property bool cut: false

        stderr: StdioCollector { id: connectErr }
        onExited: code => root.ended(connect, true, code, connectErr.text)
    }

    Process {
        id: disconnect

        property var provider: null
        property bool announce: false

        stderr: StdioCollector { id: disconnectErr }
        onExited: code => root.ended(disconnect, false, code, disconnectErr.text)
    }

    // runtime file: survives a shell restart, forgotten at logout
    FileView {
        path: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-vpn.json"
        atomicWrites: true
        blockLoading: true
        printErrors: false
        onAdapterUpdated: writeAdapter()

        JsonAdapter {
            id: state
            // ids of the providers whose last command that worked was the connect one
            property var sent: []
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
            return JSON.stringify({ up: root.active ? root.active.name : "", unchecked: root.unchecked ? root.displayName(root.unchecked) : "", busy: root.busy, errors: root.errors });
        }
    }

    Timer {
        id: refreshSoon
        interval: 1500
        onTriggered: root.refresh()
    }
}
