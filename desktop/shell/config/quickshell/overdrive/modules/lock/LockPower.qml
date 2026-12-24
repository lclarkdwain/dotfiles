// The lock's power keys: square icon keys, each needing a second press within 3s. The first press arms it red
// and spells out what the next press does.
import QtQuick
import Quickshell
import qs.services
import qs.theme

Row {
    id: root

    property bool preview: false
    property string armed: ""
    // standby is fine during an update; the other two would cut it off halfway
    readonly property bool blocked: Updates.running && armed !== "standby"

    spacing: 10
    layoutDirection: Qt.RightToLeft

    Timer {
        id: disarm
        interval: 3000
        onTriggered: root.armed = ""
    }

    Repeater {
        model: [["halt", "󰐥", "SHUT DOWN", ["systemctl", "poweroff"]], ["restart", "󰜉", "RESTART", ["systemctl", "reboot"]], ["standby", "󰤄", "STANDBY", ["systemctl", "suspend"]]]

        MouseArea {
            id: key
            required property var modelData
            readonly property bool on: root.armed === modelData[0]

            width: 46
            height: 46
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: {
                if (on && root.blocked)
                    disarm.restart();
                else if (on) {
                    root.armed = "";
                    if (!root.preview)
                        Quickshell.execDetached(modelData[3]);
                } else {
                    root.armed = modelData[0];
                    disarm.restart();
                }
            }

            Rectangle {
                anchors.fill: parent
                color: key.on ? Qt.alpha(Theme.alert, 0.22) : key.containsMouse ? Qt.alpha(Theme.accent, 0.1) : Qt.alpha(Theme.bg, 0.6)
                border.color: key.on ? Theme.alert : key.containsMouse ? Theme.accent : Qt.alpha(Theme.accent, 0.3)
                border.width: 1
            }
            // a cut corner, the drafting cross on it
            Rectangle { x: -4; y: 0; width: 9; height: 1; color: key.on ? Theme.alert : Theme.glitch }
            Rectangle { x: 0; y: -4; width: 1; height: 9; color: key.on ? Theme.alert : Theme.glitch }
            Text {
                anchors.centerIn: parent
                text: key.modelData[1]
                color: key.on ? Theme.alert : key.containsMouse ? Theme.accent : Theme.fgSoft
                font.family: Theme.icon
                font.pixelSize: 20
            }
            // its name under it on hover; armed, the warning sits to the left of the row
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: parent.height + 8
                visible: key.containsMouse && !key.on
                text: key.modelData[2]
                color: Theme.accent
                font.family: Theme.mono
                font.pixelSize: 10
                font.letterSpacing: 3
            }
        }
    }

    Column {
        anchors.verticalCenter: parent.verticalCenter
        visible: root.armed !== ""
        rightPadding: 8
        Text {
            anchors.right: parent.right
            text: root.blocked ? "UPDATE RUNNING" : "PRESS AGAIN"
            color: Theme.alert
            font.family: Theme.mono
            font.pixelSize: 11
            font.letterSpacing: 4
        }
        Text {
            anchors.right: parent.right
            text: (root.blocked ? "WAIT TO " : "TO ") + (({ halt: "SHUT DOWN", restart: "RESTART", standby: "STANDBY" })[root.armed] ?? "")
            color: Theme.alert
            font.family: Theme.text
            font.weight: Font.DemiBold
            font.pixelSize: 16
            font.letterSpacing: 3
        }
    }
}
