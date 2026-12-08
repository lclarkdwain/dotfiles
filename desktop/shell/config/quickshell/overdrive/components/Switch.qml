// On/off switch; a label beside it is optional, as rows carry their own
import QtQuick
import qs.theme

Row {
    id: root

    property string label: ""
    property bool on: false
    property color sign: Theme.accent
    signal toggled

    spacing: Tokens.s4
    opacity: enabled ? 1 : 0.4

    Txt {
        visible: root.label !== ""
        role: "label"
        text: root.label
        anchors.verticalCenter: parent.verticalCenter
    }

    Rectangle {
        width: Tokens.px(36)
        height: Tokens.px(18)
        color: "transparent"
        border.color: root.on ? root.sign : area.containsMouse && root.enabled ? Theme.dim : Theme.line
        anchors.verticalCenter: parent.verticalCenter

        Neon {
            x: root.on ? parent.width - width - 3 : 3
            y: 3
            width: Tokens.px(14)
            height: parent.height - 6
            lit: root.on
            color: root.sign
            dimmed: 1

            Behavior on x { NumberAnimation { duration: Tokens.snap; easing.type: Easing.OutCubic } }

            Rectangle {
                anchors.fill: parent
                color: root.on ? root.sign : Theme.dim
            }
        }

        MouseArea {
            id: area
            anchors.fill: parent
            hoverEnabled: true
            enabled: root.enabled
            cursorShape: Qt.PointingHandCursor
            onClicked: root.toggled()
        }
    }
}
