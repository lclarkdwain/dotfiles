pragma Singleton
// The Settings window's pages: each page's title and its file in modules/settings/pages/. Order here is the
// nav order and the page index; the launcher's command index reads it too.
import QtQuick
import Quickshell

Singleton {
    readonly property var groups: [
        { name: "STYLE", pages: [{ name: "WALLPAPER & STYLE", file: "StylePage" }, { name: "WINDOWS", file: "WindowsPage" }, { name: "PANELS", file: "PanelsPage" }] },
        { name: "CONNECTIONS", pages: [{ name: "NETWORK", file: "NetworkPage" }, { name: "DEVICES", file: "DevicesPage" }, { name: "AUDIO", file: "AudioPage" }] },
        { name: "SYSTEM", pages: [{ name: "OVERDRIVE", file: "OverdrivePage" }, { name: "UPDATES", file: "UpdatesPage" }, { name: "SSH", file: "SshPage" }, { name: "SERVICES", file: "ServicesPage" }, { name: "APPS", file: "AppsPage" }] },
        { name: "GENERAL", pages: [{ name: "ACCOUNTS", file: "AccountsPage" }, { name: "LANGUAGE & REGION", file: "RegionPage" }, { name: "ABOUT", file: "AboutPage" }] }
    ]
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])
}
