// A settings-style window's contents (Settings, Overdrive): the page list (or search results) in a sidebar,
// and the page in the drop panels' hologram frame. Typing in the search finds pages and the settings on them; picking a setting opens its
// page, scrolls to it and flashes it. Tab and the arrows move between the controls, which take the keys they use
// themselves first (a slider's left and right, a field's typing).
import QtQuick
import qs.components
import qs.services
import qs.theme

FocusScope {
    id: root

    focus: true

    property bool shown: true
    // the window's page groups, the current page's index, and how it is labelled. Pages that share a file have
    // an id; one with a code is drawn as a blueprint row, with its note on the right; one with a status, such as a
    // task, has it under its label, in its tone; one with under belongs to the page above it, and one with a mark, "work" or "lead", has a square on the line. A group can have a tone too
    property var groups: SettingsPages.groups
    property int current: Panels.settingsPage
    property string heading: "// SETTINGS"
    property string tag: "CFG-01"
    // what the search looks through: the launcher's commands for these pages
    property var searchable: Commands.settings
    // what stays at the sidebar's foot, above the keys
    property Component foot: null
    signal closeRequested
    signal picked(int index)
    // a group with a fold key can be shut: then its first keep pages show, the current one, and a line that says what
    // else is in it. folds is what the user chose for each key; without a choice the group's own shut counts
    property var folds: ({})
    signal folded(string key, bool shut)

    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])
    readonly property var page: pages[current] ?? null
    readonly property string groupName: (groups.find(g => g.pages.some(p => page && key(p) === key(page))) || { name: "" }).name

    function key(p) {
        return p.id ?? p.file;
    }
    // another page in the same file: load it afresh, as its source does not change
    readonly property string pageId: page?.id ?? ""
    property string loadedFile: ""
    onPageIdChanged: {
        if (page && page.file === loadedFile) {
            loader.active = false;
            loader.active = true;
        }
        loadedFile = page?.file ?? "";
    }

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
        Qt.callLater(focusNav);
    }

    // Esc: out of the page's form first, then the window
    readonly property bool inForm: view !== null && view.inForm === true
    function back() {
        if (inForm)
            view.leaveForm();
        else
            closeRequested();
    }

    // ---- keyboard: the search, the page list (one Tab stop) and the page's controls
    readonly property Item view: loader.item
    // where the keyboard last was on the page, to return there when a list is rebuilt under it
    property int lastIndex: -1
    property string lastSign: ""
    onViewChanged: lastIndex = -1

    readonly property Item activeItem: Window.activeFocusItem
    onActiveItemChanged: {
        const c = control();
        if (!c) {
            restore.restart();
            return;
        }
        lastIndex = view && KeyNav.within(c, view) ? Math.max(0, KeyNav.collect(view.contentItem).indexOf(c)) : -1;
        lastSign = KeyNav.sign(c);
    }

    // a danger button is never picked up again by itself: the row under it may be another one
    Timer {
        id: restore
        interval: 50
        onTriggered: {
            const c = root.control() ? null : root.lastControl();
            if (c && !c.danger)
                KeyNav.focus(c);
        }
    }

    function lastControl() {
        const c = view && lastIndex >= 0 ? KeyNav.collect(view.contentItem)[lastIndex] : null;
        return c && KeyNav.sign(c) === lastSign ? c : null;
    }

    // the control the keyboard is on, or null
    function control() {
        for (let i = activeItem; i && i !== root; i = i.parent)
            if (i.navigable === true)
                return i.visible ? i : null;
        return null;
    }

    // what is pinned to the page's top, then what scrolls, then what is in the title's row
    function pageControls() {
        return view ? KeyNav.collect(view).filter(c => !KeyNav.within(c, view.contentItem)).concat(KeyNav.collect(view.contentItem), KeyNav.collect(beside)) : [];
    }

    function focusNav() {
        const rows = KeyNav.collect(list);
        const r = rows.find(r => r.active) ?? rows[0];
        if (r)
            KeyNav.focus(r);
    }

    // a control's place in the page's view
    function box(c) {
        const p = c.mapToItem(view, 0, 0);
        return { c: c, top: p.y, bottom: p.y + c.height, left: p.x, right: p.x + c.width, pinned: !KeyNav.within(c, view.contentItem) };
    }

    function enterPage() {
        const all = pageControls();
        const c = lastControl() ?? all.map(box).filter(b => b.pinned || (b.top >= view.pinned && b.bottom <= view.height)).map(b => b.c)[0] ?? all[0];
        if (c)
            KeyNav.focus(c);
        return !!c;
    }

    function scrollPage(by) {
        if (view && !view.scrollKey(by))
            view.contentY = Math.max(-view.topMargin, Math.min(Math.max(-view.topMargin, view.contentHeight - view.height), view.contentY + by));
    }

    function tab(back) {
        const c = control();
        const page = pageControls();
        const i = c ? page.indexOf(c) : -1;
        const next = i + (back ? -1 : 1);
        if (!c && lastIndex >= 0 && enterPage())
            return;
        if (i >= 0 && next >= 0 && next < page.length)
            KeyNav.focus(page[next]);
        else if (i >= 0 ? back : c === search && !back)
            focusNav();
        else if (page.length && c && i < 0 && (c === search) === back)
            KeyNav.focus(page[back ? page.length - 1 : 0]);
        else
            KeyNav.focus(search);
    }

    function moveNav(c, dir) {
        const rows = KeyNav.collect(list);
        const next = rows[rows.indexOf(c) + dir];
        if (next)
            KeyNav.focus(next);
        else if (dir < 0)
            KeyNav.focus(search);
    }

    // the nearest control above or below; where the next one is far off, scroll so nothing between is skipped
    function moveVertical(c, dir) {
        if (view.moveKey(c, 0, dir))
            return;
        const from = box(c);
        const gap = b => dir > 0 ? b.top - from.bottom : from.top - b.bottom;
        const aside = b => Math.max(0, b.left - from.right, from.left - b.right);
        const all = pageControls().map(box);
        const flow = all.filter(b => !b.pinned && (from.pinned ? dir > 0 && b.top >= view.pinned : gap(b) >= 0));
        const near = from.pinned ? Math.min(...flow.map(b => b.top)) : Math.min(...flow.map(gap));
        // the same row of controls: level with the nearest, then the least to the side
        const next = flow.filter(b => (from.pinned ? b.top : gap(b)) < near + 12).sort((a, b) => aside(a) - aside(b))[0]
            ?? (dir < 0 && !from.pinned && view.contentY <= -view.topMargin + 1 ? all.find(b => b.pinned) : undefined);
        if (next && next.bottom > -view.height * 0.6 && next.top < view.height * 1.6)
            KeyNav.focus(next.c);
        else
            scrollPage(dir * view.height * 0.5);
    }

    function moveSideways(c, dir) {
        if (view.moveKey(c, dir, 0))
            return;
        const from = box(c);
        const next = pageControls().map(box).filter(b => b.top < from.bottom && b.bottom > from.top && b.pinned === from.pinned && (dir > 0 ? b.left >= from.right : b.right <= from.left))
            .sort((a, b) => dir > 0 ? a.left - b.left : b.right - a.right)[0];
        if (next)
            KeyNav.focus(next.c);
        else if (dir < 0)
            focusNav();
    }

    Keys.onPressed: event => {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier))
            return;
        const c = control();
        const inNav = c !== null && KeyNav.within(c, nav);
        const page = pageControls();
        event.accepted = true;
        switch (event.key) {
        case Qt.Key_Tab:
            return tab(false);
        case Qt.Key_Backtab:
            return tab(true);
        case Qt.Key_PageUp:
            return scrollPage(-(view ? view.height : 0) * 0.8);
        case Qt.Key_PageDown:
            return scrollPage((view ? view.height : 0) * 0.8);
        case Qt.Key_Home:
            return page.length ? KeyNav.focus(page[0]) : scrollPage(-1e6);
        case Qt.Key_End:
            return page.length ? KeyNav.focus(page[page.length - 1]) : scrollPage(1e6);
        case Qt.Key_Up:
        case Qt.Key_Down:
            const dir = event.key === Qt.Key_Down ? 1 : -1;
            if (c === search)
                return dir > 0 ? focusNav() : undefined;
            if (inNav)
                return moveNav(c, dir);
            if (c)
                return moveVertical(c, dir);
            return lastIndex < 0 || !enterPage() ? focusNav() : undefined;
        case Qt.Key_Left:
        case Qt.Key_Right:
            const side = event.key === Qt.Key_Right ? 1 : -1;
            if (c === null || inNav)
                return side > 0 ? enterPage() : c ? undefined : focusNav();
            return moveSideways(c, side);
        }
        event.accepted = false;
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
                // over results the arrows pick one, and typing goes on; else they leave for the page list
                Keys.onDownPressed: event => {
                    event.accepted = root.query !== "";
                    if (event.accepted)
                        root.sel = Math.min(root.sel + 1, root.results.length - 1);
                }
                Keys.onUpPressed: root.sel = Math.max(root.sel - 1, 0)
                onAccepted: root.pick(root.results[root.sel])
            }
        }

        Flickable {
            id: navView
            anchors.top: navHead.bottom
            anchors.topMargin: Tokens.s4
            anchors.bottom: footView.top
            anchors.bottomMargin: footView.item ? Tokens.s5 : 0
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
                        readonly property string fold: modelData.fold ?? ""
                        readonly property int keep: modelData.keep ?? 0
                        readonly property var kept: modelData.pages.slice(0, keep).map(p => root.key(p))
                        readonly property bool folds: fold !== "" && modelData.pages.length > keep
                        readonly property bool shut: folds && (root.folds[fold] ?? modelData.shut === true)
                        Txt { topPadding: Tokens.s4; bottomPadding: Tokens.s2; role: "label"; text: group.modelData.name; visible: text !== ""; color: group.modelData.tone ?? Theme.muted }
                        Component {
                            id: pageRow
                            Column {
                                id: entry
                                required property var modelData
                                readonly property int pageIndex: root.pages.findIndex(p => root.key(p) === root.key(modelData))
                                // a page that holds the one that is shown is lit in its place
                                readonly property bool active: root.current === pageIndex || root.page !== null && (modelData.holds ?? []).includes(root.key(root.page))
                                // a page can be in a fold of its own within the group, which starts shut
                                readonly property string inFold: modelData.inFold ?? ""
                                readonly property var after: modelData.foldAfter ?? null
                                readonly property bool afterShut: after !== null && (root.folds[after.key] ?? true)
                                readonly property bool inSight: !group.shut || group.kept.includes(root.key(modelData))
                                width: list.width
                                spacing: list.spacing
                                NavRow {
                                    // the page that is shown stays in sight
                                    visible: entry.modelData.hidden !== true && (entry.active || entry.inSight && (entry.inFold === "" || !(root.folds[entry.inFold] ?? true)))
                                    text: entry.modelData.label ?? entry.modelData.name
                                    sub: entry.modelData.status ?? ""
                                    tone: entry.modelData.tone ?? Theme.muted
                                    inset: entry.modelData.status !== undefined
                                    under: entry.modelData.under === true
                                    mark: entry.modelData.mark ?? ""
                                    code: entry.modelData.code ?? ""
                                    note: entry.modelData.note ?? ""
                                    active: entry.active
                                    // the page a group folds under shuts and opens it
                                    toggle: group.folds && group.keep === 1 && entry.inSight && group.kept.includes(root.key(entry.modelData)) ? (group.shut ? "shut" : "open") : ""
                                    onToggled: root.folded(group.fold, !group.shut)
                                    onClicked: root.picked(entry.pageIndex)
                                }
                                FoldRow { visible: entry.after !== null && entry.inSight; shut: entry.afterShut; text: entry.after?.summary ?? ""; onClicked: root.folded(entry.after.key, !entry.afterShut) }
                            }
                        }
                        Repeater { model: group.modelData.pages.slice(0, group.keep); delegate: pageRow }
                        FoldRow { visible: group.folds && (group.shut || group.keep === 0); shut: group.shut; plain: group.keep === 1; text: group.modelData.summary ?? ""; onClicked: root.folded(group.fold, !group.shut) }
                        Repeater { model: group.modelData.pages.slice(group.keep); delegate: pageRow }
                        FoldRow { visible: group.folds && !group.shut && group.keep > 1; shut: false; text: "SHOW FEWER"; onClicked: root.folded(group.fold, true) }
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

        Loader {
            id: footView
            x: Tokens.s5
            width: parent.width - 2 * Tokens.s5
            anchors.bottom: closeHint.top
            anchors.bottomMargin: item ? Tokens.s5 : 0
            sourceComponent: root.foot
        }

        Note {
            id: closeHint
            x: Tokens.s5
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Tokens.s5
            text: "[TAB] [ARROWS] MOVE\n[ENTER] PRESS  [ESC] " + (root.inForm ? root.view.leaveText : "CLOSE")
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
        subtitle: root.page?.sub ?? (root.page && !root.page.name.includes(root.groupName) ? root.groupName : "")
        holo: true
        holoStyle: "trace"
        holoTag: root.tag
        holoScan: false
        shown: root.shown

        headerRight: [
            Loader {
                id: beside
                anchors.verticalCenter: closeBox.verticalCenter
                sourceComponent: root.view?.titleRight ?? null
                visible: sourceComponent !== null
            },
            Item {
                id: closeBox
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
        ]

        Loader {
            id: loader
            anchors.fill: parent
            source: root.page ? "pages/" + root.page.file + ".qml" : ""
        }
    }

    component Square: Rectangle {
        property int size
        anchors.centerIn: parent
        width: size
        height: size
        color: "transparent"
    }

    // the line that shuts a group or opens it
    component FoldRow: ListRow {
        id: foldRow
        property bool shut: false
        property string text: ""
        // under a row that has the sign itself
        property bool plain: false
        width: parent ? parent.width : 0
        height: Tokens.px(24)
        navigable: true
        Txt {
            x: Tokens.s3 + Tokens.s4
            width: parent.width - x
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            role: "caption"
            color: foldRow.hovered ? Theme.bright : Theme.muted
            text: (foldRow.plain ? "" : foldRow.shut ? "+  " : "−  ") + foldRow.text
        }
    }
    component NavRow: ListRow {
        id: row
        property string text
        property string sub: ""
        property string code: ""
        property string note: ""
        property color tone: Theme.muted
        // under a blueprint row, close to its margin line
        property bool inset: false
        // under a row like that, smaller and joined to it
        property bool under: false
        // a square on that line
        property string mark: ""
        // "open" or "shut": it folds what is under it, with a sign of its own to press
        property string toggle: ""
        signal toggled
        width: parent ? parent.width : 0
        height: under ? Tokens.px(35) : sub || code ? Tokens.px(40) : Tokens.px(30)
        navigable: true

        // where a blueprint row's margin line is, which the rows under it go on from
        readonly property real edge: code || inset ? Tokens.s3 : 0
        Rectangle {
            x: row.edge
            width: parent.width - x
            height: parent.height
            color: row.active ? Qt.alpha(Theme.accent, 0.14) : row.hovered ? Qt.alpha(Theme.accent, 0.06) : "transparent"
        }
        // the active page's marker
        Rectangle {
            visible: row.active && row.code === ""
            x: row.edge
            // over the gap between the rows
            y: row.inset ? -list.spacing : 0
            width: 1
            height: parent.height - y
            color: Theme.accent
        }
        // the margin line goes on beside works and what belongs to them
        Rectangle { visible: row.mark !== "" || row.under; x: row.edge; y: -list.spacing; width: 1; height: parent.height - y; color: Qt.alpha(Theme.muted, 0.35) }
        Loader {
            active: row.mark !== ""
            sourceComponent: Item {
                readonly property int size: Tokens.px(3) * 2 + 1
                x: row.edge
                y: names.y + Tokens.px(8)
                Square { size: parent.size; border.color: row.tone }
                Square { visible: row.mark === "lead"; size: parent.size + 2 * Tokens.s2; border.color: row.tone }
            }
        }
        Loader {
            active: row.under
            sourceComponent: Item {
                Rectangle { x: Tokens.px(24); y: -Tokens.s2; width: 1; height: row.height * 0.5 + 2 * Tokens.s2; color: Qt.alpha(Theme.muted, 0.6) }
                Rectangle { x: Tokens.px(24) - Tokens.s1; y: row.height * 0.5; width: Tokens.px(10); height: 1; color: Theme.muted }
            }
        }
        // hairlines that cross and run past each other, as SettingsSection draws them
        Loader {
            anchors.fill: parent
            active: row.code !== ""
            sourceComponent: Item {
                readonly property color tone: row.active || row.hovered ? Theme.accent : Theme.muted
                Rectangle { y: Tokens.s2; width: parent.width; height: 1; color: Qt.alpha(parent.tone, 0.35) }
                Rectangle { x: Tokens.px(50); y: Tokens.s2 + 3; width: parent.width * 0.5; height: 1; color: Qt.alpha(parent.tone, 0.16) }
                Rectangle { x: Tokens.s3; width: 1; height: parent.height; color: Qt.alpha(parent.tone, 0.6) }
                Rectangle { x: 0; y: Tokens.s2; width: 2 * Tokens.s3 + 1; height: 1; color: parent.tone }
                Rectangle { x: parent.width - Tokens.s4; y: 0; width: 1; height: 2 * Tokens.s2 + 1; color: parent.tone }
                Txt { x: Tokens.px(16); anchors.verticalCenter: parent.verticalCenter; anchors.verticalCenterOffset: Tokens.s2; role: "caption"; color: parent.tone; text: row.code }
            }
        }
        ListRow {
            id: sign
            visible: row.toggle !== ""
            anchors.right: parent.right
            width: Tokens.px(26)
            height: parent.height
            z: 1
            navigable: visible
            onClicked: row.toggled()
            Txt { anchors.centerIn: parent; anchors.verticalCenterOffset: Tokens.s2; font.pixelSize: Tokens.row; color: sign.hovered ? Theme.bright : Theme.muted; text: row.toggle === "shut" ? "+" : "−" }
        }
        Txt {
            id: noteText
            anchors.right: parent.right
            anchors.rightMargin: Tokens.s4 + (row.toggle !== "" ? sign.width - Tokens.s2 : 0)
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: Tokens.s2
            role: "caption"
            text: row.note
        }
        Column {
            id: names
            x: row.under || row.code ? Tokens.px(40) : row.inset ? Tokens.px(20) : Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            anchors.verticalCenterOffset: row.code ? Tokens.s2 : 0
            width: parent.width - x - Tokens.s3 - (row.note ? noteText.width + Tokens.s4 : 0) - (row.toggle !== "" ? sign.width - Tokens.s2 : 0)
            Txt {
                width: parent.width
                elide: Text.ElideRight
                role: "body"
                font.bold: !row.under
                font.letterSpacing: row.under ? 0 : 1
                font.pixelSize: row.under ? Tokens.small : Tokens.body
                color: row.active ? Theme.bright : Theme.fg
                text: row.text
            }
            Txt {
                visible: row.sub !== ""
                width: parent.width
                elide: Text.ElideRight
                role: "caption"
                color: row.tone
                text: row.sub
            }
        }
    }
}
