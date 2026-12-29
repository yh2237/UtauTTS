import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Dialog {
    id: root
    required property var host
    property string message: ""
    property string saveText: ""
    property bool saveEnabled: true
    property string discardText: ""
    readonly property bool compact: !!host && host.mobileLayout === true
    signal saveRequested()
    signal discardRequested()

    component ChoiceButton: Button {
        property bool compact: false
        signal dismissed()
        Layout.fillWidth: compact
        Layout.preferredHeight: compact ? Theme.mobileControlHeight : implicitHeight
        font.pixelSize: compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
        Keys.onReturnPressed: dismissed()
        Keys.onEnterPressed: dismissed()
    }

    modal: true
    width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidthWide)
    anchors.centerIn: Overlay.overlay
    closePolicy: Popup.CloseOnEscape
    focus: true
    onOpened: cancelButton.forceActiveFocus()

    contentItem: ColumnLayout {
        spacing: Theme.spacingLarge

        Label {
            Layout.fillWidth: true
            text: root.message
            wrapMode: Text.WordWrap
        }

        GridLayout {
            Layout.fillWidth: true
            columns: root.compact ? 1 : 4
            columnSpacing: Theme.spacingMedium
            rowSpacing: Theme.spacing

            Item {
                visible: !root.compact
                Layout.fillWidth: true
            }

            ChoiceButton {
                compact: root.compact
                text: root.saveText
                highlighted: enabled
                enabled: root.saveEnabled
                onDismissed: root.close()
                onClicked: root.saveRequested()
            }

            ChoiceButton {
                compact: root.compact
                text: root.discardText
                onDismissed: root.close()
                onClicked: root.discardRequested()
            }

            ChoiceButton {
                id: cancelButton
                compact: root.compact
                focus: true
                text: root.host.translator.tr("common.cancel")
                onDismissed: root.close()
                onClicked: root.close()
            }
        }
    }
}
