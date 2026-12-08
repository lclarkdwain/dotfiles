// Phase 4 system monitor at real size, dropping from the CPU/MEM island
import QtQuick
import qs.components
import qs.modules.cards
import qs.modules.monitor
import qs.theme
import "../"

Column {
    // set by the gallery for every page
    property string mode: "new"
    property var uses: ({})

    spacing: Tokens.s6

    Specimen {
        title: "SYSTEM MONITOR"
        note: "CPU · GPU · MEMORY · THERMALS · POWER · STORAGE · NETWORK · PROCESSES"

        HoloCard {
            width: implicitWidth
            implicitWidth: body.width + 2 * Tokens.s6
            height: implicitHeight
            title: "SYSTEM"
            subtitle: "MONITOR"
            style: "lattice"
            tag: "SYS-02"
            tetherX: -1

            MonitorBody { id: body }
        }
    }
}
