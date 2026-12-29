// A task in a list: its name, how it is doing and since when. A click opens its page
import QtQuick
import qs.components
import qs.services
import qs.theme

ListRow {
    id: taskRow
    required property var modelData
    property string note: ""
    width: parent ? parent.width : 0
    height: Tokens.px(taskRow.note ? 48 : 34)
    navigable: true
    onClicked: Agents.page = "task:" + modelData.id
    Rectangle { anchors.fill: parent; color: Qt.alpha(Theme.accent, taskRow.hovered ? 0.05 : 0) }
    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.6) }
    Txt { id: title; y: (parent.height - height - (under.visible ? under.height : 0)) / 2; width: parent.width * 0.5; font.bold: true; text: Redact.mask(taskRow.modelData.title) }
    Txt { id: under; visible: text !== ""; anchors.top: title.bottom; width: parent.width - Tokens.s4; role: "caption"; text: taskRow.note }
    Txt { x: parent.width * 0.53; width: parent.width * 0.32; anchors.verticalCenter: title.verticalCenter; role: "caption"; color: Tasks.tone(taskRow.modelData); text: Tasks.say(taskRow.modelData) }
    Txt { anchors.right: parent.right; anchors.rightMargin: Tokens.s4; anchors.verticalCenter: title.verticalCenter; role: "caption"; text: Agents.ago(taskRow.modelData.since ?? taskRow.modelData.created) }
}
