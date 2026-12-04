// Uppercase label text, as in "CPU"
import QtQuick
import qs.theme

Text {
    color: Theme.muted
    font.family: Theme.ui
    font.pixelSize: 12
    font.bold: true
    font.letterSpacing: 2
    anchors.verticalCenter: parent ? parent.verticalCenter : undefined
}
