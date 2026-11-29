// Labelled on/off switch
import QtQuick
import qs.theme

Row {
    id: root

    property string label: ""
    property bool on: false
    signal toggled

    spacing: 8

    Text {
        text: root.label
        color: Theme.muted
        font.family: Theme.ui
        font.pixelSize: 12
        font.bold: true
        font.letterSpacing: 2
        anchors.verticalCenter: parent.verticalCenter
    }

    Rectangle {
        width: 34
        height: 16
        color: "transparent"
        border.color: root.on ? Theme.accent : Theme.dim

        Rectangle {
            x: root.on ? parent.width - width - 3 : 3
            y: 3
            width: 12
            height: 10
            color: root.on ? Theme.accent : Theme.dim
            Behavior on x { NumberAnimation { duration: 140; easing.type: Easing.OutCubic } }
        }

        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: root.toggled()
        }
    }
}
