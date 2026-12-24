// Seg you can click, drag or scroll. value runs 0..100; moved() reports the value asked for and the caller
// decides whether to apply it
import QtQuick
import qs.theme

Item {
    id: slider

    property real value: 0
    property int count: 24
    property color on: Theme.accent
    // greys the lit part, for a control that is present but inactive
    property bool dim: false
    // how far one wheel notch or arrow key moves it
    property real step: 5
    // off on scrolling pages, where the wheel must scroll and not change what it passes over
    property bool wheel: true
    signal moved(real value)
    signal released

    readonly property bool navigable: true
    function nudge(by) {
        moved(Math.max(0, Math.min(100, value + by * step)));
    }
    Keys.onLeftPressed: nudge(-1)
    Keys.onRightPressed: nudge(1)
    Keys.onReleased: event => {
        if ((event.key === Qt.Key_Left || event.key === Qt.Key_Right) && !event.isAutoRepeat)
            released();
    }
    FocusRing {}

    function valueAt(px) {
        return Math.max(0, Math.min(100, px / width * 100));
    }

    implicitWidth: 220
    implicitHeight: 14

    Seg {
        anchors.fill: parent
        stretch: true
        count: slider.count
        value: slider.value
        on: slider.dim ? Theme.dim : slider.on
    }

    // taller than the bar, so a thin slider is still easy to grab
    MouseArea {
        y: -5
        width: parent.width
        height: parent.height + 10
        cursorShape: Qt.PointingHandCursor
        preventStealing: true
        onReleased: slider.released()
        onPressed: m => slider.moved(slider.valueAt(m.x))
        onPositionChanged: m => {
            if (pressed)
                slider.moved(slider.valueAt(m.x));
        }
        onWheel: w => {
            w.accepted = slider.wheel;
            if (slider.wheel)
                slider.nudge(Math.sign(w.angleDelta.y));
        }
    }
}
