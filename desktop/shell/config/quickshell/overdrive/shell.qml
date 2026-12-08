//@ pragma IconTheme Papirus-Dark
import QtQuick
import Quickshell
import qs.modules.askpass
import qs.modules.bar
import qs.modules.dashboard
import qs.modules.gallery
import qs.modules.hud
import qs.modules.keys
import qs.modules.kill
import qs.modules.launcher
import qs.modules.lock
import qs.modules.media
import qs.modules.notifications
import qs.modules.osd
import qs.modules.packages
import qs.modules.panels
import qs.modules.session
import qs.modules.settings
import qs.modules.sidebar
import qs.modules.switcher
import qs.modules.wallpaper
import qs.services

ShellRoot {
    // started here so scripts can reach `qs ipc call sounds` before any event has played
    readonly property var sounds: Sounds

    Askpass {}
    Launcher {}
    Dashboard {}
    Gallery {}
    Notifications {}
    Osd {}
    PowerMenu {}
    Settings {}
    Sidebar {}
    Switcher {}
    WallpaperPicker {}
    CheatSheet {}
    KillMode {}
    Lock {}
    PackageWatch {}
    NetPanel {}
    BtPanel {}
    SoundPanel {}
    WorkspacesRest {}

    Variants {
        model: Quickshell.screens

        Scope {
            id: screen

            required property var modelData

            Bar { modelData: screen.modelData }
            Hud { modelData: screen.modelData }
            MediaCard { modelData: screen.modelData }
            HotCorner { modelData: screen.modelData }
        }
    }
}
