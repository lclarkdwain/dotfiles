// A large hover-opened card under a bar island, for one screen: Today, the system monitor. Laid out like
// CardWindow's cards (a full-screen layer, so the hologram frame can reach past the card's edges), but only
// the card and the gap up to the bar take the pointer, so the bar stays usable and hovering can close it.
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

PanelWindow {
    id: root

    required property var modelData
    // the Panels name this window shows for, and its hover state
    required property string name
    required property HoverOpen hover
    // the screen it is wanted on ("" for any), and the island's centre x and bottom y on that screen
    property string screenName: ""
    property real anchorX: -1
    property real anchorBottom: 38
    // where the hover zone starts, when the tether hangs from something below the island
    property real hitTop: anchorBottom
    property string title: ""
    property string subtitle: ""
    property color sign: Theme.accent
    property string style: "trace"
    property string tag: ""
    property Component body
    // see-through: the sub-panels inside carry their own backing for the text
    property real fillAlpha: 0.5
    property bool scan: true

    readonly property bool shown: Panels.open === name && (screenName === "" || screenName === modelData.name)
    // where the card sits: under the island, kept on screen
    readonly property real cardX: anchorX >= 0 ? Math.max(12, Math.min(width - card.width - 12, anchorX - card.width / 2)) : (width - card.width) / 2

    screen: modelData
    visible: shown || tear.present
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "overdrive-" + name
    // hover-opened: never takes the keyboard; pinned: Esc closes
    WlrLayershell.keyboardFocus: shown && hover.pinned ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
    mask: Region { item: hit }

    Item {
        id: hit
        x: card.x
        y: root.hitTop
        width: card.width
        height: card.y + card.height - y
    }

    // on the window, an ancestor of the card: on a sibling, a click inside the card ended the hover and closed it
    HoverHandler {
        onHoveredChanged: root.hover.panelHovered = hovered
    }

    Item {
        focus: root.shown
        Keys.onEscapePressed: Panels.close()
    }

    Glitch {
        id: tear
        anchors.fill: parent
        shown: root.shown

        HoloCard {
            id: card
            x: root.cardX
            y: Math.max(56, root.anchorBottom + 18)
            width: implicitWidth
            // before the body loads, a stand-in size keeps the card sensible
            implicitWidth: (body.item ? body.item.width : 1000) + 2 * Tokens.s6
            height: implicitHeight
            title: root.title
            subtitle: root.subtitle
            sign: root.sign
            style: root.style
            tag: root.tag
            shown: root.shown
            fillAlpha: root.fillAlpha
            scan: root.scan
            tetherX: root.anchorX >= 0 ? root.anchorX - x : -1
            tetherLength: y - root.anchorBottom
            anchored: root.hover.pinned

            // loaded only while showing, so its samplers and animations stop with it
            Loader {
                id: body
                active: root.shown || tear.present
                sourceComponent: root.body
            }
        }
    }
}
