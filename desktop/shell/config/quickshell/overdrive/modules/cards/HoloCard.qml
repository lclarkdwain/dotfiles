// A card on the Panel with its hologram layer, sized to its content, hanging from its island by a tether
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    default property alias content: holder.data
    property string title: ""
    property string subtitle: ""
    property color sign: Theme.accent
    property string style: "trace"
    property string tag: "SYS-01"
    property bool shown: true
    // the island's centre in this card's x; negative hides the tether
    property real tetherX: 40
    property real tetherLength: 12
    property bool anchored: true
    property real fillAlpha: Tokens.panelAlpha
    property bool scan: true

    implicitWidth: 380
    implicitHeight: Tokens.px(50) + holder.childrenRect.height + Tokens.s6

    // clicks inside stay inside
    MouseArea { anchors.fill: parent }

    Panel {
        anchors.fill: parent
        title: root.title
        subtitle: root.subtitle
        sign: root.sign
        holo: true
        holoStyle: root.style
        holoTag: root.tag
        shown: root.shown
        fillAlpha: root.fillAlpha
        holoScan: root.scan

        Item {
            id: holder
            width: parent.width
        }
    }

    Tether {
        visible: root.tetherX >= 0
        at: root.tetherX
        length: root.tetherLength
        sign: root.sign
        anchored: root.anchored
    }
}
