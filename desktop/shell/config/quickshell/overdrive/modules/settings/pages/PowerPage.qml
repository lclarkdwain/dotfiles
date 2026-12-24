// Power profile, the idle steps (written for hypridle, which restarts to read them) and the battery's charge limit
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    // the path hypridle.conf sources, which cannot read XDG_CONFIG_HOME
    readonly property string idleFile: Quickshell.env("HOME") + "/.config/hypr/user/idle.local.conf"
    // hypridle has no "never"; a year idle is close enough
    readonly property int never: 525600
    property string conservation: ""

    function minutes(m) {
        return m === 0 ? "Never" : m + " min";
    }

    function writeIdle() {
        const i = Config.idle;
        const s = m => (m === 0 ? root.never : m) * 60;
        idle.setText("# written by Settings > Power & Idle; edit there\n"
            + "$lockAfter = " + s(i.lock) + "\n$screenOffAfter = " + s(i.screenOff) + "\n$suspendAfter = " + s(i.suspend) + "\n");
        // quiet when it works: this follows every slider change, and the page may be closing
        Jobs.act("Applying the idle times", ["systemctl", "--user", "restart", "hypridle.service"]);
    }

    Component.onCompleted: Commands.refresh()
    onActed: Commands.refresh()
    // closed before the debounce ran: write now rather than lose the change
    Component.onDestruction: if (apply.running)
        root.writeIdle()

    FileView {
        id: idle
        path: root.idleFile
        printErrors: false
        // the write finishes before hypridle restarts to read it
        blockWrites: true
        onSaveFailed: err => Jobs.notify("Saving the idle times", FileViewError.toString(err))
    }
    // one write after the slider stops, not one per step
    Timer {
        id: apply
        interval: 800
        onTriggered: root.writeIdle()
    }
    // Lenovo's conservation mode; other laptops show no battery section
    Process {
        running: true
        command: ["sh", "-c", "cat /sys/bus/platform/drivers/ideapad_acpi/*/conservation_mode 2>/dev/null"]
        stdout: StdioCollector {
            onStreamFinished: root.conservation = text.trim()
        }
    }

    SettingsSection {
        title: "POWER PROFILE"

        SettingRow {
            label: "PROFILE"
            description: "Balanced suits most work; performance runs hotter and louder; power saver stretches the battery."

            Row {
                spacing: 8
                Repeater {
                    model: [["BALANCED", "balanced"], ["PERFORMANCE", "performance"], ["POWER SAVER", "power-saver"]]
                    Button {
                        required property var modelData
                        text: modelData[0]
                        primary: Commands.profile === modelData[1]
                        enabled: !root.acting
                        onClicked: root.act("POWER PROFILE " + modelData[0], ["powerprofilesctl", "set", modelData[1]])
                    }
                }
            }
        }
    }

    SettingsSection {
        title: "IDLE"

        SettingRow {
            label: "LOCK AFTER"
            description: root.minutes(Config.idle.lock) + " without input."
            Level { current: Config.idle.lock; max: 120; whole: true; onPicked: v => { Config.idle.lock = v; apply.restart(); } }
        }

        SettingRow {
            label: "SCREEN OFF AFTER"
            description: root.minutes(Config.idle.screenOff) + " without input. Any key or movement wakes it."
            Level { current: Config.idle.screenOff; max: 120; whole: true; onPicked: v => { Config.idle.screenOff = v; apply.restart(); } }
        }

        SettingRow {
            label: "SUSPEND AFTER"
            description: root.minutes(Config.idle.suspend) + " without input. Keep Awake in Controls holds all three off."
            Level { current: Config.idle.suspend; max: 240; whole: true; onPicked: v => { Config.idle.suspend = v; apply.restart(); } }
        }
    }

    SettingsSection {
        visible: root.conservation !== ""
        title: "BATTERY"

        SettingRow {
            label: "CHARGE LIMIT"
            description: (root.conservation === "1" ? "On: the battery stops charging short of full, which keeps it healthy on a laptop that stays plugged in." : "Off: the battery charges to full.") + " Changing it needs root; not offered here yet."
            Txt { role: "label"; text: root.conservation === "1" ? "ON" : "OFF"; color: root.conservation === "1" ? Theme.accent : Theme.muted }
        }
    }
}
