//@ pragma IconTheme Papirus-Dark
//@ pragma Env QS_NO_RELOAD_POPUP=1
// the reload popup can stay up and leave `qs ipc call` unanswered, which the lock and Redact rely on
import QtQuick
import Quickshell
import qs.modules.agents
import qs.modules.askpass
import qs.modules.bar
import qs.modules.cards
import qs.modules.gallery
import qs.modules.hud
import qs.modules.keys
import qs.modules.kill
import qs.modules.launcher
import qs.modules.lock
import qs.modules.media
import qs.modules.monitor
import qs.modules.notifications
import qs.modules.osd
import qs.modules.packages
import qs.modules.session
import qs.modules.settings
import qs.modules.switcher
import qs.modules.today
import qs.modules.wallpaper
import qs.services
import qs.theme

ShellRoot {
    // started here so scripts can reach `qs ipc call sounds` before any event has played
    readonly property var sounds: Sounds
    // and an install that outlived a restart still reports how it ended
    readonly property var store: Store

    Askpass {}
    Launcher {}
    Today {}
    SystemMonitor {}
    Gallery {}
    Notifications {}
    Osd {}
    PowerMenu {}
    Settings {}
    SystemWindow {}
    AgentsWindow {}
    Controls {}
    Switcher {}
    WallpaperPicker {}
    CheatSheet {}
    KillMode {}
    Lock {}
    PackageWatch {}
    CardWindow {
        name: "net"
        title: "NETWORK"
        sign: Theme.sign.network
        tag: "NET-01"
        body: Component { NetSection {} }
    }
    CardWindow {
        name: "bt"
        title: "BLUETOOTH"
        sign: Theme.sign.network
        tag: "BT-01"
        cardWidth: 380
        body: Component { BtSection {} }
    }
    CardWindow {
        name: "sound"
        title: "SOUND"
        sign: Theme.sign.audio
        style: "orbit"
        tag: "AUD-01"
        cardWidth: 420
        body: Component { SoundSection {} }
    }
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
