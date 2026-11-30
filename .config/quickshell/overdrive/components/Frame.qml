// Chamfered panel with a title row and corner ticks, for drop-downs and popups
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property alias headerRight: header.data
    property string title: ""
    property string subtitle: ""
    property int cut: 16

    Chamfer {
        anchors.fill: parent
        topRight: root.cut
        bottomLeft: root.cut
        fill: Theme.bg
        stroke: Theme.line
    }

    Ticks {
        anchors.fill: parent
        size: 12
        bottomRight: false
    }

    Row {
        x: 16
        y: 14
        spacing: 10

        Text {
            id: titleText
            text: root.title
            color: Theme.head
            font.family: Theme.text
            font.pixelSize: 18
            font.bold: true
            font.letterSpacing: 2
        }

        Text {
            visible: root.subtitle !== ""
            text: "// " + root.subtitle
            color: Theme.glitch
            font.family: Theme.mono
            font.pixelSize: 12
            font.letterSpacing: 1
            anchors.baseline: titleText.baseline
        }
    }

    Row {
        id: header
        anchors.right: parent.right
        anchors.rightMargin: 22
        anchors.top: parent.top
        anchors.topMargin: 14
        spacing: 8
    }

    Item {
        id: body
        anchors.fill: parent
        anchors.topMargin: 50
        anchors.leftMargin: 16
        anchors.rightMargin: 16
        anchors.bottomMargin: 14
    }
}
