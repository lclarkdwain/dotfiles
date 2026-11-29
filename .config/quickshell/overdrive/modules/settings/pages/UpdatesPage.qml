// Pending package updates: counts, the full list, check now and update
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    // [{ name, from, to, aur }]
    property var packages: []
    property bool loading: false

    function load() {
        loading = true;
        list.running = true;
    }

    Component.onCompleted: load()

    Process {
        id: list
        command: ["sh", "-c", "checkupdates 2>/dev/null; command -v paru >/dev/null && paru -Qua 2>/dev/null | sed 's/^/aur /'"]
        stdout: StdioCollector {
            onStreamFinished: {
                // "name old -> new", AUR lines prefixed with "aur "
                root.packages = text.trim().split("\n").filter(l => l).map(l => {
                    const aur = l.startsWith("aur ");
                    const p = (aur ? l.slice(4) : l).split(/\s+/);
                    return { name: p[0], from: p[1], to: p[3], aur };
                });
                root.loading = false;
            }
        }
    }

    Process {
        id: recount
        command: [Quickshell.env("HOME") + "/.local/bin/overdrive-updates"]
        onExited: root.load()
    }

    SettingRow {
        label: Updates.total > 0 ? Updates.total + " UPDATES PENDING" : "UP TO DATE"
        description: Updates.repo + " from the official repos, " + Updates.aur + " from the AUR. Checked every 6 hours."

        Row {
            spacing: 8

            Button {
                text: root.loading ? "CHECKING..." : "CHECK NOW"
                enabled: !root.loading
                onClicked: {
                    root.loading = true;
                    recount.running = true;
                }
            }

            Button {
                text: "UPDATE  (paru)"
                primary: true
                enabled: Updates.total > 0
                onClicked: Updates.update()
            }
        }
    }

    Heading { text: "◆  PACKAGES  //  " + root.packages.length }

    Repeater {
        model: root.packages

        Rectangle {
            required property var modelData

            width: parent.width
            height: 26
            color: Qt.alpha(Theme.surface, 0.6)
            border.color: Theme.line

            Text {
                x: 10
                width: 260
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: parent.modelData.name
                color: Theme.fg
                font.family: Theme.mono
                font.pixelSize: 11
            }

            Text {
                x: 280
                width: parent.width - 360
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideMiddle
                text: parent.modelData.from + "  →  " + parent.modelData.to
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 11
            }

            Badge {
                anchors.right: parent.right
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                text: parent.modelData.aur ? "AUR" : "REPO"
                on: parent.modelData.aur
            }
        }
    }

    Note {
        visible: !root.loading && root.packages.length === 0
        text: "NOTHING TO UPDATE"
    }
}
