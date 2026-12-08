// A switch bound to one shell.json setting: Config[section][key]
import QtQuick
import qs.components
import qs.services

Toggle {
    required property string section
    required property string key
    on: Config[section][key]
    onToggled: Config[section][key] = !Config[section][key]
}
