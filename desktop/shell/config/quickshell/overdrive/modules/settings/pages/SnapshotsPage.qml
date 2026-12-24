// Snapper snapshots of /, newest first, an update's pre and post as one row. Restoring runs in a
// terminal, where overdrive shows what it does and asks first.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: list.running && rows.length === 0

    // { n, post, date, description, cleanup, important }
    property var rows: []
    property bool read: false

    function refresh() {
        if (!list.running)
            list.running = true;
    }

    function inTerminal(cmd) {
        Jobs.open("a terminal", [...Config.promptTerminal, "sh", "-c", cmd + "; printf '\\npress enter to close'; read -r _"]);
    }

    Component.onCompleted: refresh()

    Process {
        id: list
        command: ["overdrive", "--json", "snapshot", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                let env = null;
                try {
                    env = JSON.parse(text);
                } catch (e) {}
                if (!env || env.exit !== 0) {
                    root.fail("SNAPSHOTS: " + (((env && env.messages) || []).filter(m => m.level === "error").map(m => m.text).join("\n") || "overdrive gave no answer"));
                    return;
                }
                root.read = true;
                const all = env.data || [];
                const posts = {};
                for (const s of all)
                    if (s.type === "post")
                        posts[s.pre_number] = s;
                root.rows = all.filter(s => s.number > 0 && !(s.type === "post" && all.some(p => p.number === s.pre_number))).map(s => ({
                    n: s.number, post: s.type === "pre" && posts[s.number] ? posts[s.number].number : 0, date: s.date, description: s.description || "",
                    cleanup: s.cleanup || "", important: !!(s.userdata && s.userdata.important === "yes")
                })).reverse();
            }
        }
    }

    // a failed one keeps its name, to try again
    onActed: (label, ok) => {
        if (!ok)
            return;
        name.text = "";
        refresh();
    }

    SettingsSection {
        title: "TAKE ONE"

        SettingRow {
            label: "NEW SNAPSHOT"
            description: "A copy of / to come back to before a risky change. Kept until snapper's cleanup removes it; polkit asks for your password."

            Row {
                spacing: Tokens.s3

                Field {
                    id: name
                    width: Tokens.px(240)
                    hint: "WHAT IS IT BEFORE"
                    onAccepted: if (take.enabled)
                        take.clicked()
                }

                Button {
                    id: take
                    text: root.acting ? "TAKING..." : "TAKE"
                    primary: name.text.trim() !== ""
                    busy: root.acting
                    enabled: name.text.trim() !== "" && !root.acting
                    onClicked: root.act("SNAPSHOT", ["overdrive", "snapshot", "create", name.text.trim()])
                }
            }
        }
    }

    SettingsSection {
        title: "SNAPSHOTS : " + root.rows.length

        headerRight: Button {
            text: "REFRESH"
            busy: list.running
            onClicked: root.refresh()
        }

        Note {
            width: parent.width
            wrapMode: Text.Wrap
            text: "RESTORE OPENS A TERMINAL: OVERDRIVE SHOWS WHAT CHANGES AND ASKS FIRST. THE RESTORED SYSTEM STARTS AT THE NEXT BOOT; TODAY'S IS SET ASIDE, NOT DELETED."
        }

        Repeater {
            model: root.rows

            SettingRow {
                id: row

                required property var modelData

                label: "#" + modelData.n + (modelData.post ? " → #" + modelData.post : "") + "  //  " + modelData.description.toUpperCase()
                description: modelData.date + (modelData.post ? "  //  before and after an update; restoring goes back to before it" : "") + (modelData.cleanup ? "  //  kept by " + modelData.cleanup + " cleanup" : "  //  kept until deleted")

                Row {
                    spacing: Tokens.s3

                    Badge {
                        visible: row.modelData.important
                        anchors.verticalCenter: parent.verticalCenter
                        text: "IMPORTANT"
                    }

                    Button {
                        text: "RESTORE"
                        onClicked: root.inTerminal("overdrive snapshot restore " + row.modelData.n)
                    }
                }
            }
        }

        Note {
            visible: root.read && root.rows.length === 0 && !list.running
            text: "NO SNAPSHOTS"
        }
    }
}
