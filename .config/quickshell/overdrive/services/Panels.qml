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
    readonly property var dashTabs: ["OVERVIEW", "MEDIA", "PERFORMANCE", "WEATHER"]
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
        sidebarPinned = open === "sidebar";
    }

    function close() {
        open = "";
        dashPinned = false;
        sidebarPinned = false;
    }

    // sidebar: a key or click pins it open; the screen's bottom-right corner opens it on hover
    property bool sidebarPinned: false
    property bool cornerHovered: false
    property bool sidebarHovered: false

    function hoverCorner(hovered) {
        cornerHovered = hovered;
        if (hovered && open !== "sidebar" && Config.sidebar.hover) {
            sidebarPinned = false;
            open = "sidebar";
        }
    }

    onCornerHoveredChanged: sidebarClose.restart()
    onSidebarHoveredChanged: sidebarClose.restart()

    // close a hover-opened sidebar shortly after the pointer leaves both corner and panel
    Timer {
        id: sidebarClose
        interval: 350
        onTriggered: {
            if (root.open === "sidebar" && !root.sidebarPinned && !root.cornerHovered && !root.sidebarHovered)
                root.open = "";
        }
    }

    // key or click: pin it open on the focused screen, or close it when already showing that tab
    function toggleDash(tab) {
        if (open === "dashboard" && dashPinned && (tab === undefined || tab === dashTab)) {
            close();
            return;
        }
        // an index past the last tab would open it blank
        if (tab !== undefined && tab >= 0 && tab < dashTabs.length)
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
