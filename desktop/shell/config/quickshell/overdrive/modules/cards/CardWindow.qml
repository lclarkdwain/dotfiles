// One card's overlay: the card drops under the island that opened it, tethered to it
import QtQuick
import qs.components
import qs.services
import qs.theme

PanelOverlay {
    id: root

    property string title: ""
    property color sign: Theme.accent
    property string style: "trace"
    property string tag: ""
    property real cardWidth: 400
    property Component body

    // the island's centre and bottom on screen; before any island click, the card sits at the right edge
    readonly property bool anchored: Panels.anchorX >= 0
    readonly property real cardX: anchored ? Math.max(12, Math.min(width - cardWidth - 12, Panels.anchorX - cardWidth / 2)) : width - cardWidth - 12

    HoloCard {
        x: root.cardX
        y: 56
        width: root.cardWidth
        height: implicitHeight
        title: root.title
        sign: root.sign
        style: root.style
        tag: root.tag
        shown: root.wanted
        tetherX: root.anchored ? Panels.anchorX - x : -1
        tetherLength: y - Panels.anchorBottom

        // loaded only while showing, so scanners and trackers stop with the card
        Loader {
            width: parent.width
            active: root.visible
            sourceComponent: root.body
        }
    }
}
