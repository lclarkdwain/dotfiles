// Numbered workspace cells; filled when focused, red dot when urgent
import QtQuick
import Quickshell.Hyprland
import qs.components
import qs.services
import qs.theme

Plate {
    pad: 8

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
            anchors.verticalCenter: parent.verticalCenter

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
