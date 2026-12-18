import QtQuick
import QtQuick.Controls

SpinBox {
    id: root
    editable: true

    Binding {
        target: root.contentItem
        property: "text"
        value: root.textFromValue(root.value, root.locale)
    }
}
