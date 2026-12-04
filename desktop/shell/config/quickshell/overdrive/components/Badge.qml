// Small boxed status tag; lit in the accent when on
import QtQuick
import qs.theme

Rectangle {
    id: root

    property alias text: label.text
    property bool on: false

    width: label.implicitWidth + 10
    height: 16
    color: "transparent"
    border.color: on ? Theme.accent : Theme.line

    Neon {
        anchors.fill: parent
        lit: root.on
        color: Theme.accent
        dimmed: 1

        Text {
            id: label
            anchors.centerIn: parent
            color: root.on ? Theme.accent : Theme.muted
            font.family: Theme.mono
            font.pixelSize: 10
            font.letterSpacing: 1
        }
    }
}
