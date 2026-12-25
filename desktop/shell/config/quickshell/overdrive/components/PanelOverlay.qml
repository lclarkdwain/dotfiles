// Full-screen overlay for one named panel: shown while Panels.open is its name; Esc or an outside click closes
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.services

PanelWindow {
    id: root

    required property string name
    property bool exclusiveKeys: false
    // screen dim behind the content; it tears with the content
    property color backdrop: "transparent"
    readonly property bool wanted: Panels.open === name
    // a Draft frame that makes its own entrance and exit; the overlay then stays up until it has closed
    property Item frame: null
    readonly property bool framed: frame !== null
    default property alias content: fx.content
    property alias late: fx.late

    visible: framed ? wanted || frame.present : wanted || fx.present
    Component.onCompleted: {
        if (!Panels.names.includes(name))
            console.warn(`PanelOverlay: "${name}" is missing from Panels.names`);
    }
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "overdrive-" + name
    WlrLayershell.keyboardFocus: !wanted ? WlrKeyboardFocus.None : exclusiveKeys ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.OnDemand

    MouseArea {
        anchors.fill: parent
        onClicked: Panels.close()
    }

    // hand Esc back to the window after a field that took focus goes away
    function refocus() {
        escapeCatcher.forceActiveFocus();
    }

    Item {
        id: escapeCatcher
        focus: true
        Keys.onEscapePressed: Panels.close()
    }

    Glitch {
        id: fx
        anchors.fill: parent
        shown: root.framed || root.wanted

        Rectangle {
            anchors.fill: parent
            color: root.backdrop
            opacity: root.framed && !root.wanted ? 0 : 1
        }
    }
}
