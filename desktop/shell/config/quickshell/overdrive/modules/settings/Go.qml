// An action that is only a word. Several in a row stand apart by one thin line between them, so that two do not
// read as one, and the pointer fills the one under it. No box: a list of five rows would be five boxes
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
    readonly property real pad: cell ? Tokens.s3 : Tokens.s2
    readonly property color line: Qt.alpha(Theme.muted, 0.4)

    width: word.implicitWidth + 2 * pad
    height: Tokens.px(24)
    navigable: true

    Item {
        visible: go.cell
        x: go.led ? -go.gap : 0
        width: go.width - x + (go.followed ? go.gap : 0)
        height: parent.height
        Rectangle { anchors.fill: parent; color: Qt.alpha(go.risky ? Theme.warn : Theme.accent, go.hovered ? 0.1 : 0) }
        // one thin line between it and the word before
        Rectangle { visible: go.led; anchors.verticalCenter: parent.verticalCenter; width: 1; height: Tokens.px(12); color: go.line }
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
