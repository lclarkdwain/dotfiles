// Hatched gap between the alert plate's parts
import QtQuick
import qs.components
import qs.theme

Hatch {
    width: 10
    height: 18
    stripe: Theme.line
    anchors.verticalCenter: parent ? parent.verticalCenter : undefined
}
