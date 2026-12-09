// Shell text by role: label (CPU), value (42), caption (status line), heading (OUTPUT), title (panel),
// body, display (a readout's hero number). Colour follows the role unless set.
import QtQuick
import qs.theme

Text {
    id: root

    property string role: "body"

    // much of what the shell shows comes from outside (window titles, logs, names); never render it as markup
    textFormat: Text.PlainText

    readonly property var specs: ({
        label: { family: Theme.ui, size: Tokens.small, bold: true, track: Tokens.track, color: Theme.muted },
        value: { family: Theme.mono, size: Tokens.row, bold: true, track: 0, color: Theme.accentHi },
        caption: { family: Theme.mono, size: Tokens.caption, bold: false, track: Tokens.trackMono, color: Theme.muted },
        heading: { family: Theme.mono, size: Tokens.small, bold: false, track: 1.5, color: Theme.head },
        title: { family: Theme.text, size: Tokens.title, bold: true, track: Tokens.track, color: Theme.head },
        body: { family: Theme.ui, size: Tokens.body, bold: false, track: 0, color: Theme.fg },
        display: { family: Theme.mono, size: Tokens.display, bold: false, track: 0, color: Theme.bright }
    })
    readonly property var spec: specs[role] ?? specs.body

    color: spec.color
    elide: Text.ElideRight
    font.family: spec.family
    font.pixelSize: spec.size
    font.bold: spec.bold
    font.letterSpacing: spec.track
}
