// Desktop HUD on an empty workspace, click-through; one panel per subject. Left: SYSTEM (sensors), then
// SECURITY (posture, auth events). Right: NETWORK (listening in, connections out), then DEV (worktrees).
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
    readonly property bool shown: Config.desktop.hud && (!monitor || !monitor.activeWorkspace || monitor.activeWorkspace.toplevels.values.length === 0)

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
    onShownChanged: syncViewer()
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

    // { label, value, level }: level OK, WARN or ALERT is scored; INFO and "--" (not known yet) are not
    readonly property var posture: [
        {
            label: "FIREWALL",
            value: !Security.postureReady ? "" : Security.firewall ? Security.firewall.toUpperCase() + " ACTIVE" : "NONE RUNNING",
            level: !Security.postureReady ? "--" : Security.firewall ? "OK" : "ALERT"
        },
        {
            label: "SSH SERVER",
            value: !Security.postureReady ? "" : Security.sshd ? "LISTENING" : "OFF",
            level: !Security.postureReady ? "--" : Security.sshd ? "WARN" : "OK"
        },
        {
            label: "EXPOSED PORTS",
            value: Security.exposed > 0 ? Security.exposed + " ON THE NETWORK" : "NONE",
            level: Security.exposed > 0 ? "WARN" : "OK"
        },
        {
            label: "CVES",
            value: !Security.auditInstalled ? "ARCH-AUDIT NOT INSTALLED" : !Security.auditReady ? "CHECKING" : Security.vulnerable === 0 ? "NONE KNOWN" : Security.vulnerable + " PKGS  //  " + Security.fixable + " FIXABLE",
            level: !Security.auditInstalled ? "INFO" : !Security.auditReady ? "--" : Security.fixable > 0 ? "ALERT" : Security.vulnerable > 0 ? "WARN" : "OK"
        },
        {
            label: "UPDATES",
            value: Updates.total > 0 ? Updates.total + " PENDING" : "UP TO DATE",
            level: Updates.total > 0 ? "WARN" : "OK"
        },
        {
            label: "FAILED UNITS",
            value: !Security.postureReady ? "" : Security.failedUnits > 0 ? String(Security.failedUnits) : "NONE",
            level: !Security.postureReady ? "--" : Security.failedUnits > 0 ? "ALERT" : "OK"
        },
        {
            label: "AUTO-LOCK",
            value: Toggles.keepAwake ? "HELD OFF BY KEEP-AWAKE" : "ARMED",
            level: Toggles.keepAwake ? "WARN" : "OK"
        },
        {
            label: "VPN",
            value: Vpn.active ? Vpn.active.name.toUpperCase() : "OFF",
            level: "INFO"
        }
    ]
    readonly property var scored: posture.filter(p => p.level === "OK" || p.level === "WARN" || p.level === "ALERT")
    readonly property int okCount: scored.filter(p => p.level === "OK").length

    // { label, value, detail, load (0..100 for the meter, -1 for none), hot }
    readonly property var sensors: [
        { label: "CPU", value: SysStats.cpu + "%", detail: SysStats.cpuTemp + "°C", load: SysStats.cpu, hot: SysStats.cpu > 85 || SysStats.cpuTemp > 85 },
        {
            label: "GPU",
            // awake but not polled: reading it would keep a card that may sleep from sleeping
            value: !Gpu.present ? "--" : Gpu.sleeping ? "ASLEEP" : Gpu.polling ? Gpu.load + "%" : "AWAKE",
            detail: Gpu.polling ? Gpu.temp + "°C" : "",
            load: Gpu.polling ? Gpu.load : -1,
            hot: Gpu.temp > 85
        },
        { label: "LOAD", value: Sensors.load.map(l => l.toFixed(2)).join("  "), detail: "1  5  15 MIN", load: -1, hot: false },
        { label: "DISK", value: "↓ " + Sensors.bytes(Sensors.readRate) + "   ↑ " + Sensors.bytes(Sensors.writeRate), detail: Sensors.ssdTemp ? "SSD " + Sensors.ssdTemp + "°C" : "", load: -1, hot: Sensors.ssdTemp > 70 },
        {
            label: "POWER",
            // on AC with no current flowing: full, or held below full by a charge limit
            value: !Battery.present ? "AC" : Battery.rate < 0.1 ? (Battery.charging ? "ON AC  //  HOLDING " + Battery.percent + "%" : "IDLE") : Battery.rate.toFixed(1) + " W  " + (Battery.charging ? "CHARGING" : "DRAWING"),
            detail: !Battery.present ? "" : (Battery.timeLeft > 0 ? Battery.duration(Battery.timeLeft) + "  " : "") + (Battery.health > 0 ? "HEALTH " + Battery.health + "%" : ""),
            load: -1,
            hot: Battery.low
        }
    ]

    function levelColor(level) {
        return level === "OK" ? Theme.accent : level === "WARN" ? Theme.warn : level === "ALERT" ? Theme.alert : Theme.dim;
    }

    screen: modelData
    visible: shown || content.opacity > 0
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-desktop-hud"
    mask: Region {}

    // a titled box: label and tag over a glowing slanted rule, then a framed body
    component Section: Column {
        id: section

        default property alias body: inner.data
        property string title: ""
        property string tag: ""
        property color tagColor: Theme.accent
        // space between the rows, or between SubBoxes
        property int gap: 5

        spacing: 0

        Item {
            width: section.width
            height: 30

            Text {
                x: 4
                text: section.title
                color: Theme.fg
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 2
                style: Text.Outline
                styleColor: Qt.alpha(Theme.bg, 0.85)
            }

            Text {
                anchors.right: parent.right
                anchors.rightMargin: 4
                text: section.tag
                color: section.tagColor
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 2
                style: Text.Outline
                styleColor: Qt.alpha(Theme.bg, 0.85)
            }

            // slanted rule with a soft glow
            Canvas {
                y: 14
                width: parent.width
                height: 16
                onPaint: {
                    const c = getContext("2d");
                    c.reset();
                    const a = Theme.accent;
                    for (const [w, alpha] of [[7, 0.1], [3, 0.3], [1.2, 1]]) {
                        const g = c.createLinearGradient(0, 0, width, 0);
                        g.addColorStop(0, Qt.rgba(a.r, a.g, a.b, alpha));
                        g.addColorStop(0.7, Qt.rgba(a.r, a.g, a.b, alpha * 0.6));
                        g.addColorStop(1, Qt.rgba(a.r, a.g, a.b, 0));
                        c.strokeStyle = g;
                        c.lineWidth = w;
                        c.beginPath();
                        c.moveTo(0, 3);
                        c.lineTo(width, 11);
                        c.stroke();
                    }
                }
            }
        }

        Rectangle {
            width: section.width
            height: inner.implicitHeight + 24
            color: Qt.alpha(Theme.bg, 0.72)
            border.color: Qt.alpha(Theme.accent, 0.5)

            Rectangle {
                width: parent.width
                height: 2
                color: Theme.accent
                opacity: 0.8
            }

            Column {
                id: inner
                x: 12
                y: 12
                width: parent.width - 24
                spacing: section.gap
            }
        }
    }

    // one part of a panel in its own lighter box, headed by a glyph and a label
    component SubBox: Rectangle {
        id: box

        default property alias body: boxBody.data
        property string glyph: "◆"
        property string label: ""

        width: parent ? parent.width : 0
        height: boxBody.implicitHeight + 18
        color: Qt.alpha(Theme.surface, 0.55)
        border.color: Qt.alpha(Theme.accent, 0.28)

        Column {
            id: boxBody
            x: 10
            y: 9
            width: parent.width - 20
            spacing: 5

            Row {
                spacing: 8

                Text {
                    text: box.glyph
                    color: Theme.accentHi
                    font.family: Theme.mono
                    font.pixelSize: 12
                }

                Key {
                    text: box.label
                    color: Theme.fg
                    font.pixelSize: 11
                }
            }
        }
    }

    // fixed-width status chip
    component Status: Rectangle {
        id: chip

        property string level: "--"

        width: 50
        height: 16
        color: Qt.alpha(root.levelColor(level), 0.14)
        border.color: root.levelColor(level)

        Text {
            anchors.centerIn: parent
            text: chip.level
            color: root.levelColor(chip.level)
            font.family: Theme.mono
            font.pixelSize: 9
            font.bold: true
            font.letterSpacing: 1
        }
    }

    // one line of a table: mono cells at fixed x positions
    component Cell: Text {
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        elide: Text.ElideRight
        color: Theme.fg
        font.family: Theme.mono
        font.pixelSize: 11
    }

    Item {
        id: content

        anchors.fill: parent
        opacity: root.shown ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }

        // ---- left: the machine, then whether it is safe
        Column {
            x: 28
            y: 92
            width: 540
            spacing: 18

            Section {
                width: parent.width
                title: "SYSTEM  //  SENSORS"
                tag: SysStats.mem + "% MEM  //  UP " + Sensors.uptime.toUpperCase()

                Repeater {
                    model: root.sensors

                    Item {
                        id: sensor

                        required property var modelData

                        width: parent.width
                        height: 22

                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: sensor.modelData.label
                            color: Theme.muted
                            font.family: Theme.ui
                            font.pixelSize: 13
                            font.bold: true
                            font.letterSpacing: 2
                        }

                        Seg {
                            x: 70
                            anchors.verticalCenter: parent.verticalCenter
                            visible: sensor.modelData.load >= 0
                            count: 12
                            value: Math.max(0, sensor.modelData.load)
                            hot: sensor.modelData.hot
                        }

                        Cell {
                            x: sensor.modelData.load >= 0 ? 164 : 70
                            width: parent.width - x - 130
                            text: sensor.modelData.value
                            color: sensor.modelData.hot ? Theme.alert : Theme.fg
                            font.bold: true
                        }

                        Cell {
                            anchors.right: parent.right
                            text: sensor.modelData.detail
                            color: sensor.modelData.hot ? Theme.alert : Theme.dim
                        }
                    }
                }
            }

            Section {
                id: security

                readonly property int failures: Security.auth.filter(a => a.failed).length

                width: parent.width
                title: "SECURITY  //  HOST"
                gap: 8
                tag: root.scored.length ? root.okCount + " / " + root.scored.length + " OK" + (failures > 0 ? "  //  " + failures + " FAILED AUTH" : "") : "SCANNING"
                tagColor: failures > 0 || root.scored.some(p => p.level === "ALERT") ? Theme.alert : root.okCount === root.scored.length ? Theme.accent : Theme.warn

                // posture: how the machine is set up
                SubBox {
                    glyph: "◆"
                    label: "POSTURE  //  FIREWALL, EXPOSURE, PATCHES"

                    Repeater {
                        model: root.posture

                        Item {
                            required property var modelData

                            width: parent.width
                            height: 22

                            Status {
                                anchors.verticalCenter: parent.verticalCenter
                                level: parent.modelData.level
                            }

                            Text {
                                x: 64
                                anchors.verticalCenter: parent.verticalCenter
                                text: parent.modelData.label
                                color: Theme.muted
                                font.family: Theme.ui
                                font.pixelSize: 13
                                font.bold: true
                                font.letterSpacing: 2
                            }

                            Text {
                                x: 220
                                width: parent.width - 220
                                anchors.verticalCenter: parent.verticalCenter
                                elide: Text.ElideRight
                                text: parent.modelData.value
                                color: parent.modelData.level === "ALERT" ? Theme.alert : parent.modelData.level === "WARN" ? Theme.warn : Theme.fg
                                font.family: Theme.mono
                                font.pixelSize: 12
                                font.bold: true
                            }
                        }
                    }
                }

                // auth: who asked for privileges, newest last
                SubBox {
                    glyph: "◆"
                    label: "AUTH  //  SUDO, POLKIT, LOGIN, SSH"

                    Repeater {
                        model: Security.auth.slice(-8)

                        Item {
                            id: event

                            required property var modelData
                            required property int index

                            width: parent.width
                            height: 18
                            opacity: 0.55 + 0.45 * (index + 1) / Math.min(8, Security.auth.length)

                            Cell { x: 0; width: 44; text: event.modelData.time; color: Theme.dim }
                            Cell { x: 50; width: 80; text: event.modelData.source; color: event.modelData.failed ? Theme.alert : Theme.accentHi; font.bold: true }
                            Cell { x: 136; width: parent.width - 136; text: event.modelData.text; color: event.modelData.failed ? Theme.alert : Theme.fg }
                        }
                    }

                    Note {
                        visible: Security.auth.length === 0
                        text: "NO RECENT AUTH EVENTS"
                    }
                }
            }

        }

        // ---- right: the outside world, then your work
        Column {
            anchors.right: parent.right
            anchors.rightMargin: 28
            y: 92
            width: 520
            spacing: 18

            Section {
                width: parent.width
                title: "NETWORK  //  TRAFFIC"
                gap: 8
                tag: "↓ " + Sensors.bytes(Sensors.rxRate) + "   ↑ " + Sensors.bytes(Sensors.txRate)

                // inbound: what listens on this machine
                SubBox {
                    glyph: "↘"
                    label: "IN  //  LISTENING  //  " + Security.ports.length + " OPEN, " + Security.exposed + " EXPOSED"

                    Repeater {
                        model: Security.ports.slice(0, 6)

                        Item {
                            id: port

                            required property var modelData

                            width: parent.width
                            height: 20

                            Cell { x: 0; width: 40; text: port.modelData.proto; color: Theme.dim }
                            Cell { x: 44; width: 70; text: ":" + port.modelData.port; color: Theme.bright; font.bold: true }
                            Cell { x: 118; width: 150; text: port.modelData.addr }
                            Cell { x: 272; width: 140; text: port.modelData.proc || "(system)"; color: port.modelData.proc ? Theme.fg : Theme.dim }
                            Cell {
                                anchors.right: parent.right
                                text: port.modelData.scope
                                color: port.modelData.scope === "EXPOSED" ? Theme.warn : Theme.dim
                                font.bold: true
                                font.letterSpacing: 1
                            }
                        }
                    }

                    Note {
                        visible: Security.ports.length > 6
                        text: "+" + (Security.ports.length - 6) + " MORE"
                    }

                    Note {
                        visible: Security.ports.length === 0
                        text: "NOTHING LISTENING"
                    }
                }

                // outbound: who this machine is talking to
                SubBox {
                    glyph: "↗"
                    label: "OUT  //  CONNECTIONS  //  " + Security.connectionCount + " FROM " + Security.connections.length + " PROCESSES"

                    Repeater {
                        model: Security.connections.slice(0, 6)

                        Item {
                            id: conn

                            required property var modelData

                            width: parent.width
                            height: 20

                            Cell { x: 0; width: 120; text: conn.modelData.proc; color: conn.modelData.proc === "(system)" ? Theme.dim : Theme.bright; font.bold: true }
                            Cell { x: 124; width: 34; text: "×" + conn.modelData.count; color: Theme.accentHi }
                            Cell {
                                x: 162
                                width: parent.width - 162 - 76
                                text: conn.modelData.remotes.slice(0, 2).join("   ") + (conn.modelData.remotes.length > 2 ? "  +" + (conn.modelData.remotes.length - 2) : "")
                            }
                            Cell {
                                anchors.right: parent.right
                                text: conn.modelData.unusual ? "ODD PORT" : conn.modelData.lan ? "LAN" : "WEB"
                                color: conn.modelData.unusual ? Theme.warn : Theme.dim
                                font.bold: true
                                font.letterSpacing: 1
                            }
                        }
                    }

                    Note {
                        visible: Security.connections.length > 6
                        text: "+" + (Security.connections.length - 6) + " MORE PROCESSES"
                    }

                    Note {
                        visible: Security.connections.length === 0
                        text: "NO OUTBOUND CONNECTIONS"
                    }
                }
            }

            Section {
                width: parent.width
                title: "DEV  //  WORKTREES"
                tag: Worktrees.ready ? Worktrees.repos.length + " PENDING  //  " + Worktrees.scanned + " REPOS" : "SCANNING"

                Repeater {
                    model: Worktrees.repos.slice(0, 6)

                    Item {
                        id: repo

                        required property var modelData

                        width: parent.width
                        height: 22

                        Text {
                            width: 170
                            anchors.verticalCenter: parent.verticalCenter
                            elide: Text.ElideRight
                            text: repo.modelData.name
                            color: Theme.bright
                            font.family: Theme.text
                            font.pixelSize: 13
                            font.weight: Font.DemiBold
                        }

                        Cell { x: 178; width: 150; text: repo.modelData.branch; color: Theme.accentHi }

                        Row {
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 12

                            Cell { visible: repo.modelData.changed > 0; text: "●" + repo.modelData.changed; color: Theme.warn }
                            Cell { visible: repo.modelData.ahead > 0; text: "↑" + repo.modelData.ahead; color: Theme.accentHi }
                            Cell { visible: repo.modelData.behind > 0; text: "↓" + repo.modelData.behind; color: Theme.muted }
                        }
                    }
                }

                Note {
                    visible: Worktrees.ready && Worktrees.repos.length === 0
                    text: Worktrees.scanned > 0 ? "ALL CLEAN  //  NOTHING UNCOMMITTED OR UNPUSHED" : "NO REPOS FOUND  //  SET dev.roots IN shell.json"
                }

                Note {
                    visible: Worktrees.repos.length > 6
                    text: "+" + (Worktrees.repos.length - 6) + " MORE"
                }

                Note {
                    text: "●  UNCOMMITTED    ↑  UNPUSHED    ↓  BEHIND LAST FETCH"
                    color: Qt.alpha(Theme.dim, 0.8)
                }
            }
        }
    }
}
