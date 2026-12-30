pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0
import "../FlagUtils.js" as FlagUtils
import "../SettingsIO.js" as SettingsIO

Item {
    id: root
    required property var window
    property var audioOutputDevices: []
    readonly property var backend: window.appBackend

    SettingsDraft {
        id: settingsDraft
        backend: root.backend
        translator: root.window.translator
        audioOutputDevices: root.audioOutputDevices
    }

    component SettingLabelRow: RowLayout {
        id: settingLabelRow
        property string labelText: ""
        property var translator: null
        signal resetRequested()
        Layout.fillWidth: true

        Label {
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            elide: Text.ElideRight
            text: settingLabelRow.labelText
            font.pixelSize: Theme.fontMedium
        }
        SettingsResetButton {
            translator: settingLabelRow.translator
            onResetRequested: settingLabelRow.resetRequested()
        }
    }

    function resetDraftField(field) {
        SettingsIO.reset(settingsDraft, field, root.backend);
    }

    Component {
        id: mobileSettingRowComponent

        ColumnLayout {
            id: mobileSettingRow
            required property var modelData
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            enabled: !modelData.renderers || !modelData.renderers.length
                     || modelData.renderers.indexOf(root.window.normalizeRenderer(settingsDraft.defaultRenderer)) >= 0

            SettingValue {
                id: setting
                definition: mobileSettingRow.modelData
                draft: settingsDraft
            }

            RowLayout {
                Layout.fillWidth: true
                visible: setting.kind === "boolean"
                CheckBox {
                    Layout.fillWidth: true
                    Layout.minimumHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    text: setting.label
                    checked: !!setting.current
                    onToggled: setting.set(checked)
                }
                SettingsResetButton {
                    translator: root.window.translator
                    onResetRequested: setting.reset()
                }
            }
            RowLayout {
                Layout.fillWidth: true
                visible: setting.kind === "integer"
                         || setting.kind === "number"
                Label {
                    Layout.fillWidth: true
                    Layout.minimumWidth: 0
                    elide: Text.ElideRight
                    text: setting.label
                    font.pixelSize: Theme.fontMedium
                }
                ValueSpinBox {
                    id: settingSpinBox
                    Layout.preferredWidth: Theme.fieldWidthSmall + Theme.touchTarget
                    Layout.preferredHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMedium
                    from: setting.minimum
                    to: setting.maximum
                    stepSize: setting.step
                    value: setting.scaled
                    textFromValue: value => setting.format(value)
                    valueFromText: text => setting.parse(text)
                    onValueModified: setting.set(value / setting.factor)
                }
                SettingsResetButton {
                    translator: root.window.translator
                    onResetRequested: setting.reset()
                }
            }
            ColumnLayout {
                Layout.fillWidth: true
                visible: setting.kind === "enum"
                spacing: Theme.spacingSmall
                SettingLabelRow {
                    labelText: setting.label
                    translator: root.window.translator
                    onResetRequested: setting.reset()
                }
                ComboBox {
                    Layout.fillWidth: true
                    Layout.preferredHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    model: setting.options
                    textRole: "label"
                    valueRole: "value"
                    currentIndex: count > 0 ? indexOfValue(String(setting.current)) : -1
                    onActivated: setting.set(currentValue)
                }
            }
        }
    }

    function openMenu() { menuDrawer.open(); }
    function openSettings() { menuDrawer.close(); settingsDialog.open(); }
    function openSynthesisLog() { synthesisLogDialog.open(); }
    function closeSynthesisLog() { synthesisLogDialog.close(); }

    Component.onCompleted: {
        if (root.window.showOnboarding)
            onboardingDialog.open();
    }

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
        objectName: "mobileMenuDrawer"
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

            // スマホで使わない項目と重複項目は省く。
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
                    text: root.window.translator.tr("menu.file.recent")
                    enabled: false
                }
                Repeater {
                    model: root.backend.recentProjects || []
                    delegate: MenuRow {
                        required property string modelData
                        text: root.window.recentProjectLabel(modelData)
                        enabled: !root.backend.busy && !root.window.batchExportActive
                        onClicked: {
                            menuDrawer.close();
                            root.window.loadRecentProject(modelData);
                        }
                    }
                }
                MenuRow {
                    visible: !(root.backend.recentProjects || []).length
                    text: root.window.translator.tr("menu.file.recent.empty")
                    enabled: false
                }
                MenuRow {
                    visible: !Platform.isAndroid && (root.backend.recentProjects || []).length > 0
                    text: root.window.translator.tr("menu.file.recent.clear")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: root.backend.clearRecentProjects()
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
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.hasExportableText()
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
                    onClicked: root.openSettings()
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
                    text: root.window.translator.tr("menu.help.about")
                    onClicked: { menuDrawer.close(); root.window.showAbout(); }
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
        objectName: "mobileSettingsDialog"
        title: root.window.translator.tr("menu.settings")
        readonly property var draft: settingsDraft

        function loadCurrent() {
            SettingsIO.loadCurrent(settingsDraft, root.backend);
        }

        function applyCurrent(closeAfter) {
            if (!root.window.applySettingsDraft(settingsDialog.draft))
                return;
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

                            Label {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                elide: Text.ElideRight
                                text: root.window.translator.tr("settings.section.display")
                                font.pixelSize: Theme.fontMedium
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.theme")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("darkMode")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: [root.window.translator.tr("settings.theme.light"),
                                            root.window.translator.tr("settings.theme.dark")]
                                    currentIndex: settingsDraft.darkMode ? 1 : 0
                                    onActivated: settingsDraft.darkMode = (currentIndex === 1)
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.language")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("language")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: SettingsIO.languageOptions(root.backend, root.window.translator)
                                    textRole: "label"
                                    valueRole: "id"
                                    currentIndex: root.backend.languageCodes().indexOf(settingsDraft.language)
                                    onActivated: settingsDraft.language = String(currentValue)
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        visible: settingsDraft.audioOutputs.length > 1
                        implicitHeight: audioCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: audioCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingLarge

                            Label {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                elide: Text.ElideRight
                                text: root.window.translator.tr("settings.section.audio")
                                font.pixelSize: Theme.fontMedium
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.audioOutput")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("audioOutputDeviceId")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: settingsDraft.audioOutputs
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: settingsDraft.audioOutputIndex
                                    onActivated: settingsDraft.audioOutputDeviceId = String(currentValue)
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: behaviorCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: behaviorCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingLarge

                            Label {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                elide: Text.ElideRight
                                text: root.window.translator.tr("settings.section.behavior")
                                font.pixelSize: Theme.fontMedium
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.autoPreview")
                                    checked: settingsDraft.autoPreviewEnabled
                                    onToggled: settingsDraft.autoPreviewEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("autoPreviewEnabled")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.extendedDetails")
                                    checked: settingsDraft.extendedDetailsVisible
                                    onToggled: settingsDraft.extendedDetailsVisible = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("extendedDetailsVisible")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.closeLogOnSuccess")
                                    checked: settingsDraft.closeLogOnSuccess
                                    onToggled: settingsDraft.closeLogOnSuccess = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("closeLogOnSuccess")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.supportsUpdateCheck
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.updateCheckEnabled")
                                    checked: settingsDraft.updateCheckEnabled
                                    onToggled: settingsDraft.updateCheckEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("updateCheckEnabled")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.supportsUpdateCheck
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.preReleaseUpdateCheckEnabled")
                                    checked: settingsDraft.preReleaseUpdateCheckEnabled
                                    onToggled: settingsDraft.preReleaseUpdateCheckEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("preReleaseUpdateCheckEnabled")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    Layout.minimumWidth: 0
                                    elide: Text.ElideRight
                                    text: root.window.translator.tr("settings.previewCacheFileCount")
                                    font.pixelSize: Theme.fontMedium
                                }
                                ValueSpinBox {
                                    id: previewCacheSpin
                                    Layout.preferredWidth: Theme.fieldWidthSmall + Theme.touchTarget
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMedium
                                    from: 1
                                    to: 256
                                    value: settingsDraft.previewCacheFileCount
                                    property string unitText: root.window.translator.tr(
                                            "settings.previewCacheFileCount.unit")
                                    textFromValue: value => value + " " + previewCacheSpin.unitText
                                    valueFromText: text => parseInt(text)
                                    onValueModified: settingsDraft.previewCacheFileCount = value
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("previewCacheFileCount")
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
                            spacing: Theme.spacingLarge

                            Label {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                elide: Text.ElideRight
                                text: root.window.translator.tr("settings.section.export")
                                font.pixelSize: Theme.fontMedium
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.exportTextWithWav")
                                    checked: settingsDraft.exportTextWithWav
                                    onToggled: settingsDraft.exportTextWithWav = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("exportTextWithWav")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                CheckBox {
                                    Layout.fillWidth: true
                                    Layout.minimumHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    text: root.window.translator.tr("settings.exportLabWithWav")
                                    checked: settingsDraft.exportLabWithWav
                                    onToggled: settingsDraft.exportLabWithWav = checked
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("exportLabWithWav")
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.exportTextEncoding")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("exportTextEncoding")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: ["UTF-8", "Shift_JIS (CP932)"]
                                    currentIndex: settingsDraft.exportTextEncoding === "shift_jis" ? 1 : 0
                                    onActivated: settingsDraft.exportTextEncoding = currentIndex === 1 ? "shift_jis" : "utf-8"
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: synthesisCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: synthesisCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingLarge

                            Label {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                elide: Text.ElideRight
                                text: root.window.translator.tr("settings.page.synthesis")
                                font.pixelSize: Theme.fontMedium
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultVoicebank")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultVoicebankId")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.backend.voicebanks
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: settingsDraft.voicebankIndex
                                    onActivated: settingsDraft.defaultVoicebankId = String(currentValue)
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    Layout.minimumWidth: 0
                                    elide: Text.ElideRight
                                    text: root.window.translator.tr("settings.defaultTone")
                                    font.pixelSize: Theme.fontMedium
                                }
                                ToneSpinBox {
                                    id: defaultToneInput
                                    Layout.preferredWidth: Theme.fieldWidthSmall + Theme.touchTarget
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMedium
                                    automaticText: root.window.translator.tr("main.aliasPolicy.auto")
                                    onToneModified: tone => settingsDraft.defaultTone = tone
                                    Binding on value {
                                        value: defaultToneInput.toneToValue(settingsDraft.defaultTone)
                                    }
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultTone")
                                }
                            }
                            Repeater {
                                model: settingsDraft.sections.common
                                delegate: mobileSettingRowComponent
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultAliasPolicy")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultAliasPolicy")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.window.aliasPolicyOptions()
                                    textRole: "display_name"
                                    valueRole: "id"
                                    currentIndex: count > 0 ? indexOfValue(settingsDraft.defaultAliasPolicy) : -1
                                    onActivated: settingsDraft.defaultAliasPolicy = String(currentValue)
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultModel")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultModelId")
                                }
                                ComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: [{
                                        id: "none",
                                        display_name: root.window.translator.tr("main.modelNone")
                                    }].concat(SettingsIO.defaultModels(root.backend))
                                    textRole: "display_name"
                                    valueRole: "id"
                                    currentIndex: count > 0 ? indexOfValue(SettingsIO.validDefaultModelId(
                                            root.backend, settingsDraft.defaultModelId)) : -1
                                    onActivated: settingsDraft.defaultModelId = String(currentValue)
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                visible: Platform.hasExternalTools || rendererCombo.count > 1
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultRenderer")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultRenderer")
                                }
                                ComboBox {
                                    id: rendererCombo
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.window.rendererOptionsFor(settingsDraft.defaultRenderer)
                                    textRole: "display_name"
                                    valueRole: "id"
                                    currentIndex: count > 0
                                            ? Math.max(0, indexOfValue(root.window.normalizeRenderer(
                                                    settingsDraft.defaultRenderer))) : -1
                                    onActivated: settingsDraft.defaultRenderer = String(currentValue)
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                visible: root.window.rendererUsesTools(settingsDraft.defaultRenderer)
                                         && root.window.rendererAvailable(settingsDraft.defaultRenderer)
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultResampler")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultResampler")
                                }
                                ToolComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    hostWindow: root.window
                                    tool: "resampler"
                                    selectedId: settingsDraft.defaultResampler
                                    onSelected: toolId => settingsDraft.defaultResampler = toolId
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                visible: root.window.rendererUsesTools(settingsDraft.defaultRenderer)
                                         && root.window.rendererAvailable(settingsDraft.defaultRenderer)
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultWavtool")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultWavtool")
                                }
                                ToolComboBox {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    hostWindow: root.window
                                    tool: "wavtool"
                                    selectedId: settingsDraft.defaultWavtool
                                    onSelected: toolId => settingsDraft.defaultWavtool = toolId
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                SettingLabelRow {
                                    labelText: root.window.translator.tr("settings.defaultFlags")
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultFlagEntries")
                                }
                                FlagLayerEditor {
                                    Layout.fillWidth: true
                                    translator: root.window.translator
                                    backend: root.backend
                                    rendererId: settingsDraft.defaultRenderer
                                    resamplerId: settingsDraft.defaultResampler
                                    descriptors: root.window.activeFlagDescriptors(
                                            settingsDraft.defaultRenderer, settingsDraft.defaultResampler)
                                    target: "settings"
                                    entries: FlagUtils.decodeEntries(settingsDraft.defaultFlagEntries)
                                    fallbackEntries: []
                                    showSliders: true
                                    mobileLayout: true
                                    onEntriesEdited: entries => {
                                        settingsDraft.defaultFlagEntries = FlagUtils.encodeEntries(entries);
                                    }
                                }
                            }
                        }
                    }

                    Repeater {
                        model: settingsDraft.sections.groups

                        delegate: Rectangle {
                            id: settingGroupCard
                            required property var modelData
                            Layout.fillWidth: true
                            implicitHeight: settingGroupColumn.implicitHeight + Theme.spacingLarge * 2
                            radius: Theme.radiusLarge
                            color: Theme.view
                            border.width: 1
                            border.color: Theme.frameLine

                            ColumnLayout {
                                id: settingGroupColumn
                                anchors.fill: parent
                                anchors.margins: Theme.spacingLarge
                                spacing: Theme.spacingLarge

                                Label {
                                    Layout.fillWidth: true
                                    Layout.minimumWidth: 0
                                    elide: Text.ElideRight
                                    text: settingsDraft.groupLabel(String(settingGroupCard.modelData.id))
                                    font.pixelSize: Theme.fontMedium
                                }
                                Repeater {
                                    model: settingGroupCard.modelData.settings
                                    delegate: mobileSettingRowComponent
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
        objectName: "mobileOnboardingDialog"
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
