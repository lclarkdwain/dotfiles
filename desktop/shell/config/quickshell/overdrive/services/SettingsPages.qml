pragma Singleton
// The Settings and Overdrive windows' pages: each page's title and its file in modules/settings/pages/. Order
// here is the nav order and the page index; the launcher's command index reads it too.
import QtQuick
import Quickshell

Singleton {
    readonly property var groups: [
        { name: "STYLE", pages: [{ name: "WALLPAPER & STYLE", file: "StylePage", words: "background theme colours colors scheme font glitch" }, { name: "WINDOWS", file: "WindowsPage", words: "gaps borders rounding opacity transparency blur animations" }, { name: "BAR", file: "BarPage", words: "plates workspaces tray clock desktop hud media card signal lights traffic visualiser" }, { name: "PANELS", file: "PanelsPage", words: "today monitor controls sidebar hover open" }, { name: "NOTIFICATIONS", file: "NotificationsPage", words: "pop-ups popups toasts dnd do not disturb alerts" }] },
        { name: "CONNECTIONS", pages: [{ name: "NETWORK", file: "NetworkPage", words: "wifi wi-fi password wireless internet ethernet vpn wireguard tailscale warp netbird" }, { name: "DEVICES", file: "DevicesPage", words: "bluetooth pair headphones" }, { name: "AUDIO", file: "AudioPage", words: "sound volume speakers microphone output input" }] },
        { name: "SYSTEM", pages: [{ name: "DISPLAYS & INPUT", file: "DisplaysPage", words: "monitor screen resolution refresh rate hz scale position keyboard repeat mouse pointer speed acceleration touchpad tap scroll" }, { name: "POWER & IDLE", file: "PowerPage", words: "battery power profile performance saver idle lock screen off suspend sleep charge" }, { name: "APPS", file: "AppsPage", words: "default applications web browser file manager images pictures video pdf text editor email mail open with keys keybinds super terminal" }] },
        { name: "GENERAL", pages: [{ name: "ACCOUNTS", file: "AccountsPage", words: "git identity email name github signing" }, { name: "PRIVACY", file: "PrivacyPage", words: "redact redaction screen share streaming hide" }, { name: "KEYBINDINGS", file: "KeysPage", words: "shortcuts keys binds hotkeys cheat sheet" }, { name: "LANGUAGE & REGION", file: "RegionPage", words: "keyboard layout clock time zone world weather location" }, { name: "ABOUT", file: "AboutPage", words: "system version hardware files" }] }
    ]
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])

    // the Overdrive window's: the system itself rather than preferences
    readonly property var systemGroups: [
        { name: "SYSTEM", pages: [{ name: "MODULES", file: "OverdrivePage", words: "overdrive modules extensions apply review host enable disable" }, { name: "UPDATES", file: "UpdatesPage", words: "upgrade packages pacman aur arch news history rollback" }, { name: "STORE", file: "StorePage", words: "apps install remove find search packages programs software" }, { name: "SNAPSHOTS", file: "SnapshotsPage", words: "snapper restore rollback btrfs backup" }, { name: "HEALTH", file: "HealthPage", words: "doctor checks problems status diagnose" }] },
        { name: "ACCESS", pages: [{ name: "SERVICES", file: "ServicesPage", words: "systemd units daemons background update check health check polkit agent ydotool pipewire restart" }, { name: "SSH", file: "SshPage", words: "keys agent github known hosts identity alias server sshd remote login pair" }] }
    ]
    readonly property var systemPages: systemGroups.reduce((all, g) => all.concat(g.pages), [])
}
