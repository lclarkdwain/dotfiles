// Pending updates in two lanes, each run through overdrive in a terminal: the Arch lane (news,
// pacman -Syu, trusted AUR upgrades) and the Overdrive lane (the checkout and extensions)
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
    property bool checking: false

    Process {
        id: recount
        command: ["overdrive", "update", "--check"]
        onExited: root.checking = false
    }

    SettingRow {
        label: Updates.total > 0 ? Updates.total + " UPDATES PENDING" : "UP TO DATE"
        description: (Updates.checked ? "Checked " + new Date(Updates.checked).toLocaleString(Qt.locale(), Locale.ShortFormat) : "Not checked yet") + ", and every 6 hours." + (Updates.stale ? "\nThe last check could not reach every source; the counts may be old." : "")

        Button {
            text: root.checking ? "CHECKING..." : "CHECK NOW"
            busy: root.checking
            enabled: !root.checking
            onClicked: {
                root.checking = true;
                recount.running = true;
            }
        }
    }

    SettingRow {
        visible: Updates.reboot.length > 0
        label: "RESTART NEEDED"
        description: Updates.reboot.map(r => "· " + r).join("\n")

        Button {
            text: "RESTART"
            danger: true
            onClicked: Panels.toggle("power")
        }
    }

    SettingRow {
        label: "SYSTEM : " + Updates.system
        description: Updates.repo + " from the official repos, " + Updates.aur + " from the AUR (trusted maintainers only)." + (Updates.news > 0 ? "\n" + Updates.news + " unread Arch news: shown before anything installs." : "") + (Updates.kernel ? "\nA new kernel: reboot afterwards." : "") + "\nOpens a terminal: it needs your password."

        Button {
            text: "UPDATE SYSTEM"
            primary: Updates.system > 0
            enabled: Updates.system > 0 || Updates.news > 0
            onClicked: Updates.updateSystem()
        }
    }

    SettingRow {
        label: "OVERDRIVE : " + ((Updates.overdrive ? 1 : 0) + Updates.extensions)
        description: (Updates.overdrive ? "New Overdrive commits to pull." : "No new commits; updating still rebuilds packages after local changes.") + (Updates.extensions > 0 ? "\n" + Updates.extensions + " incoming in your extensions." : "") + "\nShows what is incoming and asks before pulling; opens a terminal."

        Button {
            text: "UPDATE OVERDRIVE"
            primary: Updates.overdrive || Updates.extensions > 0
            onClicked: Updates.updateOverdrive()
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
