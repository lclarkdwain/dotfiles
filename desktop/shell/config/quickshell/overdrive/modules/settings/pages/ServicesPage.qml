// User services the desktop relies on: running state, start at login, toggle. The ones it cannot do without
// (essential, as their modules are) are restarted here, never switched off
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: query.running

    readonly property var units: [
        { unit: "overdrive-update-check.timer", label: "UPDATE CHECK", description: "Counts pending updates after login and every 6 hours." },
        { unit: "overdrive-doctor.timer", label: "HEALTH CHECK", description: "Post-login system health report, notifies on problems." },
        { unit: "overdrive-agent.service", label: "AGENT DAEMON", description: "Starts the agents that wait their turn, and stops what resting ones leave running." },
        { unit: "hyprpolkitagent.service", label: "POLKIT AGENT", description: "Password prompts for admin actions.", restart: ["hyprpolkitagent.service"] },
        { unit: "ydotool.service", label: "YDOTOOL", description: "Types the latest clipboard entry (Ctrl+Shift+Alt+V)." },
        { unit: "pipewire.service", label: "PIPEWIRE", description: "Audio and screen sharing. A restart cuts sound for a moment, and calls and recordings with it.",
            restart: ["pipewire.service", "pipewire-pulse.service", "wireplumber.service"] }
    ]
    // unit -> { active, enabled }
    property var states: ({})

    function refresh() {
        query.running = true;
    }

    function toggle(u) {
        const on = (states[u.unit] || {}).enabled;
        act(u.label + (on ? " OFF" : " ON"), ["systemctl", "--user", on ? "disable" : "enable", "--now", u.unit]);
    }

    onActed: later.restart()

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
        text: "SWITCHING ONE OFF STOPS IT NOW AND AT LOGIN. THE POLKIT AGENT AND PIPEWIRE ARE ESSENTIAL: THEY RESTART, BUT DO NOT SWITCH OFF. THE SHELL, WALLPAPER AND IDLE LOCK START WITH HYPRLAND, NOT HERE."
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
                visible: !row.modelData.restart || !row.unitState.enabled
                on: row.unitState.enabled
                opacity: row.unitState.missing ? 0.4 : 1
                onToggled: if (!row.unitState.missing) root.toggle(row.modelData)
            }

            Button {
                visible: row.modelData.restart !== undefined && row.unitState.enabled
                text: "RESTART"
                confirm: true
                enabled: !root.acting
                onClicked: root.act("RESTART " + row.modelData.label, ["systemctl", "--user", "restart", ...row.modelData.restart])
            }
        }
    }

    Button {
        text: "REFRESH"
        busy: query.running
        onClicked: root.refresh()
    }
}
