// Small boxed status tag, filled when on
import QtQuick
import qs.theme

Rectangle {
    id: root

    property alias text: label.text
    property bool on: false

    width: label.implicitWidth + 8
    height: 14
    color: on ? Theme.accent : "transparent"
    border.color: on ? Theme.accent : Theme.dim

    Text {
        id: label
        anchors.centerIn: parent
        color: root.on ? Theme.bg : Theme.dim
        font.family: Theme.ui
        font.pixelSize: 9
        font.bold: true
        font.letterSpacing: 1
    }
}
