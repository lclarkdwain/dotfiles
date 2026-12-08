// The island bar at real size over the wallpaper, in three windows: left, centre and right
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import "../"
import qs.modules.bar

Column {
    id: page

    property string mode: "new"
    property var uses: ({})
    property string wallpaper: ""

    spacing: Tokens.s5

    Process {
        running: true
        command: ["readlink", "-f", (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/wallpaper"]
        stdout: StdioCollector { onStreamFinished: page.wallpaper = text.trim() }
    }

    // a window onto the full-width bar at real size, over the wallpaper
    component Floor: Item {
        id: floor
        property real shift: 0
        width: Tokens.px(1120)
        height: 52
        clip: true
        Image {
            x: -floor.shift
            width: 1920
            height: 1080
            source: page.wallpaper ? "file://" + page.wallpaper : ""
            fillMode: Image.PreserveAspectCrop
            asynchronous: true
            sourceSize.width: 1920
        }
        IslandBar { x: -floor.shift; y: 4; width: 1920 }
    }

    Specimen {
        title: "ISLAND BAR"
        note: "HUD ISLANDS · LAYERED LINKS · NETWORK AND DISK ACTIVITY TRAVEL THE SPINE EDGE TO EDGE"
        Column {
            spacing: Tokens.s4
            Txt { role: "caption"; text: "LEFT" }
            Floor { shift: 0 }
            Txt { role: "caption"; text: "CENTRE · THE VISUALISER STAYS BEHIND THE CLOCK" }
            Floor { shift: 400 }
            Txt { role: "caption"; text: "RIGHT" }
            Floor { shift: 800 }
        }
    }
}
