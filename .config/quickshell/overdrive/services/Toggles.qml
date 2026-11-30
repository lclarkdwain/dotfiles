pragma Singleton
// Quick toggles: do-not-disturb, game mode (no animations, blur, shadows or gaps) and keep-awake
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland

Singleton {
    id: root

    property alias dnd: state.dnd
    property alias gameMode: state.gameMode
    property alias keepAwake: state.keepAwake

    // runtime file: toggles survive a shell restart and reset at logout
    FileView {
        path: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-toggles.json"
        atomicWrites: true
        onAdapterUpdated: writeAdapter()
        // first start this login: create the file with the defaults
        onLoadFailed: err => {
            if (err === FileViewError.FileNotFound)
                writeAdapter();
        }

        JsonAdapter {
            id: state

            property bool dnd: false
            property bool gameMode: false
            property bool keepAwake: false
        }
    }

    function applyGameMode() {
        Quickshell.execDetached(["hyprctl", "eval", "hl.config({ animations = { enabled = false }, decoration = { blur = { enabled = false }, shadow = { enabled = false }, glow = { enabled = false } }, general = { gaps_in = 0, gaps_out = 0 } })"]);
    }

    // a reload rebuilds every option from the config files
    onGameModeChanged: gameMode ? applyGameMode() : Quickshell.execDetached(["hyprctl", "reload"])

    // re-apply game mode if the config reloads while it is on
    Connections {
        target: Hyprland
        function onRawEvent(event) {
            if (event.name === "configreloaded" && root.gameMode)
                root.applyGameMode();
        }
    }

    // keep-awake: an idle inhibitor needs a surface, so hold an invisible one on every screen;
    // Variants rebuilds them when a monitor reconnects, which destroys the old surface
    Variants {
        model: root.keepAwake ? Quickshell.screens : []

        Scope {
            id: holder

            required property var modelData

            IdleInhibitor {
                enabled: true
                window: PanelWindow {
                    screen: holder.modelData
                    implicitWidth: 0
                    implicitHeight: 0
                    color: "transparent"
                    mask: Region {}
                    WlrLayershell.namespace: "overdrive-inhibitor"
                }
            }
        }
    }

    IpcHandler {
        target: "toggles"
        function dnd(): void { root.dnd = !root.dnd; }
        function gameMode(): void { root.gameMode = !root.gameMode; }
        function keepAwake(): void { root.keepAwake = !root.keepAwake; }
    }
}
