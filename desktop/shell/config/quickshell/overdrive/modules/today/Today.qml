// Today: one per screen, plus its shortcuts and IPC. Hovering the bar's clock opens it.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.components
import qs.modules.cards
import qs.services

Scope {
    // fetch weather at launch, so the first open already has it
    Component.onCompleted: Weather.refresh()

    Variants {
        model: Quickshell.screens

        DropWindow {
            name: "dashboard"
            hover: Panels.dashHover
            screenName: Panels.dashScreen
            anchorX: Panels.dashAnchorX
            // below the floating row when it shows, chained to it
            anchorBottom: Math.max(Panels.dashAnchorBottom, Panels.rowBottoms[modelData.name] || 0)
            hitTop: Panels.dashAnchorBottom
            title: "TODAY"
            subtitle: Qt.formatDate(clock.date, "ddd dd.MM").toUpperCase()
            // the dial brings its own rings; an orbit behind it would clash
            style: "trace"
            tag: "DAY-01"
            body: Component { TodayBody {} }
        }
    }

    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }

    // named "dashboard" still: Super+K and scripts call these
    IpcHandler {
        target: "dashboard"
        function toggle(): void { Panels.toggleDash(); }
    }

    IpcHandler {
        target: "weather"
        function setCity(name: string): void { Config.weather.city = name; }
        function refresh(): void { Weather.refresh(); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "dashboard"
        description: "Toggle Today"
        onPressed: Panels.toggleDash()
    }

    // compatibility with the old media panel's IPC target
    ShellAction {
        name: "media"
        description: "Open Today, which holds the media player"
        onTriggered: Panels.toggleDash()
    }

    // media keys; Hyprland binds overdrive:mediaToggle and friends
    Variants {
        model: [
            { name: "mediaToggle", description: "Play or pause media", run: () => Media.player && Media.player.togglePlaying() },
            { name: "mediaNext", description: "Next track", run: () => Media.player && Media.player.next() },
            { name: "mediaPrev", description: "Previous track", run: () => Media.player && Media.player.previous() },
            { name: "mediaStop", description: "Stop media", run: () => Media.player && Media.player.stop() }
        ]

        GlobalShortcut {
            required property var modelData
            appid: "overdrive"
            name: modelData.name
            description: modelData.description
            onPressed: modelData.run()
        }
    }
}
