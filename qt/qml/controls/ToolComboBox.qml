import QtQuick
import QtQuick.Controls

ComboBox {
    id: control
    required property var hostWindow
    required property string tool
    required property string selectedId
    signal selected(string toolId)

    readonly property var options: hostWindow.toolOptions(tool, selectedId)
    model: options.length ? options : [{ id: "", display_name: hostWindow.translator.tr("main.param.noResamplers") }]
    enabled: options.length > 0
    textRole: "display_name"
    valueRole: "id"
    currentIndex: selectedId ? options.findIndex(entry => entry.id === selectedId) : 0
    onActivated: index => {
        const entry = options[index];
        if (entry && !entry.missing)
            selected(entry.id);
    }
}
