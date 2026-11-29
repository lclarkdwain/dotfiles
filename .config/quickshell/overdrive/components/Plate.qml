// Chamfered plate: top-right and bottom-left corners cut, 2px accent edge on the left
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    default property alias content: row.data
    property int pad: 12
    property int cut: 9
    property color fill: Theme.plate
    property color stroke: Theme.line
    property color edge: Theme.accent
    property bool interactive: false
    readonly property alias hovered: hover.hovered

    signal clicked(var mouse)
    signal wheeled(var wheel)

    implicitWidth: row.implicitWidth + pad * 2
    implicitHeight: 36

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: root.fill
            strokeColor: hover.hovered && root.interactive ? Theme.accentSoft : root.stroke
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
        width: 2
        height: parent.height - root.cut
        color: root.edge
    }

    Row {
        id: row
        anchors.centerIn: parent
        spacing: 8
    }

    HoverHandler { id: hover }

    MouseArea {
        anchors.fill: parent
        enabled: root.interactive
        acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
        cursorShape: Qt.PointingHandCursor
        onClicked: m => root.clicked(m)
        onWheel: w => root.wheeled(w)
    }
}
