// One right-side bar plate; on the bar's current page it sits at its spot, off it it waits under +N or the right-edge group
import QtQuick

Item {
    id: root

    required property string key
    // fold order when the strip overflows, highest first; 0 never folds
    property int rank: 0
    property bool wanted: true
    // the bar's right-side area, which holds the layout plan
    readonly property var area: parent
    readonly property bool onPage: area.page.includes(key)

    implicitWidth: children.length > 0 ? children[0].implicitWidth : 0
    width: implicitWidth
    height: 36
    x: onPage ? (area.xs[key] ?? 0) : (area.plan.off[key] ?? 0)
    opacity: wanted && onPage ? 1 : 0
    visible: opacity > 0

    Behavior on x {
        enabled: root.area.sliding
        NumberAnimation { duration: 260; easing.type: Easing.OutCubic }
    }
    // leaving fades fast and arriving slower, so passing plates barely overlap
    Behavior on opacity { NumberAnimation { duration: root.opacity > 0.5 ? 110 : 220 } }
}
