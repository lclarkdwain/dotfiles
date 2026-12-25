// A drafting line inside the launcher's frame, faint, with an optional bright cross at either end
import QtQuick
import qs.theme

Item {
    id: root

    property bool vertical: false
    property real len: 0
    property real strength: 0.18
    property bool crossStart: false
    property bool crossEnd: false

    component Cross: Item {
        Rectangle { x: -Tokens.s2; width: 2 * Tokens.s2 + 1; height: 1; color: Qt.alpha(Theme.accent, 0.6) }
        Rectangle { y: -Tokens.s2; width: 1; height: 2 * Tokens.s2 + 1; color: Qt.alpha(Theme.accent, 0.6) }
    }

    Rectangle {
        width: root.vertical ? 1 : root.len
        height: root.vertical ? root.len : 1
        color: Qt.alpha(Theme.accent, root.strength)
    }
    Cross { visible: root.crossStart }
    Cross { visible: root.crossEnd; x: root.vertical ? 0 : root.len; y: root.vertical ? root.len : 0 }
}
