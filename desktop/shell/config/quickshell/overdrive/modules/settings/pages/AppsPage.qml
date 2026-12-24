// Default apps per file type, and the installed apps with search and launch
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: query_.running

    readonly property var kinds: [
        { label: "WEB BROWSER", mimes: ["x-scheme-handler/http", "x-scheme-handler/https", "text/html"] },
        { label: "FILE MANAGER", mimes: ["inode/directory"] },
        { label: "IMAGES", mimes: ["image/png", "image/jpeg", "image/webp", "image/gif"] },
        { label: "VIDEO", mimes: ["video/mp4", "video/x-matroska", "video/webm"] },
        { label: "PDF", mimes: ["application/pdf"] },
        { label: "TEXT", mimes: ["text/plain"] },
        { label: "EMAIL", mimes: ["x-scheme-handler/mailto"] }
    ]
    // label -> desktop file id
    property var defaults: ({})
    property int choosing: -1
    property string query: ""
    readonly property var apps: DesktopEntries.applications.values.filter(e => !e.noDisplay && (query === "" || (e.name + " " + (e.genericName || "")).toLowerCase().includes(query.toLowerCase()))).sort((a, b) => a.name.localeCompare(b.name))

    function nameOf(id) {
        const e = DesktopEntries.applications.values.find(x => x.id + ".desktop" === id || x.id === id);
        return e ? e.name : id || "NOT SET";
    }

    function setDefault(kind, app) {
        // xdg-mime exits 0 even when another file still overrides the choice, so read it back
        act(kind.label + " → " + app.name, ["sh", "-c", 'xdg-mime default "$@" || exit; now=$(xdg-mime query default "$2"); [ "$now" = "$1" ] || { echo "still ${now:-not set}" >&2; exit 1; }',
            "sh", app.id + ".desktop", ...kind.mimes]);
        choosing = -1;
    }

    onActed: later.restart()

    Component.onCompleted: query_.running = true

    Process {
        id: query_
        command: ["sh", "-c", root.kinds.map(k => `printf '%s\\t%s\\n' "${k.label}" "$(xdg-mime query default ${k.mimes[0]})"`).join("; ")]
        stdout: StdioCollector {
            onStreamFinished: {
                const d = {};
                for (const l of text.trim().split("\n")) {
                    const [label, id] = l.split("\t");
                    d[label] = id;
                }
                root.defaults = d;
            }
        }
    }

    Timer {
        id: later
        interval: 500
        onTriggered: query_.running = true
    }

    SettingsSection {
        title: "DEFAULT APPS"

        Repeater {
            model: root.kinds

            SettingRow {
                id: kind

                required property var modelData
                required property int index

                label: modelData.label
                description: root.nameOf(root.defaults[modelData.label])

                Button {
                    text: root.choosing === kind.index ? "PICK BELOW..." : "CHANGE"
                    primary: root.choosing === kind.index
                    onClicked: root.choosing = root.choosing === kind.index ? -1 : kind.index
                }
            }
        }
    }

    SettingsSection {
        title: root.choosing >= 0 ? "CHOOSE THE " + root.kinds[root.choosing].label : "INSTALLED APPS : " + root.apps.length

        Field {
            width: 320
            hint: "SEARCH APPS"
            onTextChanged: root.query = text
        }

        Repeater {
            model: root.apps

            ListRow {
                id: app

                required property var modelData

                width: parent.width
                height: 36

                AppIcon {
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    size: 22
                    appId: app.modelData.id
                }

                Column {
                    x: 42
                    width: parent.width - 220
                    anchors.verticalCenter: parent.verticalCenter

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        text: app.modelData.name
                        color: Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 13
                        font.weight: Font.DemiBold
                    }

                    Note { text: app.modelData.id + ".desktop" }
                }

                Button {
                    anchors.right: parent.right
                    anchors.rightMargin: 8
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.choosing >= 0 ? "SET AS " + root.kinds[root.choosing].label : "LAUNCH"
                    primary: root.choosing >= 0
                    enabled: root.choosing < 0 || !root.acting
                    onClicked: root.choosing >= 0 ? root.setDefault(root.kinds[root.choosing], app.modelData) : Apps.run(app.modelData)
                }
            }
        }
    }
}
