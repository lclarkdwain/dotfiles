// A change to the agent accounts that wants a yes first, with what speaks against it
import QtQuick
import qs.components
import qs.services
import qs.theme

SettingsSection {
    visible: Agents.asked !== null
    height: visible ? implicitHeight : 0
    sign: Theme.head
    title: "ARE YOU SURE?"

    Repeater {
        model: Agents.asked?.why ?? []
        Txt {
            required property string modelData
            width: parent.width
            wrapMode: Text.Wrap
            text: "·  " + Redact.mask(modelData)
        }
    }
    Txt { width: parent.width; wrapMode: Text.Wrap; color: Theme.bright; text: Redact.mask(Agents.asked?.prompt ?? "") }
    Row {
        spacing: Tokens.s4
        Button { text: "GO BACK"; primary: true; onClicked: Agents.answer(false) }
        Button { text: "YES, CHANGE IT"; danger: true; onClicked: Agents.answer(true) }
    }
}
