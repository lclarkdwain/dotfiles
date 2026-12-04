pragma Singleton
// Hyprland actions in the Lua dispatch syntax this config uses, and which special workspace each monitor shows
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io

Singleton {
    id: root

    // open special workspace per monitor name without the "special:" prefix, e.g. { "eDP-1": "communication" }
    property var special: ({})

    function focusWorkspace(id) {
        Hyprland.dispatch(`hl.dsp.focus({ workspace = "${id}" })`);
    }

    function toggleSpecial(name) {
        Hyprland.dispatch(`hl.dsp.workspace.toggle_special("${name}")`);
    }

    function setSpecial(monitor, workspace) {
        const next = Object.assign({}, special);
        next[monitor] = workspace.replace(/^special:/, "");
        special = next;
    }

    // "activespecial>>special:communication,eDP-1", with an empty name when it closes
    Connections {
        target: Hyprland
        function onRawEvent(event) {
            if (event.name !== "activespecial")
                return;
            const comma = event.data.lastIndexOf(",");
            root.setSpecial(event.data.slice(comma + 1), event.data.slice(0, comma));
        }
    }

    // what is already open when the shell starts
    Process {
        running: true
        command: ["hyprctl", "monitors", "-j"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    for (const m of JSON.parse(text))
                        root.setSpecial(m.name, m.specialWorkspace ? m.specialWorkspace.name : "");
                } catch (e) {}
            }
        }
    }
}
