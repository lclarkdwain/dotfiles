// Where a Flickable is scrolled to, on its right edge: drag the thumb, or press the track to jump there
import QtQuick
import qs.theme

Item {
    id: root

    required property Flickable view

    readonly property real start: view.originY - view.topMargin
    readonly property real range: view.contentHeight + view.topMargin + view.bottomMargin - view.height
    readonly property real thumbHeight: Math.max(24, height * view.height / Math.max(1, range + view.height))

    // on the view itself, not in its content, which would carry it out of sight
    parent: view
    z: 2
    anchors.top: parent.top
    anchors.bottom: parent.bottom
    anchors.right: parent.right
    width: 10
    visible: range > 1

    Rectangle {
        x: parent.width - 2
        width: 1
        height: parent.height
        color: Theme.line
    }

    Rectangle {
        id: thumb
        anchors.right: parent.right
        width: area.containsMouse || area.pressed ? 6 : 3
        height: root.thumbHeight
        y: root.range > 0 ? Math.max(0, Math.min(1, (root.view.contentY - root.start) / root.range)) * (root.height - height) : 0
        color: Theme.accent
        opacity: root.view.moving || area.containsMouse || area.pressed ? 0.9 : 0.35
        Behavior on opacity { NumberAnimation { duration: 250 } }
    }

    MouseArea {
        id: area

        // where on the thumb it was grabbed
        property real grab: 0

        function drag(y) {
            const room = root.height - root.thumbHeight;
            if (room > 0)
                root.view.contentY = root.start + Math.max(0, Math.min(1, (y - grab) / room)) * root.range;
        }

        anchors.fill: parent
        hoverEnabled: true
        preventStealing: true
        onPressed: m => {
            const on = m.y >= thumb.y && m.y <= thumb.y + thumb.height;
            grab = on ? m.y - thumb.y : thumb.height / 2;
            drag(m.y);
        }
        onPositionChanged: m => {
            if (pressed)
                drag(m.y);
        }
    }
}
