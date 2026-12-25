// A drafting frame for overlays: blueprint lines that close into a box and run past each other at the
// corners, a margin line and a header rule crossing inside, and a second outline set off from the box
// whose left side is the margin line. Opens like a region select: a crosshair drags the box out from the
// top left with its size beside it, the lines shoot past the corners, then the contents glitch in.
// Closes the other way. The lines overshoot the item by `over`: leave that much room around it.
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property string title: ""
    property string tag: ""
    // dim text after the title
    property string note: ""
    // a light at the header's right that blinks each time this changes; undefined for none
    property var beat: undefined
    property color sign: Theme.accent
    // how opaque the background is; 0 leaves what is under the frame in view
    property real fill: 0.92
    property bool shown: true
    property real pad: Tokens.s5
    // close like an old TV switching off: squash to a bright line, the line to a dot, the dot out
    property bool tvOff: false
    // for a frame typed into at once: the box and its contents are there from the first frame and only the
    // lines run out; the TV switch-off takes half the time
    property bool quick: false
    readonly property real pace: quick ? 0.5 : 1
    // starts already drawn, with no opening: for frames inside a panel that opens on its own
    property bool still: false
    // split the area under the header into this many cells a row, over rows rows, divided by drafting
    // lines like the margin line and the header rule; the body is then that whole area
    property int cells: 0
    property int rows: 1
    property int selected: -1
    readonly property real cellWidth: cells > 0 ? (width - margin - 1) / cells : 0
    readonly property real cellHeight: (height - head - 1) / Math.max(1, rows)
    // from the moment shown turns on until the closing has finished: what a window stays mapped for
    readonly property bool present: shown || opening.running || closing.running || switchOff.running
    // shown changes before loading has finished are its initial value, not an opening or a closing
    property bool ready: false

    readonly property real head: title !== "" ? Tokens.px(30) : 0
    readonly property real over: Tokens.s3
    readonly property real margin: Tokens.s4
    readonly property real shift: Tokens.s2
    readonly property color lineColor: Qt.alpha(sign, 0.4)
    readonly property color faintColor: Qt.alpha(sign, 0.18)
    readonly property color markColor: Qt.alpha(sign, 0.95)

    // d drags the box out, p runs the lines past the corners; the contents' glitch is tear's own
    property real d: 1
    property real p: 1
    // for stills: holds the glitch at this progress (0 settled, 1 gone); -1 lets it run
    property real torn: -1
    readonly property real w: width * d
    readonly property real h: height * d
    // the TV switch-off: the squash, and how bright the collapsing picture burns
    property real sx: 1
    property real sy: 1
    property real glow: 0

    transform: Scale {
        origin.x: root.width / 2
        origin.y: root.height / 2
        xScale: root.sx
        yScale: root.sy
    }

    implicitHeight: body.y + body.childrenRect.height + pad

    function replay() {
        closing.stop();
        switchOff.stop();
        if (quick) {
            settle();
            tear.shown = true;
            tear.snap(true);
            d = 1;
            linesOut.restart();
        } else {
            opening.restart();
        }
    }

    // undo what the switch-off left, with the lines drawn back in
    function settle() {
        sx = 1;
        sy = 1;
        glow = 0;
        opacity = 1;
        p = 0;
    }

    onShownChanged: {
        if (!ready)
            return;
        if (shown) {
            replay();
        } else {
            opening.stop();
            linesOut.stop();
            (tvOff ? switchOff : closing).restart();
        }
    }
    Component.onCompleted: {
        ready = true;
        if (torn >= 0) {
            tear.progress = Qt.binding(() => root.torn);
        } else if (shown && still) {
            tear.shown = true;
            tear.snap(true);
        } else if (shown) {
            replay();
        } else {
            d = 0;
            p = 0;
        }
    }

    SequentialAnimation {
        id: opening
        ScriptAction {
            script: {
                tear.shown = false;
                tear.snap(false);
                root.settle();
                root.d = 0.04;
            }
        }
        NumberAnimation { target: root; property: "d"; to: 1; duration: 240; easing.type: Easing.OutCubic }
        NumberAnimation { target: root; property: "p"; to: 1; duration: 110; easing.type: Easing.OutQuad }
        ScriptAction { script: tear.shown = true }
    }

    NumberAnimation {
        id: linesOut
        target: root
        property: "p"
        to: 1
        duration: 160
        easing.type: Easing.OutQuad
    }

    SequentialAnimation {
        id: closing
        ScriptAction { script: tear.shown = false }
        PauseAnimation { duration: 150 }
        NumberAnimation { target: root; property: "p"; to: 0; duration: 90 }
        NumberAnimation { target: root; property: "d"; to: 0; duration: 140; easing.type: Easing.InCubic }
    }

    SequentialAnimation {
        id: switchOff
        ParallelAnimation {
            NumberAnimation { target: root; property: "sy"; to: 0.02; duration: 110 * root.pace; easing.type: Easing.InCubic }
            NumberAnimation { target: root; property: "glow"; to: 1; duration: 110 * root.pace; easing.type: Easing.InQuad }
        }
        NumberAnimation { target: root; property: "sx"; to: 0.012; duration: 120 * root.pace; easing.type: Easing.InCubic }
        PauseAnimation { duration: 40 * root.pace }
        NumberAnimation { target: root; property: "opacity"; to: 0; duration: 70 * root.pace }
        ScriptAction {
            script: {
                tear.shown = false;
                tear.snap(false);
                root.d = 0;
                root.p = 0;
            }
        }
    }

    component H: Rectangle {
        property real len
        property bool mark: false
        width: Math.max(0, len)
        height: 1
        color: mark ? root.markColor : root.lineColor
    }
    component V: Rectangle {
        property real len
        property bool mark: false
        width: 1
        height: Math.max(0, len)
        color: mark ? root.markColor : root.lineColor
    }
    // a bright cross where two lines meet
    component Cross: Item {
        property real arm: Tokens.s2
        property color tint: root.markColor
        H { x: -parent.arm; len: 2 * parent.arm + 1; color: parent.tint }
        V { y: -parent.arm; len: 2 * parent.arm + 1; color: parent.tint }
    }

    // the fill, and the header band tinted in the sign
    Rectangle {
        width: root.w
        height: root.h
        color: Qt.alpha(Theme.bg, root.fill)
    }
    Rectangle {
        visible: root.head > 0
        width: root.w
        height: Math.min(root.head, root.h)
        color: Qt.alpha(root.sign, 0.08)
        opacity: root.p
    }

    // the box, every line running past its corners by o
    Item {
        readonly property real o: root.over * root.p

        H { x: -parent.o; y: 0; len: root.w + 2 * parent.o }
        H { x: -parent.o; y: root.h - 1; len: root.w + 2 * parent.o }
        V { x: 0; y: -parent.o; len: root.h + 2 * parent.o }
        V { x: root.w - 1; y: -parent.o; len: root.h + 2 * parent.o }
        V { visible: root.w > root.margin; x: root.margin; y: -parent.o; len: root.h + 2 * parent.o; color: root.faintColor }
        H { visible: root.head > 0 && root.h > root.head; x: -parent.o; y: root.head; len: root.w + 2 * parent.o; color: root.faintColor }
        Cross { x: 0; y: 0 }
        Cross { visible: root.head > 0; x: root.margin; y: root.head; opacity: root.p; tint: Theme.glitch }

        // the cell dividers, run like the margin line, crossing the header rule and the bottom edge
        Repeater {
            model: Math.max(0, root.cells - 1)
            Item {
                required property int index
                x: root.margin + (index + 1) * root.cellWidth * root.d
                V { y: -parent.parent.o; len: root.h + 2 * parent.parent.o; color: root.faintColor }
                Cross { visible: root.head > 0; y: root.head; opacity: root.p * 0.6 }
                Cross { y: root.h - 1; opacity: root.p * 0.6 }
            }
        }

        // the row dividers, run like the header rule, crossing the margin line
        Repeater {
            model: root.cells > 0 ? Math.max(0, root.rows - 1) : 0
            Item {
                required property int index
                y: root.head + (index + 1) * root.cellHeight * root.d
                H { x: -parent.parent.o; len: root.w + 2 * parent.parent.o; color: root.faintColor }
                Cross { x: root.margin; opacity: root.p * 0.6 }
            }
        }
    }

    // the selected cell, tinted, its corners crossed brightly
    Item {
        visible: root.cells > 0 && root.selected >= 0
        x: root.margin + root.selected % Math.max(1, root.cells) * root.cellWidth
        y: root.head + Math.floor(root.selected / Math.max(1, root.cells)) * root.cellHeight
        width: root.cellWidth
        height: root.cellHeight + 1
        opacity: root.p

        Rectangle { x: 1; y: 1; width: parent.width - 1; height: parent.height - 2; color: Qt.alpha(root.sign, 0.1) }
        Cross { x: 0; y: 0 }
        Cross { x: parent.width; y: 0 }
        Cross { x: 0; y: parent.height - 1 }
        Cross { x: parent.width; y: parent.height - 1 }
    }

    // the offset outline, sliding out of the box from the margin line
    Item {
        readonly property real off: root.shift * root.p
        opacity: root.p

        H { x: root.margin; y: parent.off; len: root.w + parent.off - root.margin; color: root.faintColor }
        H { x: root.margin; y: root.h - 1 + parent.off; len: root.w + parent.off - root.margin; color: root.faintColor }
        V { x: root.w - 1 + parent.off; y: parent.off; len: root.h; color: root.faintColor }
        Cross { x: root.w - 1 + parent.off; y: root.h - 1 + parent.off }
    }

    // the crosshair dragging the box out, with its size
    Item {
        x: root.w - 1
        y: root.h - 1
        visible: root.d < 1 || root.p < 1
        opacity: 1 - root.p

        H { x: -4 * root.over; len: 8 * root.over + 1; mark: true }
        V { y: -4 * root.over; len: 8 * root.over + 1; mark: true }
        Txt {
            x: Tokens.s2
            y: Tokens.s2
            role: "caption"
            color: root.markColor
            text: Math.round(root.w) + " × " + Math.round(root.h)
        }
    }

    Glitch {
        id: tear
        anchors.fill: parent
        frozen: root.torn >= 0

        Txt {
            id: titleText
            visible: root.title !== ""
            x: root.margin + Tokens.s3
            y: (root.head - height) / 2
            role: "label"
            text: root.title
            color: Theme.glitch
        }
        Txt {
            visible: root.title !== "" && root.note !== ""
            x: titleText.x + titleText.width + Tokens.s4
            anchors.baseline: titleText.baseline
            role: "caption"
            text: root.note
            color: Qt.alpha(root.sign, 0.7)
        }
        Rectangle {
            id: beatLight
            visible: root.beat !== undefined
            anchors.right: parent.right
            anchors.rightMargin: Tokens.s3
            y: (Math.max(root.head, Tokens.px(16)) - height) / 2
            width: Tokens.px(6)
            height: Tokens.px(6)
            color: root.sign
            opacity: 0.15
            SequentialAnimation {
                id: blink
                PropertyAction { target: beatLight; property: "opacity"; value: 1 }
                PauseAnimation { duration: 120 }
                PropertyAction { target: beatLight; property: "opacity"; value: 0.15 }
            }
            Connections {
                target: root
                function onBeatChanged() {
                    if (root.beat !== undefined)
                        blink.restart();
                }
            }
        }
        Txt {
            visible: root.tag !== ""
            anchors.right: parent.right
            anchors.rightMargin: Tokens.s3 + (beatLight.visible ? beatLight.width + Tokens.s2 : 0)
            y: root.head > 0 ? (root.head - height) / 2 : Tokens.s2
            role: "caption"
            text: root.tag
            color: Qt.alpha(root.sign, 0.7)
        }

        // with cells the body is the whole area under the header, for a row of cellWidth-wide cells
        Item {
            id: body
            x: root.cells > 0 ? root.margin + 1 : root.margin + Tokens.s3
            y: root.cells > 0 ? root.head + 1 : root.head + root.pad * (root.head > 0 ? 0.6 : 1)
            width: root.cells > 0 ? root.width - x : root.width - x - root.pad
            height: root.cells > 0 ? root.height - y - 1 : root.height - y - root.pad
        }
    }

    // the collapsing picture burns white as it squashes
    Rectangle {
        visible: root.glow > 0
        width: root.w
        height: root.h
        color: Theme.bright
        opacity: root.glow
    }
}
