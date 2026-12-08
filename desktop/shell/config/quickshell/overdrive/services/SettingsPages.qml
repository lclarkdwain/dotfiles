pragma Singleton
// The Settings window's pages: each page's title and its file in modules/settings/pages/. Order here is the
// nav order and the page index; the launcher's command index reads it too.
import QtQuick
import Quickshell

Singleton {
    readonly property var groups: [
        { name: "STYLE", pages: [{ name: "WALLPAPER & STYLE", file: "StylePage", words: "background theme colours colors scheme font glitch" }, { name: "WINDOWS", file: "WindowsPage", words: "gaps borders rounding opacity transparency blur animations" }, { name: "BAR", file: "BarPage", words: "plates workspaces tray clock desktop hud media card" }, { name: "PANELS", file: "PanelsPage", words: "today monitor controls sidebar hover open" }, { name: "NOTIFICATIONS", file: "NotificationsPage", words: "pop-ups popups toasts dnd do not disturb alerts" }] },
        { name: "CONNECTIONS", pages: [{ name: "NETWORK", file: "NetworkPage", words: "wifi wireless internet ethernet vpn wireguard" }, { name: "DEVICES", file: "DevicesPage", words: "bluetooth pair headphones" }, { name: "AUDIO", file: "AudioPage", words: "sound volume speakers microphone output input" }] },
        { name: "SYSTEM", pages: [{ name: "DISPLAYS & INPUT", file: "DisplaysPage", words: "monitor screen resolution refresh rate hz scale position keyboard repeat mouse pointer speed acceleration touchpad tap scroll" }, { name: "POWER & IDLE", file: "PowerPage", words: "battery power profile performance saver idle lock screen off suspend sleep charge" }, { name: "OVERDRIVE", file: "OverdrivePage" }, { name: "UPDATES", file: "UpdatesPage", words: "upgrade packages pacman aur" }, { name: "SSH", file: "SshPage", words: "keys agent" }, { name: "SERVICES", file: "ServicesPage", words: "systemd units daemons" }, { name: "APPS", file: "AppsPage", words: "default applications browser terminal" }] },
        { name: "GENERAL", pages: [{ name: "ACCOUNTS", file: "AccountsPage", words: "git identity email" }, { name: "PRIVACY", file: "PrivacyPage", words: "redact redaction screen share streaming hide" }, { name: "KEYBINDINGS", file: "KeysPage", words: "shortcuts keys binds hotkeys cheat sheet" }, { name: "LANGUAGE & REGION", file: "RegionPage", words: "keyboard layout clock time zone world weather location" }, { name: "ABOUT", file: "AboutPage", words: "system version hardware files" }] }
    ]
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])
}
