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
    // how far along its path the line has been drawn, 0 to 1
    property real draw: 1
    // 1 as the pick lands: the overruns shoot out from there, and the crosses shrink
    property real flash: 0

    readonly property real over: Tokens.px(16) * (1 - flash)
    readonly property real cut: Tokens.px(26)
    readonly property real gap: Tokens.px(6)
    // where the copy turns down, a golden-ratio step into the margin
    readonly property real turn: Math.round(lineRight + (width - lineRight) * 0.382)

    // how much of the stretch from a to b is drawn
    function part(a: real, b: real): real {
        return Math.max(0, Math.min(1, (draw - a) / (b - a)));
    }

    component H: Rectangle {
        property real to
        property real strength: 0.6
        property color ink: root.tint
        width: Math.max(0, to - x)
        height: 1
        color: Qt.alpha(ink, strength)
    }
    component V: Rectangle {
        property real to
        property real strength: 0.6
        property color ink: root.tint
        width: 1
        height: Math.max(0, to - y)
        color: Qt.alpha(ink, strength)
    }
    // the 45 degree cut that ends d left of x and d below y
    component Cut: Rectangle {
        property real d
        property real strength: 0.6
        property color ink: root.tint
        width: d * Math.SQRT2
        height: 1
        transformOrigin: Item.Left
        rotation: 45
        antialiasing: true
        color: Qt.alpha(ink, strength)
    }
    component Cross: Item {
        id: cross
        property color ink: Theme.head
        property real arm: Tokens.px(7) * (1 + root.flash)
        Rectangle { x: -cross.arm; width: 2 * cross.arm + 1; height: 1; color: cross.ink }
        Rectangle { y: -cross.arm; width: 1; height: 2 * cross.arm + 1; color: cross.ink }
    }

    // the copy, in the theme's second colour round the pick
    Item {
        id: copy

        readonly property real faint: 0.28
        readonly property real x1: root.lineRight - root.gap
        readonly property real y1: root.shelf + root.gap
        readonly property real x0: root.pickLeft - root.gap
        // shorter than the main line's, so that the two stay parallel
        readonly property real d: root.cut - root.gap * 0.6

        H { y: copy.y1; to: (root.picked ? copy.x1 - copy.d : root.width) * root.part(0, 0.5); strength: copy.faint }
        Item {
            visible: root.picked
            Cut { visible: root.draw > 0.5; x: copy.x1 - copy.d; y: copy.y1; d: copy.d; strength: copy.faint }
            V { x: copy.x1; y: copy.y1 + copy.d; to: y + (root.pickTop + root.gap + root.over - y) * root.part(0.5, 0.6); strength: copy.faint }
            H { x: to - (to - copy.x0 + root.over) * root.part(0.55, 0.72); y: root.pickTop + root.gap; to: copy.x1 + root.over; strength: copy.faint; ink: Theme.head }
            V { x: copy.x0; y: root.pickTop + root.gap - root.over; to: y + (root.pickBottom + root.gap + root.over - y) * root.part(0.68, 0.76); strength: copy.faint; ink: Theme.head }
            H { x: copy.x0 - root.over; y: root.pickBottom + root.gap; to: x + (root.lineRight - x) * root.part(0.74, 0.88); strength: copy.faint; ink: Theme.head }
            H { x: root.lineRight; y: root.pickBottom + root.gap; to: x + (root.turn - root.cut - x) * root.part(0.88, 0.92); strength: copy.faint }
            Cut { visible: root.draw > 0.92; x: root.turn - root.cut; y: root.pickBottom + root.gap; d: root.cut; strength: copy.faint }
            V {
                readonly property real from: root.pickBottom + root.gap + root.cut
                x: root.turn
                y: from
                to: from + (root.height - from) * root.part(0.92, 1)
                strength: copy.faint
            }
        }
    }

    // the main line, brighter from the joints on
    V { x: root.lineLeft; to: root.shelf * root.part(0, 0.22); strength: 0.42 }
    V { visible: root.draw > 0.22; x: root.lineLeft; y: root.shelf - root.over; to: root.shelf + root.over }
    H { x: root.lineLeft - root.over; y: root.shelf; to: x + ((root.picked ? root.lineRight - root.cut : root.width) - x) * root.part(0.22, 0.5) }
    Item {
        visible: root.picked
        Cut { visible: root.draw > 0.5; x: root.lineRight - root.cut; y: root.shelf; d: root.cut }
        V { x: root.lineRight; y: root.shelf + root.cut; to: y + (root.pickTop + root.over - y) * root.part(0.5, 0.6) }
        H { x: to - (to - root.pickLeft + root.over) * root.part(0.55, 0.72); y: root.pickTop; to: root.lineRight + root.over; strength: 0.75 }
        V { x: root.pickLeft; y: root.pickTop - root.over; to: y + (root.pickBottom + root.over - y) * root.part(0.68, 0.76); strength: 0.75 }
        H { x: root.pickLeft - root.over; y: root.pickBottom; to: x + (root.lineRight - x) * root.part(0.74, 0.88); strength: 0.75 }
        H { x: root.lineRight; y: root.pickBottom; to: x + (root.width - x) * root.part(0.88, 1); strength: 0.42 }
        Cross { visible: root.draw > 0.58; x: root.lineRight; y: root.pickTop }
        Cross { visible: root.draw > 0.7; x: root.pickLeft; y: root.pickTop }
        Cross { visible: root.draw > 0.75; x: root.pickLeft; y: root.pickBottom }
        Cross { visible: root.draw > 0.88; x: root.lineRight; y: root.pickBottom }
    }
    Cross { visible: root.draw > 0.2; x: root.lineLeft; y: root.shelf; arm: Tokens.px(7); ink: Theme.glitch }
}
