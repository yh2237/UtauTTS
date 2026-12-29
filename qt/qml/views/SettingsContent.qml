pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Dialogs
import QtQuick.Layouts
import "../FlagUtils.js" as FlagUtils
import "../SettingsIO.js" as SettingsIO
import UtauTTS.Platform 1.0
import UtauTTSStyle

Item {
    id: root
    required property var hostWindow
    required property var backend
    required property var translator
    readonly property bool compact: width < 600
    property var audioOutputDevices: []
    signal applyRequested(bool closeAfter)
    signal closeRequested()

    property int currentPage: 0
    SettingsDraft {
        id: draftObject
        backend: root.backend
        translator: root.translator
        audioOutputDevices: root.audioOutputDevices
    }
    property QtObject draft: draftObject
    property var languageCodes: root.backend.languageCodes()
    function languageLabels() {
        return SettingsIO.languageLabels(root.backend, root.translator);
    }

    function settingsPageLabels() {
        return [root.translator.tr("settings.page.appearance"),
            root.translator.tr("settings.page.synthesis"),
            root.translator.tr("settings.page.shortcuts")];
    }

    Component {
        id: settingRowComponent
        RowLayout {
            id: settingRow
            enabled: !modelData.renderers || !modelData.renderers.length
                     || modelData.renderers.indexOf(root.hostWindow.normalizeRenderer(draftObject.defaultRenderer)) >= 0
            required property var modelData
            Layout.fillWidth: true
            SettingValue {
                id: setting
                definition: settingRow.modelData
                draft: draftObject
            }

            Label {
                Layout.fillWidth: true
                text: setting.label
            }
            ValueSpinBox {
                id: settingSpinBox
                visible: setting.kind === "integer"
                         || setting.kind === "number"
                Layout.preferredWidth: Theme.fieldWidthLarge
                Layout.alignment: Qt.AlignVCenter
                from: setting.minimum
                to: setting.maximum
                stepSize: setting.step
                value: setting.scaled
                textFromValue: value => setting.format(value)
                valueFromText: text => setting.parse(text)
                onValueModified: setting.set(value / setting.factor)
            }
            Switch {
                visible: setting.kind === "boolean"
                Layout.alignment: Qt.AlignVCenter
                checked: !!setting.current
                onToggled: setting.set(checked)
            }
            ComboBox {
                visible: setting.kind === "enum"
                Layout.preferredWidth: Theme.fieldWidthLarge
                model: setting.options
                textRole: "label"
                valueRole: "value"
                currentIndex: count > 0 ? indexOfValue(String(setting.current)) : -1
                onActivated: setting.set(currentValue)
            }
            SettingsResetButton {
                translator: root.translator
                onResetRequested: setting.reset()
            }
        }
    }

    FolderDialog {
        id: ffmpegFolderDialog
        title: root.translator.tr("settings.ffmpegPath.choose")
        onAccepted: {
            const path = root.backend.localFilePath(selectedFolder);
            if (path.length)
                draftObject.ffmpegPath = path;
        }
    }

    FolderDialog {
        id: exportFolderDialog
        title: root.translator.tr("settings.exportDirectory")
        onAccepted: {
            const path = root.backend.localFilePath(selectedFolder);
            if (path.length)
                draftObject.exportDirectory = path;
        }
    }

    function loadCurrent() {
        SettingsIO.loadCurrent(draftObject, root.backend);
    }

    function resetField(field) {
        SettingsIO.reset(root.draft, field, root.backend);
    }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: Theme.spacingLarge
        spacing: 0

        GridLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            columns: root.compact ? 1 : 2
            columnSpacing: Theme.spacingLarge
            rowSpacing: Theme.spacingLarge

            ComboBox {
                visible: root.compact
                Layout.fillWidth: true
                Layout.preferredHeight: Theme.mobileControlHeight
                font.pixelSize: Theme.fontMobileBody
                model: root.settingsPageLabels()
                currentIndex: root.currentPage
                onActivated: root.currentPage = currentIndex
            }

            SideList {
                visible: !root.compact
                Layout.preferredWidth: Theme.sidebarWidth
                Layout.fillHeight: true
                model: root.settingsPageLabels()
                currentIndex: root.currentPage
                onClicked: index => root.currentPage = index
            }

            StackLayout {
                Layout.fillWidth: true
                Layout.fillHeight: true
                currentIndex: root.currentPage

                SettingsTabs {
                    titles: [root.translator.tr("settings.section.display"),
                        root.translator.tr("settings.section.audio"),
                        root.translator.tr("settings.section.behavior"),
                        root.translator.tr("settings.section.export")]

                    SettingsSection {
                        compact: root.compact
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.theme")
                            }
                            ComboBox {
                                id: themeCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: [root.translator.tr("settings.theme.light"), root.translator.tr("settings.theme.dark")]
                                currentIndex: draftObject.darkMode ? 1 : 0
                                onActivated: draftObject.darkMode = currentIndex === 1
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("darkMode")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.language")
                            }
                            ComboBox {
                                id: languageCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: root.languageLabels()
                                currentIndex: root.languageCodes.indexOf(draftObject.language)
                                onActivated: draftObject.language = root.languageCodes[currentIndex]
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("language")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.tachieVisible")
                            }
                            Switch {
                                id: tachieSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.tachieVisible
                                onToggled: draftObject.tachieVisible = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("tachieVisible")
                            }
                        }
                    }
                    SettingsSection {
                        compact: root.compact
                        RowLayout {
                            Layout.fillWidth: true
                            visible: draftObject.audioOutputs.length > 1
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.audioOutput")
                            }
                            ComboBox {
                                id: audioOutputCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: draftObject.audioOutputs
                                textRole: "name"
                                valueRole: "id"
                                currentIndex: draftObject.audioOutputIndex
                                onActivated: draftObject.audioOutputDeviceId = currentValue
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("audioOutputDeviceId")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.hasFfmpegBackend
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.ffmpegPath")
                            }
                            RowLayout {
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                Layout.maximumWidth: Theme.fieldWidthLarge
                                spacing: Theme.spacingSmall
                                TextField {
                                    id: ffmpegPathField
                                    Layout.fillWidth: true
                                    Layout.minimumWidth: 0
                                    placeholderText: root.translator.tr("settings.ffmpegPath.placeholder")
                                    text: draftObject.ffmpegPath
                                    selectByMouse: true
                                    onTextEdited: draftObject.ffmpegPath = text
                                }
                                Button {
                                    text: root.translator.tr("settings.ffmpegPath.choose")
                                    onClicked: ffmpegFolderDialog.open()
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("ffmpegPath")
                            }
                        }
                    }
                    SettingsSection {
                        compact: root.compact
                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.supportsUpdateCheck
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.updateCheckEnabled")
                            }
                            Switch {
                                id: updateCheckSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.updateCheckEnabled
                                onToggled: draftObject.updateCheckEnabled = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("updateCheckEnabled")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.supportsUpdateCheck
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.preReleaseUpdateCheckEnabled")
                            }
                            Switch {
                                id: preReleaseUpdateSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.preReleaseUpdateCheckEnabled
                                onToggled: draftObject.preReleaseUpdateCheckEnabled = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("preReleaseUpdateCheckEnabled")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.autoPreview")
                            }
                            Switch {
                                id: autoPreviewSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.autoPreviewEnabled
                                onToggled: draftObject.autoPreviewEnabled = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("autoPreviewEnabled")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.extendedDetails")
                            }
                            Switch {
                                id: extendedDetailsSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.extendedDetailsVisible
                                onToggled: draftObject.extendedDetailsVisible = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("extendedDetailsVisible")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.closeLogOnSuccess")
                            }
                            Switch {
                                id: closeLogOnSuccessSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.closeLogOnSuccess
                                onToggled: draftObject.closeLogOnSuccess = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("closeLogOnSuccess")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: root.translator.tr("settings.previewCacheFileCount")
                                Layout.fillWidth: true
                            }
                            ValueSpinBox {
                                id: previewCacheSpin
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                from: 1
                                to: 256
                                value: draftObject.previewCacheFileCount
                                property string unitText: root.translator.tr("settings.previewCacheFileCount.unit")
                                textFromValue: value => value + " " + previewCacheSpin.unitText
                                valueFromText: text => parseInt(text)
                                onValueModified: draftObject.previewCacheFileCount = value
                                TapHandler {
                                    acceptedButtons: Qt.LeftButton
                                    grabPermissions: PointerHandler.CanTakeOverFromAnything
                                    onDoubleTapped: root.resetField("previewCacheFileCount")
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("previewCacheFileCount")
                            }
                        }
                    }
                    SettingsSection {
                        compact: root.compact
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.exportTextWithWav")
                            }
                            Switch {
                                id: exportTextWithWavSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.exportTextWithWav
                                onToggled: draftObject.exportTextWithWav = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("exportTextWithWav")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.exportLabWithWav")
                            }
                            Switch {
                                id: exportLabWithWavSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.exportLabWithWav
                                onToggled: draftObject.exportLabWithWav = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("exportLabWithWav")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.exportTextEncoding")
                            }
                            ComboBox {
                                id: exportTextEncodingCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: ["UTF-8", "Shift_JIS (CP932)"]
                                currentIndex: draftObject.exportTextEncoding === "shift_jis" ? 1 : 0
                                onActivated: draftObject.exportTextEncoding = currentIndex === 1 ? "shift_jis" : "utf-8"
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("exportTextEncoding")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.hasNativeFileDialog
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.exportDirectory")
                            }
                            RowLayout {
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                Layout.maximumWidth: Theme.fieldWidthLarge
                                spacing: Theme.spacingSmall
                                TextField {
                                    id: exportDirectoryField
                                    Layout.fillWidth: true
                                    Layout.minimumWidth: 0
                                    text: draftObject.exportDirectory
                                    selectByMouse: true
                                    onTextEdited: draftObject.exportDirectory = text
                                }
                                Button {
                                    text: root.translator.tr("settings.exportDirectory.choose")
                                    onClicked: exportFolderDialog.open()
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("exportDirectory")
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.hasNativeFileDialog
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.exportOverwrite")
                            }
                            Switch {
                                id: exportOverwriteSwitch
                                Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                checked: draftObject.exportOverwrite
                                onToggled: draftObject.exportOverwrite = checked
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("exportOverwrite")
                            }
                        }
                    }
                }

                SettingsTabs {
                    objectName: "synthesisTabs"
                    titles: [root.translator.tr("settings.synthesisGeneral")].concat(
                            draftObject.sections.groups.map(group => draftObject.groupLabel(String(group.id))))

                    SettingsSection {
                        compact: root.compact
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: root.translator.tr("settings.defaultVoicebank")
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: defaultVoicebankCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: root.backend.voicebanks
                                textRole: "name"
                                valueRole: "id"
                                currentIndex: draftObject.voicebankIndex
                                onActivated: draftObject.defaultVoicebankId = currentValue
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultVoicebankId")
                            }
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: root.translator.tr("settings.defaultTone")
                                Layout.fillWidth: true
                            }
                            ToneSpinBox {
                                id: defaultToneInput
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                automaticText: root.translator.tr("main.aliasPolicy.auto")
                                onToneModified: tone => draftObject.defaultTone = tone
                                Binding on value {
                                    value: defaultToneInput.toneToValue(draftObject.defaultTone)
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultTone")
                            }
                        }
                        Repeater {
                            model: draftObject.sections.common
                            delegate: settingRowComponent
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: root.translator.tr("settings.defaultAliasPolicy")
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: defaultAliasPolicyCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: root.hostWindow.aliasPolicyOptions()
                                textRole: "display_name"
                                valueRole: "id"
                                currentIndex: count > 0 ? indexOfValue(draftObject.defaultAliasPolicy) : -1
                                onActivated: draftObject.defaultAliasPolicy = currentValue
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultAliasPolicy")
                            }
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: root.translator.tr("settings.defaultModel")
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: defaultModelCombo
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: [{
                                    id: "none",
                                    display_name: root.translator.tr("main.modelNone")
                                }].concat(SettingsIO.defaultModels(root.backend))
                                textRole: "display_name"
                                valueRole: "id"
                                currentIndex: count > 0 ? indexOfValue(SettingsIO.validDefaultModelId(root.backend, draftObject.defaultModelId)) : -1
                                onActivated: draftObject.defaultModelId = currentValue
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultModelId")
                            }
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            readonly property var availableRenderers: root.hostWindow && typeof root.hostWindow.rendererOptionsFor === "function"
                                                                      ? root.hostWindow.rendererOptionsFor(draftObject.defaultRenderer) : []
                            visible: Platform.hasExternalTools || availableRenderers.length > 1
                            Label {
                                text: root.translator.tr("settings.defaultRenderer")
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                model: parent.availableRenderers
                                textRole: "display_name"
                                valueRole: "id"
                                currentIndex: count > 0 ? Math.max(0, indexOfValue(root.hostWindow.normalizeRenderer(draftObject.defaultRenderer))) : -1
                                onActivated: draftObject.defaultRenderer = currentValue
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultRenderer")
                            }
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            visible: !!root.hostWindow && root.hostWindow.rendererUsesTools(draftObject.defaultRenderer)
                                     && root.hostWindow.rendererAvailable(draftObject.defaultRenderer)
                            Label {
                                text: root.translator.tr("settings.defaultResampler")
                                Layout.fillWidth: true
                            }
                            ToolComboBox {
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                hostWindow: root.hostWindow
                                tool: "resampler"
                                selectedId: draftObject.defaultResampler
                                onSelected: toolId => draftObject.defaultResampler = toolId
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultResampler")
                            }
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            visible: !!root.hostWindow && root.hostWindow.rendererUsesTools(draftObject.defaultRenderer)
                                     && root.hostWindow.rendererAvailable(draftObject.defaultRenderer)
                            Label {
                                text: root.translator.tr("settings.defaultWavtool")
                                Layout.fillWidth: true
                            }
                            ToolComboBox {
                                Layout.preferredWidth: Theme.fieldWidthLarge
                                hostWindow: root.hostWindow
                                tool: "wavtool"
                                selectedId: draftObject.defaultWavtool
                                onSelected: toolId => draftObject.defaultWavtool = toolId
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetField("defaultWavtool")
                            }
                        }
                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    text: root.translator.tr("settings.defaultFlags")
                                    Layout.fillWidth: true
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: defaultFlagEditor.emitEntries([], defaultFlagEditor.target)
                                }
                            }
                            FlagLayerEditor {
                                id: defaultFlagEditor
                                Layout.fillWidth: true
                                translator: root.translator
                                backend: root.backend
                                rendererId: draftObject.defaultRenderer
                                resamplerId: draftObject.defaultResampler
                                descriptors: root.hostWindow && typeof root.hostWindow.activeFlagDescriptors === "function"
                                             ? root.hostWindow.activeFlagDescriptors(draftObject.defaultRenderer, draftObject.defaultResampler)
                                             : []
                                target: "settings"
                                entries: FlagUtils.decodeEntries(draftObject.defaultFlagEntries)
                                fallbackEntries: []
                                showSliders: true
                                onEntriesEdited: entries => {
                                    draftObject.defaultFlagEntries = FlagUtils.encodeEntries(entries);
                                }
                            }
                        }
                    }
                    Repeater {
                        model: draftObject.sections.groups
                        delegate: SettingsSection {
                            id: settingGroup
                            required property var modelData
                            compact: root.compact

                            Repeater {
                                model: settingGroup.modelData.settings
                                delegate: settingRowComponent
                            }
                        }
                    }
                }

                SettingsTabs {
                    titles: [root.translator.tr("settings.page.shortcuts")]

                    SettingsSection {
                        compact: root.compact
                        Label {
                            Layout.fillWidth: true
                            text: root.translator.tr("settings.shortcutHint")
                            wrapMode: Text.WordWrap
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.undo")
                            value: draftObject.undoShortcut
                            translator: root.translator
                            onValueEdited: draftObject.undoShortcut = value
                            onResetRequested: root.resetField("undoShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.redo")
                            value: draftObject.redoShortcut
                            translator: root.translator
                            onValueEdited: draftObject.redoShortcut = value
                            onResetRequested: root.resetField("redoShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.synthesize")
                            value: draftObject.synthesizeShortcut
                            translator: root.translator
                            onValueEdited: draftObject.synthesizeShortcut = value
                            onResetRequested: root.resetField("synthesizeShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.saveProject")
                            value: draftObject.saveProjectShortcut
                            translator: root.translator
                            onValueEdited: draftObject.saveProjectShortcut = value
                            onResetRequested: root.resetField("saveProjectShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.reloadVoicebanks")
                            value: draftObject.reloadVoicebanksShortcut
                            translator: root.translator
                            onValueEdited: draftObject.reloadVoicebanksShortcut = value
                            onResetRequested: root.resetField("reloadVoicebanksShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.addUtterance")
                            value: draftObject.addUtteranceShortcut
                            translator: root.translator
                            onValueEdited: draftObject.addUtteranceShortcut = value
                            onResetRequested: root.resetField("addUtteranceShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.removeUtterance")
                            value: draftObject.removeUtteranceShortcut
                            clearOnDelete: false
                            translator: root.translator
                            onValueEdited: draftObject.removeUtteranceShortcut = value
                            onResetRequested: root.resetField("removeUtteranceShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.export")
                            value: draftObject.exportShortcut
                            visible: Platform.hasNativeFileDialog
                            translator: root.translator
                            onValueEdited: draftObject.exportShortcut = value
                            onResetRequested: root.resetField("exportShortcut")
                        }

                        ShortcutRow {
                            labelText: root.translator.tr("settings.shortcut.exportAll")
                            value: draftObject.exportAllShortcut
                            visible: Platform.hasNativeFileDialog
                            translator: root.translator
                            onValueEdited: draftObject.exportAllShortcut = value
                            onResetRequested: root.resetField("exportAllShortcut")
                        }
                    }
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.topMargin: Theme.spacingLarge
            spacing: Theme.spacingMedium
            Item {
                Layout.fillWidth: true
            }
            Button {
                text: root.translator.tr("common.ok")
                highlighted: true
                onClicked: root.applyRequested(true)
            }
            Button {
                text: root.translator.tr("common.cancel")
                onClicked: {
                    root.loadCurrent();
                    root.closeRequested();
                }
            }
            Button {
                text: root.translator.tr("common.apply")
                onClicked: root.applyRequested(false)
            }
        }
    }

}
