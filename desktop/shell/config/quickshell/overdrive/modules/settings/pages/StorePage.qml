// The app store (ADR 0022): your apps or the search results on the left, the picked one on the right. A client of
// `overdrive store --json`; an install runs in services/Store, a removal in a terminal where pacman asks.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property string query: find.text.trim()
    property bool all: false
    // what the store installed, and what the last search found
    property var mine: []
    property var results: []
    property int total: 0
    // the query the results answer; "" before any
    property string answered: ""
    property bool catalog: true
    readonly property bool searching: query !== ""
    readonly property var rows: searching ? results : mine
    // the picked row, and what `store info` says about it; null until it has answered
    property string pickedName: ""
    readonly property var app: rows.find(r => r.name === pickedName) ?? rows[0] ?? null
    readonly property string appName: app ? app.name : ""
    property var info: null
    property string infoError: ""
    readonly property var plan: info ? info.plan : null
    readonly property bool conflicts: plan !== null && plan.conflicts.length > 0
    readonly property bool installingThis: Store.active && Store.app.name === appName

    loading: listP.running || searchP.running || infoP.running
    spacing: 0
    toast: Store.status
    toastBad: Store.failed
    toastBusy: Store.active
    onToastHiddenChanged: if (toastHidden && actText === "") Store.clear()

    inForm: searching
    leaveText: "CLEAR SEARCH"
    function leaveForm() {
        find.text = "";
        find.takeFocus();
    }

    onQueryChanged: {
        pickedName = "";
        later.restart();
    }
    onAllChanged: {
        answered = "";
        results = [];
        search();
    }
    onAppNameChanged: {
        info = null;
        infoError = "";
        side.contentY = 0;
        packages.contentY = 0;
        infoLater.restart();
    }
    Component.onCompleted: {
        Store.watched = true;
        list();
        focusFind.start();
    }
    Component.onDestruction: Store.watched = false

    Connections {
        target: Store
        function onEnded() { root.reload(); }
    }

    // a terminal run that ended
    IpcHandler {
        target: "storepage"
        function reload(): void { root.reload(); }
    }

    function reload() {
        list();
        if (searching)
            search();
        ask();
    }

    function list() {
        listP.again = listP.running;
        listP.running = true;
    }

    function search() {
        later.stop();
        if (!searching)
            return;
        searchP.again = searchP.running;
        if (searchP.running)
            return;
        searchP.asked = query;
        searchP.command = ["overdrive", "--json", "store", "search", ...(all ? ["--all"] : []), "--", query];
        searchP.running = true;
    }

    function ask() {
        infoP.again = infoP.running;
        if (infoP.running || appName === "")
            return;
        infoP.asked = appName;
        infoP.command = ["overdrive", "--json", "store", "info", appName];
        infoP.running = true;
    }

    function quote(s) {
        return "'" + String(s).replace(/'/g, "'\\''") + "'";
    }

    function inTerminal(args) {
        Jobs.open("a terminal", [...Config.promptTerminal, "sh", "-c", args.map(quote).join(" ") + "; qs -c overdrive ipc call storepage reload >/dev/null 2>&1; printf '\\npress enter to close'; read -r _"]);
    }

    function size(n) {
        return n >= 1 << 30 ? (n / (1 << 30)).toFixed(1) + "\u00a0GiB" : n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + "\u00a0MiB" : Math.round(n / 1024) + "\u00a0KiB";
    }

    // the entry OPEN starts: the catalog's if it is installed, or the only one; never a guess among several
    readonly property string opens: {
        const have = info ? info.desktops : [];
        return app && have.includes(app.desktop) ? app.desktop : have.length === 1 ? have[0] : "";
    }

    function open() {
        const id = opens.replace(/\.desktop$/, "");
        const entry = DesktopEntries.applications.values.find(e => e.id === id);
        if (entry)
            Apps.run(entry);
        else
            fail(app.title + " is not in the launcher yet; try again in a moment");
    }

    Timer { id: later; interval: 300; onTriggered: root.search() }
    Timer { id: infoLater; interval: 200; onTriggered: root.ask() }
    // after the window has settled its own focus
    Timer { id: focusFind; interval: 80; onTriggered: find.takeFocus() }

    Process {
        id: listP
        property bool again: false
        command: ["overdrive", "--json", "store", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Store.envelope(text);
                if (env && env.exit === 0)
                    root.mine = env.data.map(r => Object.assign({}, r, { version: r.current, installed: true }));
                else
                    root.fail(Store.errorOf(env));
            }
        }
        onRunningChanged: if (!running && again) Qt.callLater(root.list)
    }

    Process {
        id: searchP
        property bool again: false
        property string asked: ""
        stdout: StdioCollector {
            onStreamFinished: {
                if (searchP.again || !root.searching)
                    return;
                const env = Store.envelope(text);
                if (!env || env.exit !== 0) {
                    root.fail(Store.errorOf(env));
                    return;
                }
                root.results = env.data.results;
                root.total = env.data.total;
                root.catalog = env.data.apps_only || root.all;
                root.answered = searchP.asked;
            }
        }
        onRunningChanged: if (!running && again) Qt.callLater(root.search)
    }

    Process {
        id: infoP
        property bool again: false
        property string asked: ""
        stdout: StdioCollector {
            onStreamFinished: {
                if (infoP.asked !== root.appName)
                    return;
                const env = Store.envelope(text);
                root.info = env && env.exit === 0 ? env.data : null;
                root.infoError = root.info ? "" : Store.errorOf(env);
            }
        }
        onRunningChanged: if (!running && (again || asked !== root.appName)) Qt.callLater(root.ask)
    }

    // ---- keyboard: the list and the details are side by side and scroll on their own
    function rowsOf() { return KeyNav.collect(listColumn); }
    function buttons() { return KeyNav.collect(details); }
    function pickedRow() { return rowsOf().find(r => r.active) ?? rowsOf()[0] ?? null; }

    function toDetails() {
        const b = buttons()[0];
        if (b)
            KeyNav.focus(b);
        return !!b;
    }

    function moveKey(c, dx, dy) {
        const inList = KeyNav.within(c, listColumn);
        const inSide = KeyNav.within(c, details);
        if (!inList && !inSide) {
            if (dx !== 0 && c !== find)
                KeyNav.focus(dx < 0 ? (c === allSwitch ? appsSwitch : find) : allSwitch);
            else if (dx !== 0)
                KeyNav.focus(dx > 0 ? appsSwitch : find);
            else if (dy > 0 && pickedRow())
                KeyNav.focus(pickedRow());
            else
                return dy > 0;
            return dx >= 0 || c !== find;
        }
        const all = inList ? rowsOf() : buttons();
        const i = all.indexOf(c);
        if (inList) {
            if (dx > 0)
                return toDetails() || true;
            if (dx < 0)
                return false;
            KeyNav.focus(all[i + dy] ?? (dy < 0 ? find : c));
            return true;
        }
        if (dx < 0 && i === 0 || dy < 0 && packages.contentY <= 0)
            KeyNav.focus(dx < 0 ? pickedRow() ?? find : find);
        else if (dx !== 0)
            KeyNav.focus(all[i + dx] ?? c);
        else
            scrollKey(dy * 60);
        return true;
    }

    function scrollKey(by) {
        const c = Window.activeFocusItem;
        const views = c && KeyNav.within(c, details) ? [packages, side] : [listView];
        const v = views.find(v => v.contentHeight > v.height + 1);
        if (v)
            v.contentY = Math.max(0, Math.min(v.contentHeight - v.height, v.contentY + by));
        return true;
    }

    Item {
        id: body
        width: parent.width
        height: Math.max(200, root.height - root.pinned - 8)

        // ---- what to look for
        Field {
            id: find
            width: parent.width - switches.width - 24
            hint: "FIND AN APP"
            // to the results; never an install
            onAccepted: if (root.pickedRow()) KeyNav.focus(root.pickedRow())
        }

        Row {
            id: switches
            anchors.right: parent.right
            anchors.verticalCenter: find.verticalCenter
            spacing: 10

            Choice { id: appsSwitch; text: "APPS"; active: !root.all; onClicked: root.all = false }
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: "/"; color: Theme.dim }
            Choice { id: allSwitch; text: "ALL PACKAGES"; active: root.all; onClicked: root.all = true }
        }

        Txt {
            id: notice
            visible: root.searching && root.answered !== "" && !root.catalog && !root.all
            y: find.height + 8
            width: parent.width
            wrapMode: Text.Wrap
            role: "caption"
            text: "The app catalog is off, so this lists every package. The module system/optional/store adds app names and icons."
        }

        // ---- your apps, or the results
        SettingsSection {
            id: left
            y: find.height + (notice.visible ? notice.height + 8 : 0)
            width: Math.round(parent.width * 0.47)
            title: !root.searching ? "MY APPS : " + root.mine.length : root.answered === "" ? "SEARCHING" : root.total > root.results.length ? root.results.length + " OF " + root.total : "RESULTS : " + root.total
            spacing: 6

            Flickable {
                id: listView
                width: parent.width
                height: Math.min(contentHeight, body.height - left.y - 70)
                contentHeight: listColumn.implicitHeight
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                ScrollThumb { view: listView }

                Column {
                    id: listColumn
                    width: parent.width - (listView.contentHeight > listView.height + 1 ? 12 : 0)

                    Repeater {
                        model: root.rows

                        ListRow {
                            id: row
                            required property var modelData
                            readonly property string text: modelData.name
                            width: parent.width
                            height: 50
                            navigable: true
                            active: modelData.name === root.appName
                            onActiveFocusChanged: if (activeFocus) root.pickedName = modelData.name
                            onClicked: {
                                root.pickedName = modelData.name;
                                if (activeFocus)
                                    root.toDetails();
                                else
                                    KeyNav.focus(row);
                            }

                            Rectangle {
                                anchors.fill: parent
                                color: row.active ? Qt.alpha(Theme.accent, 0.12) : row.hovered ? Qt.alpha(Theme.accent, 0.06) : "transparent"
                            }
                            Rectangle { visible: row.active; width: 2; height: parent.height; color: Theme.accent }
                            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Qt.alpha(Theme.line, 0.7) }

                            StoreIcon { x: 12; anchors.verticalCenter: parent.verticalCenter; size: 32; app: row.modelData }

                            Column {
                                x: 56
                                width: parent.width - x - 10
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: 2
                                Txt {
                                    width: parent.width
                                    text: row.modelData.title
                                    font.pixelSize: 14
                                    font.bold: true
                                    font.letterSpacing: 1
                                    color: row.active ? Theme.bright : Theme.fg
                                }
                                Txt {
                                    width: parent.width
                                    text: (root.searching && row.modelData.installed ? "Installed. " : "") + row.modelData.summary
                                    font.pixelSize: 13
                                    color: Theme.muted
                                }
                            }
                        }
                    }
                }
            }

            Txt {
                visible: text !== ""
                width: parent.width
                wrapMode: Text.Wrap
                color: Theme.muted
                text: !root.searching ? (root.mine.length > 0 || listP.running ? "" : "Nothing installed from the store. Search to find an app.")
                    : root.answered === "" ? "" : root.total === 0 ? (root.all ? "Nothing found." : "Nothing found. ALL PACKAGES also looks through what is not an app.")
                    : root.total > root.results.length ? "Add a word to narrow it down." : ""
            }
        }

        // ---- the picked app
        Flickable {
            id: side
            visible: root.app !== null
            x: left.width + 36
            y: left.y
            width: parent.width - x
            height: parent.height - y
            contentHeight: details.implicitHeight
            clip: contentHeight > height + 1
            boundsBehavior: Flickable.StopAtBounds
            ScrollThumb { view: side }

            Column {
                id: details
                // the section lines run past the edges
                x: Tokens.s4
                width: parent.width - 2 * Tokens.s4

                SettingsSection {
                    id: about
                    title: ["ARCH", (root.info ? root.info.repo : root.app?.repo ?? "").toUpperCase()].filter(s => s).join(" : ")
                    spacing: 12

                    Item {
                        width: parent.width
                        height: 64
                        StoreIcon { size: 64; app: root.app }
                        Column {
                            x: 80
                            width: parent.width - x
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 4
                            Txt { width: parent.width; role: "title"; text: root.app ? root.app.title : "" }
                            Txt { width: parent.width; role: "caption"; text: root.app ? root.app.name + "  " + (root.info ? root.info.installed || root.info.version : root.app.version) : "" }
                        }
                    }

                    Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: 14; text: root.app ? root.app.summary : "" }

                    // what an install brings, right above its button
                    Txt {
                        visible: root.plan !== null
                        width: parent.width
                        wrapMode: Text.Wrap
                        role: "value"
                        text: root.plan ? (1 + root.plan.with.length) + (root.plan.with.length ? "\u00a0PACKAGES" : "\u00a0PACKAGE") + "   " + root.size(root.plan.download) + "\u00a0DOWNLOAD   " + root.size(root.info.plan_size) + "\u00a0ON\u00a0DISK" : ""
                    }

                    Flow {
                        width: parent.width
                        spacing: 8

                        Button {
                            visible: root.info !== null && root.info.installed !== "" && root.opens !== ""
                            text: "OPEN"
                            primary: true
                            onClicked: root.open()
                        }
                        Button {
                            visible: root.plan !== null || root.info === null && root.infoError === "" && root.app !== null && !root.app.installed
                            text: root.installingThis ? "INSTALLING..." : root.conflicts ? "INSTALL IN A TERMINAL" : "INSTALL"
                            primary: true
                            busy: root.installingThis
                            // only the plan on screen can be installed, and one app at a time; busy keeps the keyboard here
                            enabled: root.plan !== null && (!Store.active || root.installingThis)
                            onClicked: root.conflicts ? root.inTerminal(["overdrive", "store", "install", root.appName])
                                : Store.install(root.appName, root.app.title, root.plan.review, 1 + root.plan.with.length)
                        }
                        Button {
                            visible: root.info !== null && root.info.blocked_by === "updates"
                            text: "UPDATES"
                            primary: true
                            onClicked: Panels.openSystem(SettingsPages.systemPages.findIndex(p => p.file === "UpdatesPage"))
                        }
                        Button {
                            visible: root.info !== null && root.info.blocked_by === "module"
                            text: "MODULES"
                            primary: true
                            onClicked: Panels.openSystem(SettingsPages.systemPages.findIndex(p => p.file === "OverdrivePage"))
                        }
                        Button {
                            visible: root.info !== null && /^https?:\/\//.test(root.info.url)
                            text: "WEBSITE"
                            onClicked: Jobs.open("the website", ["xdg-open", root.info.url])
                        }
                        Button {
                            visible: root.info !== null && root.info.from_store && root.info.module_state !== "enabled"
                            text: "REMOVE"
                            danger: true
                            onClicked: root.inTerminal(["overdrive", "store", "remove", root.appName])
                        }
                    }

                    Repeater {
                        model: root.notes

                        Txt {
                            required property var modelData
                            width: parent.width
                            wrapMode: Text.Wrap
                            role: "caption"
                            color: modelData.bad ? Theme.alert : Theme.muted
                            text: modelData.text
                        }
                    }
                }

                SettingsSection {
                    id: installs
                    visible: root.plan !== null
                    title: "INSTALLS"

                    Flickable {
                        id: packages
                        width: parent.width
                        // the rest of the page, but never too little to read; the whole side scrolls then
                        height: Math.min(contentHeight, Math.max(120, side.height - about.height - 80))
                        contentHeight: packageColumn.implicitHeight
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        ScrollThumb { view: packages }

                        Column {
                            id: packageColumn
                            width: parent.width - 14
                            spacing: 7

                            Repeater {
                                model: root.plan ? [root.plan.target].concat(root.plan.with) : []

                                Item {
                                    id: pkg
                                    required property var modelData
                                    required property int index
                                    width: parent.width
                                    height: 17
                                    Txt { width: parent.width - version.width - 8; role: "caption"; font.pixelSize: 12; text: pkg.modelData.name; color: pkg.index === 0 ? Theme.fg : Theme.muted }
                                    Txt { id: version; anchors.right: parent.right; role: "caption"; font.pixelSize: 12; text: pkg.modelData.version }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // what to know about the picked app: [{ text, bad }]
    readonly property var notes: {
        const out = [];
        const say = (text, bad) => out.push({ text: text, bad: bad === true });
        if (infoError !== "")
            say(infoError, true);
        if (!info)
            return out;
        if (info.installed !== "") {
            if (info.from_store)
                say("From the store, " + new Date(info.since).toLocaleDateString(Qt.locale(), Locale.ShortFormat) + ". " + (info.module_state === "enabled" ? "The module " + info.module + " needs it now, so it stays."
                    : "Remove opens a terminal, where pacman lists what goes and asks. Files the app wrote in your home folder stay."));
            else
                say("Installed outside the store." + (info.module ? " The module " + info.module + " includes it." : ""));
        } else if (info.blocked_by === "module") {
            say("The module " + info.module + " includes it and is on, but it is not installed. Updating Overdrive installs what a module misses.");
        } else if (info.blocked_by === "updates") {
            say("Updates come first: installing it now would leave the system half updated.");
        } else if (info.blocked) {
            say(info.blocked, true);
        } else {
            if (conflicts)
                say("Conflicts with " + plan.conflicts.join(", ") + ", which is installed and would have to be removed. pacman asks you in the terminal.", true);
            if (info.module)
                say("The module " + info.module + " includes it. Turning that on in MODULES installs all of it.");
            if (Store.active && !installingThis)
                say(Store.app.title + " is installing; one at a time.");
        }
        return out;
    }

    // one side of a two-way switch
    component Choice: ListRow {
        id: choice
        property string text
        width: label.implicitWidth
        height: 24
        navigable: true
        Txt {
            id: label
            anchors.verticalCenter: parent.verticalCenter
            role: "caption"
            font.pixelSize: 12
            text: choice.text
            color: choice.active ? Theme.accent : choice.hovered ? Theme.fg : Theme.muted
        }
    }

    // the catalog's icon, an installed app's own, or two letters
    component StoreIcon: Item {
        id: icon
        property var app
        property int size: 32
        width: size
        height: size

        Image {
            id: image
            anchors.fill: parent
            asynchronous: true
            sourceSize: Qt.size(icon.size * 2, icon.size * 2)
            source: icon.app && icon.app.icon ? "file://" + icon.app.icon.split("/").map(encodeURIComponent).join("/") : ""
        }
        AppIcon {
            id: own
            visible: image.status !== Image.Ready && icon.app !== null && icon.app.installed === true
            size: icon.size
            appId: visible ? (icon.app.desktop || icon.app.name).replace(/\.desktop$/, "") : ""
        }
        Rectangle {
            visible: image.status !== Image.Ready && !own.visible
            anchors.fill: parent
            color: "transparent"
            border.color: Theme.line
            Txt {
                anchors.centerIn: parent
                text: icon.app ? icon.app.title.slice(0, 2).toUpperCase() : ""
                font.bold: true
                font.pixelSize: icon.size * 0.4
                color: Theme.muted
            }
        }
    }
}
