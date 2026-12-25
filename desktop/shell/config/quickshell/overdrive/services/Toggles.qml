pragma Singleton
// Quick toggles: do-not-disturb, game mode (no animations, blur, shadows, gaps, bar lights, music visuals or HUD), keep-awake and redaction
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io

Singleton {
    id: root

    property alias dnd: state.dnd
    property alias gameMode: state.gameMode
    property alias keepAwake: state.keepAwake
    property alias redact: state.redact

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
            property bool redact: false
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

    // keep-awake: hold a logind idle lock, which hypridle honours; cat exits when the shell dies
    Process {
        running: root.keepAwake
        stdinEnabled: true
        command: ["systemd-inhibit", "--what=idle", "--who=overdrive", "--why=Keep-awake toggle", "cat"]
    }

    IpcHandler {
        target: "toggles"
        function dnd(): void { root.dnd = !root.dnd; }
        function gameMode(): void { root.gameMode = !root.gameMode; }
        function keepAwake(): void { root.keepAwake = !root.keepAwake; }
        function redact(): void { root.redact = !root.redact; }
    }
}
