pragma Singleton
// Which full-screen panel is open; opening one closes the others. Also the dashboard's and sidebar's hover state.
import QtQuick
import Quickshell
import Quickshell.Hyprland

Singleton {
    id: root

    property string open: ""
    // centre x and bottom y, on screen, of the island that last opened a card
    property real anchorX: -1
    property real anchorBottom: 38
    // every panel open can name; a typo otherwise just closes everything with no error
    readonly property var names: ["launcher", "power", "switcher", "wallpaper", "sidebar", "net", "bt", "sound", "dashboard", "keys", "kill"]

    onOpenChanged: {
        if (open !== "" && !names.includes(open))
            console.warn(`Panels: no panel named "${open}"`);
    }

    // dashboard: which screen and which tab
    property string dashScreen: ""
    property int dashTab: 0
    // the clock's centre x on its screen, for Today's tether; -1 before any clock reported it
    property real dashAnchorX: -1
    readonly property var dashTabs: ["OVERVIEW", "MEDIA", "PERFORMANCE", "WEATHER", "PROCESSES"]

    // the bar's clock opens the dashboard on hover; the screen's bottom-right corner opens Controls
    readonly property HoverOpen dashHover: HoverOpen {
        name: "dashboard"
        enabled: Config.dashboard.hover
    }
    readonly property HoverOpen sidebarHover: HoverOpen {
        name: "sidebar"
        enabled: Config.sidebar.hover
    }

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
        sidebarHover.pinned = open === "sidebar";
    }

    // a card that drops from an island: remember where the island is, for the tether
    function toggleFrom(name, island) {
        const p = island.mapToItem(null, island.width / 2, island.height);
        anchorX = p.x;
        anchorBottom = p.y;
        toggle(name);
    }

    function close() {
        open = "";
        dashHover.pinned = false;
        sidebarHover.pinned = false;
    }

    // key or click: pin it open on the focused screen, or close it when already showing that tab
    function toggleDash(tab) {
        if (open === "dashboard" && dashHover.pinned && (tab === undefined || tab === dashTab)) {
            close();
            return;
        }
        // an index past the last tab would open it blank
        if (tab !== undefined && tab >= 0 && tab < dashTabs.length)
            dashTab = tab;
        dashScreen = Hyprland.focusedMonitor ? Hyprland.focusedMonitor.name : "";
        dashHover.pinned = true;
        open = "dashboard";
    }

    // hovering a clock opens the dashboard on that clock's screen
    function hoverClock(screen, hovered, island) {
        if (hovered && open !== "dashboard") {
            dashScreen = screen;
            if (island)
                dashAnchorX = island.mapToItem(null, island.width / 2, 0).x;
        }
        dashHover.hoverTrigger(hovered);
    }
}
