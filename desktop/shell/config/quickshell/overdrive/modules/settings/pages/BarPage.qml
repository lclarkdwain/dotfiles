// What the bar and the empty desktop show; every switch writes shell.json straight away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    SettingsSection {
        title: "BAR"

        SettingRow { label: "WORKSPACES"; description: "Workspace cells on the left; the ones that do not fit fold into a range cell that opens on hover."; ConfigToggle { section: "bar"; key: "workspaces" } }
        SettingRow { label: "OPEN WINDOWS"; description: "Each workspace cell shows its windows' icons; click one to focus it, middle-click to close it."; ConfigToggle { section: "bar"; key: "windows" } }
        SettingRow { label: "MEDIA"; description: "Track title while something plays; opens Today, which holds the player."; ConfigToggle { section: "bar"; key: "media" } }
        SettingRow { label: "TRAY"; description: "System tray icons, after the workspaces."; ConfigToggle { section: "bar"; key: "tray" } }
        SettingRow { label: "UPDATES"; description: "Pending update count beside the clock, only when there are some."; ConfigToggle { section: "bar"; key: "updates" } }
        SettingRow { label: "NEW NOTIFICATIONS"; description: "How many you have not seen, only when there are some; click to open them in Controls."; ConfigToggle { section: "bar"; key: "messages" } }
        SettingRow { label: "AUDIO VISUALISER"; description: "While something plays, the island borders pulse with the bass and the bottom lane lights from the clock outward with the volume. Off in game mode."; ConfigToggle { section: "bar"; key: "visualiserBorders" } }
        SettingRow { label: "SIGNAL LIGHTS"; description: "Small lights run along the bar with network and disk traffic. Off saves some CPU. Off in game mode."; ConfigToggle { section: "bar"; key: "signalLights" } }
        SettingRow { label: "CPU"; description: "Processor load, the first meter of the SYS plate."; ConfigToggle { section: "bar"; key: "cpu" } }
        SettingRow { label: "MEMORY"; description: "Memory use, the second meter of the SYS plate."; ConfigToggle { section: "bar"; key: "mem" } }
        SettingRow { label: "VOLUME"; description: "Volume meter; scroll to change, click for the audio panel."; ConfigToggle { section: "bar"; key: "vol" } }
        SettingRow { label: "NETWORK"; description: "Connection and signal icon; click for the network panel."; ConfigToggle { section: "bar"; key: "net" } }
        SettingRow { label: "BLUETOOTH"; description: "Bluetooth icon; click for the device panel."; ConfigToggle { section: "bar"; key: "bt" } }
        SettingRow { label: "BATTERY"; description: "Charge meter, on laptops."; ConfigToggle { section: "bar"; key: "bat" } }
    }

    SettingsSection {
        title: "DESKTOP"

        SettingRow { label: "TELEMETRY HUD"; description: "Live system readouts and feeds on empty workspaces. Hidden in game mode."; ConfigToggle { section: "desktop"; key: "hud" } }
        SettingRow { label: "MEDIA CARD"; description: "Now-playing card in the bottom left of empty workspaces."; ConfigToggle { section: "desktop"; key: "mediaCard" } }
    }
}
