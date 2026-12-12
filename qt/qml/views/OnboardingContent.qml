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

    function languageLabels() {
        const labels = [];
        const codes = content.backend.languageCodes();
        for (let index = 0; index < codes.length; ++index) {
            const code = codes[index];
            labels.push(code === "auto" ? content.translator.tr("settings.language.auto")
                                        : content.backend.languageDisplayName(code));
        }
        return labels;
    }

    anchors.margins: content.compact ? 0 : Theme.spacingXLarge
    spacing: content.compact ? Theme.spacingLarge : Theme.spacingXLarge

    Label {
        visible: !content.compact
        Layout.fillWidth: true
        Layout.bottomMargin: Theme.spacingXLarge
        text: content.translator.tr("onboarding.title")
        font.pixelSize: Theme.fontTitle
        font.bold: true
        horizontalAlignment: Text.AlignHCenter
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: onboardingGrid.implicitHeight + (content.compact ? Theme.spacingLarge * 2 : 0)
        radius: content.compact ? Theme.radiusLarge : 0
        color: content.compact ? Theme.view : "transparent"
        border.width: content.compact ? 1 : 0
        border.color: Theme.frameLine

        GridLayout {
            id: onboardingGrid
            anchors.fill: parent
            anchors.margins: content.compact ? Theme.spacingLarge : 0
            columns: content.compact ? 1 : 2
            columnSpacing: Theme.spacingLarge
            rowSpacing: content.compact ? Theme.spacingSmall : Theme.spacingLarge

            Label {
                Layout.fillWidth: true
                text: content.translator.tr("settings.language")
                font.pixelSize: content.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            }
            ComboBox {
                id: languageCombo
                Layout.fillWidth: content.compact
                Layout.preferredWidth: content.compact ? -1 : Theme.fieldWidth
                Layout.preferredHeight: content.compact ? Theme.mobileControlHeight : implicitHeight
                Layout.bottomMargin: content.compact ? Theme.spacing : 0
                font.pixelSize: content.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                model: content.languageLabels()
                currentIndex: content.backend.languageCodes().indexOf(content.backend.language)
                onActivated: content.backend.setLanguage(content.backend.languageCodes()[currentIndex])
            }

            Label {
                Layout.fillWidth: true
                text: content.translator.tr("settings.theme")
                font.pixelSize: content.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            }
            ComboBox {
                id: themeCombo
                Layout.fillWidth: content.compact
                Layout.preferredWidth: content.compact ? -1 : Theme.fieldWidth
                Layout.preferredHeight: content.compact ? Theme.mobileControlHeight : implicitHeight
                font.pixelSize: content.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                model: [content.translator.tr("settings.theme.light"),
                        content.translator.tr("settings.theme.dark")]
                currentIndex: content.backend.darkMode ? 1 : 0
                onActivated: content.backend.setDarkMode(currentIndex === 1)
            }
        }
    }

    Label {
        Layout.fillWidth: true
        text: content.translator.tr("onboarding.translationNotice")
        font.pixelSize: content.compact ? Theme.fontMedium : Qt.application.font.pixelSize
        wrapMode: Text.WordWrap
    }

    Item { Layout.fillHeight: true }

    Button {
        objectName: "onboardingStartButton"
        Layout.fillWidth: content.compact
        Layout.preferredHeight: content.compact ? Theme.mobileControlHeight : implicitHeight
        Layout.alignment: content.compact ? Qt.AlignVCenter : Qt.AlignRight
        font.pixelSize: content.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
        highlighted: true
        text: content.translator.tr("onboarding.start")
        onClicked: {
            content.backend.setOnboardingCompleted(true);
            content.closeRequested();
        }
    }
}
