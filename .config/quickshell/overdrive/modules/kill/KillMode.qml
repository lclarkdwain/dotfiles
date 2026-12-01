// Kill mode: every window on the focused screen outlined in red; click one twice to force-kill its process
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
                    border.width: 2
                    border.color: Qt.alpha(Theme.alert, target.hot || target.armed ? 1 : 0.45)
                }

                // hazard band along the foot of an armed window
                Hatch {
                    visible: target.armed
                    x: 12
                    y: parent.height - 22
                    width: parent.width - 24
                    height: 10
                    gap: 7
                    lineWidth: 2
                    stripe: Theme.alert
                }

                // which window, top left
                Rectangle {
                    x: 10
                    y: 10
                    width: tag.implicitWidth + 14
                    height: 22
                    color: target.hot || target.armed ? Theme.alert : Qt.alpha(Theme.crust, 0.85)
                    border.color: Theme.alert

                    Text {
                        id: tag
                        anchors.centerIn: parent
                        text: target.modelData.cls + "  //  PID " + target.modelData.pid
                        color: target.hot || target.armed ? Theme.crust : Theme.alert
                        font.family: Theme.mono
                        font.pixelSize: 12
                        font.letterSpacing: 1
                    }
                }

                Neon {
                    anchors.centerIn: parent
                    width: prompt.implicitWidth
                    height: prompt.implicitHeight
                    visible: target.hot || target.armed
                    lit: target.hot && !target.armed
                    buzz: target.armed
                    color: Theme.alert
                    dimmed: 1

                    Column {
                        id: prompt
                        spacing: 6

                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: target.armed ? "CLICK AGAIN TO FORCE-KILL" : "CLICK TO ARM"
                            color: Theme.alert
                            font.family: Theme.text
                            font.pixelSize: 26
                            font.bold: true
                            font.letterSpacing: 3
                        }

                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            width: Math.min(implicitWidth, target.width - 40)
                            elide: Text.ElideRight
                            text: target.armed ? "ENDS PROCESS " + target.modelData.pid + ", AND EVERY WINDOW IT OWNS" : target.modelData.title
                            color: Theme.fg
                            font.family: Theme.mono
                            font.pixelSize: 12
                        }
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

        // what this mode is, top centre
        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 56
            width: banner.implicitWidth + 32
            height: 34
            color: Qt.alpha(Theme.crust, 0.92)
            border.color: Theme.alert

            Row {
                id: banner
                anchors.centerIn: parent
                spacing: 12

                Text {
                    text: "KILL MODE"
                    color: Theme.alert
                    font.family: Theme.text
                    font.pixelSize: 16
                    font.bold: true
                    font.letterSpacing: 3
                    anchors.verticalCenter: parent.verticalCenter
                }

                Text {
                    text: "// CLICK A WINDOW TWICE TO FORCE-KILL IT  //  ESC CANCELS"
                    color: Theme.fg
                    font.family: Theme.mono
                    font.pixelSize: 12
                    anchors.verticalCenter: parent.verticalCenter
                }
            }
        }
    }
}
