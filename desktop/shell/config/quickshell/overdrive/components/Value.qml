// Monospace readout text, as in "42"
import QtQuick
import qs.theme

Text {
    textFormat: Text.PlainText
    color: Theme.accentHi
    font.family: Theme.mono
    font.pixelSize: 14
    font.bold: true
    anchors.verticalCenter: parent ? parent.verticalCenter : undefined
}
