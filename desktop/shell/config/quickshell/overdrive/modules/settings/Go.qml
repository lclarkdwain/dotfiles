// An action that is only a word. Several in a row are cells of one thin frame, whose lines cross and run past each
// other as the session menu's do, so that two do not read as one; alone it is a plain word
import QtQuick
import qs.components
import qs.theme

ListRow {
    id: go

    property alias text: word.text
    property color tone: Theme.accent
    // it takes something away
    property bool risky: false
    readonly property bool isGo: true
    // where it stands among the words of its row: -1 without a neighbour on that side
    function beside(step) {
        const all = parent?.visibleChildren ?? [];
        for (let i = 0; i < all.length; i++)
            if (all[i] === go)
                return all[i + step]?.isGo === true;
        return false;
    }
    readonly property bool led: beside(-1)
    readonly property bool followed: beside(1)
    readonly property bool cell: led || followed
    // half of the gap to a neighbour belongs to the cell
    readonly property real gap: (parent?.spacing ?? 0) / 2
    readonly property real pad: cell ? Tokens.s4 : Tokens.s2
    readonly property color line: Qt.alpha(Theme.muted, 0.4)
    readonly property real past: Tokens.px(3)

    width: word.implicitWidth + 2 * pad
    height: Tokens.px(24)
    navigable: true

    Item {
        visible: go.cell
        x: go.led ? -go.gap : 0
        width: go.width - x + (go.followed ? go.gap : 0)
        height: parent.height
        Rectangle { anchors.fill: parent; color: Qt.alpha(go.risky ? Theme.warn : Theme.accent, go.hovered ? 0.1 : 0) }
        // over and under, past the ends of the row
        Rectangle { x: go.led ? 0 : -go.past; width: parent.width - x + (go.followed ? 0 : go.past); height: 1; color: go.line }
        Rectangle { x: go.led ? 0 : -go.past; y: parent.height - 1; width: parent.width - x + (go.followed ? 0 : go.past); height: 1; color: go.line }
        // the line before it, and the one that ends the row
        Rectangle { y: -go.past; width: 1; height: parent.height + 2 * go.past; color: go.line }
        Rectangle { visible: !go.followed; x: parent.width - 1; y: -go.past; width: 1; height: parent.height + 2 * go.past; color: go.line }
    }
    Txt {
        id: word
        x: go.pad
        anchors.verticalCenter: parent.verticalCenter
        role: "caption"
        font.bold: true
        color: go.hovered ? Theme.bright : go.risky ? Theme.warn : go.tone
    }
    Rectangle { visible: go.hovered && !go.cell; x: word.x; y: word.y + word.height + 1; width: word.width; height: 1; color: word.color }
}
