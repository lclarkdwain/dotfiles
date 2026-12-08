// Redaction: covering private text in the shell while the screen is shared, or always
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    SettingsSection {
        title: "REDACTION"

        SettingRow { label: "REDACT WHILE SHARING"; description: "Cover IP addresses, network and device names, notification text, your user and host, and your city while the screen is shared, recorded or captured."; ConfigToggle { section: "privacy"; key: "autoRedact" } }
        SettingRow {
            label: "ALWAYS REDACT"
            description: "Keep them covered all the time. Resets at logout. Bindable: qs -c overdrive ipc call toggles redact"

            Toggle {
                on: Toggles.redact
                onToggled: Toggles.redact = !Toggles.redact
            }
        }
    }
}
