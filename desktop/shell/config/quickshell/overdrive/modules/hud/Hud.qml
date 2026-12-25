// Desktop HUD on an empty workspace, click-through: readouts in Draft frames, in their areas' colours. Left: SYSTEM,
// SECURITY (grouped checks, auth events). Right: NETWORK (traffic, link, listeners, connections), DEV.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

PanelWindow {
    id: root

    required property var modelData
    readonly property var monitor: Hyprland.monitorFor(modelData)
    readonly property bool shown: Config.desktop.hud && !Toggles.gameMode && !Session.locked && (!monitor || !monitor.activeWorkspace || monitor.activeWorkspace.toplevels.values.length === 0)

    // whether this HUD is in the services' viewer counts; shown can change before onCompleted runs, so sync from both
    property bool counted: false
    function syncViewer() {
        if (shown === counted)
            return;
        const d = shown ? 1 : -1;
        Security.viewers += d;
        Worktrees.viewers += d;
        Vpn.viewers += d;
        Sensors.viewers += d;
        Gpu.glanceViewers += d;
        counted = shown;
    }
    onShownChanged: {
        syncViewer();
        if (!shown)
            hold.restart();
    }
    Component.onCompleted: syncViewer()
    Component.onDestruction: {
        if (!counted)
            return;
        Security.viewers -= 1;
        Worktrees.viewers -= 1;
        Vpn.viewers -= 1;
        Sensors.viewers -= 1;
        Gpu.glanceViewers -= 1;
    }

    screen: modelData
    // stays up while the frames switch off
    visible: shown || hold.running
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-desktop-hud"
    mask: Region {}

    Timer {
        id: hold
        interval: 500
    }

    Item {
        anchors.fill: parent

        // ---- left: the machine, then whether it is safe
        Column {
            x: 28
            y: 92
            width: 640
            spacing: Tokens.s5

            HudPanel {
                shown: root.shown
                width: parent.width
                title: "SYSTEM"
                note: "UP " + Monitor.uptime.toUpperCase()
                tag: "LIVE · 1 HZ"
                beat: Monitor.last
                sign: Theme.sign.system

                SystemHud {
                    width: parent.width
                    live: root.shown
                }
            }

            HudPanel {
                shown: root.shown
                width: parent.width
                title: "SECURITY"
                note: security.scored.length ? security.passing + "/" + security.scored.length + " PASS" : ""
                tag: Security.checkedAt ? "CHECKED " + Security.checkedAt : "CHECKING"
                sign: Theme.sign.security

                SecurityHud {
                    id: security
                    width: parent.width
                }
            }
        }

        // ---- right: the outside world, then your work
        Column {
            anchors.right: parent.right
            anchors.rightMargin: 28
            y: 92
            width: 520
            spacing: Tokens.s5

            HudPanel {
                shown: root.shown
                width: parent.width
                title: "NETWORK"
                note: Redact.mask(Net.name.toUpperCase())
                tag: Vpn.active ? "VPN " + Redact.mask(Vpn.active.name.toUpperCase()) : "NO VPN"
                sign: Theme.sign.network

                NetTrace {
                    width: parent.width
                    down: Sensors.rxHistory
                    up: Sensors.txHistory
                    sign: Theme.sign.network
                }

                Row {
                    id: net
                    readonly property real colW: (width - spacing) / 2
                    width: parent.width
                    spacing: Tokens.px(28)

                    HudGroup {
                        width: net.colW
                        title: "LINK"
                        sign: Theme.sign.network
                        rows: [
                            ["TYPE", Net.wired ? "WIRED" : Net.wifi ? "WI-FI" : "OFFLINE", !Net.online],
                            ["SIGNAL", Net.online ? Net.strength + "%" : "--", Net.wifi !== null && Net.strength < 40],
                            ["VPN", Vpn.active ? "ON" : "OFF", false]
                        ]
                    }
                    HudGroup {
                        width: net.colW
                        title: "SOCKETS"
                        sign: Theme.sign.network
                        rows: [
                            ["LISTENING", Security.ports.length + " · " + Security.exposed + " EXPOSED", Security.exposed > 0],
                            ["ESTABLISHED", Security.connectionCount + " · " + Security.connections.length + " PROCS", false],
                            ["ODD PORTS", String(Security.connections.filter(c => c.unusual).length), Security.connections.some(c => c.unusual)]
                        ]
                    }
                }

                // what listens here, exposed first; loopback-only last
                HudTable {
                    width: parent.width
                    title: "LISTENING"
                    sign: Theme.sign.network
                    columns: [{ head: "PORT", w: 1.2 }, { head: "PROTO", w: 0.9 }, { head: "PROCESS", w: 2.4 }, { head: "BOUND", w: 1.5, right: true }]
                    rows: Security.ports.slice(0, 5).map(p => ({
                        cells: [":" + p.port, p.proto, (p.proc || "system").toUpperCase(), p.ephemeral ? "CLIENT" : p.scope === "EXPOSED" ? "NETWORK" : p.scope === "LINK" ? "LINK-LOCAL" : "THIS MACHINE"],
                        flag: Security.newListeners.some(n => n.port === p.port && n.proc === p.proc) ? "ALERT" : p.scope === "EXPOSED" && !p.ephemeral
                    }))
                    empty: "NOTHING LISTENING"
                }

                // who talks out, busiest first (TCP only: QUIC traffic is not counted); destinations hidden in privacy
                // mode; NEW counts addresses the process had not talked to when the shell started
                HudTable {
                    width: parent.width
                    title: "CONNECTIONS"
                    sign: Theme.sign.network
                    columns: [{ head: "PROCESS", w: 1.7 }, { head: "↓ IN", w: 1.1, right: true }, { head: "↑ OUT", w: 1.1, right: true }, { head: "TO", w: 2.7 }, { head: "NEW", w: 0.6, right: true }, { head: "NET", w: 1, right: true }]
                    rows: Security.connections.slice(0, 5).map(c => ({
                        cells: [c.proc.toUpperCase(), c.rx >= 1 ? Sensors.bytes(c.rx) : "--", c.tx >= 1 ? Sensors.bytes(c.tx) : "--", Redact.mask(c.remotes[0] + (c.remotes.length > 1 ? " +" + (c.remotes.length - 1) : "")), c.fresh > 0 ? String(c.fresh) : "", c.lan ? "LAN" : "INTERNET"],
                        flag: c.unusual
                    }))
                    empty: "NO OPEN CONNECTIONS"
                }
            }

            HudPanel {
                shown: root.shown
                width: parent.width
                title: "DEV"
                note: Worktrees.ready ? Worktrees.repos.length + " PENDING" + (dev.risky ? " · " + dev.risky + " AT RISK" : "") + " · " + Worktrees.scanned + " REPOS" : ""
                tag: Worktrees.ready ? "" : "SCANNING"
                sign: Theme.sign.dev

                DevHud {
                    id: dev
                    width: parent.width
                }
            }
        }
    }
}
