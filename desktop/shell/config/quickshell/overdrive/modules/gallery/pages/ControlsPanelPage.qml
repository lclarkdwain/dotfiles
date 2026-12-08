// Phase 3 Controls (Super+N) at real size, dropping from under the bar's right group of islands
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
        title: "CONTROLS"
        note: "SUPER+N · FROM UNDER THE RIGHT GROUP TO THE SCREEN'S BOTTOM · SHOWN SHORTER HERE"

        Item {
            width: 760
            height: 44 + controls.height + 20

            Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.crust, 0.6) }

            Row {
                id: group
                x: 760 - width - 8
                y: 6
                spacing: 18
                Island { sign: Theme.sign.network; Key { text: "NET" } Value { text: "ON"; color: Theme.sign.network } }
                Island { sign: Theme.sign.network; Key { text: "BT" } Value { text: Bt.enabled ? "ON" : "OFF"; color: Theme.sign.network } }
                Island { sign: Theme.sign.audio; Key { text: "VOL" } Value { text: String(Audio.volume); color: Theme.sign.audio } }
                Island { sign: Theme.sign.power; Key { text: "BAT" } Value { text: Battery.percent; color: Theme.sign.power } }
            }

            HoloCard {
                id: controls
                x: 760 - width - 8
                y: 44 + 10
                width: 460
                // on screen it runs to the bottom; here a representative height
                height: 640
                title: "CONTROLS"
                subtitle: Qt.formatDate(new Date(), "ddd dd.MM").toUpperCase()
                tag: "CTL-01"
                // it belongs to the whole group, not one island, so no tether
                tetherX: -1

                ControlsBody {
                    width: parent.width
                    fillHeight: controls.height - Tokens.px(50) - Tokens.s6
                }
            }
        }
    }
}
