// The hologram layer's styles on the same readout panel, to pick one (or one per surface)
import QtQuick
import qs.components
import qs.services
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})
    property bool shown: true

    spacing: Tokens.s5

    Timer { id: replay; interval: 300; onTriggered: page.shown = true }

    component Readout: Item {
        id: readout
        property string style: "trace"
        property string tag: "SYS-01"
        width: Tokens.px(660)
        height: Tokens.px(350)

        Panel {
            x: Tokens.px(36)
            y: Tokens.px(36)
            width: Tokens.px(590)
            height: Tokens.px(280)
            title: "SYSTEM"
            subtitle: "SENSORS"
            holo: true
            holoStyle: readout.style
            holoTag: readout.tag
            shown: page.shown && page.visible
            sign: Theme.sign.system

            Row {
                spacing: Tokens.s7

                Ring {
                    width: Tokens.px(190)
                    height: Tokens.px(190)
                    value: SysStats.cpu
                    hot: SysStats.cpu > 85
                    color: Theme.sign.system

                    Column {
                        Txt { role: "display"; text: SysStats.cpu; anchors.horizontalCenter: parent.horizontalCenter }
                        Txt { role: "label"; text: "CPU %"; anchors.horizontalCenter: parent.horizontalCenter }
                    }
                }

                Column {
                    width: Tokens.px(300)
                    spacing: Tokens.s5
                    anchors.verticalCenter: parent.verticalCenter

                    Item {
                        width: parent.width
                        height: memLabel.height
                        Txt { id: memLabel; role: "label"; text: "MEMORY" }
                        Txt { anchors.right: parent.right; role: "value"; text: SysStats.mem + "%"; color: Theme.sign.memory }
                    }
                    Meter { width: parent.width; stretch: true; count: 24; value: SysStats.mem; color: Theme.sign.memory; hot: SysStats.mem > 85 }

                    Item {
                        width: parent.width
                        height: cpuLabel.height
                        Txt { id: cpuLabel; role: "label"; text: "CPU" }
                        Txt { anchors.right: parent.right; role: "value"; text: SysStats.cpu + "%"; color: Theme.sign.system }
                    }
                    Meter { width: parent.width; stretch: true; count: 24; value: SysStats.cpu; color: Theme.sign.system; hot: SysStats.cpu > 85 }
                }
            }
        }
    }

    Specimen {
        title: "DRAW-ON"
        note: "BRACKETS → ECHOES → GUIDES → RULERS → READOUTS · IDLE MOTION STOPS WHILE HIDDEN"
        Sample {
            label: "PLAY THE OPENING AGAIN"
            Button { text: "↻ REPLAY"; onClicked: { page.shown = false; replay.restart(); } }
        }
    }

    Specimen {
        title: "TRACE"
        note: "BRACKETS, CROSSING ECHOES, GUIDES, RULERS · THE QUIET ONE · LOCK, OSD"
        Readout { style: "trace"; tag: "SYS-01" }
    }

    Specimen {
        title: "LATTICE"
        note: "TRACE + A FAINT GRID, CROSSHAIRS AND A SCAN LINE · HUD"
        Readout { style: "lattice"; tag: "GRD-02" }
    }

    Specimen {
        title: "ORBIT"
        note: "TRACE + ARCS TURNING AROUND THE RING · TODAY'S PERFORMANCE"
        Readout { style: "orbit"; tag: "TRK-03" }
    }
}
