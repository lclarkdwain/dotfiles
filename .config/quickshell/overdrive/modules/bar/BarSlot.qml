// One right-side bar plate; the bar places it in the strip, or in the drop row when the strip overflows
import QtQuick

Item {
    id: root

    required property string key
    // hide order when the strip overflows, highest first; 0 never hides
    property int rank: 0
    property bool wanted: true
    // the bar's right-side area, which holds the layout plan
    readonly property var area: parent
    readonly property bool dropped: area.hidden.includes(key)

    implicitWidth: children.length > 0 ? children[0].implicitWidth : 0
    width: implicitWidth
    height: 36
    x: area.xs[key] ?? 0
    y: dropped ? (area.open ? area.dropY : area.dropY - 8) : 0
    opacity: !wanted ? 0 : dropped ? (area.open ? 1 : 0) : 1
    visible: opacity > 0

    Behavior on y { NumberAnimation { duration: 160; easing.type: Easing.OutCubic } }
    Behavior on opacity { NumberAnimation { duration: 140 } }
}
