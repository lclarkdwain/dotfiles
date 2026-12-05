// Bar alert: glowing text in the alert colour behind a pulsing dot or an icon, for states like recording
import QtQuick
import qs.theme

Neon {
    id: root

    property alias text: label.text
    // a glyph in place of the pulsing dot
    property string icon: ""
    property color tone: Theme.alert

    lit: true
    color: tone
    glow: 0.9
    dimmed: 1
    implicitWidth: row.implicitWidth
    implicitHeight: row.implicitHeight
    width: implicitWidth
    height: implicitHeight

    Row {
        id: row
        spacing: 6

        Rectangle {
            visible: root.icon === ""
            width: 7
            height: 7
            radius: 3.5
            color: root.tone
            anchors.verticalCenter: parent.verticalCenter

            SequentialAnimation on opacity {
                loops: Animation.Infinite
                NumberAnimation { to: 0.2; duration: 600 }
                NumberAnimation { to: 1; duration: 600 }
            }
        }

        Text {
            visible: root.icon !== ""
            text: root.icon
            color: root.tone
            font.family: Theme.icon
            font.pixelSize: 14
            anchors.verticalCenter: parent.verticalCenter
        }

        Text {
            id: label
            color: root.tone
            font.family: Theme.mono
            font.pixelSize: 13
            font.letterSpacing: 1
            anchors.verticalCenter: parent.verticalCenter
        }
    }
}
