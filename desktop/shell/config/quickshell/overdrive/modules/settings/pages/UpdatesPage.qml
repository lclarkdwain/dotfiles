// Pending updates in two lanes: the Arch lane (news, pacman -Syu, trusted AUR upgrades) runs in a terminal
// for sudo; the Overdrive lane (the checkout and extensions) runs here, reviewed first, polkit asking
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var packages: Updates.packages
    readonly property bool checking: acting
    readonly property bool reviewed: Updates.runKind === "review" && !Updates.runActive && Updates.runExit === 0
    readonly property bool upToDate: reviewed && Updates.runLines.some(l => l.indexOf("already up to date") >= 0)
    property int unfolded: -1

    function when(iso) {
        return iso ? new Date(iso).toLocaleString(Qt.locale(), Locale.ShortFormat) : "";
    }

    function took(a, b) {
        const s = Math.round((new Date(b) - new Date(a)) / 1000);
        return !b || isNaN(s) ? "" : s < 60 ? s + "s" : Math.floor(s / 60) + "m " + s % 60 + "s";
    }

    SettingRow {
        label: Updates.total > 0 ? Updates.total + " UPDATES PENDING" : "UP TO DATE"
        description: (Updates.checked ? "Checked " + new Date(Updates.checked).toLocaleString(Qt.locale(), Locale.ShortFormat) : "Not checked yet") + ", and every 6 hours." + (Updates.stale ? "\nThe last check could not reach every source; the counts may be old." : "")

        Button {
            text: root.checking ? "CHECKING..." : "CHECK NOW"
            busy: root.checking
            enabled: !root.checking
            // 3: something is pending
            onClicked: root.act("UPDATE CHECK", ["overdrive", "update", "--check"], [0, 3])
        }
    }

    SettingRow {
        visible: Updates.reboot.length > 0
        label: "RESTART NEEDED"
        description: Updates.reboot.map(r => "· " + r).join("\n") + (Updates.running ? "\nWait for the running update to finish first." : "")

        Button {
            text: "RESTART"
            danger: true
            enabled: !Updates.running
            onClicked: Panels.toggle("power")
        }
    }

    SettingsSection {
        visible: Updates.progress !== null
        title: "RUNNING"

        SettingRow {
            label: Updates.progress ? (Updates.progress.lane === "system" ? "ARCH" : "OVERDRIVE") + " : " + Updates.progress.message.toUpperCase() : ""
            description: Updates.progress ? "Step " + Updates.progress.step + " of " + Updates.progress.steps + ", started " + root.when(Updates.progress.started) + (Updates.progress.lane === "system" ? ". Running in its terminal." : "") : ""

            Meter {
                width: Tokens.px(220)
                stretch: true
                count: Updates.progress ? Updates.progress.steps : 1
                value: Updates.progress ? 100 * Updates.progress.step / Updates.progress.steps : 0
            }
        }
    }

    SettingsSection {
        title: "LANES"

        SettingRow {
            label: "SYSTEM : " + Updates.system
            description: Updates.repo + " from the official repos, " + Updates.aur + " from the AUR (trusted maintainers only)." + (Updates.news > 0 ? "\n" + Updates.news + " unread Arch news: the terminal shows it and asks before going on." : "") + (Updates.kernel ? "\nA new kernel: reboot afterwards." : "") + "\nOpens a terminal: it needs your password."

            Button {
                text: "UPDATE SYSTEM"
                primary: Updates.system > 0 && !Updates.running
                enabled: !Updates.running && (Updates.system > 0 || Updates.news > 0)
                onClicked: Updates.updateSystem()
            }
        }

        SettingRow {
            label: "OVERDRIVE : " + ((Updates.overdrive ? 1 : 0) + Updates.extensions)
            description: (Updates.overdrive ? "New Overdrive commits to pull." : "No new commits; updating still rebuilds packages after local changes.") + (Updates.extensions > 0 ? "\n" + Updates.extensions + " incoming in your extensions." : "") + "\nReview shows what is incoming; Apply pulls, builds and installs, polkit asking for your password. It keeps going if this window closes."

            Row {
                spacing: Tokens.s3

                Button {
                    text: Updates.runActive && Updates.runKind === "review" ? "REVIEWING..." : "REVIEW"
                    busy: Updates.runActive && Updates.runKind === "review"
                    enabled: !Updates.running && !Updates.runActive
                    onClicked: Updates.runLane("review")
                }

                Button {
                    text: Updates.runActive && Updates.runKind === "apply" ? "APPLYING..." : "APPLY"
                    primary: root.reviewed && !root.upToDate
                    busy: Updates.runActive && Updates.runKind === "apply"
                    enabled: !Updates.running && root.reviewed && !root.upToDate
                    onClicked: Updates.runLane("apply")
                }
            }
        }

        SettingRow {
            visible: Updates.runNeedsTerminal
            label: "NEEDS A TERMINAL"
            description: "This update needs a terminal for something polkit cannot ask, such as building an AUR package."

            Button {
                text: "OPEN TERMINAL"
                primary: true
                enabled: !Updates.running
                onClicked: Updates.updateOverdrive()
            }
        }
    }

    SettingsSection {
        visible: Updates.runKind !== ""
        title: (Updates.runKind === "apply" ? "APPLY" : "REVIEW") + " : " + (Updates.runActive ? "RUNNING" : Updates.runExit === 0 ? "DONE" : Updates.runExit < 0 ? "INTERRUPTED" : "STOPPED, EXIT " + Updates.runExit)

        Rectangle {
            width: parent.width
            height: Math.min(Tokens.px(260), logText.height + 2 * Tokens.s3)
            color: Theme.mantle
            border.color: Theme.line

            Flickable {
                id: logView
                anchors.fill: parent
                anchors.margins: Tokens.s3
                clip: true
                contentHeight: logText.height
                onContentHeightChanged: contentY = Math.max(0, contentHeight - height)

                TextEdit {
                    id: logText
                    width: logView.width
                    readOnly: true
                    selectByMouse: true
                    wrapMode: TextEdit.WrapAnywhere
                    text: Redact.mask(Updates.runLines.join("\n"))
                    color: Theme.fgSoft
                    selectionColor: Theme.raised
                    font.family: Theme.mono
                    font.pixelSize: 11
                }
            }
        }
    }

    SettingsSection {
        title: "HISTORY : " + Updates.history.length

        Repeater {
            model: Updates.history

            SettingRow {
                id: run

                required property var modelData
                required property int index
                readonly property bool ok: modelData.result === "ok"

                label: (modelData.lane === "system" ? "ARCH" : "OVERDRIVE") + (modelData.kind === "rollback" ? " ROLLBACK" : "") + "  //  " + root.when(modelData.started)
                description: (run.ok ? "Done" : modelData.result === "running" ? "Did not finish" : modelData.result.charAt(0).toUpperCase() + modelData.result.slice(1)) + (root.took(modelData.started, modelData.ended) ? " in " + root.took(modelData.started, modelData.ended) : "") + ". " + modelData.changed.length + (modelData.built ? " packages built" : " packages changed") + (modelData.pre ? ". Snapshots #" + modelData.pre + (modelData.post ? " → #" + modelData.post : "") : "") + "." + (root.unfolded === index ? "\n" + modelData.changed.slice(0, 60).join("\n") + (modelData.changed.length > 60 ? "\n…" : "") : "")

                Row {
                    spacing: Tokens.s3

                    Badge {
                        anchors.verticalCenter: parent.verticalCenter
                        text: run.ok ? "OK" : run.modelData.result.startsWith("refused") ? "STOPPED" : "FAILED"
                        on: !run.ok
                    }

                    Button {
                        visible: run.modelData.changed.length > 0
                        text: root.unfolded === run.index ? "HIDE" : "PACKAGES"
                        onClicked: root.unfolded = root.unfolded === run.index ? -1 : run.index
                    }
                }
            }
        }

        Note {
            visible: Updates.history.length === 0
            text: "NO UPDATES RUN YET"
        }
    }

    SettingsSection {
        title: "PACKAGES : " + root.packages.length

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
            visible: root.packages.length === 0
            text: "NO PACKAGES TO UPDATE"
        }
    }
}
