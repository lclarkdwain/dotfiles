// Tilted panel with corner ticks and a header; shows the given lines, newest last and brightest
import QtQuick
import qs.theme

Item {
    id: root

    property string title: ""
    property string tag: ""
    property var lines: []
    property real tilt: -8

    layer.enabled: true
    layer.smooth: true
    layer.samples: 4
    layer.textureSize: Qt.size(width * 2, height * 2)
    transform: Rotation {
        origin.x: root.width
        origin.y: root.height / 2
        axis { x: 0; y: 1; z: 0 }
        angle: root.tilt
    }

    // depth slabs toward the screen centre
    Repeater {
        model: 2

        Rectangle {
            required property int index
            x: -(index + 1) * 3
            y: (index + 1) * 2
            width: root.width
            height: root.height
            color: "transparent"
            border.color: Theme.accent
            opacity: 0.24 - index * 0.07
        }
    }

    Rectangle {
        anchors.fill: parent
        color: Qt.alpha(Theme.bg, 0.6)
        border.color: Theme.line
    }

    Repeater {
        model: 4

        Item {
            required property int index
            width: 14
            height: 14
            x: index % 2 ? root.width - width : 0
            y: index > 1 ? root.height - height : 0

            Rectangle { width: 14; height: 2; y: parent.index > 1 ? 12 : 0; color: Theme.accent }
            Rectangle { width: 2; height: 14; x: parent.index % 2 ? 12 : 0; color: Theme.accent }
        }
    }

    Rectangle {
        id: head
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 1
        height: 22
        color: Qt.alpha(Theme.surface, 0.8)

        Text {
            anchors.left: parent.left
            anchors.leftMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: root.title
            color: Theme.muted
            font.family: Theme.ui
            font.pixelSize: 13
            font.bold: true
            font.letterSpacing: 1
        }

        Text {
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: root.tag
            color: Theme.accent
            font.family: Theme.mono
            font.pixelSize: 11
        }
    }

    Column {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: head.bottom
        anchors.margins: 10
        spacing: 3

        Repeater {
            model: root.lines

            Text {
                required property string modelData
                required property int index
                width: parent.width
                elide: Text.ElideRight
                text: modelData
                color: index === root.lines.length - 1 ? Theme.fg : Theme.dim
                font.family: Theme.mono
                font.pixelSize: 11
            }
        }
    }
}
