// Pop-up behaviour; writes shell.json straight away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    SettingsSection {
        title: "POP-UPS"

        SettingRow {
            label: "DO NOT DISTURB"
            description: "Hold pop-ups back; critical ones still show. They stay in Controls to read later."

            Toggle {
                on: Toggles.dnd
                onToggled: Toggles.dnd = !Toggles.dnd
            }
        }

        SettingRow {
            label: "HOW LONG POP-UPS STAY"
            description: Config.notifications.duration + " s, when the app does not set its own time. Hovering a pop-up holds it."
            Level { current: Config.notifications.duration; max: 30; whole: true; onPicked: v => Config.notifications.duration = Math.max(2, v) }
        }

        SettingRow {
            label: "CRITICAL ONES STAY"
            description: "Critical pop-ups, such as a low battery, wait for you to dismiss them."
            ConfigToggle { section: "notifications"; key: "criticalStays" }
        }
    }
}
