// One setting: label and description on the left, its control on the right
import QtQuick
import qs.services
import qs.theme

Item {
    id: root

    property string label: ""
    property string description: ""
    default property alias control: slot.data

    implicitHeight: Math.max(text.implicitHeight, slot.childrenRect.height) + 14
    width: parent ? parent.width : 0

    // the launcher asked for this setting: scroll it into view and flash it
    readonly property bool targeted: {
        const f = Panels.settingsFocus;
        if (!f)
            return false;
        const [l, d] = f.split("\n");
        return l === label && (!d || d === description);
    }
    onTargetedChanged: if (targeted) reveal.restart()
    Component.onCompleted: if (targeted) reveal.restart()

    // after the page has laid out, so the row's position is final
    Timer {
        id: reveal
        interval: 150
        onTriggered: {
            let f = root.parent;
            while (f && f.contentY === undefined)
                f = f.parent;
            if (f) {
                const y = root.mapToItem(f.contentItem, 0, 0).y;
                f.contentY = Math.max(-f.topMargin, Math.min(f.contentHeight - f.height, y - f.height / 3));
            }
            flash.restart();
            const first = KeyNav.collect(slot)[0];
            if (first)
                KeyNav.focus(first);
            Panels.settingsFocus = "";
        }
    }

    Rectangle {
        id: mark
        anchors.fill: parent
        opacity: 0
        color: Qt.alpha(Theme.accent, 0.12)
        border.color: Theme.accent
    }
    SequentialAnimation {
        id: flash
        NumberAnimation { target: mark; property: "opacity"; to: 1; duration: 150 }
        PauseAnimation { duration: 1400 }
        NumberAnimation { target: mark; property: "opacity"; to: 0; duration: 700 }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: Qt.alpha(Theme.line, 0.7)
    }

    Column {
        id: text
        anchors.left: parent.left
        anchors.right: slot.left
        anchors.rightMargin: 16
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2

        Text {
            width: parent.width
            text: root.label
            textFormat: Text.PlainText
            elide: Text.ElideRight
            color: Theme.fg
            font.family: Theme.ui
            font.pixelSize: 14
            font.bold: true
            font.letterSpacing: 1
        }

        Text {
            width: parent.width
            visible: root.description !== ""
            text: root.description
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            color: Theme.muted
            font.family: Theme.ui
            font.pixelSize: 13
        }
    }

    Item {
        id: slot
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: childrenRect.width
        height: childrenRect.height
    }
}
