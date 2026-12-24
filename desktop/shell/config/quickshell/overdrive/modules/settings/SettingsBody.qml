// A settings-style window's contents (Settings, Overdrive): the page list (or search results) in a sidebar,
// and the page in the drop panels' hologram frame. Typing in the search finds pages and the settings on them; picking a setting opens its
// page, scrolls to it and flashes it.
import QtQuick
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    property bool shown: true
    // the window's page groups, the current page's index, and how it is labelled
    property var groups: SettingsPages.groups
    property int current: Panels.settingsPage
    property string heading: "// SETTINGS"
    property string tag: "CFG-01"
    // what the search looks through: the launcher's commands for these pages
    property var searchable: Commands.settings
    signal closeRequested
    signal picked(int index)

    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])
    readonly property var page: pages[current] ?? null
    readonly property string groupName: (groups.find(g => g.pages.some(p => page && p.file === page.file)) || { name: "" }).name

    // search: pages and settings, best match first
    readonly property string query: search.text.toLowerCase().trim()
    readonly property var results: query === "" ? [] : Commands.rank(root.searchable, query).slice(0, 40)
    property int sel: 0
    onQueryChanged: sel = 0

    function pick(c) {
        if (!c)
            return;
        c.run();
        search.text = "";
    }

    // ---- the page list, or the search results
    Rectangle {
        id: nav
        width: Tokens.px(260)
        height: parent.height
        color: Theme.mantle

        Rectangle {
            anchors.right: parent.right
            width: 1
            height: parent.height
            color: Theme.line
        }

        Column {
            id: navHead
            x: Tokens.s5
            y: Tokens.s6
            width: parent.width - 2 * Tokens.s5
            spacing: Tokens.s2

            Txt {
                role: "title"
                text: "OVERDRIVE"
                color: Theme.head
            }
            Note { text: root.heading; color: Theme.glitch; bottomPadding: Tokens.s4 }

            Field {
                id: search
                width: parent.width
                hint: "SEARCH " + root.heading.replace("// ", "")
                Keys.onDownPressed: root.sel = Math.min(root.sel + 1, root.results.length - 1)
                Keys.onUpPressed: root.sel = Math.max(root.sel - 1, 0)
                onAccepted: root.pick(root.results[root.sel])
            }
        }

        Flickable {
            id: navView
            anchors.top: navHead.bottom
            anchors.topMargin: Tokens.s4
            anchors.bottom: closeHint.top
            x: Tokens.s5
            width: parent.width - 2 * Tokens.s5
            clip: true
            contentHeight: list.implicitHeight
            boundsBehavior: Flickable.StopAtBounds

            ScrollThumb { view: navView }

            Column {
                id: list
                width: parent.width
                spacing: Tokens.s1

                // groups and their pages
                Repeater {
                    model: root.query === "" ? root.groups : []
                    Column {
                        id: group
                        required property var modelData
                        width: list.width
                        spacing: Tokens.s1
                        Txt { topPadding: Tokens.s4; bottomPadding: Tokens.s2; role: "label"; text: group.modelData.name }
                        Repeater {
                            model: group.modelData.pages
                            NavRow {
                                required property var modelData
                                readonly property int pageIndex: root.pages.findIndex(p => p.file === modelData.file)
                                text: modelData.name
                                active: root.current === pageIndex
                                onClicked: root.picked(pageIndex)
                            }
                        }
                    }
                }

                // results: name, and the page it is on
                Repeater {
                    model: root.results
                    NavRow {
                        required property var modelData
                        required property int index
                        text: modelData.name.toUpperCase()
                        sub: modelData.group === "SETTING" ? modelData.sub.split(" · ")[0].toUpperCase() : "PAGE"
                        active: index === root.sel
                        onClicked: root.pick(modelData)
                    }
                }

                Txt {
                    visible: root.query !== "" && root.results.length === 0
                    topPadding: Tokens.s4
                    role: "caption"
                    text: "NOTHING MATCHES"
                }
            }
        }

        Note {
            id: closeHint
            x: Tokens.s5
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Tokens.s5
            text: "[ESC] CLOSE"
            color: Theme.glitch
        }
    }

    // ---- the page, in the drop panels' hologram frame
    Panel {
        anchors.left: nav.right
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        // room for the frame's lines outside the panel
        anchors.margins: Tokens.px(26)
        title: root.page ? root.page.name : ""
        subtitle: root.page && !root.page.name.includes(root.groupName) ? root.groupName : ""
        holo: true
        holoStyle: "trace"
        holoTag: root.tag
        holoScan: false
        shown: root.shown

        headerRight: Item {
            width: Tokens.px(20)
            height: Tokens.px(20)
            Txt {
                anchors.centerIn: parent
                font.family: Theme.icon
                font.pixelSize: Tokens.lead
                color: closeArea.containsMouse ? Theme.glitch : Theme.fg
                text: "\u{f0156}"
            }
            MouseArea {
                id: closeArea
                anchors.fill: parent
                anchors.margins: -Tokens.s2
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.closeRequested()
            }
        }

        Loader {
            anchors.fill: parent
            source: root.page ? "pages/" + root.page.file + ".qml" : ""
        }
    }

    component NavRow: ListRow {
        id: row
        property string text
        property string sub: ""
        width: parent ? parent.width : 0
        height: sub ? Tokens.px(40) : Tokens.px(30)

        Rectangle {
            anchors.fill: parent
            color: row.active ? Qt.alpha(Theme.accent, 0.14) : row.hovered ? Qt.alpha(Theme.accent, 0.06) : "transparent"
        }
        // the active page's marker
        Rectangle {
            visible: row.active
            width: 2
            height: parent.height
            color: Theme.accent
        }
        Column {
            x: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - x - Tokens.s3
            Txt {
                width: parent.width
                elide: Text.ElideRight
                role: "body"
                font.bold: true
                font.letterSpacing: 1
                color: row.active ? Theme.bright : Theme.fg
                text: row.text
            }
            Txt {
                visible: row.sub !== ""
                width: parent.width
                elide: Text.ElideRight
                role: "caption"
                text: row.sub
            }
        }
    }
}
