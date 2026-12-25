// One launcher row: a single line, or, for the pick, opened in place with its details and its keys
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
    property bool on: false
    property real lineHeight: 40

    readonly property string kind: it ? it.kind : ""
    readonly property bool isApp: kind === "app"
    readonly property bool armed: kind === "cmd" && host.armed === it.cmd.id
    readonly property int windows: isApp ? host.windowsOf(it.entry).length : 0
    readonly property color sign: armed ? Theme.glitch : Theme.accent
    // clipboard text is masked while redacting, so its match could not be marked
    readonly property string term: isApp || kind === "cmd" ? host.term : ""
    readonly property string name: !it ? "" : kind === "clip" ? Redact.mask(it.name.replace(/\s+/g, " ")) : it.name
    readonly property string about: isApp ? it.entry.comment : kind === "cmd" ? it.cmd.sub : kind === "fetch" ? it.sub : ""
    readonly property string facts: {
        if (kind === "cmd")
            return it.cmd.group;
        if (!isApp)
            return "";
        const pin = host.pinOf(it.entry);
        return [host.sourceOf(it.entry), host.codeOf(it.entry), pin >= 0 ? "PINNED " + (pin + 1) : "", (it.entry.command || []).join(" ")].filter(t => t).join("  ·  ");
    }
    // a command's state at the right end, or its group when it has none
    readonly property string status: kind === "cmd" ? it.cmd.state() : ""
    readonly property string tag: kind !== "cmd" ? "" : armed ? "PRESS AGAIN" : status !== "" ? status : on ? "" : it.cmd.group
    readonly property var keys: {
        if (isApp) {
            const pinned = host.pinOf(it.entry) >= 0;
            return [["ENTER", "OPEN"]].concat(windows > 0 ? [["TAB", "GO TO WINDOW"]] : [], pinned ? [["CTRL+P", "UNPIN"]] : host.pinned.length < host.maxPins ? [["CTRL+P", "PIN"]] : []);
        }
        if (kind === "cmd")
            return [["ENTER", armed ? "CONFIRM" : it.cmd.confirm ? "RUN, ASKS TWICE" : it.cmd.stay ? "SWITCH" : "RUN"]];
        if (kind === "clip")
            return [["ENTER", "COPY BACK"], ["CTRL+DEL", "FORGET"]];
        return [["ENTER", kind === "fetch" ? "DOWNLOAD" : "COPY"]];
    }
    readonly property real textX: Tokens.px(92)
    readonly property real tagRoom: Tokens.px(130)

    // the pick's cell, tinted, its corners crossed brightly, like the switcher's
    Item {
        visible: root.on
        anchors.fill: parent

        Rectangle {
            anchors.fill: parent
            anchors.margins: 1
            color: Qt.alpha(root.sign, 0.1)
        }
        Repeater {
            model: 4
            Item {
                required property int index
                x: index % 2 * parent.width
                y: Math.floor(index / 2) * parent.height
                Rectangle { x: -Tokens.s2; width: 2 * Tokens.s2 + 1; height: 1; color: Qt.alpha(root.sign, 0.95) }
                Rectangle { y: -Tokens.s2; width: 1; height: 2 * Tokens.s2 + 1; color: Qt.alpha(root.sign, 0.95) }
            }
        }
    }

    Txt {
        visible: root.it !== null
        x: Tokens.s5
        y: root.on ? Tokens.s5 : (root.lineHeight - height) / 2
        role: "caption"
        text: root.number
        color: root.on ? Theme.accent : Qt.alpha(Theme.accent, 0.6)
    }

    // one line
    Item {
        visible: root.it !== null && !root.on
        anchors.fill: parent

        ItemIcon {
            x: Tokens.px(46)
            anchors.verticalCenter: parent.verticalCenter
            it: root.it
        }
        MatchedName {
            id: lineName
            x: root.textX
            width: parent.width - x - root.tagRoom
            anchors.verticalCenter: parent.verticalCenter
            text: root.name
            term: root.term
        }
        Txt {
            x: lineName.x + lineName.textWidth + Tokens.s5
            width: Math.max(0, parent.width - x - root.tagRoom)
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: 1
            text: root.isApp ? (root.it.entry.genericName || root.host.codeOf(root.it.entry)) : root.about
            color: Theme.muted
            font.pixelSize: Tokens.row
        }
    }

    // opened
    Item {
        visible: root.on
        anchors.fill: parent

        ItemIcon {
            visible: root.kind !== "calc"
            x: Tokens.px(34)
            y: Tokens.px(18)
            it: root.it
            size: Tokens.px(48)
            color: root.sign
        }
        Txt {
            visible: root.kind === "calc"
            x: Tokens.px(34)
            y: Tokens.s4
            width: parent.width - 2 * x
            role: "display"
            text: root.name
            font.pixelSize: Tokens.px(44)
        }
        Txt {
            visible: root.kind === "clip"
            x: root.textX
            y: Tokens.s5
            width: parent.width - x - Tokens.s7
            wrapMode: Text.Wrap
            maximumLineCount: 3
            text: root.name
            color: Theme.bright
            font.family: Theme.mono
            font.pixelSize: Tokens.px(15)
        }
        MatchedName {
            visible: root.kind !== "calc" && root.kind !== "clip"
            x: root.textX
            y: Tokens.px(10)
            width: parent.width - x - root.tagRoom
            text: root.name
            term: root.term
            size: Tokens.px(24)
            color: Theme.bright
            family: Theme.text
        }
        Txt {
            x: root.textX
            y: Tokens.px(42)
            width: parent.width - x - Tokens.s7
            text: root.about
            font.pixelSize: Tokens.lead
        }
        Txt {
            x: root.textX
            y: Tokens.px(65)
            width: parent.width - x - Tokens.s7
            role: "caption"
            text: root.facts
            font.pixelSize: Tokens.small
        }
        Row {
            x: root.kind === "calc" ? Tokens.px(34) : root.textX
            y: Tokens.px(90)
            spacing: Tokens.s6

            Repeater {
                model: root.on ? root.keys : []
                Row {
                    required property var modelData
                    spacing: Tokens.s3
                    Txt { role: "caption"; text: parent.modelData[0]; color: Theme.accent }
                    Txt { role: "caption"; text: parent.modelData[1]; color: Theme.fg }
                }
            }
        }
    }

    OpenCount {
        anchors.right: parent.right
        anchors.rightMargin: Tokens.px(14)
        y: root.on ? Tokens.px(18) : (root.lineHeight - height) / 2
        count: root.windows
    }
    Txt {
        anchors.right: parent.right
        anchors.rightMargin: Tokens.px(14)
        y: root.on ? Tokens.px(18) : (root.lineHeight - height) / 2
        role: "caption"
        text: root.tag
        color: root.armed ? Theme.glitch : ["ON", "LIVE", "ACTIVE", "REC"].includes(root.status) ? Theme.accent : Theme.muted
    }
}
