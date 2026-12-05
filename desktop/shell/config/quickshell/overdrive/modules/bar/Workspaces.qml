// Numbered workspace cells, filled when focused, red dot when urgent. While a special workspace is open
// on this screen the numbers slide out and a strip naming it slides in; clicking the strip closes it.
import QtQuick
import Quickshell.Hyprland
import qs.components
import qs.services
import qs.theme

Plate {
    id: root

    property var barScreen: null
    readonly property string special: barScreen ? (Hypr.special[barScreen.name] || "") : ""
    readonly property bool inSpecial: special !== ""
    // kept after it closes, so the strip still has its name while it slides out
    property string shownSpecial: ""
    onSpecialChanged: if (special !== "") shownSpecial = special

    readonly property var specialWs: Hyprland.workspaces.values.find(w => w.name === "special:" + shownSpecial) ?? null
    readonly property var monitor: barScreen ? Hyprland.monitorFor(barScreen) : null

    // icons for the special workspaces in hypr/user/toggles.json; anything else gets the diamond
    readonly property var glyphs: ({
        communication: "󰭹",
        music: "󰝚",
        todo: "󰄲",
        sysmon: "󰍛"
    })

    pad: 8

    Item {
        id: stage

        anchors.verticalCenter: parent.verticalCenter
        width: root.inSpecial ? specialFace.implicitWidth : cells.implicitWidth
        height: 24
        clip: true

        Behavior on width { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }

        Row {
            id: cells

            y: root.inSpecial ? -stage.height : 0
            opacity: root.inSpecial ? 0 : 1
            spacing: 8

            Behavior on y { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }
            Behavior on opacity { NumberAnimation { duration: 180 } }

            Repeater {
                model: {
                    let max = 5;
                    for (const w of Hyprland.workspaces.values)
                        if (w.id > max && w.id < 100)
                            max = w.id;
                    return Array.from({ length: max }, (_, i) => i + 1);
                }

                Item {
                    id: cell

                    required property int modelData
                    readonly property var ws: Hyprland.workspaces.values.find(w => w.id === modelData) ?? null
                    readonly property bool focused: ws !== null && ws.focused
                    readonly property bool occupied: ws !== null && ws.toplevels.values.length > 0

                    width: 30
                    height: 24

                    Rectangle {
                        anchors.fill: parent
                        color: cell.focused ? Theme.accent : "transparent"
                        border.color: cell.focused ? Theme.accent : Theme.line
                        border.width: 1
                    }

                    Text {
                        anchors.centerIn: parent
                        text: String(cell.modelData).padStart(2, "0")
                        color: cell.focused ? Theme.bg : cell.occupied ? Theme.muted : Theme.dim
                        font.family: Theme.ui
                        font.pixelSize: 13
                        font.bold: true
                    }

                    Rectangle {
                        visible: cell.ws !== null && cell.ws.urgent
                        anchors.right: parent.right
                        anchors.top: parent.top
                        width: 5
                        height: 5
                        color: Theme.alert
                    }

                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: Hypr.focusWorkspace(cell.modelData)
                    }
                }
            }
        }

        Row {
            id: specialFace

            y: root.inSpecial ? 0 : stage.height
            opacity: root.inSpecial ? 1 : 0
            height: stage.height
            spacing: 8

            Behavior on y { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }
            Behavior on opacity { NumberAnimation { duration: 180 } }

            // hatched block marking the overlay, with the workspace's icon on it
            Item {
                width: 30
                height: parent.height

                Rectangle {
                    anchors.fill: parent
                    color: Qt.alpha(Theme.accent, 0.16)
                    border.color: Theme.accent
                }

                Hatch {
                    anchors.fill: parent
                    anchors.margins: 1
                    stripe: Qt.alpha(Theme.accent, 0.35)
                    gap: 5
                }

                Text {
                    anchors.centerIn: parent
                    text: root.glyphs[root.shownSpecial] || "◆"
                    color: Theme.bright
                    font.family: Theme.icon
                    font.pixelSize: 14
                }
            }

            Key {
                text: root.shownSpecial.toUpperCase()
                color: Theme.accentHi
            }

            Value {
                text: root.specialWs ? root.specialWs.toplevels.values.length : 0
                color: Theme.fg
                font.pixelSize: 12
            }

            // the workspace underneath, which comes back when this closes
            Key {
                text: "↩ " + (root.monitor && root.monitor.activeWorkspace ? String(root.monitor.activeWorkspace.id).padStart(2, "0") : "--")
                color: Theme.dim
                font.letterSpacing: 1
            }
        }

        MouseArea {
            anchors.fill: parent
            enabled: root.inSpecial
            cursorShape: Qt.PointingHandCursor
            onClicked: Hypr.toggleSpecial(root.special)
        }
    }
}
