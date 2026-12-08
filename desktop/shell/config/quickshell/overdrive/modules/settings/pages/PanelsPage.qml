// How the drop-down panels open; every switch writes shell.json straight away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    SettingsSection {
        title: "TODAY"

        SettingRow { label: "OPEN ON HOVER"; description: "Drop Today down when the pointer reaches the bar's clock. Off: click the clock or press Super+K."; ConfigToggle { section: "dashboard"; key: "hover" } }
    }

    SettingsSection {
        title: "SYSTEM MONITOR"

        SettingRow { label: "OPEN ON HOVER"; description: "Drop the system monitor down when the pointer reaches the bar's CPU/MEM island. Off: click the island."; ConfigToggle { section: "monitor"; key: "hover" } }
    }

    SettingsSection {
        title: "CONTROLS"

        SettingRow { label: "OPEN ON HOVER"; description: "Open Controls when the pointer reaches the screen's bottom-right corner. Off: press Super+N."; ConfigToggle { section: "sidebar"; key: "hover" } }
    }
}
