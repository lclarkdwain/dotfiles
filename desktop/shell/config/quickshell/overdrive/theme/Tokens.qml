// Sizes, spacing and timing for every panel, beside the scheme colours in Theme. Not generated.
pragma Singleton
import QtQuick

QtObject {
    // multiplies every size below; motion multiplies every duration (0 turns animation off)
    property real scale: 1
    property real motion: 1

    function px(v: real): int { return Math.round(v * scale); }
    function dur(v: real): int { return Math.round(v * motion); }

    // text sizes
    readonly property int tiny: px(10) // corner tags
    readonly property int caption: px(11) // status lines, notes
    readonly property int small: px(12) // labels, section heads
    readonly property int body: px(13)
    readonly property int row: px(14) // a row's name, readouts
    readonly property int lead: px(16)
    readonly property int title: px(18) // panel titles
    readonly property int value: px(26) // a card's big number
    readonly property int display: px(34) // a readout panel's hero number
    readonly property real track: 2 // letter-spacing of uppercase labels
    readonly property real trackMono: 1

    // spacing steps
    readonly property int s1: px(2)
    readonly property int s2: px(4)
    readonly property int s3: px(6)
    readonly property int s4: px(8)
    readonly property int s5: px(12)
    readonly property int s6: px(16)
    readonly property int s7: px(24)

    // the bar's height; panels open below it
    readonly property int bar: 44
    // how far panels sit from the bar and the screen edges
    readonly property int gap: px(12)

    // control and frame geometry
    readonly property int control: px(28) // buttons, fields, switches' row height
    readonly property int rowHeight: px(44)
    readonly property int cutSmall: px(6) // controls
    readonly property int cutMid: px(10) // cards, tiles
    readonly property int cutLarge: px(16) // panels
    readonly property real hair: 1
    readonly property real holoAlpha: 0.35 // hologram lines read as light, not borders
    readonly property real panelAlpha: 0.82 // see-through panels; text sits on its own plate

    // timing
    readonly property int flick: dur(50) // one step of a flicker or tear
    readonly property int snap: dur(120) // hover, press, a state flip
    readonly property int move: dur(220) // something travelling or resizing
    readonly property int reveal: dur(420) // panels opening, hologram lines drawing on
    readonly property int pulse: dur(900) // alert pulses and indeterminate meters
}
