// An action that is only a word. Behind another one it stands after a slash, so that two do not read as one, and it
// is larger to hit than its letters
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
    // the one before it in its row is a word too
    readonly property bool led: {
        const all = parent?.visibleChildren ?? [];
        for (let i = 1; i < all.length; i++)
            if (all[i] === go)
                return all[i - 1].isGo === true;
        return false;
    }
    readonly property real pad: Tokens.s2

    width: word.x + word.implicitWidth + pad
    height: Tokens.px(24)
    navigable: true

    Txt { id: slash; visible: go.led; anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: Theme.dim; text: "/" }
    Txt {
        id: word
        x: (go.led ? slash.implicitWidth + Tokens.s4 : 0) + go.pad
        anchors.verticalCenter: parent.verticalCenter
        role: "caption"
        font.bold: true
        color: go.hovered ? Theme.bright : go.risky ? Theme.warn : go.tone
    }
    Rectangle { visible: go.hovered; x: word.x; y: word.y + word.height + 1; width: word.width; height: 1; color: word.color }
}
