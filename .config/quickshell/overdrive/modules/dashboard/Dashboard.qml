// Dashboard: one drop-down per screen, plus its shortcuts and IPC. Hovering the bar's clock opens it.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.services

Scope {
    // fetch weather at launch, so the first open already has it
    Component.onCompleted: Weather.refresh()

    Variants {
        model: Quickshell.screens

        DashboardWindow {}
    }

    IpcHandler {
        target: "dashboard"
        function toggle(): void { Panels.toggleDash(); }
        function tab(index: int): void { Panels.toggleDash(index); }
    }

    IpcHandler {
        target: "weather"
        function setCity(name: string): void { Config.weather.city = name; }
        function refresh(): void { Weather.refresh(); }
    }

    // compatibility with the old media panel's IPC target
    IpcHandler {
        target: "media"
        function toggle(): void { Panels.toggleDash(1); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "dashboard"
        description: "Toggle the dashboard"
        onPressed: Panels.toggleDash()
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "media"
        description: "Open the dashboard's media tab"
        onPressed: Panels.toggleDash(1)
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
