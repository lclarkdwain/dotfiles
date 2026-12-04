// User services the desktop relies on: running state, start at login, toggle
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var units: [
        { unit: "overdrive-update-check.timer", label: "UPDATE CHECK", description: "Counts pending updates after login and every 6 hours." },
        { unit: "sddm-sync.path", label: "LOGIN SCREEN SYNC", description: "Copies the wallpaper and palette to the SDDM theme." },
        { unit: "overdrive-doctor.timer", label: "HEALTH CHECK", description: "Post-login system health report, notifies on problems." },
        { unit: "hyprpolkitagent.service", label: "POLKIT AGENT", description: "Password prompts for admin actions." },
        { unit: "ydotool.service", label: "YDOTOOL", description: "Types the latest clipboard entry (Ctrl+Shift+Alt+V)." },
        { unit: "pipewire.service", label: "PIPEWIRE", description: "Audio and screen sharing." }
    ]
    // unit -> { active, enabled }
    property var states: ({})

    function refresh() {
        query.running = true;
    }

    function toggle(unit) {
        const s = states[unit] || {};
        Quickshell.execDetached(["systemctl", "--user", s.enabled ? "disable" : "enable", "--now", unit]);
        later.restart();
    }

    Component.onCompleted: refresh()

    Process {
        id: query
        command: ["sh", "-c", root.units.map(u => `printf '%s %s %s\\n' ${u.unit} "$(systemctl --user is-active ${u.unit})" "$(systemctl --user is-enabled ${u.unit} 2>/dev/null || echo missing)"`).join("; ")]
        stdout: StdioCollector {
            onStreamFinished: {
                const s = {};
                for (const l of text.trim().split("\n")) {
                    const [unit, active, enabled] = l.split(" ");
                    s[unit] = { active: active === "active", enabled: enabled === "enabled" || enabled === "static", missing: enabled === "missing" || enabled === "not-found" };
                }
                root.states = s;
            }
        }
    }

    Timer {
        id: later
        interval: 800
        onTriggered: root.refresh()
    }

    Note {
        width: parent.width
        wrapMode: Text.Wrap
        text: "SWITCHING ONE OFF STOPS IT NOW AND AT LOGIN. THE SHELL, WALLPAPER AND IDLE LOCK START WITH HYPRLAND, NOT HERE."
    }

    Repeater {
        model: root.units

        SettingRow {
            id: row

            required property var modelData
            readonly property var unitState: root.states[modelData.unit] || { active: false, enabled: false, missing: true }

            label: modelData.label
            description: modelData.description + "\n" + modelData.unit + "  //  " + (unitState.missing ? "NOT INSTALLED" : (unitState.active ? "RUNNING" : "STOPPED") + (unitState.enabled ? ", STARTS AT LOGIN" : ""))

            Toggle {
                on: row.unitState.enabled
                opacity: row.unitState.missing ? 0.4 : 1
                onToggled: if (!row.unitState.missing) root.toggle(row.modelData.unit)
            }
        }
    }

    Button {
        text: "REFRESH"
        onClicked: root.refresh()
    }
}
