// Today for one screen: the card drops under the bar's clock, tethered to it
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.components
import qs.modules.cards
import qs.services
import qs.theme

PanelWindow {
    id: root

    required property var modelData
    readonly property bool shown: Panels.open === "dashboard" && (Panels.dashScreen === "" || Panels.dashScreen === modelData.name)
    // the gap between the bar and the card, which the tether crosses
    readonly property int drop: 10

    screen: modelData
    visible: shown || tear.present
    anchors.top: true
    implicitWidth: card.width
    implicitHeight: card.height + drop
    color: "transparent"
    exclusionMode: ExclusionMode.Normal
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-today"
    // hover-opened: never takes the keyboard; pinned: Esc closes
    WlrLayershell.keyboardFocus: shown && Panels.dashHover.pinned ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

    HoverHandler {
        onHoveredChanged: Panels.dashHover.panelHovered = hovered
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
            y: root.drop
            width: implicitWidth
            // before the body loads, a stand-in size keeps the window non-empty
            implicitWidth: (body.item ? body.item.width : 1000) + 2 * Tokens.s6
            height: implicitHeight
            title: "TODAY"
            subtitle: Qt.formatDate(clock.date, "ddd dd.MM").toUpperCase()
            // the dial brings its own rings; an orbit behind it would clash
            style: "trace"
            tag: "DAY-01"
            shown: root.shown
            // the window is centred on the screen; the clock may sit off centre when UPD or RST show beside it
            tetherX: Panels.dashAnchorX >= 0 ? Panels.dashAnchorX - (root.modelData.width - root.width) / 2 : width / 2
            tetherLength: root.drop

            // only while showing, so its trackers and viewers stop with it
            Loader {
                id: body
                active: root.shown || tear.present
                sourceComponent: TodayBody {}
            }
        }
    }

    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }
}
