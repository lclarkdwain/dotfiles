// The system monitor: one per screen, plus its shortcut and IPC. Hovering the bar's CPU/MEM island opens it.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.modules.cards
import qs.services
import qs.theme

Scope {
    Variants {
        model: Quickshell.screens

        DropWindow {
            name: "monitor"
            hover: Panels.monitorHover
            screenName: Panels.monitorScreen
            anchorX: Panels.monitorAnchorX
            anchorBottom: Panels.monitorAnchorBottom
            title: "SYSTEM"
            subtitle: "MONITOR"
            sign: Theme.sign.system
            style: "lattice"
            // the numbers move enough; a sweeping line over them distracts
            scan: false
            tag: "SYS-02"
            body: Component { MonitorBody {} }
        }
    }

    IpcHandler {
        target: "monitor"
        function toggle(): void { Panels.toggleMonitor(); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "monitor"
        description: "Toggle the system monitor"
        onPressed: Panels.toggleMonitor()
    }
}
