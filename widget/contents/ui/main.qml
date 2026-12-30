// A switch for the panel or the system tray: one click allows or blocks Alexa's orders.
// It only shows what the service says over D-Bus (control.go) and keeps no state of its own.
import QtQuick
import org.kde.kirigami as Kirigami
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.plasmoid
import org.kde.plasma.workspace.dbus as DBus

PlasmoidItem {
    id: root

    readonly property string service: "org.koroalex.Daemon"
    DBus.Properties { id: link; busType: DBus.BusType.Session; service: root.service; path: "/org/koroalex/Daemon"; iface: root.service }
    DBus.DBusServiceWatcher { id: watcher; busType: DBus.BusType.Session; watchedService: root.service }

    // Values arrive wrapped, and a wrapped "false" counts as true: make plain ones of them
    function text(name) { const v = link.properties[name]; return v === undefined || v === null ? "" : "" + v; }

    readonly property bool running: watcher.registered
    readonly property bool allowed: running && text("Allowed") === "true"
    readonly property var last: text("Last").split("\n")
    onRunningChanged: if (running) link.updateAll()

    function toggle() {
        if (running)
            DBus.SessionBus.asyncCall({ service: root.service, path: "/org/koroalex/Daemon", iface: root.service, member: "SetAllowed", arguments: [new DBus.bool(!allowed)] });
        else
            DBus.SessionBus.asyncCall({ service: "org.freedesktop.systemd1", path: "/org/freedesktop/systemd1", iface: "org.freedesktop.systemd1.Manager", member: "StartUnit", arguments: ["koroalex.service", "replace"] });
    }
    function openWindow() {
        DBus.SessionBus.asyncCall({ service: root.service, path: "/org/koroalex/Daemon", iface: root.service, member: "OpenWindow", arguments: [] });
    }

    readonly property string state_: !running ? "Koroalex está apagado" : allowed ? "Alexa puede dar órdenes" : "Órdenes de Alexa bloqueadas"
    readonly property string hint: !running ? "Clic para encenderlo" : allowed ? "Clic para bloquearlas" : "Clic para permitirlas"
    Plasmoid.icon: Qt.resolvedUrl(allowed ? "../icons/on.svg" : "../icons/off.svg")
    Plasmoid.status: PlasmaCore.Types.ActiveStatus // always in sight: it is a switch
    toolTipMainText: state_
    toolTipSubText: hint + (running && last.length > 1 ? "\nÚltima orden: " + last[0] + "\n" + last[1] : "")
    toolTipTextFormat: Text.PlainText
    activationTogglesExpanded: false
    Plasmoid.onActivated: toggle()
    preferredRepresentation: compactRepresentation

    Plasmoid.contextualActions: [
        PlasmaCore.Action { text: "Permitir órdenes de Alexa"; icon.name: "microphone-sensitivity-high"; checkable: true; checked: root.allowed; enabled: root.running; onTriggered: root.toggle() },
        PlasmaCore.Action { text: "Historial y conexión"; icon.name: "koroalex"; enabled: root.running; onTriggered: root.openWindow() }
    ]

    compactRepresentation: MouseArea {
        id: compact
        hoverEnabled: true
        activeFocusOnTab: true
        acceptedButtons: Qt.LeftButton | Qt.MiddleButton
        Accessible.role: Accessible.CheckBox
        Accessible.checked: root.allowed
        Accessible.name: root.state_
        Accessible.description: root.hint
        Accessible.onPressAction: root.toggle()
        Keys.onReturnPressed: root.toggle()
        Keys.onSpacePressed: root.toggle()
        onClicked: mouse => mouse.button === Qt.MiddleButton ? root.openWindow() : root.toggle()
        Kirigami.Icon {
            anchors.centerIn: parent
            width: Kirigami.Units.iconSizes.roundedIconSize(Math.min(parent.width, parent.height)); height: width
            source: Plasmoid.icon
            isMask: true
            color: Kirigami.Theme.textColor
            active: compact.containsMouse
            opacity: root.allowed ? 1 : 0.55
        }
    }
    fullRepresentation: Item {}
}
