// Row of tab plates; the current one is filled. Emits picked(index).
import QtQuick
import qs.theme

Row {
    id: root

    property var labels: []
    property int current: 0
    signal picked(int index)

    spacing: 4

    Repeater {
        model: root.labels

        Rectangle {
            id: tab

            required property string modelData
            required property int index
            readonly property bool active: index === root.current

            width: label.implicitWidth + 22
            height: 22
            color: active ? Theme.accent : area.containsMouse ? Qt.alpha(Theme.accent, 0.15) : "transparent"
            border.color: active ? Theme.accent : Theme.line

            Text {
                id: label
                anchors.centerIn: parent
                text: (tab.index + 1) + "  " + tab.modelData
                color: tab.active ? Theme.bg : Theme.muted
                font.family: Theme.ui
                font.pixelSize: 11
                font.bold: true
                font.letterSpacing: 2
            }

            MouseArea {
                id: area
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.picked(tab.index)
            }
        }
    }
}
