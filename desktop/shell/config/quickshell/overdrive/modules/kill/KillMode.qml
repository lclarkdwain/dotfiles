// Kill mode: every window on the focused screen in a red Draft frame, its class and PID in the header; click one
// twice to force-kill its process
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    // windows on the focused screen, bottom to top: { address, x, y, w, h, cls, title, pid }
    property var windows: []
    property string screenName: ""
    property string armed: ""
    onArmedChanged: if (armed !== "") Sounds.play("armed")

    function parse(text) {
        const [monitorsJson, clientsJson] = text.split("\u001e");
        const monitor = JSON.parse(monitorsJson).find(m => m.focused);
        if (!monitor)
            return;
        const visible = c => c.monitor === monitor.id && c.mapped && !c.hidden && (c.workspace.id === monitor.activeWorkspace.id || c.workspace.name === monitor.specialWorkspace.name);
        // tiled first, then floating, then the special workspace, which draws over both
        const rank = c => (c.workspace.name === monitor.specialWorkspace.name ? 2 : 0) + (c.floating ? 1 : 0);
        root.screenName = monitor.name;
        root.windows = JSON.parse(clientsJson).filter(visible).sort((a, b) => rank(a) - rank(b)).map(c => ({
                    address: c.address,
                    x: c.at[0] - monitor.x,
                    y: c.at[1] - monitor.y,
                    w: c.size[0],
                    h: c.size[1],
                    cls: (c.class || c.initialClass || "window").toUpperCase(),
                    title: c.title || "",
                    pid: c.pid
                }));
    }

    function kill(win) {
        if (win.pid > 1)
            Quickshell.execDetached(["kill", "-KILL", String(win.pid)]);
        Panels.close();
    }

    ShellAction {
        name: "kill"
        description: "Toggle kill mode: click a window twice to force-kill it"
        onTriggered: Panels.toggle("kill")
    }

    Process {
        id: query
        command: ["sh", "-c", "hyprctl -j monitors; printf '\\036'; hyprctl -j clients"]
        stdout: StdioCollector {
            onStreamFinished: root.parse(text)
        }
    }

    PanelOverlay {
        id: win

        name: "kill"
        exclusiveKeys: true
        screen: Quickshell.screens.find(s => s.name === root.screenName) ?? null
        // under the blur rule's ignore_alpha of 0.3, so the windows stay sharp enough to see what you kill
        backdrop: Qt.alpha(Theme.crust, 0.25)
        frame: banner

        onWantedChanged: {
            root.armed = "";
            if (wanted)
                query.running = true;
        }

        Repeater {
            model: root.windows

            Item {
                id: target

                required property var modelData
                readonly property bool hot: area.containsMouse
                readonly property bool armed: root.armed === modelData.address

                x: modelData.x
                y: modelData.y
                width: modelData.w
                height: modelData.h

                Rectangle {
                    anchors.fill: parent
                    color: target.armed ? Qt.alpha(Theme.alert, 0.22) : target.hot ? Qt.alpha(Theme.alert, 0.1) : "transparent"
                }

                Draft {
                    anchors.fill: parent
                    anchors.margins: Tokens.s3
                    shown: win.wanted
                    tvOff: true
                    fill: 0
                    title: target.modelData.cls
                    tag: "PID " + target.modelData.pid
                    sign: Theme.alert
                }

                Hatch {
                    visible: target.armed
                    x: Tokens.s6
                    y: parent.height - Tokens.px(30)
                    width: parent.width - 2 * Tokens.s6
                    height: 10
                    gap: 7
                    lineWidth: 2
                    stripe: Theme.alert
                }

                Column {
                    anchors.centerIn: parent
                    visible: target.hot || target.armed
                    spacing: Tokens.s2

                    Txt {
                        anchors.horizontalCenter: parent.horizontalCenter
                        role: "value"
                        font.pixelSize: Tokens.px(24)
                        font.letterSpacing: 3
                        text: target.armed ? "CLICK AGAIN TO FORCE-KILL" : "CLICK TO ARM"
                        color: Theme.alert
                    }
                    Txt {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.min(implicitWidth, target.width - 40)
                        elide: Text.ElideRight
                        role: "caption"
                        text: target.armed ? "ENDS PROCESS " + target.modelData.pid + " AND EVERY WINDOW IT OWNS" : Redact.mask(target.modelData.title)
                        color: Theme.bright
                    }
                }

                MouseArea {
                    id: area
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.CrossCursor
                    onClicked: {
                        if (target.armed)
                            root.kill(target.modelData);
                        else
                            root.armed = target.modelData.address;
                    }
                }
            }
        }

        Draft {
            id: banner
            anchors.horizontalCenter: parent.horizontalCenter
            y: 56
            width: Tokens.px(440)
            height: head + pad * 0.6 + hint.implicitHeight + pad
            shown: win.wanted
            tvOff: true
            title: "KILL MODE"
            tag: "ESC CANCELS"
            sign: Theme.alert

            Txt {
                id: hint
                role: "caption"
                text: "CLICK A WINDOW TWICE TO FORCE-KILL IT"
                color: Theme.bright
            }
        }
    }
}
