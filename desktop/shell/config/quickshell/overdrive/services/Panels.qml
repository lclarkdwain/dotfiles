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
    readonly property var names: ["launcher", "power", "switcher", "wallpaper", "sidebar", "net", "bt", "sound", "dashboard", "monitor", "keys", "kill"]

    onOpenChanged: {
        if (open !== "" && !names.includes(open))
            console.warn(`Panels: no panel named "${open}"`);
    }

    // Today (still named "dashboard" for its IPC and shortcut): which screen
    property string dashScreen: ""
    // the clock's centre x and bottom on its screen, for Today's tether; x -1 before any clock reported it
    property real dashAnchorX: -1
    property real dashAnchorBottom: 38
    // the screen whose floating row a right-click on the clock opened, "" for none
    property string rowScreen: ""
    function toggleRow(screen) {
        rowScreen = rowScreen === screen ? "" : screen;
    }
    // each screen's floating row bottom, 0 while hidden: Today hangs below it
    property var rowBottoms: ({})
    function setRowBottom(screen, bottom) {
        if ((rowBottoms[screen] || 0) !== bottom)
            rowBottoms = Object.assign({}, rowBottoms, { [screen]: bottom });
    }

    // the bar's clock opens the dashboard on hover; the screen's bottom-right corner opens Controls
    readonly property HoverOpen dashHover: HoverOpen {
        name: "dashboard"
        enabled: Config.dashboard.hover
    }
    readonly property HoverOpen monitorHover: HoverOpen {
        name: "monitor"
        enabled: Config.monitor.hover
    }
    property string monitorScreen: ""
    property real monitorAnchorX: -1
    property real monitorAnchorBottom: 38
    readonly property HoverOpen sidebarHover: HoverOpen {
        name: "sidebar"
        enabled: Config.sidebar.hover
    }

    // settings is a normal window, so it sits outside the one-panel-at-a-time rule
    property bool settingsOpen: false
    property int settingsPage: 0
    // the Overdrive window, a normal window too
    property bool systemOpen: false
    property int systemPage: 0
    // a setting to scroll to and flash once its page shows: its label, a newline, its description
    property string settingsFocus: ""

    function toggleSettings() {
        settingsOpen = !settingsOpen;
    }

    function openSettings(page) {
        if (page !== undefined && page >= 0)
            settingsPage = page;
        settingsOpen = true;
        open = "";
    }

    function toggleSystem() {
        systemOpen = !systemOpen;
    }

    function openSystem(page) {
        if (page !== undefined && page >= 0)
            systemPage = page;
        systemOpen = true;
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
        monitorHover.pinned = false;
        sidebarHover.pinned = false;
    }

    // where an island hangs its drop: its centre x and its bottom, on screen
    function clockAt(island) {
        const p = island.mapToItem(null, island.width / 2, island.height);
        dashAnchorX = p.x;
        dashAnchorBottom = p.y;
    }
    function monitorAt(island) {
        const p = island.mapToItem(null, island.width / 2, island.height);
        monitorAnchorX = p.x;
        monitorAnchorBottom = p.y;
    }

    // key or click: pin the monitor open on the focused screen, or close it when pinned
    function toggleMonitor() {
        if (open === "monitor" && monitorHover.pinned) {
            close();
            return;
        }
        monitorScreen = Hyprland.focusedMonitor ? Hyprland.focusedMonitor.name : "";
        monitorHover.pinned = true;
        open = "monitor";
    }

    // hovering the CPU/MEM island opens the monitor on that island's screen
    function hoverMonitor(screen, hovered, island) {
        if (hovered && open !== "monitor") {
            monitorScreen = screen;
            monitorAt(island);
        }
        monitorHover.hoverTrigger(hovered);
    }

    // key or click: pin Today open on the focused screen, or close it when pinned
    function toggleDash() {
        if (open === "dashboard" && dashHover.pinned) {
            close();
            return;
        }
        dashScreen = Hyprland.focusedMonitor ? Hyprland.focusedMonitor.name : "";
        dashHover.pinned = true;
        open = "dashboard";
    }

    // hovering a clock opens the dashboard on that clock's screen
    function hoverClock(screen, hovered, island) {
        if (hovered && open !== "dashboard") {
            dashScreen = screen;
            if (island)
                clockAt(island);
        }
        dashHover.hoverTrigger(hovered);
    }
}
