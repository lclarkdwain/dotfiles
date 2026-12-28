// Controls (Super+N): drops from under the bar's right group and runs to the screen's bottom
import QtQuick
import Quickshell
import qs.components
import qs.services
import qs.theme

PanelOverlay {
    id: root

    readonly property bool shown: Panels.open === "sidebar"

    // counted only on a real change, and handed back if it goes away while shown
    property bool counted: false
    onShownChanged: {
        if (shown === counted)
            return;
        Vpn.viewers += shown ? 1 : -1;
        Recorder.viewers += shown ? 1 : -1;
        NightLight.viewers += shown ? 1 : -1;
        counted = shown;
        // open long enough to have been read, not a brush against the hot corner
        if (!shown && looked)
            Notifs.readAll();
        looked = false;
    }
    property bool looked: false
    Timer { running: root.shown; interval: 1000; onTriggered: root.looked = true }
    Component.onDestruction: if (counted) {
        Vpn.viewers--;
        Recorder.viewers--;
        NightLight.viewers--;
    }

    name: "sidebar"

    ShellAction {
        name: "sidebar"
        description: "Toggle Controls: quick toggles, recording and notifications"
        onTriggered: Panels.toggle("sidebar")
    }

    // the window lives all session, so the date needs a clock to roll over at midnight
    SystemClock {
        id: today
        precision: SystemClock.Hours
    }

    // the panel plus its margins down to the screen corner, so the pointer can travel from the hot corner
    Item {
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.topMargin: 56
        anchors.bottom: parent.bottom
        width: 460 + 24

        HoverHandler {
            onHoveredChanged: Panels.sidebarHover.panelHovered = hovered
        }

        HoloCard {
            id: card
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 24
            width: 460
            title: "CONTROLS"
            subtitle: Qt.formatDate(today.date, "ddd dd.MM").toUpperCase()
            tag: "CTL-01"
            shown: root.wanted
            tetherX: -1

            Loader {
                width: parent.width
                active: root.visible
                sourceComponent: ControlsBody {
                    width: card.width - 2 * Tokens.s6
                    fillHeight: card.height - Tokens.px(50) - Tokens.s6
                    onDone: Panels.close()
                }
            }
        }
    }
}
