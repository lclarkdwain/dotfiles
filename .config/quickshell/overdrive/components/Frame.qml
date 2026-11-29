// Chamfered panel with a title row and accent rule, for drop-down panels and popups
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property alias headerRight: header.data
    property string title: ""
    property string subtitle: ""
    property int cut: 16

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: Theme.bg
            strokeColor: Theme.accentSoft
            strokeWidth: 1
            startX: 0
            startY: 0
            PathLine { x: root.width - root.cut; y: 0 }
            PathLine { x: root.width; y: root.cut }
            PathLine { x: root.width; y: root.height }
            PathLine { x: root.cut; y: root.height }
            PathLine { x: 0; y: root.height - root.cut }
            PathLine { x: 0; y: 0 }
        }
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
