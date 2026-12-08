// What the bar, desktop and dashboard show; every switch writes shell.json straight away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    component Switch: Toggle {
        required property string section
        required property string key
        on: Config[section][key]
        onToggled: Config[section][key] = !Config[section][key]
    }

    SettingsSection {
        title: "BAR"

        SettingRow { label: "WORKSPACES"; description: "Workspace cells on the left; the ones that do not fit fold into a range cell that opens on hover."; Switch { section: "bar"; key: "workspaces" } }
        SettingRow { label: "OPEN WINDOWS"; description: "Each workspace cell shows its windows' icons; click one to focus it, middle-click to close it."; Switch { section: "bar"; key: "windows" } }
        SettingRow { label: "MEDIA"; description: "Track title while something plays; opens Today, which holds the player."; Switch { section: "bar"; key: "media" } }
        SettingRow { label: "TRAY"; description: "System tray icons, after the workspaces."; Switch { section: "bar"; key: "tray" } }
        SettingRow { label: "UPDATES"; description: "Pending update count beside the clock, only when there are some."; Switch { section: "bar"; key: "updates" } }
        SettingRow { label: "AUDIO VISUALISER"; description: "A solid coral audio waveform behind the clock while something plays."; Switch { section: "bar"; key: "visualiser" } }
        SettingRow { label: "CPU"; description: "Processor load, the first meter of the SYS plate."; Switch { section: "bar"; key: "cpu" } }
        SettingRow { label: "MEMORY"; description: "Memory use, the second meter of the SYS plate."; Switch { section: "bar"; key: "mem" } }
        SettingRow { label: "VOLUME"; description: "Volume meter; scroll to change, click for the audio panel."; Switch { section: "bar"; key: "vol" } }
        SettingRow { label: "NETWORK"; description: "Connection and signal icon; click for the network panel."; Switch { section: "bar"; key: "net" } }
        SettingRow { label: "BLUETOOTH"; description: "Bluetooth icon; click for the device panel."; Switch { section: "bar"; key: "bt" } }
        SettingRow { label: "BATTERY"; description: "Charge meter, on laptops."; Switch { section: "bar"; key: "bat" } }
    }

    SettingsSection {
        title: "DESKTOP"

        SettingRow { label: "TELEMETRY HUD"; description: "Live system readouts and feeds on empty workspaces."; Switch { section: "desktop"; key: "hud" } }
        SettingRow { label: "MEDIA CARD"; description: "Now-playing card in the bottom left of empty workspaces."; Switch { section: "desktop"; key: "mediaCard" } }
    }

    SettingsSection {
        title: "PRIVACY"

        SettingRow { label: "REDACT WHILE SHARING"; description: "Cover IP addresses, network and device names, notification text, your user and host, and your city while the screen is shared, recorded or captured."; Switch { section: "privacy"; key: "autoRedact" } }
        SettingRow {
            label: "ALWAYS REDACT"
            description: "Keep them covered all the time. Resets at logout. Bindable: qs -c overdrive ipc call toggles redact"

            Toggle {
                on: Toggles.redact
                onToggled: Toggles.redact = !Toggles.redact
            }
        }
    }

    SettingsSection {
        title: "TODAY"

        SettingRow { label: "OPEN ON HOVER"; description: "Drop Today down when the pointer reaches the bar's clock. Off: click the clock or press Super+K."; Switch { section: "dashboard"; key: "hover" } }
    }

    SettingsSection {
        title: "SYSTEM MONITOR"

        SettingRow { label: "OPEN ON HOVER"; description: "Drop the system monitor down when the pointer reaches the bar's CPU/MEM island. Off: click the island."; Switch { section: "monitor"; key: "hover" } }
    }

    SettingsSection {
        title: "SIDEBAR"

        SettingRow { label: "OPEN ON HOVER"; description: "Open Controls when the pointer reaches the screen's bottom-right corner. Off: press Super+N."; Switch { section: "sidebar"; key: "hover" } }
    }
}
