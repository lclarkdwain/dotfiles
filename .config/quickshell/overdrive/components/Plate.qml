// Bar group on the bar's rail, led by a dim slash; children sit in a centred row. Hovering an interactive
// group flickers its slash and a halo round its text on in the edge colour; a marked group is underlined.
import QtQuick
import QtQuick.Effects
import qs.services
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
    readonly property bool lit: interactive && hovered
    // 1 when steady; dips while the sign flickers on
    property real flicker: 1

    signal clicked(var mouse)
    signal wheeled(var wheel)

    implicitWidth: items.implicitWidth + 2 * pad
    implicitHeight: 36

    // centred in the 14px gap the bar leaves before each group
    onLitChanged: {
        if (lit && Config.style.glitch)
            flickerAnim.restart();
        else {
            flickerAnim.stop();
            flicker = 1;
        }
    }

    SequentialAnimation {
        id: flickerAnim
        PropertyAction { target: plate; property: "flicker"; value: 0 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: plate; property: "flicker"; value: 1 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: plate; property: "flicker"; value: 0.05 }
        PauseAnimation { duration: 70 }
        PropertyAction { target: plate; property: "flicker"; value: 0.9 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: plate; property: "flicker"; value: 0.25 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: plate; property: "flicker"; value: 1 }
        PauseAnimation { duration: 110 }
        PropertyAction { target: plate; property: "flicker"; value: 0.45 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: plate; property: "flicker"; value: 1 }
    }

    Text {
        visible: plate.slash
        x: -7 - Math.round(width / 2)
        anchors.verticalCenter: parent.verticalCenter
        text: "/"
        color: plate.lit ? plate.edge : Theme.dim
        opacity: plate.lit ? plate.flicker : 1
        font.family: Theme.mono
        font.pixelSize: plate.lit ? 19 : 15
        font.bold: plate.lit
        layer.enabled: plate.lit
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: plate.edge
            shadowBlur: 1
            shadowScale: 1.4
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 24
        }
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
        opacity: 0.3 + 0.7 * plate.flicker
        // a softer halo than the slash, in the same colour
        layer.enabled: plate.lit
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: plate.edge
            shadowOpacity: 0.55
            shadowBlur: 0.5
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 14
        }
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
