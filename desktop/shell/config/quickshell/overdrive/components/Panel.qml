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

    HudFrame {
        id: frame
        anchors.fill: parent
        sign: root.sign
        cut: Tokens.cutLarge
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

    // for the title and the subtitle, up to what is on the right
    readonly property real titleRoom: header.x - padding - Tokens.s5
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
            width: Math.min(implicitWidth, root.titleRoom - (subtitleText.visible ? subtitleText.width + Tokens.s5 : 0))
        }

        Txt {
            id: subtitleText
            visible: root.subtitle !== ""
            role: "caption"
            text: "// " + root.subtitle
            // a long one gives way to the title
            width: Math.min(implicitWidth, Math.max(root.titleRoom * 0.4, root.titleRoom - titleText.implicitWidth - Tokens.s5))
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
        id: body
        anchors.fill: parent
        anchors.topMargin: root.title !== "" ? Tokens.px(50) : root.padding
        anchors.leftMargin: root.padding
        anchors.rightMargin: root.padding
        anchors.bottomMargin: root.padding
    }
}
