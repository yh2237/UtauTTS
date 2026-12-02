pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

GridLayout {
    id: content
    required property var backend
    required property var translator
    property bool compact: width < 600
    property int currentIndex: 0
    readonly property var selectedVoicebank: content.backend.voicebanks.length
                                     && content.currentIndex >= 0
                                     && content.currentIndex < content.backend.voicebanks.length
                                     ? content.backend.voicebanks[content.currentIndex] : null

    anchors.margins: content.compact ? 0 : Theme.spacingLarge
    columns: compact ? 1 : 2
    columnSpacing: Theme.spacingLarge
    rowSpacing: Theme.spacingLarge

    ComboBox {
        id: voicebankSelector
        visible: content.compact
        Layout.fillWidth: true
        Layout.preferredHeight: Theme.mobileControlHeight
        font.pixelSize: Theme.fontMobileBody
        model: content.backend.voicebanks
        textRole: "name"
        currentIndex: content.currentIndex
        enabled: count > 0
        onActivated: {
            content.currentIndex = currentIndex;
            voicebankReadmeScroll.contentItem.contentY = 0;
        }
    }

    SideList {
        id: voicebankDetailsList
        visible: !content.compact
        Layout.preferredWidth: Theme.sidebarWidth
        Layout.fillHeight: true
        model: content.backend.voicebanks
        textRole: "name"
        currentIndex: content.currentIndex
        onClicked: index => content.currentIndex = index
    }

    ColumnLayout {
        Layout.fillWidth: true
        Layout.fillHeight: true
        spacing: Theme.spacing

        Label {
            visible: !content.compact
            Layout.fillWidth: true
            text: content.selectedVoicebank ? content.selectedVoicebank.name : ""
            font.pixelSize: Theme.fontTitle
            font.bold: true
        }
        Label {
            Layout.fillWidth: true
            text: {
                if (!content.selectedVoicebank)
                    return "";
                const counts = content.selectedVoicebank.alias_counts || {};
                return content.translator.tr("voicebankDetails.capabilities",
                                             counts["CV"] || 0,
                                             counts["VCV"] || 0,
                                             counts["VC"] || 0);
            }
            font.pixelSize: content.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            wrapMode: Text.Wrap
            color: Theme.inactiveText
        }
        Label {
            Layout.fillWidth: true
            text: "readme.txt"
            font.pixelSize: content.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            font.bold: true
        }
        ListFrame {
            Layout.fillWidth: true
            Layout.fillHeight: true
            ScrollView {
                id: voicebankReadmeScroll
                anchors.fill: parent
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                ScrollBar.vertical.policy: content.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn
                TextArea {
                    width: voicebankReadmeScroll.availableWidth
                    text: content.selectedVoicebank ? (content.selectedVoicebank.readme_text || content.translator.tr("voicebankDetails.noReadme")) : ""
                    textFormat: TextEdit.PlainText
                    font: content.compact ? Qt.font({family: Qt.application.font.family, pixelSize: Theme.fontMedium}) : Qt.application.font
                    leftPadding: content.compact ? Theme.spacingLarge : Theme.spacingMedium
                    rightPadding: content.compact ? Theme.spacingLarge : Theme.spacingMedium
                    topPadding: content.compact ? Theme.spacing : Theme.spacingMedium
                    bottomPadding: content.compact ? Theme.spacing : Theme.spacingMedium
                    readOnly: true
                    selectByMouse: true
                    wrapMode: TextEdit.Wrap
                }
            }
        }
    }
}
