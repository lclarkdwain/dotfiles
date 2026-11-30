// Bar plate: a hairline Chamfer cut at two corners with a corner tick in its edge colour; children sit
// in a centred row. Interactive plates outline on hover and report clicks and wheel turns.
import QtQuick
import qs.theme

Item {
    id: plate

    default property alias content: items.data
    property int pad: 12
    property int cut: 9
    property color fill: Theme.plate
    property color stroke: Theme.line
    property color edge: Theme.accent
    property bool interactive: false
    readonly property bool hovered: pointer.hovered

    signal clicked(var mouse)
    signal wheeled(var wheel)

    implicitWidth: items.implicitWidth + 2 * pad
    implicitHeight: 36

    Chamfer {
        anchors.fill: parent
        topRight: plate.cut
        bottomLeft: plate.cut
        fill: plate.fill
        stroke: plate.interactive && plate.hovered ? Theme.accentSoft : plate.stroke
    }

    Ticks {
        anchors.fill: parent
        size: 7
        bottomRight: false
        color: plate.edge
    }

    Row {
        id: items
        anchors.centerIn: parent
        spacing: 8
    }

    HoverHandler { id: pointer }

    MouseArea {
        anchors.fill: parent
        enabled: plate.interactive
        acceptedButtons: Qt.AllButtons
        cursorShape: Qt.PointingHandCursor
        onClicked: m => plate.clicked(m)
        onWheel: w => plate.wheeled(w)
    }
}
