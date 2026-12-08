// Sample panels built only from the set, so a component is judged in place. Readout panels carry the
// hologram layer; work panels do not.
import QtQuick
import qs.components
import qs.services
import qs.theme
import "../"

Column {
    id: page

    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s5

    Job { id: save; name: "save appearance" }

    Specimen {
        title: "READOUT PANEL · HUD / TODAY"
        note: "HOLO, RING, METERS, GRAPH"

        Item {
            width: Tokens.px(640)
            height: Tokens.px(330)

            Panel {
                x: Tokens.px(24)
                y: Tokens.px(24)
                width: Tokens.px(590)
                height: Tokens.px(280)
                title: "SYSTEM"
                subtitle: "SENSORS"
                holo: true
                shown: page.visible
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
    }

    Row {
        spacing: Tokens.s5
        width: parent.width

        Specimen {
            width: Tokens.px(440)
            title: "WORK PANEL · SOUND CARD"
            note: "NO HOLO"

            Panel {
                width: Tokens.px(400)
                height: Tokens.px(330)
                title: "SOUND"
                sign: Theme.sign.audio
                headerRight: Switch { on: true; sign: Theme.sign.audio; onToggled: on = !on }

                Column {
                    width: parent.width
                    spacing: Tokens.s4

                    Txt { role: "label"; text: "OUTPUT" }
                    Row {
                        spacing: Tokens.s4
                        Text { text: "󰕾"; color: Theme.sign.audio; font.family: Theme.icon; font.pixelSize: Tokens.lead; anchors.verticalCenter: parent.verticalCenter }
                        Slider { value: 65; on: Theme.sign.audio; onMoved: v => value = v; anchors.verticalCenter: parent.verticalCenter }
                        Txt { role: "value"; text: "65"; color: Theme.sign.audio; anchors.verticalCenter: parent.verticalCenter }
                    }
                    Section {
                        title: "DEVICES"
                        sign: Theme.sign.audio
                        headerRight: Chip { text: "2" }
                        Entry { label: "SPEAKERS"; description: "Built-in audio"; clickable: true; selected: true; sign: Theme.sign.audio }
                        Entry { label: "HEADPHONES"; description: "Bluetooth"; clickable: true }
                    }
                }
            }
        }

        Specimen {
            width: parent.width - Tokens.px(440) - Tokens.s5
            title: "WORK PANEL · SETTINGS"
            note: "SECTIONS, ENTRIES, A RUNNING ACTION"

            Column {
                width: Tokens.px(460)
                spacing: Tokens.s3

                Section {
                    title: "APPEARANCE"
                    Entry { label: "SCHEME"; description: Config.style.scheme; clickable: true; leads: true }
                    Entry { label: "GLITCH ON OPEN"; description: "Tear panels in and out"; Switch { on: Config.style.glitch } }
                }
                Section { title: "WALLPAPER"; expanded: false; Entry { label: "FOLDER"; description: "~/Pictures/Wallpapers" } }
                Section { title: "PANELS"; expanded: false; Entry { label: "BAR"; description: "Workspaces, clock, status" } }

                ActionButton {
                    width: parent.width
                    job: save
                    text: "SAVE"
                    primary: true
                    command: ["sh", "-c", "echo writing shell.json; sleep 1; echo done"]
                }
            }
        }
    }

    Specimen {
        title: "OSD"
        note: "STRAIGHT SEGMENTS"

        Item {
            width: Tokens.px(420)
            height: Tokens.px(70)

            HudFrame { anchors.fill: parent; cut: Tokens.cutMid; sign: Theme.sign.audio; fill: Qt.alpha(Theme.bg, Tokens.panelAlpha) }
            Row {
                anchors.centerIn: parent
                spacing: Tokens.s5
                Text { text: "󰕾"; color: Theme.sign.audio; font.family: Theme.icon; font.pixelSize: Tokens.title; anchors.verticalCenter: parent.verticalCenter }
                Meter { width: Tokens.px(260); height: Tokens.px(14); stretch: true; count: 30; value: 65; color: Theme.sign.audio; anchors.verticalCenter: parent.verticalCenter }
                Txt { role: "value"; text: "65"; color: Theme.bright; font.pixelSize: Tokens.title; anchors.verticalCenter: parent.verticalCenter }
            }
        }
    }
}
