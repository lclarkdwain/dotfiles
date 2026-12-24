// Labelled on/off switch
import QtQuick
import qs.theme

Row {
    id: root

    property string label: ""
    property bool on: false
    signal toggled

    readonly property bool navigable: true
    Keys.onPressed: event => ring.key(event)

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
        FocusRing { id: ring; visible: root.activeFocus; onPressed: root.toggled() }

        width: 34
        height: 16
        color: "transparent"
        border.color: root.on ? Theme.accent : Theme.line

        Neon {
            x: root.on ? parent.width - width - 3 : 3
            y: 3
            width: 12
            height: 10
            lit: root.on
            color: Theme.accent
            dimmed: 1
            Behavior on x { NumberAnimation { duration: 140; easing.type: Easing.OutCubic } }

            Rectangle {
                anchors.fill: parent
                color: root.on ? Theme.accent : Theme.dim
            }
        }

        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: root.toggled()
        }
    }
}
