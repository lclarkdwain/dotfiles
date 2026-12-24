// Outlined text button with a cut corner; hover lights its label, primary stays lit, danger is red. busy: its
// action is running, so it takes no clicks and a bar sweeps through it
import QtQuick
import qs.theme

Item {
    id: root

    property string text: ""
    property bool danger: false
    property bool primary: false
    property bool enabled: true
    property bool busy: false
    // asks for a second press within 3 s, for what cannot be undone
    property bool confirm: false
    property bool armed: false
    signal clicked

    readonly property bool navigable: enabled
    Keys.onPressed: event => ring.key(event)
    FocusRing { id: ring; onPressed: root.press() }

    function press() {
        if (!enabled || busy)
            return;
        if (confirm && !armed) {
            armed = true;
            disarm.restart();
            return;
        }
        armed = false;
        clicked();
    }

    Timer {
        id: disarm
        interval: 3000
        onTriggered: root.armed = false
    }

    readonly property color edge: danger ? Theme.alert : Theme.accent

    implicitWidth: label.implicitWidth + 24
    implicitHeight: 28
    opacity: enabled || busy ? 1 : 0.4

    Chamfer {
        anchors.fill: parent
        topRight: 6
        fill: root.primary ? Theme.surface : "transparent"
        stroke: root.primary || area.containsMouse && root.enabled ? root.edge : Theme.line
    }

    Neon {
        anchors.fill: parent
        lit: root.primary || area.containsMouse && root.enabled
        color: root.edge
        dimmed: 1

        Text {
            id: label
            anchors.centerIn: parent
            text: root.armed ? "PRESS AGAIN" : root.text
            color: root.danger ? Theme.alert : root.primary || area.containsMouse ? root.edge : Theme.fg
            font.family: Theme.ui
            font.pixelSize: 13
            font.bold: true
            font.letterSpacing: 1
        }
    }

    Item {
        anchors.fill: parent
        anchors.margins: 1
        visible: root.busy
        clip: true

        Rectangle {
            id: sweep
            width: parent.width * 0.35
            height: parent.height
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: "transparent" }
                GradientStop { position: 0.7; color: Qt.alpha(root.edge, 0.3) }
                GradientStop { position: 1; color: Qt.alpha(root.edge, 0.6) }
            }
            NumberAnimation on x {
                running: root.busy && root.visible
                from: -sweep.width
                to: sweep.parent.width
                duration: 900
                loops: Animation.Infinite
            }
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        enabled: root.enabled && !root.busy
        cursorShape: root.busy ? Qt.BusyCursor : Qt.PointingHandCursor
        onClicked: root.press()
    }
}
