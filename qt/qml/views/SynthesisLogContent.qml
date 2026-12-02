pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: content
    required property var backend
    required property var translator
    property bool compact: false
    signal closeRequested()

    readonly property bool failed: content.backend.logOperationState === "failed"
    readonly property string headerKey: {
        const kind = content.backend.logOperationKind;
        const state = content.backend.logOperationState;
        if (kind === "referenceIndex")
            return "log.referenceIndex." + state;
        if (kind === "voicebankInstall")
            return "log.voicebankInstall." + state;
        if (kind === "synthesis")
            return state === "running" ? "log.synthesizing" : "log." + state;
        return "";
    }

    Label {
        Layout.fillWidth: true
        visible: content.headerKey.length > 0
        text: content.headerKey.length ? content.translator.tr(content.headerKey) : ""
        color: content.failed ? Theme.negative : content.palette.text
        font.pixelSize: content.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
        font.bold: true
        wrapMode: Text.Wrap
    }

    ListFrame {
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumHeight: 0
        ScrollView {
            id: synthesisLogScroll
            anchors.fill: parent
            contentWidth: availableWidth
            clip: true
            ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
            ScrollBar.vertical.policy: ScrollBar.AlwaysOn
            TextArea {
                id: synthesisLogText
                width: synthesisLogScroll.availableWidth
                text: content.backend.logLines.join("\n")
                readOnly: true
                selectByMouse: true
                wrapMode: TextEdit.Wrap
                onTextChanged: cursorPosition = length
            }
        }
    }

    RowLayout {
        Layout.fillWidth: true
        Item {
            Layout.fillWidth: true
        }
        Button {
            Layout.preferredHeight: content.compact ? Theme.mobileControlHeight : implicitHeight
            font.pixelSize: content.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
            text: content.translator.tr("common.close")
            onClicked: content.closeRequested()
        }
    }
}
