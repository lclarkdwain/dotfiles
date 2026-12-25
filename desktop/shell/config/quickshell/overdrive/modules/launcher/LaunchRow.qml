// One launcher row in two layers that swap as it becomes the pick: a single line, and the item opened with its keys
import QtQuick
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    // the launcher window, which holds the items and what they do
    required property var host
    property var it: null
    property int number: 0
    // 0 a single line, 1 the pick; in between while the pick moves on or off it
    property real open: 0
    property real flash: 0
    property real lineHeight: 0
    // where the pick starts below the row's top
    property real inset: 0
    property real hintX: 0
    property real textX: 0
    property real rightPad: 0

    readonly property string kind: it ? it.kind : ""
    readonly property bool isApp: kind === "app"
    readonly property bool armed: it?.kind === "cmd" && host.armed === it.cmd.id
    readonly property int windows: isApp ? host.windowsOf(it?.entry).length : 0
    readonly property color sign: armed ? Theme.glitch : Theme.accent
    // clipboard text is masked while redacting, so its match could not be marked
    readonly property string term: isApp || kind === "cmd" || kind === "project" && !Redact.active ? host.term : ""
    readonly property string name: !it ? "" : kind === "clip" ? Redact.mask(it.name.replace(/\s+/g, " ")) : kind === "project" ? Redact.mask(it.name) : it.name
    readonly property string about: it?.entry?.comment ?? it?.cmd?.sub ?? (it?.kind === "project" ? Redact.mask(it.sub) : it?.sub) ?? ""
    readonly property string status: it?.cmd?.state() ?? ""
    readonly property string enter: kind === "app" ? "open" : kind === "project" ? "open in editor" : kind === "cmd" ? (armed ? "press again" : it?.cmd?.confirm ? "run, asks twice" : it?.cmd?.stay ? "switch" : "run") : kind === "clip" ? "copy back" : kind === "fetch" ? "download" : "copy"
    readonly property var keys: {
        // not isApp: it can lag behind a change of item
        if (it?.kind === "clip")
            return [["Ctrl+Del", "forget"]];
        if (it?.kind === "project")
            return [["Tab", "terminal here"]];
        if (it?.kind !== "app")
            return [];
        const pinned = host.pinOf(it.entry) >= 0;
        return [].concat(windows > 0 ? [["Tab", "go to window"]] : [], pinned ? [["Ctrl+P", "unpin"]] : host.pinned.length < host.maxPins ? [["Ctrl+P", "pin"]] : []);
    }
    readonly property real tagRoom: Tokens.px(130)

    component Tag: Txt {
        anchors.right: parent.right
        anchors.rightMargin: root.rightPad
        font.pixelSize: Tokens.px(16)
        color: ["ON", "LIVE", "ACTIVE", "REC"].includes(root.status) ? Theme.accent : Theme.muted
    }

    Item {
        width: parent.width
        height: root.lineHeight
        opacity: Math.max(0, 1 - root.open * 2.5)
        visible: opacity > 0

        KeyHint {
            x: root.hintX
            anchors.verticalCenter: parent.verticalCenter
            held: "Alt+"
            key: root.number
            size: Tokens.px(13)
        }
        ItemIcon {
            x: Tokens.px(112) - width / 2
            anchors.verticalCenter: parent.verticalCenter
            it: root.it
            size: Tokens.px(30)
        }
        MatchedName {
            id: lineName
            x: root.textX
            width: parent.width - x - root.rightPad - root.tagRoom
            anchors.verticalCenter: parent.verticalCenter
            text: root.name
            term: root.term
            size: Tokens.px(20)
            family: Theme.text
        }
        Txt {
            x: lineName.x + lineName.textWidth + Tokens.px(16)
            width: Math.max(0, parent.width - x - root.rightPad - root.tagRoom)
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: 1
            text: root.it?.entry?.genericName ?? root.about
            color: Theme.muted
            font.pixelSize: Tokens.px(16)
        }
        Tag {
            anchors.verticalCenter: parent.verticalCenter
            text: root.windows > 0 ? root.windows + (root.windows > 1 ? " windows" : " window") : root.status || (root.it?.cmd?.group.toLowerCase() ?? (root.kind === "project" ? "project" : ""))
            color: root.windows > 0 || ["ON", "LIVE", "ACTIVE", "REC"].includes(root.status) ? Theme.accent : Theme.muted
        }
    }

    Item {
        y: root.inset
        width: parent.width
        height: parent.height - 2 * root.inset
        opacity: Math.max(0, root.open * 2.5 - 1.5)
        visible: opacity > 0

        ItemIcon {
            x: Tokens.px(92) - width / 2
            anchors.verticalCenter: parent.verticalCenter
            it: root.it
            size: Tokens.px(68)
            color: root.sign
        }
        MatchedName {
            visible: root.kind !== "clip"
            x: root.textX
            y: Tokens.px(37) - height / 2
            width: parent.width - x - root.rightPad - root.tagRoom
            text: root.name
            term: root.term
            size: Tokens.px(34)
            color: Theme.bright
            family: Theme.text
        }
        Txt {
            visible: root.kind === "clip"
            x: root.textX
            y: Tokens.px(16)
            width: parent.width - x - root.rightPad
            wrapMode: Text.Wrap
            maximumLineCount: 3
            text: root.name
            color: Theme.bright
            font.family: Theme.mono
            font.pixelSize: Tokens.px(17)
        }
        Txt {
            x: root.textX
            y: Tokens.px(65)
            width: parent.width - x - root.rightPad
            text: root.about
            font.pixelSize: Tokens.px(18)
        }
        Tag { y: Tokens.px(27); text: root.status }
        Row {
            x: root.textX
            y: Tokens.px(102)
            spacing: Tokens.px(22)
            Repeater {
                model: root.keys
                KeyHint { required property var modelData; key: modelData[0]; does: modelData[1] }
            }
        }
        KeyHint {
            anchors.right: parent.right
            anchors.rightMargin: root.rightPad
            y: Tokens.px(102)
            opacity: 1 - root.flash * 0.7
            key: "Enter"
            does: root.enter
            tint: Theme.head
            color: root.armed ? root.sign : Theme.bright
        }
    }
}
