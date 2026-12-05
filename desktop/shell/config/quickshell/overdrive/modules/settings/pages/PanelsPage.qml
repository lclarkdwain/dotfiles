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

    Heading { text: "BAR"; topPadding: 0 }

    SettingRow { label: "WORKSPACES"; description: "Numbered workspace cells on the left."; Switch { section: "bar"; key: "workspaces" } }
    SettingRow { label: "OPEN WINDOWS"; description: "Icons of the windows on the current workspace; click to focus, middle-click to close."; Switch { section: "bar"; key: "windows" } }
    SettingRow { label: "ALL WORKSPACES"; description: "List windows from every workspace instead of only the current one."; Switch { section: "bar"; key: "allWindows" } }
    SettingRow { label: "MEDIA"; description: "Track title while something plays; opens the dashboard's media tab."; Switch { section: "bar"; key: "media" } }
    SettingRow { label: "TRAY"; description: "System tray icons, after the open windows."; Switch { section: "bar"; key: "tray" } }
    SettingRow { label: "UPDATES"; description: "Pending update count beside the clock, only when there are some."; Switch { section: "bar"; key: "updates" } }
    SettingRow { label: "AUDIO VISUALISER"; description: "A solid coral audio waveform behind the clock while something plays."; Switch { section: "bar"; key: "visualiser" } }
    SettingRow { label: "CPU"; description: "Processor load meter."; Switch { section: "bar"; key: "cpu" } }
    SettingRow { label: "MEMORY"; description: "Memory use meter."; Switch { section: "bar"; key: "mem" } }
    SettingRow { label: "VOLUME"; description: "Volume meter; scroll to change, click for the audio panel."; Switch { section: "bar"; key: "vol" } }
    SettingRow { label: "NETWORK"; description: "Wi-Fi name and signal; click for the network panel."; Switch { section: "bar"; key: "net" } }
    SettingRow { label: "BLUETOOTH"; description: "Bluetooth state; click for the device panel."; Switch { section: "bar"; key: "bt" } }
    SettingRow { label: "BATTERY"; description: "Charge meter, on laptops."; Switch { section: "bar"; key: "bat" } }

    Heading { text: "BAR OVERFLOW" }

    Note { text: "When the bar runs out of room, plates fold into the +N plate beside the clock; hovering it deals them back in. Pinned plates stay in the bar unless nothing else is left to fold. Alerts and the volume, battery and power group at the right edge always stay." }

    SettingRow { label: "PIN MEDIA"; description: "Keep the track title in the bar."; Switch { section: "pin"; key: "media" } }
    SettingRow { label: "PIN CPU"; description: "Keep the processor meter in the bar."; Switch { section: "pin"; key: "cpu" } }
    SettingRow { label: "PIN MEMORY"; description: "Keep the memory meter in the bar."; Switch { section: "pin"; key: "mem" } }
    SettingRow { label: "PIN NETWORK"; description: "Keep the network plate in the bar."; Switch { section: "pin"; key: "net" } }
    SettingRow { label: "PIN BLUETOOTH"; description: "Keep the Bluetooth plate in the bar."; Switch { section: "pin"; key: "bt" } }

    Heading { text: "DESKTOP" }

    SettingRow { label: "TELEMETRY HUD"; description: "Live system readouts and feeds on empty workspaces."; Switch { section: "desktop"; key: "hud" } }
    SettingRow { label: "MEDIA CARD"; description: "Now-playing card in the bottom left of empty workspaces."; Switch { section: "desktop"; key: "mediaCard" } }

    Heading { text: "PRIVACY" }

    SettingRow { label: "REDACT WHILE SHARING"; description: "Cover IP addresses, network and device names, notification text, your user and host, and your city while the screen is shared, recorded or captured."; Switch { section: "privacy"; key: "autoRedact" } }
    SettingRow {
        label: "ALWAYS REDACT"
        description: "Keep them covered all the time. Resets at logout. Bindable: qs -c overdrive ipc call toggles redact"

        Toggle {
            on: Toggles.redact
            onToggled: Toggles.redact = !Toggles.redact
        }
    }

    Heading { text: "DASHBOARD" }

    SettingRow { label: "OPEN ON HOVER"; description: "Drop the dashboard down when the pointer reaches the bar's clock. Off: click the clock or press Super+K."; Switch { section: "dashboard"; key: "hover" } }

    Heading { text: "SIDEBAR" }

    SettingRow { label: "OPEN ON HOVER"; description: "Open the sidebar when the pointer reaches the screen's bottom-right corner. Off: press Super+N."; Switch { section: "sidebar"; key: "hover" } }
}
