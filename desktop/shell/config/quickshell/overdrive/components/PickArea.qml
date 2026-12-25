// A clickable row or cell that hovering selects, but only once the pointer moves: a list that opens or
// changes under a resting pointer keeps its own pick. host is the window, with `property var pointer: null`
import QtQuick

MouseArea {
    id: root

    required property var host
    signal pointed

    function look() {
        const p = mapToItem(null, mouseX, mouseY), last = host.pointer;
        if (last && Math.abs(p.x - last.x) + Math.abs(p.y - last.y) < 1)
            return;
        host.pointer = p;
        if (last)
            pointed();
    }

    hoverEnabled: true
    onEntered: look()
    onPositionChanged: look()
    // what the pointer does elsewhere goes unseen, so start over
    onExited: host.pointer = null
}
