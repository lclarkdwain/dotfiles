// Full-screen click-catcher holding one Frame under the bar's right side; Esc or outside click closes
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.components
import qs.services

PanelWindow {
    id: root

    required property string name
    property alias title: frame.title
    property alias subtitle: frame.subtitle
    property alias headerRight: frame.headerRight
    property alias frameWidth: frame.width
    property alias frameHeight: frame.height
    property bool exclusiveKeys: false
    default property alias content: frame.content

    visible: Panels.open === name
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

    Frame {
        id: frame

        anchors.right: parent.right
        anchors.rightMargin: 12
        anchors.top: parent.top
        anchors.topMargin: 56

        // swallow clicks inside the frame
        MouseArea {
            anchors.fill: parent
            z: -1
        }
    }
}
