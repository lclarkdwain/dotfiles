// A panel's body: the HUD frame, a title row and the content below it. Readout panels set holo for the
// hologram line layer; panels you work in leave it off.
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property alias headerRight: header.data
    property string title: ""
    property string subtitle: ""
    property color sign: Theme.accent
    property bool holo: false
    property string holoStyle: "trace"
    property string holoTag: "SYS-01"
    // drives the hologram lines' draw-on; the panel host sets it with the open state
    property bool shown: true
    property real padding: Tokens.s6
    // how much of the background shows through: the panel's fill opacity
    property real fillAlpha: Tokens.panelAlpha
    property bool holoScan: true
    // something that sits in the top-right corner, outside a larger cut made for it
    property alias corner: cornerSlot.data
    property real cutTop: Tokens.cutLarge

    HudFrame {
        id: frame
        anchors.fill: parent
        sign: root.sign
        cut: Tokens.cutLarge
        cutTop: root.cutTop
        fill: Qt.alpha(Theme.bg, root.fillAlpha)
    }

    // above the fill so its inner lines show, below the content
    Holo {
        anchors.fill: parent
        visible: root.holo
        shown: root.holo && root.shown
        style: root.holoStyle
        scan: root.holoScan
        tag: root.holoTag
        sign: root.sign
    }

    Row {
        id: titleRow
        x: root.padding
        y: Tokens.s5
        spacing: Tokens.s5
        visible: root.title !== ""

        Txt {
            id: titleText
            role: "title"
            text: root.title
            width: Math.min(implicitWidth, root.width - 2 * root.padding - header.width - (subtitleText.visible ? subtitleText.implicitWidth + Tokens.s5 : 0))
        }

        Txt {
            id: subtitleText
            visible: root.subtitle !== ""
            role: "caption"
            text: "// " + root.subtitle
            color: Theme.glitch
            anchors.baseline: titleText.baseline
        }
    }

    Row {
        id: header
        anchors.right: parent.right
        anchors.rightMargin: root.padding + Tokens.s3
        y: Tokens.s5
        spacing: Tokens.s4
    }

    Item {
        id: cornerSlot
        // centred in the cut-off triangle
        width: root.cutTop * 0.4
        height: width
        x: root.width - root.cutTop * 0.3 - width / 2
        y: root.cutTop * 0.3 - height / 2
    }

    Item {
        id: body
        anchors.fill: parent
        anchors.topMargin: root.title !== "" ? Tokens.px(50) : root.padding
        anchors.leftMargin: root.padding
        anchors.rightMargin: root.padding
        anchors.bottomMargin: root.padding
    }
}
