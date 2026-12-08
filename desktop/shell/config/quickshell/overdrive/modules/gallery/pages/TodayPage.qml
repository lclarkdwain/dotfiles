// Phase 4 Today at real size, dropping from the clock island
import QtQuick
import qs.components
import qs.modules.bar
import qs.modules.cards
import qs.modules.today
import qs.services
import qs.theme
import "../"

Column {
    // set by the gallery for every page
    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s6

    Specimen {
        title: "TODAY"
        note: "THE CLOCK · THE DESKTOP'S CENTREPIECE · SYSTEM, TIME IN DEPTH, MONTH, WEATHER, MEDIA"

        Item {
            width: 1280
            height: 44 + today.height + 30

            Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.crust, 0.6) }

            Island {
                id: clockIsland
                x: (parent.width - width) / 2
                y: 6
                sign: Theme.accent
                Value { text: Qt.formatTime(new Date(), "hh:mm") }
            }

            HoloCard {
                id: today
                width: implicitWidth
                implicitWidth: body.width + 2 * Tokens.s6
                x: (parent.width - width) / 2
                y: 44 + 10
                height: implicitHeight
                title: "TODAY"
                subtitle: Qt.formatDate(new Date(), "ddd dd.MM").toUpperCase()
                // the dial brings its own rings; an orbit behind it would clash
                style: "trace"
                tag: "DAY-01"
                tetherX: clockIsland.x + clockIsland.width / 2 - x
                tetherLength: y - (clockIsland.y + clockIsland.height)

                TodayBody { id: body }
            }
        }
    }
}
