// Default apps per file type, the apps the app keys open, and the installed apps with search and launch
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
    // the keybinds whose app can be picked; bind is the id in hypr/keys/binds.lua
    readonly property var appKeys: [
        { label: "TERMINAL", bind: "terminal" },
        { label: "BROWSER", bind: "browser" },
        { label: "EDITOR", bind: "editor" },
        { label: "FILE MANAGER", bind: "fileManager" }
    ]
    readonly property var picks: Config.keyApps.picks || ({})
    // bind id -> { keys, unpicked }, from the list hypr/keys/binds.lua writes on each config load
    readonly property var bound: {
        const out = {};
        try {
            for (const g of JSON.parse(binds.text()))
                for (const b of g.binds)
                    out[b.id] = { keys: b.keys.map(k => KeyNames.caps(k, false).join(" + ")).join(", "), unpicked: b.unpicked || "" };
        } catch (e) {}
        return out;
    }
    // what an app is being chosen for: an entry of kinds or appKeys
    property var choosing: null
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
        choosing = null;
    }

    // by value: a Repeater's modelData may be a copy
    function isChoosing(target) {
        return choosing !== null && choosing.label === target.label && choosing.bind === target.bind;
    }

    function keysOf(key) {
        return bound[key.bind]?.keys || key.label;
    }

    function describe(key) {
        const config = bound[key.bind]?.unpicked || "the Hyprland config's app";
        const pick = picks[key.bind];
        return keysOf(key) + " opens " + (pick ? nameOf(pick.id) + ". RESET goes back to " + config : config) + ".";
    }

    // a null app drops the pick, so the Hyprland config decides again
    function setKey(key, app) {
        if (acting)
            return;
        const o = Object.assign({}, picks);
        if (app)
            o[key.bind] = { id: Apps.desktopId(app), command: Apps.shellCommand(app) };
        else
            delete o[key.bind];
        Config.keyApps.picks = o;
        choosing = null;
        // Hyprland reads the picks at load; give shell.json time to be written
        act(keysOf(key) + (app ? " → " + app.name : " reset"), ["sh", "-c", "sleep 0.5; hyprctl reload"]);
    }

    onActed: later.restart()

    Component.onCompleted: query_.running = true

    FileView {
        id: binds
        watchChanges: true
        onFileChanged: reload()
        path: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/overdrive-keybinds.json"
        printErrors: false
    }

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

                label: modelData.label
                description: root.nameOf(root.defaults[modelData.label])

                Button {
                    text: root.isChoosing(kind.modelData) ? "PICK BELOW..." : "CHANGE"
                    primary: root.isChoosing(kind.modelData)
                    onClicked: root.choosing = root.isChoosing(kind.modelData) ? null : kind.modelData
                }
            }
        }
    }

    SettingsSection {
        title: "APPS YOUR KEYS OPEN"

        Repeater {
            model: root.appKeys

            SettingRow {
                id: key

                required property var modelData

                label: modelData.label
                description: root.describe(modelData)

                Row {
                    spacing: 8

                    Button {
                        visible: root.picks[key.modelData.bind] !== undefined
                        text: "RESET"
                        enabled: !root.acting
                        onClicked: root.setKey(key.modelData, null)
                    }
                    Button {
                        text: root.isChoosing(key.modelData) ? "PICK BELOW..." : "CHANGE"
                        primary: root.isChoosing(key.modelData)
                        onClicked: root.choosing = root.isChoosing(key.modelData) ? null : key.modelData
                    }
                }
            }
        }
    }

    SettingsSection {
        title: root.choosing ? "CHOOSE THE " + root.choosing.label + (root.choosing.bind ? " FOR " + root.keysOf(root.choosing) : "") : "INSTALLED APPS : " + root.apps.length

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
                    text: !root.choosing ? "LAUNCH" : root.choosing.bind ? "SET FOR " + root.keysOf(root.choosing) : "SET AS " + root.choosing.label
                    primary: root.choosing !== null
                    enabled: !root.choosing || !root.acting
                    onClicked: !root.choosing ? Apps.run(app.modelData) : root.choosing.bind ? root.setKey(root.choosing, app.modelData) : root.setDefault(root.choosing, app.modelData)
                }
            }
        }
    }
}
