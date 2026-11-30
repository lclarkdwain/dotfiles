pragma Singleton
// Which full-screen panel is open; opening one closes the others. Also the dashboard's hover state.
import QtQuick
import Quickshell
import Quickshell.Hyprland

Singleton {
    id: root

    property string open: ""

    // dashboard: which screen, which tab, and whether a key or click pinned it open
    property string dashScreen: ""
    property int dashTab: 0
    property bool dashPinned: false
    property bool clockHovered: false
    property bool dashHovered: false

    // settings is a normal window, so it sits outside the one-panel-at-a-time rule
    property bool settingsOpen: false
    property int settingsPage: 0

    function toggleSettings() {
        settingsOpen = !settingsOpen;
    }

    function openSettings(page) {
        if (page !== undefined && page >= 0)
            settingsPage = page;
        settingsOpen = true;
        open = "";
    }

    function toggle(name) {
        open = open === name ? "" : name;
    }

    function close() {
        open = "";
        dashPinned = false;
    }

    // key or click: pin it open on the focused screen, or close it when already showing that tab
    function toggleDash(tab) {
        if (open === "dashboard" && dashPinned && (tab === undefined || tab === dashTab)) {
            close();
            return;
        }
        // the dashboard has tabs 0-3; anything else would open it blank
        if (tab !== undefined && tab >= 0 && tab <= 3)
            dashTab = tab;
        dashScreen = Hyprland.focusedMonitor ? Hyprland.focusedMonitor.name : "";
        dashPinned = true;
        open = "dashboard";
    }

    // the bar's clock reports hover; hovering opens the dashboard on that screen
    function hoverClock(screen, hovered) {
        clockHovered = hovered;
        if (hovered && open !== "dashboard" && Config.dashboard.hover) {
            dashScreen = screen;
            dashPinned = false;
            open = "dashboard";
        }
    }

    onClockHoveredChanged: hoverClose.restart()
    onDashHoveredChanged: hoverClose.restart()

    // close a hover-opened dashboard shortly after the pointer leaves both clock and dashboard
    Timer {
        id: hoverClose
        interval: 350
        onTriggered: {
            if (root.open === "dashboard" && !root.dashPinned && !root.clockHovered && !root.dashHovered)
                root.open = "";
        }
    }
}
