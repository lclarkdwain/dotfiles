pragma Singleton
// Shell settings in ~/.config/overdrive/shell.json (gitignored); written back whenever a value changes
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property alias bar: adapter.bar
    property alias desktop: adapter.desktop
    property alias dev: adapter.dev
    property alias dashboard: adapter.dashboard
    property alias sidebar: adapter.sidebar
    property alias monitor: adapter.monitor
    property alias notifications: adapter.notifications
    property alias idle: adapter.idle
    property alias input: adapter.input
    property alias displays: adapter.displays
    property alias keyApps: adapter.keyApps
    property alias clock: adapter.clock
    property alias weather: adapter.weather
    property alias terminal: adapter.terminal
    property alias promptTerminal: adapter.promptTerminal
    property alias agentTerminal: adapter.agentTerminal
    property alias style: adapter.style
    property alias vpn: adapter.vpn
    property alias privacy: adapter.privacy
    property alias windows: adapter.windows
    property alias launcher: adapter.launcher

    // clock formats shared by the bar, dashboard and lock screen
    readonly property string timeFormat: clock.twelveHour ? "h:mm AP" : "HH:mm"

    FileView {
        id: file

        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/overdrive/shell.json"
        watchChanges: true
        atomicWrites: true
        onFileChanged: reload()
        onAdapterUpdated: writeAdapter()
        // first run: create the file with the defaults
        onLoadFailed: err => {
            if (err === FileViewError.FileNotFound)
                writeAdapter();
        }

        JsonAdapter {
            id: adapter

            // which plates the bar shows
            property JsonObject bar: JsonObject {
                property bool workspaces: true
                property bool windows: true
                property bool media: true
                property bool tray: true
                property bool updates: true
                property bool messages: true
                property bool cpu: true
                property bool mem: true
                property bool vol: true
                property bool net: true
                property bool bt: true
                property bool bat: true
                // island borders pulsing with the bass and the disk lane lit with the volume, while something plays
                property bool visualiserBorders: true
                // lights travelling along the bar with network and disk traffic
                property bool signalLights: true
            }

            // colour scheme: a file in ~/.config/overdrive/schemes, or "dynamic" for the wallpaper's colours
            property JsonObject style: JsonObject {
                property string scheme: "signal"
                // tear panels in and out with the glitch shader; off leaves plain cuts
                property bool glitch: true
                // short sounds for a few events: screenshot, recording, critical notifications, arming a kill
                property bool sounds: false
            }

            // VPN providers added in settings, and the one the Controls toggle uses
            property JsonObject vpn: JsonObject {
                property var providers: []
                property string selected: ""
            }

            // cover addresses, names and notification text while the screen is shared, recorded or captured
            property JsonObject privacy: JsonObject {
                property bool autoRedact: true
            }

            // window look, read by Hyprland at load (hyprland.lua) and WezTerm; WindowStyle previews changes live
            property JsonObject windows: JsonObject {
                property real focused: 1.0
                property real unfocused: 0.92
                property real terminal: 0.495
                // darkening of unfocused windows; 0 is off
                property real dim: 0.12
                property bool glow: false
                property bool blur: true
                property bool shadow: true
                property int gapsIn: 6
                property int gapsOut: 14
                property int border: 2
                // per-app look: [{ class: "^(zen)$", opacity: 0.9, opaque: false }]
                property var apps: []
            }

            // desktop entry ids pinned in the launcher, in pin order
            property JsonObject launcher: JsonObject {
                property var pinned: []
            }

            property JsonObject desktop: JsonObject {
                property bool hud: true
                property bool mediaCard: true
            }

            // folders the HUD searches, three levels deep, for git repositories with pending work
            property JsonObject dev: JsonObject {
                property var roots: ["~/code", "~/Projects", "~/src"]
            }

            property JsonObject dashboard: JsonObject {
                property bool hover: true
            }

            property JsonObject sidebar: JsonObject {
                property bool hover: true
            }

            property JsonObject monitor: JsonObject {
                property bool hover: true
            }

            // keyboard, mouse and touchpad; Hyprland reads them at load (lib/shell.lua), Settings applies them live
            property JsonObject input: JsonObject {
                // "" is the config's own
                property string layout: ""
                property int repeatDelay: 250
                property int repeatRate: 35
                // -1 to 1, 0 is the device's own speed
                property real sensitivity: 0
                property string accel: "adaptive"
                property bool naturalScroll: true
                property bool tapToClick: true
                property bool disableWhileTyping: true
                property real scrollFactor: 0.3
            }

            // per-screen overrides by description: { mode, position, scale } or { disabled: true }
            property JsonObject displays: JsonObject {
                property var overrides: ({})
            }

            // apps picked for the app keys, by keybind id: { id: desktop entry, command: what Hyprland runs }
            property JsonObject keyApps: JsonObject {
                property var picks: ({})
            }

            // minutes idle before each step, 0 for never; Settings writes them to hypr/user/idle.local.conf
            property JsonObject idle: JsonObject {
                property int lock: 15
                property int screenOff: 20
                property int suspend: 45
            }

            property JsonObject notifications: JsonObject {
                // seconds a pop-up stays when the app does not say
                property int duration: 6
                // critical pop-ups wait to be dismissed instead of timing out
                property bool criticalStays: false
            }

            property JsonObject clock: JsonObject {
                property bool twelveHour: false
                // IANA zone names Today shows beside the local time
                property list<string> zones: ["UTC", "Europe/London", "America/New_York", "Asia/Tokyo"]
            }

            // command prefix that runs a program in a terminal
            property list<string> terminal: ["wezterm", "start", "--"]
            // the same for terminals the settings window opens (prompts, the scheme editor); Hyprland floats this class
            property list<string> promptTerminal: ["foot", "--app-id=overdrive-prompt", "--"]
            // the same for chats with coding agents; Hyprland puts this class next to the agents window. Closing one only
            // leaves the chat, so it does not ask
            property list<string> agentTerminal: ["wezterm", "--config", "window_close_confirmation='NeverPrompt'", "start", "--class", "overdrive-agents", "--"]

            property JsonObject weather: JsonObject {
                property string city: ""
                property bool fahrenheit: false
            }
        }
    }
}
