// Chamfered panel with a title row and accent rule, for drop-down panels and popups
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
        stroke: Theme.accentSoft
    }

    Rectangle {
        width: parent.width - root.cut
        height: 2
        color: Theme.accent
    }

    Row {
        x: 16
        y: 14
        spacing: 10

        Text {
            id: titleText
            text: root.title
            color: Theme.fg
            font.family: Theme.ui
            font.pixelSize: 18
            font.bold: true
            font.letterSpacing: 2
        }

        Text {
            text: root.subtitle
            color: Theme.dim
            font.family: Theme.ui
            font.pixelSize: 12
            font.bold: true
            font.letterSpacing: 2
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
