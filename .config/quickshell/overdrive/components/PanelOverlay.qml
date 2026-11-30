// Full-screen overlay for one named panel: shown while Panels.open is its name; Esc or an outside click closes
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.services

PanelWindow {
    id: root

    required property string name
    property bool exclusiveKeys: false

    visible: Panels.open === name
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
    WlrLayershell.keyboardFocus: !visible ? WlrKeyboardFocus.None : exclusiveKeys ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.OnDemand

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
}
