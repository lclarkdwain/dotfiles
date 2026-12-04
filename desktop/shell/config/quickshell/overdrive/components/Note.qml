// Small monospace status line
import QtQuick
import qs.theme

Text {
    color: Theme.muted
    elide: Text.ElideRight
    font.family: Theme.mono
    font.pixelSize: 11
    font.letterSpacing: 1
}
