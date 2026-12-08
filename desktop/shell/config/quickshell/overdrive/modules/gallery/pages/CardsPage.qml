// Phase 3 cards at real size, each hanging from its real island: NET, BT and VOL
import QtQuick
import qs.components
import qs.modules.bar
import qs.modules.cards
import qs.services
import qs.theme
import "../"

Column {
    // set by the gallery for every page
    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s6

    Specimen {
        title: "CARDS"
        note: "HOLOGRAM PANELS · TRACE FOR NETWORK AND BLUETOOTH, ORBIT FOR SOUND · TETHERED TO THEIR ISLANDS"

        Row {
            spacing: 16

            Repeater {
                model: [
                    { key: "NET", title: "NETWORK", kind: "net", style: "trace", tag: "NET-01" },
                    { key: "BT", title: "BLUETOOTH", kind: "bt", style: "trace", tag: "BT-01" },
                    { key: "VOL", title: "SOUND", kind: "sound", style: "orbit", tag: "AUD-01" }
                ]

                Item {
                    id: slot
                    required property var modelData
                    readonly property color sign: modelData.kind === "sound" ? Theme.sign.audio : Theme.sign.network
                    width: 380
                    height: 44 + card.height + 20

                    Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.crust, 0.6) }

                    Island {
                        id: island
                        x: 200
                        y: 6
                        interactive: true
                        sign: slot.sign
                        Key { text: slot.modelData.key }
                        Value {
                            text: slot.modelData.kind === "net" ? Net.name.toUpperCase().slice(0, 10) : slot.modelData.kind === "bt" ? (Bt.enabled ? "ON" : "OFF") : String(Audio.volume)
                            color: slot.sign
                            Redacted { when: slot.modelData.kind === "net" && Net.wifi !== null; grow: true }
                        }
                    }

                    HoloCard {
                        id: card
                        style: slot.modelData.style
                        tag: slot.modelData.tag
                        y: 44 + 10
                        width: 380
                        title: slot.modelData.title
                        sign: slot.sign
                        height: implicitHeight
                        tetherX: island.x + island.width / 2
                        tetherLength: y - (island.y + island.height)

                        Loader {
                            width: parent.width
                            sourceComponent: slot.modelData.kind === "net" ? net : slot.modelData.kind === "bt" ? bt : sound
                        }
                    }
                }
            }
        }
    }

    Component { id: net; NetSection {} }
    Component { id: bt; BtSection {} }
    Component { id: sound; SoundSection {} }
}
