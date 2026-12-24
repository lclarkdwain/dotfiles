// The outline on a control the keyboard is on, and its press keys: a control hands its key events to key()
import QtQuick
import qs.theme

Rectangle {
    id: root

    // how far outside the control it sits; 0 for rows in a clipped list
    property int out: 3
    signal pressed

    // Enter and Space press once: a held key must not get past PRESS AGAIN
    function key(event) {
        // a control keeps the focus when its page hides it
        if (!parent.visible || ![Qt.Key_Return, Qt.Key_Enter, Qt.Key_Space].includes(event.key))
            return;
        event.accepted = true;
        if (!event.isAutoRepeat)
            pressed();
    }

    anchors.fill: parent
    anchors.margins: -out
    z: 1
    visible: parent.activeFocus
    color: "transparent"
    border.color: Theme.bright
    border.width: 2
}
