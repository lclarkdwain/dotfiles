// The app store (ADR 0022): your apps or the search results on the left, the picked one on the right. A client of
// `overdrive store --json`; an install runs in services/Store, a removal in a terminal where pacman asks, and an
// AUR install in a terminal where paru shows the build script (ADR 0023).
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
    // where to look: apps (from Arch and Flatpak), all of arch, flatpak, or the aur, which is never in apps
    property string scope: "apps"
    property bool hasFlatpak: false
    property bool hasParu: false
    readonly property var scopes: [["apps", "APPS"], ["arch", "ARCH"], ...(hasFlatpak ? [["flatpak", "FLATPAK"]] : []), ...(hasParu ? [["aur", "AUR"]] : [])]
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
    readonly property var app: rows.find(r => ref(r) === pickedName) ?? rows[0] ?? null
    // source and name: an app can be in both sources
    readonly property string appName: app ? ref(app) : ""
    readonly property bool flatpak: app !== null && app.source === "flatpak"
    readonly property bool aur: app !== null && app.source === "aur"
    // unusual facts, never a verdict: malware can have none of them
    readonly property var unusual: aur && info && info.unusual ? info.unusual : []
    readonly property var facts: !info ? [] : (!info.aur ? [] : [["MAINTAINER", info.aur.maintainer || "nobody"], ["PUBLISHED", day(info.aur.submitted)], ["CHANGED", day(info.aur.modified)], ["VOTES", String(info.aur.votes)], ["WEBSITE", host(info.url)]])
        .concat(info.module ? [["MODULE", info.module + (info.module_state === "enabled" ? "" : " (off)")]] : [])
        .concat(app && app.also ? [["ALSO HAS", app.also.join(", ")]] : [])
    function day(t) { return new Date(t).toLocaleDateString(Qt.locale("en"), "d MMM yyyy"); }
    function host(url) { return (/^https?:\/\/([^\/?#]+)/.exec(url) ?? ["", "none"])[1]; }
    // of the last search: searched, off, no_list or failed
    property string flathub: "off"
    property string flathubError: ""
    // null for an Arch app
    readonly property var allowed: info && info.permissions ? info.permissions : []
    // above INSTALL: every broad or personal permission, and others while there is room; the rest is below
    readonly property int shownFirst: allowed.length <= 5 ? allowed.length : Math.max(3, allowed.filter(p => p.broad || p.personal).length)
    function ref(r) { return r.source + ":" + r.name; }
    property var info: null
    property string infoError: ""
    readonly property var plan: info ? info.plan : null
    readonly property bool conflicts: plan !== null && plan.conflicts.length > 0
    readonly property bool aurInstallable: aur && info !== null && info.installed === "" && !info.blocked
    // system updates build it; Arch and Flatpak apps are always updated, so only the AUR's say so
    // in MY APPS each has a receipt, so there it need not wait for the details
    readonly property bool managed: aur && (info === null ? !searching && infoError === "" && app !== null
        : info.installed !== "" && !info.gone && (info.trusted ? !info.trust_changed : info.from_store))
    // here before the store, and nothing else updates it
    readonly property bool adoptable: aur && info !== null && info.installed !== "" && !info.from_store && !info.trusted && !info.gone && info.module_state !== "enabled"
    readonly property bool installingThis: Store.active && Store.app.ref === appName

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
    onScopeChanged: {
        answered = "";
        results = [];
        search();
    }
    onAppNameChanged: {
        info = null;
        infoError = "";
        installButton.armed = false;
        side.contentY = 0;
        packages.contentY = 0;
        infoLater.restart();
    }
    Component.onCompleted: {
        Store.watched = true;
        toolsP.running = true;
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
        toolsP.running = true;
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
        if (!searching || scope === "aur" && query.length < 2)
            return;
        searchP.again = searchP.running;
        if (searchP.running)
            return;
        searchP.asked = query;
        searchP.scope = scope;
        searchP.command = ["overdrive", "--json", "store", "search", ...(scope === "arch" ? ["--all"] : scope === "apps" ? [] : ["--source", scope]), "--", query];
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
        Jobs.terminal(["sh", "-c", args.map(quote).join(" ") + "; qs -c overdrive ipc call storepage reload >/dev/null 2>&1; printf '\\npress enter to close'; read -r _"]);
    }

    function size(n) {
        return n >= 1 << 30 ? (n / (1 << 30)).toFixed(1) + "\u00a0GiB" : n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + "\u00a0MiB" : Math.round(n / 1024) + "\u00a0KiB";
    }

    // the entry OPEN starts: the catalog's if it is installed, or the only one; never a guess among several
    readonly property string opens: {
        const have = info ? info.desktops : [];
        if (flatpak)
            return app.desktop || have[0] || "";
        return app && have.includes(app.desktop) ? app.desktop : have.length === 1 ? have[0] : "";
    }

    function open() {
        // needs no desktop entry, which the session only finds after the next login
        if (flatpak) {
            Jobs.open(app.title, ["uwsm", "app", "--", "flatpak", "run", app.name]);
            return;
        }
        const id = opens.replace(/\.desktop$/, "");
        const entry = DesktopEntries.applications.values.find(e => e.id === id);
        if (entry)
            Apps.run(entry);
        else
            fail(app.title + " is not in the launcher yet; try again in a moment");
    }

    // the AUR is asked over the network, so after a pause
    Timer { id: later; interval: root.scope === "aur" ? 700 : 300; onTriggered: root.search() }
    Timer { id: infoLater; interval: 200; onTriggered: root.ask() }
    // after the window has settled its own focus
    Timer { id: focusFind; interval: 80; onTriggered: find.takeFocus() }

    Process {
        id: toolsP
        command: ["sh", "-c", "command -v flatpak paru; true"]
        stdout: StdioCollector {
            onStreamFinished: {
                root.hasFlatpak = /\/flatpak$/m.test(text);
                root.hasParu = /\/paru$/m.test(text);
                if (!root.scopes.some(s => s[0] === root.scope))
                    root.scope = "apps";
            }
        }
    }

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
        property string scope: ""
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
                root.catalog = env.data.apps_only || searchP.scope !== "apps";
                root.answered = searchP.asked;
                root.flathub = env.data.flathub ?? "off";
                root.flathubError = env.data.flathub_error ?? "";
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
    // between the field and the list, top to bottom
    function offers() { return [getCatalog, getList, searchAur].filter(b => b.visible); }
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
            const between = offers();
            const at = between.indexOf(c);
            const top = [find, ...KeyNav.collect(switches)];
            const i = top.indexOf(c);
            if (dx !== 0 && i + dx < 0)
                return false;
            if (dx !== 0)
                KeyNav.focus(top[i + dx] ?? c);
            else if (dy < 0 && at >= 0)
                KeyNav.focus(between[at - 1] ?? find);
            else if (dy < 0)
                return false;
            else if (between[at + 1])
                KeyNav.focus(between[at + 1]);
            else if (pickedRow())
                KeyNav.focus(pickedRow());
            return true;
        }
        const all = inList ? rowsOf() : buttons();
        const i = all.indexOf(c);
        if (inList) {
            if (dx > 0)
                return toDetails() || true;
            if (dx < 0)
                return false;
            KeyNav.focus(all[i + dy] ?? (dy > 0 ? c : offers().pop() ?? find));
            return true;
        }
        if (dx < 0 && i === 0 || dy < 0 && packages.contentY <= 0 && side.contentY <= 0)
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
            onAccepted: { const to = root.pickedRow() ?? root.offers().pop(); if (to) KeyNav.focus(to); }
        }

        Row {
            id: switches
            anchors.right: parent.right
            anchors.verticalCenter: find.verticalCenter
            spacing: 10

            Repeater {
                model: root.scopes
                Row {
                    id: scopeChoice
                    required property var modelData
                    required property int index
                    spacing: 10
                    Txt { visible: scopeChoice.index > 0; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: "/"; color: Theme.dim }
                    Choice { text: scopeChoice.modelData[1]; active: root.scope === scopeChoice.modelData[0]; onClicked: root.scope = scopeChoice.modelData[0] }
                }
            }
        }

        // what the last search could not look through
        Column {
            id: notices
            visible: root.searching && root.answered !== ""
            y: find.height + 8
            width: parent.width
            spacing: 8

            Row {
                visible: !root.catalog && root.scope === "apps"
                width: parent.width
                spacing: 14
                Button { id: getCatalog; text: "MODULES"; onClicked: Panels.openSystem(SettingsPages.systemPages.findIndex(p => p.file === "OverdrivePage")) }
                Txt { width: parent.width - getCatalog.width - 14; anchors.verticalCenter: parent.verticalCenter; wrapMode: Text.Wrap; role: "caption"; text: "The app catalog is off, so this lists every Arch package, without app names and icons. Its module is system/optional/store." }
            }
            Row {
                visible: root.flathub === "no_list"
                width: parent.width
                spacing: 14
                Button { id: getList; text: "GET FLATHUB'S LIST"; onClicked: root.inTerminal(["overdrive", "store", "refresh"]) }
                Txt { width: parent.width - getList.width - 14; anchors.verticalCenter: parent.verticalCenter; wrapMode: Text.Wrap; role: "caption"; text: "Flathub was not searched: its app list is not here yet. It takes about 120\u00a0MB on disk." }
            }
            Txt {
                visible: root.flathub === "failed"
                width: parent.width
                wrapMode: Text.Wrap
                role: "caption"
                color: Theme.alert
                text: "Flathub was not searched: " + root.flathubError
            }
        }

        // ---- your apps, or the results
        SettingsSection {
            id: left
            y: find.height + (notices.visible && notices.height > 0 ? notices.height + 8 : 0)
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
                            // the AUR has no icons
                            readonly property bool bare: root.searching && modelData.source === "aur"
                            readonly property string unusual: modelData.unusual && modelData.unusual.length > 0 ? modelData.unusual[0].text + " " : ""
                            width: parent.width
                            height: 50
                            navigable: true
                            active: root.ref(modelData) === root.appName
                            onActiveFocusChanged: if (activeFocus) root.pickedName = root.ref(modelData)
                            onClicked: {
                                root.pickedName = root.ref(modelData);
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

                            Txt { id: source; visible: root.hasFlatpak || root.scope === "aur" || row.modelData.source === "aur"; anchors.right: parent.right; anchors.rightMargin: 10; y: 9; role: "caption"; text: row.modelData.source.toUpperCase() }
                            StoreIcon { visible: !row.bare; x: 12; anchors.verticalCenter: parent.verticalCenter; size: 32; app: row.modelData }

                            Column {
                                x: row.bare ? 14 : 56
                                width: parent.width - x - 10
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: 2
                                Txt {
                                    width: parent.width - (source.visible ? source.width + 8 : 0)
                                    text: row.modelData.title
                                    font.pixelSize: 14
                                    font.bold: true
                                    font.letterSpacing: 1
                                    color: row.active ? Theme.bright : Theme.fg
                                }
                                Txt {
                                    width: parent.width
                                    text: (root.searching && row.modelData.installed ? "Installed. " : "") + (row.modelData.source === "flatpak" && !row.modelData.verified ? "Not verified. " : "") + row.unusual + row.modelData.summary
                                    font.pixelSize: 13
                                    color: row.unusual !== "" ? Theme.alert : Theme.muted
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
                    : root.answered === "" || root.scope === "flatpak" && root.flathub !== "searched" ? "" : root.total === 0 ? (root.scope !== "apps" ? "Nothing found." : root.flathub === "searched" ? "Nothing found in Arch or Flatpak." : "Nothing found in Arch.")
                    : root.total > root.results.length ? "Add a word to narrow it down." : ""
            }

            Button {
                id: searchAur
                visible: root.hasParu && root.scope === "apps" && root.searching && root.answered !== "" && root.total === 0
                text: "SEARCH THE AUR"
                onClicked: {
                    root.scope = "aur";
                    find.takeFocus();
                }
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
                    title: root.aur ? "AUR" : root.flatpak ? "FLATHUB" + (!root.info ? "" : root.info.verified ? " : VERIFIED" : " : NOT VERIFIED") : ["ARCH", (root.info ? root.info.repo : root.app?.repo ?? "").toUpperCase()].filter(s => s).join(" : ")
                    spacing: 12

                    Item {
                        width: parent.width
                        height: Math.max(root.aur ? 44 : 64, head.implicitHeight)
                        StoreIcon { visible: !root.aur; size: 64; app: root.app }
                        Column {
                            id: head
                            x: root.aur ? 0 : 80
                            width: parent.width - x
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 4
                            Txt { width: parent.width; role: "title"; text: root.app ? root.app.title : "" }
                            Flow {
                                width: parent.width
                                spacing: 4
                                Repeater {
                                    model: root.app ? [root.aur ? "" : root.app.name, root.info ? root.info.installed || root.info.version : root.app.version].filter(t => t) : []
                                    Txt { required property string modelData; width: Math.min(implicitWidth + 6, parent.width); height: Math.max(16, implicitHeight); verticalAlignment: Text.AlignVCenter; wrapMode: Text.WrapAnywhere; role: "caption"; text: modelData }
                                }
                                Badge { visible: root.app !== null && (root.info ? root.info.installed !== "" : root.app.installed === true); text: "INSTALLED"; on: true }
                                Badge { visible: root.managed; text: "MANAGED"; on: true }
                            }
                        }
                    }

                    Txt { width: parent.width; wrapMode: Text.Wrap; font.pixelSize: 14; text: root.app ? root.app.summary : "" }

                    Txt {
                        visible: root.aur && !root.app.installed
                        width: parent.width
                        wrapMode: Text.Wrap
                        font.pixelSize: 13
                        color: Theme.bright
                        text: "Anyone can publish on the AUR, and nobody checks it first. It can do anything you can. Read its build script before you accept it."
                    }

                    Column {
                        visible: root.unusual.length > 0
                        width: parent.width
                        spacing: 4
                        Repeater {
                            model: root.unusual
                            Txt { required property var modelData; width: parent.width; wrapMode: Text.Wrap; font.pixelSize: 13; color: Theme.alert; text: modelData.text }
                        }
                    }

                    Column {
                        visible: root.facts.length > 0
                        width: parent.width
                        spacing: 4
                        Repeater {
                            model: root.facts
                            Item {
                                id: fact
                                required property var modelData
                                width: parent.width
                                height: factText.height
                                Txt { role: "value"; text: fact.modelData[0] }
                                Txt { id: factText; x: 104; width: parent.width - x; wrapMode: Text.Wrap; role: "value"; text: fact.modelData[1] }
                            }
                        }
                    }

                    // what an install brings, right above its button
                    Txt {
                        visible: root.plan !== null && !root.flatpak
                        width: parent.width
                        wrapMode: Text.Wrap
                        role: "value"
                        text: root.plan ? (1 + root.plan.with.length) + (root.plan.with.length ? "\u00a0PACKAGES" : "\u00a0PACKAGE") + "   " + root.size(root.plan.download) + "\u00a0DOWNLOAD   " + root.size(root.info.plan_size) + "\u00a0ON\u00a0DISK" : ""
                    }

                    Txt {
                        visible: root.flatpak && root.info !== null && !root.info.verified
                        width: parent.width
                        wrapMode: Text.Wrap
                        font.pixelSize: 13
                        color: Theme.bright
                        text: "Not verified: Flathub has not confirmed that this comes from the app's makers."
                    }

                    Column {
                        visible: root.plan !== null && root.flatpak
                        width: parent.width
                        spacing: 4
                        Repeater {
                            model: root.plan && root.flatpak ? [["DOWNLOAD", root.size(root.plan.target.download) + (root.plan.with.length ? " + up to " + root.size(root.plan.download - root.plan.target.download) + "\u00a0shared" : "")], ["ON DISK", root.size(root.info.plan_size) + (root.plan.with.length ? " in all" : "")]] : []
                            Item {
                                id: total
                                required property var modelData
                                width: parent.width
                                height: amount.height
                                Txt { role: "value"; text: total.modelData[0] }
                                Txt { id: amount; x: 84; width: parent.width - x; wrapMode: Text.Wrap; role: "value"; text: total.modelData[1] }
                            }
                        }
                    }

                    Txt {
                        visible: root.hasFlatpak && !root.flatpak && root.plan !== null
                        width: parent.width
                        role: "caption"
                        wrapMode: Text.Wrap
                        text: "Arch apps have no sandbox: it can do anything you can."
                    }

                    Column {
                        visible: root.info !== null && root.flatpak
                        width: parent.width
                        spacing: 4
                        Txt { width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: root.allowed.length ? "OUTSIDE ITS SANDBOX IT CAN" : "Asks for nothing outside its sandbox." }
                        Repeater {
                            model: root.allowed.slice(0, root.shownFirst)
                            Permission { width: parent.width }
                        }
                        Txt { visible: root.allowed.length > root.shownFirst; role: "caption"; text: (root.allowed.length - root.shownFirst) + " more below." }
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
                            id: installButton
                            // an Arch install asks for the password; this one asks for nothing else
                            confirm: root.flatpak
                            visible: root.aurInstallable || root.plan !== null || root.info === null && root.infoError === "" && root.app !== null && !root.app.installed
                            text: root.installingThis ? "INSTALLING..." : root.aur ? "REVIEW IN A TERMINAL" : root.conflicts ? "INSTALL IN A TERMINAL" : "INSTALL"
                            primary: true
                            busy: root.installingThis
                            // only the plan on screen can be installed, and one app at a time; busy keeps the keyboard here
                            enabled: (root.plan !== null || root.aurInstallable) && (!Store.active || root.installingThis)
                            onClicked: root.conflicts || root.aur ? root.inTerminal(["overdrive", "store", "install", root.appName])
                                : Store.install(root.app.source, root.app.name, root.app.title, root.plan.review, 1 + root.plan.with.length)
                        }
                        Button {
                            visible: root.adoptable
                            text: "ADOPT IN A TERMINAL"
                            onClicked: root.inTerminal(["overdrive", "store", "adopt", root.appName])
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
                            onClicked: Jobs.openApart("the website", ["xdg-open", root.info.url])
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
                    visible: root.allowed.length > root.shownFirst
                    title: "IT CAN ALSO"
                    spacing: 4
                    Repeater {
                        model: root.allowed.slice(root.shownFirst)
                        Permission { width: parent.width }
                    }
                }

                SettingsSection {
                    id: installs
                    visible: root.plan !== null && (!root.flatpak || root.plan.with.length > 0)
                    title: root.flatpak && root.plan ? "SHARED PARTS : " + root.plan.with.length : "INSTALLS"

                    Txt { visible: root.flatpak; width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "Other Flatpak apps reuse these." }

                    Flickable {
                        id: packages
                        width: parent.width
                        // the rest of the page, but never too little to read; the whole side scrolls then
                        height: root.flatpak ? contentHeight : Math.min(contentHeight, Math.max(120, side.height - about.height - 80))
                        contentHeight: packageColumn.implicitHeight
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        ScrollThumb { view: packages }

                        Column {
                            id: packageColumn
                            width: parent.width - 14
                            spacing: 7

                            Repeater {
                                model: !root.plan ? [] : root.flatpak ? root.plan.with : [root.plan.target].concat(root.plan.with)

                                Item {
                                    id: pkg
                                    required property var modelData
                                    required property int index
                                    width: parent.width
                                    height: 17
                                    Txt { width: parent.width - version.width - 8; role: "caption"; font.pixelSize: 12; text: pkg.modelData.name + (root.flatpak && root.plan.with.filter(p => p.name === pkg.modelData.name).length > 1 ? "  " + pkg.modelData.version : ""); color: pkg.index === 0 && !root.flatpak ? Theme.fg : Theme.muted }
                                    Txt { id: version; anchors.right: parent.right; role: "caption"; font.pixelSize: 12; text: !root.flatpak ? pkg.modelData.version : pkg.modelData.partial ? "translations" : root.size(pkg.modelData.download) }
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
            if (info.from_store && flatpak)
                say("From the store, " + new Date(info.since).toLocaleDateString(Qt.locale(), Locale.ShortFormat) + ". Remove opens a terminal, where Flatpak asks first, then asks about shared parts nothing else uses. The app's data in ~/.var/app stays.");
            else if (info.from_store && aur)
                say("From the store, " + new Date(info.since).toLocaleDateString(Qt.locale(), Locale.ShortFormat) + ". " + (managed ? "Updating the system in a terminal shows what changed in its build script and asks. " : info.trust_changed ? "It is also on an AUR trust list, but its maintainer is not the one reviewed there, so no update builds it until that list is reviewed. " : "") + "Remove opens a terminal, where pacman lists what goes and asks.");
            else if (info.from_store)
                say("From the store, " + new Date(info.since).toLocaleDateString(Qt.locale(), Locale.ShortFormat) + ". " + (info.module_state === "enabled" ? "Its module needs it now, so it stays."
                    : "Remove opens a terminal, where pacman lists what goes and asks. Files the app wrote in your home folder stay."));
            // one that a module installs, and updates cover, has nothing left to explain
            else if (info.module_state !== "enabled" || aur && !managed)
                say((info.module_state === "enabled" ? "" : "Installed outside the store.") + (adoptable ? " No update builds it. Adopting shows its build script, and from then on updating the system includes it." : !aur || info.gone ? "" : info.trust_changed ? " It is on an AUR trust list, but its maintainer is not the one reviewed there, so no update builds it until that list is reviewed." : info.trusted ? " Nothing to adopt: it is on an AUR trust list, so updating the system already includes it." : " No update builds it, because it is on no AUR trust list."));
            if (flatpak && info.desktops.length > 0 && !DesktopEntries.applications.values.some(e => info.desktops.includes(e.id + ".desktop")))
                say("The launcher shows it after your next login. OPEN works now.");
        } else if (info.blocked_by === "module") {
            say("Its module is on, but it is not installed. Updating Overdrive installs what a module misses.");
        } else if (info.blocked_by === "updates") {
            say("Updates come first: installing it now would leave the system half updated.");
        } else if (info.blocked) {
            say(info.blocked, true);
        } else {
            if (conflicts)
                say("Conflicts with " + plan.conflicts.join(", ") + ", which is installed and would have to be removed. pacman asks you in the terminal.", true);
            if (plan && plan.end_of_life)
                say("It gets no more updates: " + plan.end_of_life, true);
            if (info.module)
                say("Turning its module on in MODULES installs all of it.");
            if (Store.active && !installingThis)
                say(Store.app.title + " is installing; one at a time.");
        }
        return out;
    }

    component Permission: Txt {
        required property var modelData
        wrapMode: Text.Wrap
        font.pixelSize: 13
        color: modelData.broad ? Theme.alert : Theme.fg
        text: modelData.text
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
