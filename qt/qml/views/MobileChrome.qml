pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Item {
    id: root
    required property var window
    readonly property var backend: window.appBackend

    function openMenu() { menuDrawer.open(); }
    function openSynthesisLog() { synthesisLogDialog.open(); }
    function closeSynthesisLog() { synthesisLogDialog.close(); }

    Connections {
        target: root.window
        function onMobileLayoutChanged() {
            if (!root.window.mobileLayout) {
                menuDrawer.close();
                settingsDialog.close();
                dictionaryDialog.close();
                licenseDialog.close();
                onboardingDialog.close();
                voicebankDetailsDialog.close();
                synthesisLogDialog.close();
            }
        }
    }

    Drawer {
        id: menuDrawer
        parent: Overlay.overlay
        edge: Qt.LeftEdge
        width: Math.min(root.window.width * 0.82, 300)
        height: parent ? parent.height : 0
        y: 0
        modal: root.window.mobileLayout
        interactive: root.window.mobileLayout
        padding: 0
        exit: Transition {
            NumberAnimation {
                property: "position"
                to: 0
                duration: root.window.mobileLayout ? 150 : 0
            }
        }
        background: Rectangle {
            color: Theme.window
            Rectangle {
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                anchors.right: parent.right
                width: 1
                color: Theme.frameLine
            }
        }

        contentItem: ScrollView {
            id: menuScroll
            implicitWidth: 0
            contentWidth: availableWidth
            ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
            ScrollBar.vertical.policy: ScrollBar.AlwaysOff

            // デスクトップのメニューバーと同じ順に並べる。スマホで使わない項目と重複項目は省く。
            ColumnLayout {
                width: menuScroll.availableWidth
                spacing: 0

                component SectionDivider: Rectangle {
                    Layout.fillWidth: true
                    Layout.topMargin: Theme.spacingSmall
                    Layout.bottomMargin: Theme.spacingSmall
                    Layout.preferredHeight: 1
                    color: Theme.frameLine
                }
                component MenuRow: ItemDelegate {
                    Layout.fillWidth: true
                    Layout.preferredHeight: Theme.mobileControlHeight
                    leftPadding: Theme.spacingXLarge
                    rightPadding: Theme.spacingXLarge
                    font.pixelSize: Theme.fontMobileBody
                }

                Item { Layout.preferredHeight: Theme.spacingSmall }

                MenuRow {
                    text: root.window.translator.tr("menu.file.new")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: { menuDrawer.close(); root.window.requestNewProject(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.open")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: { menuDrawer.close(); root.window.openProject(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.save")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: { menuDrawer.close(); root.window.saveCurrentProject(); }
                }

                SectionDivider {}
                MenuRow {
                    text: root.window.translator.tr("menu.file.saveWav")
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.utterancesModel.count > 0
                             && root.window.current().reading.length > 0
                    onClicked: { menuDrawer.close(); root.window.saveCurrentAudio(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.saveAllWav")
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.hasExportableText()
                    onClicked: { menuDrawer.close(); root.window.openSaveAllDialog(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.saveWavWithSidecars")
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.utterancesModel.count > 0
                             && root.window.current().reading.length > 0
                    onClicked: { menuDrawer.close(); root.window.saveCurrentAudio(true); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.saveAllWavWithSidecars")
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.hasExportableText()
                    onClicked: { menuDrawer.close(); root.window.openSaveAllDialog(true); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.exportUstx")
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.utterancesModel.count > 0
                    onClicked: { menuDrawer.close(); root.window.openUstxExportDialog(); }
                }

                SectionDivider {}
                MenuRow {
                    text: root.window.translator.tr("menu.playback.all")
                    enabled: !root.backend.busy && !root.window.batchExportActive && !root.window.playbackQueueActive
                             && root.window.hasPlayableTextFrom(0)
                    onClicked: { menuDrawer.close(); root.window.startPlaybackQueue(0); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.playback.fromSelected")
                    enabled: !root.backend.busy && !root.window.batchExportActive && !root.window.playbackQueueActive
                             && root.window.hasPlayableTextFrom(root.window.selectedIndex)
                    onClicked: { menuDrawer.close(); root.window.startPlaybackQueue(root.window.selectedIndex); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.playback.replay")
                    enabled: !root.backend.busy && !root.window.batchExportActive && !root.window.playbackQueueActive
                             && root.window.hasCachedAudio()
                    onClicked: { menuDrawer.close(); root.window.replayCachedAudio(); }
                }

                SectionDivider {}
                MenuRow {
                    text: root.window.translator.tr("menu.file.addVoicebank")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: { menuDrawer.close(); root.window.addVoicebanks(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.file.reloadVoicebanks")
                    enabled: !root.backend.busy
                    onClicked: { menuDrawer.close(); root.window.reloadVoicebanks(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.help.voicebankDetails")
                    enabled: root.backend.voicebanks.length > 0
                    onClicked: { menuDrawer.close(); voicebankDetailsDialog.open(); }
                }

                SectionDivider {}
                MenuRow {
                    text: root.window.translator.tr("menu.settings.settings")
                    enabled: !root.window.batchExportActive
                    onClicked: { menuDrawer.close(); settingsDialog.open(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.settings.dictionary")
                    enabled: !root.window.batchExportActive
                    onClicked: {
                        menuDrawer.close();
                        dictionaryContent.loadCurrent();
                        dictionaryDialog.open();
                    }
                }

                SectionDivider {}
                MenuRow {
                    text: root.window.translator.tr("onboarding.title")
                    onClicked: { menuDrawer.close(); onboardingDialog.open(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.help.license")
                    onClicked: { menuDrawer.close(); licenseDialog.open(); }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.help.exportDiagnostics")
                    onClicked: {
                        menuDrawer.close();
                        root.window.exportDiagnosticsTo(root.backend.defaultSaveFile("utautts-diagnostics.json"));
                    }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.help.about")
                    onClicked: {
                        menuDrawer.close();
                        if (!root.backend.showNativeAboutDialog())
                            root.window.menuDialogs.about.open();
                    }
                }
                MenuRow {
                    text: root.window.translator.tr("menu.help.repository")
                    onClicked: { menuDrawer.close(); Qt.openUrlExternally(root.window.repositoryUrl); }
                }

                Item { Layout.preferredHeight: Theme.spacingXLarge }
            }
        }
    }

    MobilePageDialog {
        id: settingsDialog
        title: root.window.translator.tr("menu.settings")
        property bool draftDarkMode: false
        property string draftLanguage: "auto"
        property bool exportText: false
        property bool exportLab: false
        property string exportEncoding: "utf-8"
        function loadCurrent() {
            draftDarkMode = root.backend.darkMode;
            draftLanguage = root.backend.language;
            exportText = root.backend.exportTextWithWav;
            exportLab = root.backend.exportLabWithWav;
            exportEncoding = root.backend.exportTextEncoding;
        }
        function applyCurrent(closeAfter) {
            root.backend.setDarkMode(draftDarkMode);
            root.backend.setLanguage(draftLanguage);
            root.backend.setExportSettings(exportText, exportLab, exportEncoding);
            if (closeAfter)
                settingsDialog.close();
        }
        onOpened: settingsDialog.loadCurrent()
        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            ScrollView {
                id: settingsScroll
                Layout.fillWidth: true
                Layout.fillHeight: true
                implicitWidth: 0
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                ScrollBar.vertical.policy: ScrollBar.AlwaysOff
                ColumnLayout {
                    width: settingsScroll.availableWidth
                    spacing: Theme.spacingLarge

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: appearanceCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: appearanceCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingLarge

                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.theme")
                                    font.pixelSize: Theme.fontMedium
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: [root.window.translator.tr("settings.theme.light"),
                                            root.window.translator.tr("settings.theme.dark")]
                                    currentIndex: settingsDialog.draftDarkMode ? 1 : 0
                                    onActivated: settingsDialog.draftDarkMode = (currentIndex === 1)
                                }
                            }

                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.language")
                                    font.pixelSize: Theme.fontMedium
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.backend.languageCodes().map(code => ({
                                        id: code, label: code === "auto" ? root.window.translator.tr("settings.language.auto")
                                                                       : root.backend.languageDisplayName(code)
                                    }))
                                    textRole: "label"
                                    valueRole: "id"
                                    currentIndex: root.backend.languageCodes().indexOf(settingsDialog.draftLanguage)
                                    onActivated: settingsDialog.draftLanguage = String(currentValue)
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: exportCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: exportCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingMedium

                            CheckBox {
                                Layout.fillWidth: true
                                Layout.minimumHeight: Theme.mobileControlHeight
                                font.pixelSize: Theme.fontMobileBody
                                text: root.window.translator.tr("settings.exportTextWithWav")
                                checked: settingsDialog.exportText
                                onToggled: settingsDialog.exportText = checked
                            }
                            CheckBox {
                                Layout.fillWidth: true
                                Layout.minimumHeight: Theme.mobileControlHeight
                                font.pixelSize: Theme.fontMobileBody
                                text: root.window.translator.tr("settings.exportLabWithWav")
                                checked: settingsDialog.exportLab
                                onToggled: settingsDialog.exportLab = checked
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                Layout.topMargin: Theme.spacingSmall
                                spacing: Theme.spacingSmall
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.exportTextEncoding")
                                    font.pixelSize: Theme.fontMedium
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: ["UTF-8", "Shift_JIS (CP932)"]
                                    currentIndex: settingsDialog.exportEncoding === "shift_jis" ? 1 : 0
                                    onActivated: settingsDialog.exportEncoding = currentIndex === 1 ? "shift_jis" : "utf-8"
                                }
                            }
                        }
                    }
                }
            }

            GridLayout {
                Layout.fillWidth: true
                columns: 2
                columnSpacing: Theme.spacing
                rowSpacing: Theme.spacing

                Button {
                    Layout.columnSpan: 2
                    Layout.fillWidth: true
                    Layout.preferredHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    text: root.window.translator.tr("common.ok")
                    highlighted: true
                    onClicked: settingsDialog.applyCurrent(true)
                }

                Button {
                    Layout.fillWidth: true
                    Layout.preferredHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    text: root.window.translator.tr("common.cancel")
                    onClicked: {
                        settingsDialog.loadCurrent();
                        settingsDialog.close();
                    }
                }

                Button {
                    Layout.fillWidth: true
                    Layout.preferredHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    text: root.window.translator.tr("common.apply")
                    onClicked: settingsDialog.applyCurrent(false)
                }
            }
        }
    }

    MobilePageDialog {
        id: dictionaryDialog
        title: root.window.translator.tr("dictionary.title")
        contentItem: DictionaryContent {
            id: dictionaryContent
            backend: root.backend
            translator: root.window.translator
            hostWindow: root.window
            onCloseRequested: dictionaryDialog.close()
        }
    }

    MobilePageDialog {
        id: licenseDialog
        title: root.window.translator.tr("license.title")
        contentItem: LicenseContent {
            compact: true
            documents: root.window.licenseDocuments
        }
    }

    MobilePageDialog {
        id: voicebankDetailsDialog
        title: root.window.translator.tr("voicebankDetails.title")
        contentItem: VoicebankDetailsContent {
            compact: true
            backend: root.backend
            translator: root.window.translator
        }
    }

    MobilePageDialog {
        id: onboardingDialog
        title: root.window.translator.tr("onboarding.title")
        contentItem: OnboardingContent {
            compact: true
            backend: root.backend
            translator: root.window.translator
            onCloseRequested: onboardingDialog.close()
        }
    }

    Dialog {
        id: synthesisLogDialog
        objectName: "mobileSynthesisLogDialog"
        parent: Overlay.overlay
        anchors.centerIn: Overlay.overlay
        title: root.window.translator.tr("log.title")
        modal: true
        width: Math.min(root.window.width - Theme.spacingXLarge * 2, 720)
        height: Math.min(root.window.height - Theme.spacingXLarge * 4, 420)
        closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutside
        standardButtons: Dialog.NoButton

        contentItem: SynthesisLogContent {
            compact: true
            backend: root.backend
            translator: root.window.translator
            onCloseRequested: synthesisLogDialog.close()
        }
    }
}
