// Desktop HUD on an empty workspace: live readouts and journal left, feed panels right; click-through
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

    // whether this HUD is in Telemetry's viewer count; shown can change before onCompleted runs, so sync from both
    property bool counted: false
    function syncViewer() {
        if (shown === counted)
            return;
        Telemetry.viewers += shown ? 1 : -1;
        counted = shown;
    }
    onShownChanged: syncViewer()
    Component.onCompleted: syncViewer()
    Component.onDestruction: if (counted) Telemetry.viewers -= 1

    screen: modelData
    visible: shown || content.opacity > 0
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-hud"
    mask: Region {}

    Item {
        id: content

        anchors.fill: parent
        opacity: root.shown ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }

        Item {
            id: left

            x: 28
            y: 70
            width: 560
            height: 470

            Text {
                x: 4
                text: "SYSTEM  //  " + Telemetry.host.toUpperCase() + "  //  LIVE"
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 2
            }

            // slanted rule with a soft glow
            Canvas {
                y: 14
                width: left.width
                height: 18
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
                        c.moveTo(0, 4);
                        c.lineTo(width, 13);
                        c.stroke();
                    }
                }
            }

            Rectangle {
                id: journal

                y: 34
                width: 330
                height: 300
                clip: true
                color: Qt.alpha(Theme.bg, 0.7)
                border.color: Qt.alpha(Theme.accent, 0.55)

                Rectangle {
                    width: parent.width
                    height: 2
                    color: Theme.accent
                    opacity: 0.8
                }

                Column {
                    x: 10
                    y: 10
                    width: parent.width - 20
                    spacing: 2

                    Repeater {
                        model: Telemetry.journal

                        Text {
                            required property string modelData
                            required property int index
                            width: parent.width
                            elide: Text.ElideRight
                            text: modelData
                            color: index === Telemetry.journal.length - 1 ? Theme.fg : Qt.alpha(Theme.accent, 0.45 + 0.5 * index / Math.max(1, Telemetry.journal.length))
                            font.family: Theme.mono
                            font.pixelSize: 11
                        }
                    }
                }
            }

            Column {
                x: journal.width + 16
                y: journal.y + 4
                spacing: 6

                Repeater {
                    model: [
                        { key: "CPU", value: () => SysStats.cpu, hot: () => SysStats.cpu > 85 },
                        { key: "MEM", value: () => SysStats.mem, hot: () => SysStats.mem > 85 },
                        { key: "BAT", value: () => Battery.present ? Battery.percent : "--", hot: () => Battery.low },
                        { key: "DSK", value: () => Telemetry.disk, hot: () => Telemetry.disk > 90 }
                    ]

                    Row {
                        required property var modelData
                        spacing: 7

                        Rectangle {
                            width: 8
                            height: 8
                            anchors.verticalCenter: parent.verticalCenter
                            color: "transparent"
                            border.color: parent.modelData.hot() ? Theme.alert : Theme.accent
                        }

                        Text {
                            width: 30
                            text: parent.modelData.key
                            color: Theme.muted
                            font.family: Theme.ui
                            font.pixelSize: 13
                            font.bold: true
                        }

                        Text {
                            text: String(parent.modelData.value()).padStart(3, " ") + (parent.modelData.key === "BAT" && Battery.charging ? " +" : "")
                            color: parent.modelData.hot() ? Theme.alert : Theme.fg
                            font.family: Theme.mono
                            font.pixelSize: 13
                            font.bold: true
                        }
                    }
                }
            }

            Column {
                x: 6
                y: journal.y + journal.height + 8
                spacing: 3

                Note { text: "UPTIME  " + Telemetry.uptime }
                Note { text: "KERNEL  " + Telemetry.kernel }
            }

            // wires from the journal box to the tag
            Canvas {
                anchors.fill: parent
                onPaint: {
                    const c = getContext("2d");
                    c.reset();
                    c.strokeStyle = Qt.alpha(Theme.accent, 0.55);
                    c.lineWidth = 1;
                    const bx = 150, by = journal.y + journal.height, tx = tag.x, ty = tag.y + tag.height / 2;
                    c.beginPath(); c.moveTo(bx, by); c.lineTo(tx, ty); c.stroke();
                    c.beginPath(); c.moveTo(bx + 26, by); c.lineTo(tx, ty - 10); c.stroke();
                    c.beginPath(); c.moveTo(journal.width, journal.y + 40); c.lineTo(journal.width, by + 40); c.lineTo(tx, ty + 6); c.stroke();
                }
            }

            Rectangle {
                id: tag

                x: 380
                y: 404
                width: 170
                height: 54
                color: Qt.alpha(Theme.accent, 0.88)

                Text {
                    x: 12
                    y: 6
                    text: Telemetry.user.toUpperCase()
                    color: Theme.bg
                    font.family: Theme.ui
                    font.pixelSize: 19
                    font.bold: true
                    font.letterSpacing: 2
                }

                Text {
                    x: 12
                    y: 30
                    text: "@ " + Telemetry.host.toUpperCase()
                    color: Theme.surface
                    font.family: Theme.ui
                    font.pixelSize: 12
                    font.bold: true
                    font.letterSpacing: 1
                }
            }
        }

        Column {
            anchors.right: parent.right
            anchors.rightMargin: 28
            anchors.top: parent.top
            anchors.topMargin: 74
            spacing: 14

            FeedPanel {
                width: 450
                height: 210
                title: "PROCESSES  //  TOP CPU"
                tag: "CPU   MEM"
                lines: Telemetry.processes
            }

            FeedPanel {
                width: 450
                height: 170
                title: "NETWORK  //  THROUGHPUT"
                tag: Net.name.toUpperCase().slice(0, 14)
                lines: Telemetry.network
            }

            FeedPanel {
                width: 450
                height: 190
                title: "STORAGE  //  MOUNTS"
                tag: Telemetry.disk + "% /"
                lines: Telemetry.storage
            }
        }
    }
}
