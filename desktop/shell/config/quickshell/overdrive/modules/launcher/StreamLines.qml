// The launcher's drawing, an S of 1px lines: down from the top of the screen, under the pinned apps, round the
// pick and out to the right. A faint copy, set inside it, comes in from the left and leaves at the bottom.
// Lines run past their corners by over; with no pick both run straight across.
import QtQuick
import qs.theme

Item {
    id: root

    property real lineLeft: 0
    property real lineRight: 0
    property real pickLeft: 0
    // the line under the pinned apps, or under the search
    property real shelf: 0
    property real pickTop: 0
    property real pickBottom: 0
    property bool picked: true
    property color tint: Theme.accent
    // how far the lines have come in from the edges of the screen
    property real draw: 1
    // 1 as the pick lands: the overruns shoot out from there, and the crosses shrink
    property real flash: 0

    readonly property real over: Tokens.px(16) * (1 - flash)
    readonly property real cut: Tokens.px(26)
    readonly property real gap: Tokens.px(6)
    // where the copy turns down, a golden-ratio step into the margin
    readonly property real turn: Math.round(lineRight + (width - lineRight) * 0.382)

    component H: Rectangle {
        property real to
        property real strength: 0.6
        width: Math.max(0, to - x)
        height: 1
        color: Qt.alpha(root.tint, strength)
    }
    component V: Rectangle {
        property real to
        property real strength: 0.6
        width: 1
        height: Math.max(0, to - y)
        color: Qt.alpha(root.tint, strength)
    }
    // the 45 degree cut that ends d left of x and d below y
    component Cut: Rectangle {
        property real d
        property real strength: 0.6
        width: d * Math.SQRT2
        height: 1
        transformOrigin: Item.Left
        rotation: 45
        antialiasing: true
        color: Qt.alpha(root.tint, strength)
    }
    component Cross: Item {
        id: cross
        property color ink: root.tint
        property real arm: Tokens.px(7) * (1 + root.flash)
        Rectangle { x: -cross.arm; width: 2 * cross.arm + 1; height: 1; color: cross.ink }
        Rectangle { y: -cross.arm; width: 1; height: 2 * cross.arm + 1; color: cross.ink }
    }

    // the copy
    Item {
        id: copy

        readonly property real faint: 0.28
        readonly property real x1: root.lineRight - root.gap
        readonly property real y1: root.shelf + root.gap
        readonly property real x0: root.pickLeft - root.gap
        // shorter than the main line's, so that the two stay parallel
        readonly property real d: root.cut - root.gap * 0.6

        H { y: copy.y1; to: (root.picked ? copy.x1 - copy.d : root.width) * root.draw; strength: copy.faint }
        Item {
            visible: root.picked
            Cut { x: copy.x1 - copy.d; y: copy.y1; d: copy.d; strength: copy.faint }
            V { x: copy.x1; y: copy.y1 + copy.d; to: root.pickTop + root.gap + root.over; strength: copy.faint }
            H { x: copy.x0 - root.over; y: root.pickTop + root.gap; to: copy.x1 + root.over; strength: copy.faint }
            V { x: copy.x0; y: root.pickTop + root.gap - root.over; to: root.pickBottom + root.gap + root.over; strength: copy.faint }
            H { x: copy.x0 - root.over; y: root.pickBottom + root.gap; to: root.turn - root.cut; strength: copy.faint }
            Cut { x: root.turn - root.cut; y: root.pickBottom + root.gap; d: root.cut; strength: copy.faint }
            V {
                readonly property real from: root.pickBottom + root.gap + root.cut
                x: root.turn
                y: root.height - (root.height - from) * root.draw
                to: root.height
                strength: copy.faint
            }
        }
    }

    // the main line, brighter from the joints on
    V { x: root.lineLeft; to: root.shelf * root.draw; strength: 0.42 }
    V { x: root.lineLeft; y: root.shelf - root.over; to: root.shelf + root.over }
    H { x: root.lineLeft - root.over; y: root.shelf; to: root.picked ? root.lineRight - root.cut : root.width }
    Item {
        visible: root.picked
        Cut { x: root.lineRight - root.cut; y: root.shelf; d: root.cut }
        V { x: root.lineRight; y: root.shelf + root.cut; to: root.pickTop + root.over }
        H { x: root.pickLeft - root.over; y: root.pickTop; to: root.lineRight + root.over; strength: 0.75 }
        V { x: root.pickLeft; y: root.pickTop - root.over; to: root.pickBottom + root.over; strength: 0.75 }
        H { x: root.pickLeft - root.over; y: root.pickBottom; to: root.lineRight; strength: 0.75 }
        H { x: root.width - (root.width - root.lineRight) * root.draw; y: root.pickBottom; to: root.width; strength: 0.42 }
        Cross { x: root.lineRight; y: root.pickTop }
        Cross { x: root.pickLeft; y: root.pickTop }
        Cross { x: root.pickLeft; y: root.pickBottom }
        Cross { x: root.lineRight; y: root.pickBottom }
    }
    Cross { x: root.lineLeft; y: root.shelf; arm: Tokens.px(7); ink: Theme.glitch }
}
