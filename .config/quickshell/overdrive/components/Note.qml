// Small monospace status line
import QtQuick
import qs.theme

Text {
    color: Theme.dim
    elide: Text.ElideRight
    font.family: Theme.mono
    font.pixelSize: 10
    font.letterSpacing: 1
}
