// Bar group on the bar's rail, led by a dim slash; children sit in a centred row. Interactive groups
// show corner brackets and light their slash in the edge colour on hover; a marked group is underlined.
import QtQuick
import qs.theme

Item {
    id: plate

    default property alias content: items.data
    property int pad: 10
    property color edge: Theme.accent
    property bool marked: false
    property bool slash: true
    property bool interactive: false
    readonly property bool hovered: pointer.hovered

    signal clicked(var mouse)
    signal wheeled(var wheel)

    implicitWidth: items.implicitWidth + 2 * pad
    implicitHeight: 36

    // centred in the 14px gap the bar leaves before each group
    Text {
        visible: plate.slash
        x: -7 - Math.round(width / 2)
        anchors.verticalCenter: parent.verticalCenter
        text: "/"
        color: plate.interactive && plate.hovered ? plate.edge : Theme.dim
        font.family: Theme.mono
        font.pixelSize: 15
    }

    Ticks {
        anchors.fill: parent
        anchors.topMargin: 5
        anchors.bottomMargin: 5
        size: 6
        visible: plate.interactive && plate.hovered
        color: plate.edge
    }

    Rectangle {
        visible: plate.marked
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 4
        width: parent.width
        height: 2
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
