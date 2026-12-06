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
    required property var hostPalette
    required property var backend
    required property var translator
    readonly property bool compact: width < 600
    property var audioOutputDevices: []
    signal applyRequested(bool closeAfter)
    signal closeRequested()

    property int currentPage: 0
    SettingsDraft { id: draftObject }
    property QtObject draft: draftObject
    property alias pendingDefaultVoicebankId: draftObject.defaultVoicebankId
    property alias pendingDefaultModelId: draftObject.defaultModelId
    property alias pendingDefaultAliasPolicy: draftObject.defaultAliasPolicy
    property alias pendingDefaultTone: draftObject.defaultTone
    property alias pendingDefaultRenderer: draftObject.defaultRenderer
    property alias pendingDefaultResampler: draftObject.defaultResampler
    property alias pendingDefaultWavtool: draftObject.defaultWavtool
    property alias pendingDefaultFlagEntries: draftObject.defaultFlagEntries
    property alias pendingExportTextEncoding: draftObject.exportTextEncoding
    property alias pendingExportDirectory: draftObject.exportDirectory
    property alias pendingExportOverwrite: draftObject.exportOverwrite
    property alias pendingDarkMode: draftObject.darkMode
    property alias pendingLanguage: draftObject.language
    property alias pendingFfmpegPath: draftObject.ffmpegPath
    property alias pendingAudioOutputDeviceId: draftObject.audioOutputDeviceId
    property alias pendingCloseLogOnSuccess: draftObject.closeLogOnSuccess
    property alias pendingUpdateCheckEnabled: draftObject.updateCheckEnabled
    property alias pendingPreReleaseUpdateCheckEnabled: draftObject.preReleaseUpdateCheckEnabled
    property alias pendingPreviewCacheFileCount: draftObject.previewCacheFileCount
    property alias pendingAutoPreviewEnabled: draftObject.autoPreviewEnabled
    property alias pendingExtendedDetailsVisible: draftObject.extendedDetailsVisible
    property alias pendingAutoSplitSentences: draftObject.autoSplitSentences
    property alias pendingFollowPlayback: draftObject.followPlayback
    property alias pendingSynthesizeShortcut: draftObject.synthesizeShortcut
    property alias pendingSaveProjectShortcut: draftObject.saveProjectShortcut
    property alias pendingReloadVoicebanksShortcut: draftObject.reloadVoicebanksShortcut
    property alias pendingAddUtteranceShortcut: draftObject.addUtteranceShortcut
    property alias pendingRemoveUtteranceShortcut: draftObject.removeUtteranceShortcut
    property alias pendingUndoShortcut: draftObject.undoShortcut
    property alias pendingRedoShortcut: draftObject.redoShortcut
    property alias pendingExportShortcut: draftObject.exportShortcut
    property alias pendingExportAllShortcut: draftObject.exportAllShortcut
    property var languageCodes: root.backend.languageCodes()
    function languageLabels() {
        const labels = [];
        for (let index = 0; index < root.languageCodes.length; ++index) {
            const code = root.languageCodes[index];
            labels.push(code === "auto" ? root.translator.tr("settings.language.auto")
                                        : root.backend.languageDisplayName(code));
        }
        return labels;
    }

    function settingsPageLabels() {
        return [root.translator.tr("settings.page.appearance"),
            root.translator.tr("settings.page.synthesis"),
            root.translator.tr("settings.page.shortcuts"),
            root.translator.tr("settings.page.indexes")];
    }

    function pendingSynthesisSetting(id, fallback) {
        const map = root.draft.synthesisSettings || {};
        const key = String(id);
        return Object.prototype.hasOwnProperty.call(map, key) ? map[key] : fallback;
    }

    function setPendingSynthesisSetting(id, value) {
        const current = root.draft.synthesisSettings || {};
        const key = String(id);
        if (current[key] === value)
            return;
        const next = Object.assign({}, current);
        next[key] = value;
        root.draft.synthesisSettings = next;
    }

    // 参照照合でも使う設定。方式ごとの欄の上に並べる。
    readonly property var commonSettingIds: ["intonation_strength", "mora_duration_ms"]

    function commonSettings() {
        const rows = [];
        const settings = root.backend.settingDefinitions;
        for (let order = 0; order < root.commonSettingIds.length; ++order) {
            for (let index = 0; index < settings.length; ++index) {
                if (String(settings[index].id) === root.commonSettingIds[order])
                    rows.push(settings[index]);
            }
        }
        return rows;
    }

    Component {
        id: settingRowComponent
        RowLayout {
            id: settingRow
            required property var modelData
            Layout.fillWidth: true
            property string settingType: String(settingRow.modelData.type || "integer")
            property bool scaled: settingRow.settingType === "number"
            property real factor: settingRow.scaled ? 100 : 1

        function settingFallback() {
            return settingRow.modelData.default;
        }
        function storedValue() {
            return root.pendingSynthesisSetting(
                String(settingRow.modelData.id),
                settingRow.settingFallback());
        }
        function minimum() {
            return settingRow.modelData.min !== undefined
                    ? Number(settingRow.modelData.min) : 0;
        }
        function maximum() {
            if (settingRow.modelData.max !== undefined)
                return Number(settingRow.modelData.max);
            return settingRow.scaled ? 1 : 100;
        }
        function stepSize() {
            const step = settingRow.modelData.step !== undefined
                    ? Number(settingRow.modelData.step) : 1;
            const scaledStep = step * settingRow.factor;
            return scaledStep > 0 ? scaledStep : 1;
        }
        function scaledValue() {
            return Math.round(Number(settingRow.storedValue())
                              * settingRow.factor);
        }
        function actualValue(value) {
            return settingRow.scaled
                    ? value / settingRow.factor : value;
        }
        function textValue(value) {
            return settingRow.scaled
                    ? (value / settingRow.factor).toFixed(2)
                    : String(value);
        }
        function parsedValue(text) {
            const parsed = settingRow.scaled
                    ? parseFloat(text) : parseInt(text);
            return isNaN(parsed)
                    ? 0
                    : Math.round(parsed * settingRow.factor);
        }
        function applyValue(value) {
            root.setPendingSynthesisSetting(
                String(settingRow.modelData.id),
                settingRow.actualValue(value));
        }
        function enumModel() {
            const options = settingRow.modelData.options || [];
            const rows = [];
            for (let index = 0; index < options.length; ++index) {
                const option = options[index];
                rows.push({
                    value: String(option.value),
                    label: root.translator.tr(option.label || option.value)
                });
            }
            return rows;
        }

        Label {
            Layout.fillWidth: true
            text: root.translator.tr(
                      settingRow.modelData.label
                      || settingRow.modelData.id)
        }
        SpinBox {
            id: settingSpinBox
            visible: settingRow.settingType === "integer"
                     || settingRow.settingType === "number"
            Layout.preferredWidth: Theme.fieldWidthLarge
            Layout.alignment: Qt.AlignVCenter
            from: Math.round(settingRow.minimum()
                             * settingRow.factor)
            to: Math.round(settingRow.maximum()
                           * settingRow.factor)
            stepSize: settingRow.stepSize()
            value: settingRow.scaledValue()
            editable: true
            textFromValue: value => settingRow.textValue(value)
            Binding {
                target: settingSpinBox.contentItem
                property: "text"
                value: settingSpinBox.textFromValue(settingSpinBox.value, settingSpinBox.locale)
            }
            valueFromText: text => settingRow.parsedValue(text)
            onValueModified: settingRow.applyValue(value)
        }
        Switch {
            visible: settingRow.settingType === "boolean"
            Layout.alignment: Qt.AlignVCenter
            checked: !!settingRow.storedValue()
            onToggled: root.setPendingSynthesisSetting(
                String(settingRow.modelData.id),
                checked)
        }
        ComboBox {
            visible: settingRow.settingType === "enum"
            Layout.preferredWidth: Theme.fieldWidthLarge
            model: settingRow.enumModel()
            textRole: "label"
            valueRole: "value"
            currentIndex: count > 0 ? indexOfValue(String(settingRow.storedValue())) : -1
            onActivated: root.setPendingSynthesisSetting(
                String(settingRow.modelData.id),
                currentValue)
        }
        SettingsResetButton {
            translator: root.translator
            onResetRequested: root.setPendingSynthesisSetting(
                String(settingRow.modelData.id),
                settingRow.modelData.default)
        }
    }
    }

    function settingGroups() {
        const groups = [];
        const settings = root.backend.settingDefinitions;
        for (let index = 0; index < settings.length; ++index) {
            const setting = settings[index];
            if (root.commonSettingIds.indexOf(String(setting.id)) >= 0)
                continue;
            const group = String(setting.group || "");
            let entry = null;
            for (let scan = 0; scan < groups.length; ++scan) {
                if (groups[scan].id === group) {
                    entry = groups[scan];
                    break;
                }
            }
            if (!entry) {
                entry = { id: group, settings: [] };
                groups.push(entry);
            }
            entry.settings.push(setting);
        }
        return groups;
    }

    function groupLabel(group) {
        const key = "settings.group." + group;
        const text = root.translator.tr(key);
        return text === key ? group : text;
    }

    FolderDialog {
        id: ffmpegFolderDialog
        title: root.translator.tr("settings.ffmpegPath.choose")
        onAccepted: {
            const path = root.backend.localFilePath(selectedFolder);
            if (path.length)
                root.pendingFfmpegPath = path;
        }
    }

    FolderDialog {
        id: exportFolderDialog
        title: root.translator.tr("settings.exportDirectory")
        onAccepted: {
            const path = root.backend.localFilePath(selectedFolder);
            if (path.length)
                root.pendingExportDirectory = path;
        }
    }

    function referenceIndexVoicebankName(voicebank) {
        const voicebanks = root.backend.voicebanks;
        for (let index = 0; index < voicebanks.length; ++index) {
            if (String(voicebanks[index].id) === String(voicebank))
                return String(voicebanks[index].name);
        }
        return String(voicebank || "");
    }

    function loadCurrent() {
        root.backend.refreshReferenceIndexes();
        SettingsIO.loadCurrent(draftObject, root.backend, {
            voicebank: value => root.validDefaultVoicebankId(value),
            model: value => root.validDefaultModelId(value)
        });
    }

    function resetDefaultVoicebank() { SettingsIO.reset(draftObject, "defaultVoicebankId"); }
    function resetDefaultAliasPolicy() { SettingsIO.reset(draftObject, "defaultAliasPolicy"); }
    function resetDefaultModel() { SettingsIO.reset(draftObject, "defaultModelId", root.backend); }
    function resetDefaultTone() { SettingsIO.reset(draftObject, "defaultTone"); }
    function resetDefaultRenderer() { SettingsIO.reset(draftObject, "defaultRenderer"); }
    function resetDefaultResampler() { SettingsIO.reset(draftObject, "defaultResampler"); }
    function resetDefaultWavtool() { SettingsIO.reset(draftObject, "defaultWavtool"); }
    function resetPreviewCacheFileCount() { SettingsIO.reset(draftObject, "previewCacheFileCount"); }
    function resetExportTextEncoding() { SettingsIO.reset(draftObject, "exportTextEncoding"); }
    function resetExportDirectory() { SettingsIO.reset(draftObject, "exportDirectory", root.backend); }
    function resetExportOverwrite() { SettingsIO.reset(draftObject, "exportOverwrite"); }
    function resetTheme() { SettingsIO.reset(draftObject, "darkMode"); }
    function resetLanguage() { SettingsIO.reset(draftObject, "language"); }
    function resetFfmpegPath() { SettingsIO.reset(draftObject, "ffmpegPath"); }
    function resetAudioOutputDevice() { SettingsIO.reset(draftObject, "audioOutputDeviceId"); }
    function resetUpdateCheckEnabled() { SettingsIO.reset(draftObject, "updateCheckEnabled"); }
    function resetPreReleaseUpdateCheckEnabled() { SettingsIO.reset(draftObject, "preReleaseUpdateCheckEnabled"); }
    function resetAutoPreviewEnabled() { SettingsIO.reset(draftObject, "autoPreviewEnabled"); }
    function resetExtendedDetailsVisible() { SettingsIO.reset(draftObject, "extendedDetailsVisible"); }
    function resetAutoSplitSentences() { SettingsIO.reset(draftObject, "autoSplitSentences"); }
    function resetFollowPlayback() { SettingsIO.reset(draftObject, "followPlayback"); }
    function resetCloseLogOnSuccess() { SettingsIO.reset(draftObject, "closeLogOnSuccess"); }
    function resetSynthesizeShortcut() { SettingsIO.reset(draftObject, "synthesizeShortcut"); }
    function resetSaveProjectShortcut() { SettingsIO.reset(draftObject, "saveProjectShortcut"); }
    function resetReloadVoicebanksShortcut() { SettingsIO.reset(draftObject, "reloadVoicebanksShortcut"); }
    function resetAddUtteranceShortcut() { SettingsIO.reset(draftObject, "addUtteranceShortcut"); }
    function resetRemoveUtteranceShortcut() { SettingsIO.reset(draftObject, "removeUtteranceShortcut"); }
    function resetUndoShortcut() { SettingsIO.reset(draftObject, "undoShortcut"); }
    function resetRedoShortcut() { SettingsIO.reset(draftObject, "redoShortcut"); }
    function resetExportShortcut() { SettingsIO.reset(draftObject, "exportShortcut"); }
    function resetExportAllShortcut() { SettingsIO.reset(draftObject, "exportAllShortcut"); }

    function defaultVoicebankIndex() {
        let id = String(root.pendingDefaultVoicebankId || "");
        // 選んでいなければ、同梱の足立レイ（AppCore.standardVoicebank）を示す。
        for (let index = 0; !id.length && index < root.backend.voicebanks.length; ++index) {
            const voice = root.backend.voicebanks[index];
            if (String(voice.id || "").indexOf("足立レイ") === 0 || String(voice.name || "").indexOf("足立レイ") >= 0)
                id = String(voice.id);
        }
        for (let index = 0; index < root.backend.voicebanks.length; ++index) {
            if (root.backend.voicebanks[index].id === id)
                return index;
        }
        return root.backend.voicebanks.length ? 0 : -1;
    }

    function validDefaultVoicebankId(value) {
        const id = String(value || "");
        for (let index = 0; index < root.backend.voicebanks.length; ++index)
            if (root.backend.voicebanks[index].id === id)
                return id;
        return "";
    }

    function validDefaultModelId(value) {
        const id = String(value || "none");
        if (id === "none")
            return id;
        for (let index = 0; index < root.backend.models.length; ++index)
            if (root.backend.models[index].id === id)
                return id;
        return root.backend.models.length ? root.backend.models[0].id : "none";
    }

    function defaultModelIndex() {
        if (root.pendingDefaultModelId === "none")
            return 0;
        for (let index = 0; index < root.backend.models.length; ++index)
            if (root.backend.models[index].id === root.pendingDefaultModelId)
                return index + 1;
        return root.backend.models.length ? 1 : 0;
    }

    function audioOutputDeviceKey(device) {
        if (!device)
            return "";
        let key = "";
        if (device.id !== undefined && device.id !== null)
            key = String(root.backend.audioOutputDeviceKey(device.id) || "");
        if (!key.length && device.description)
            key = "description:" + String(device.description);
        return key;
    }

    function audioOutputDeviceModel() {
        const rows = [{
            id: "",
            name: root.translator.tr("settings.audioOutput.default")
        }];
        const devices = root.audioOutputDevices || [];
        for (let index = 0; index < devices.length; ++index) {
            const device = devices[index];
            const id = root.audioOutputDeviceKey(device);
            if (!id.length)
                continue;
            rows.push({
                id: id,
                name: String(device.description || id)
            });
        }
        return rows;
    }

    function audioOutputDeviceIndex() {
        const id = String(root.pendingAudioOutputDeviceId || "");
        if (!id.length)
            return 0;
        const rows = root.audioOutputDeviceModel();
        for (let index = 1; index < rows.length; ++index) {
            if (rows[index].id === id)
                return index;
        }
        return 0;
    }

    function shortcutFromEvent(event) {
        const key = event.key;
        if (key === Qt.Key_Control || key === Qt.Key_Shift || key === Qt.Key_Alt || key === Qt.Key_Meta)
            return "";

        const parts = [];
        if (event.modifiers & Qt.ControlModifier)
            parts.push("Ctrl");
        if (event.modifiers & Qt.AltModifier)
            parts.push("Alt");
        if (event.modifiers & Qt.ShiftModifier)
            parts.push("Shift");
        if (event.modifiers & Qt.MetaModifier)
            parts.push("Meta");

        let keyName = "";
        if (key >= Qt.Key_A && key <= Qt.Key_Z)
            keyName = String.fromCharCode(key);
        else if (key >= Qt.Key_0 && key <= Qt.Key_9)
            keyName = String.fromCharCode(key);
        else if (key >= Qt.Key_F1 && key <= Qt.Key_F35)
            keyName = "F" + (key - Qt.Key_F1 + 1);
        else {
            switch (key) {
            case Qt.Key_Return:
            case Qt.Key_Enter: keyName = "Enter"; break;
            case Qt.Key_Space: keyName = "Space"; break;
            case Qt.Key_Tab:
            case Qt.Key_Backtab: keyName = "Tab"; break;
            case Qt.Key_Escape: keyName = "Esc"; break;
            case Qt.Key_Left: keyName = "Left"; break;
            case Qt.Key_Right: keyName = "Right"; break;
            case Qt.Key_Up: keyName = "Up"; break;
            case Qt.Key_Down: keyName = "Down"; break;
            case Qt.Key_Home: keyName = "Home"; break;
            case Qt.Key_End: keyName = "End"; break;
            case Qt.Key_PageUp: keyName = "PageUp"; break;
            case Qt.Key_PageDown: keyName = "PageDown"; break;
            case Qt.Key_Insert: keyName = "Insert"; break;
            case Qt.Key_Delete: keyName = "Delete"; break;
            case Qt.Key_Plus: keyName = "Plus"; break;
            case Qt.Key_Minus: keyName = "Minus"; break;
            case Qt.Key_Comma: keyName = "Comma"; break;
            case Qt.Key_Period: keyName = "Period"; break;
            }
        }
        return keyName ? parts.concat([keyName]).join("+") : "";
    }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: Theme.spacingLarge
        spacing: 0

        TabBar {
            id: settingsTabs
            z: 1
            currentIndex: root.currentPage
            onCurrentIndexChanged: root.currentPage = currentIndex

            Repeater {
                model: root.settingsPageLabels()
                delegate: TabButton {
                    required property string modelData
                    width: implicitWidth
                    text: modelData
                }
            }
        }

        TabFrame {
            id: settingsFrame
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.topMargin: -overlap
            contentMargin: 0

            StackLayout {
                anchors.fill: parent
                currentIndex: root.currentPage

                ScrollView {
                    id: appearanceSettingsPage
                    contentWidth: availableWidth
                    contentHeight: appearanceSettingsColumn.implicitHeight + 2 * Theme.spacingLarge
                    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                    ScrollBar.vertical.policy: root.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

                    ColumnLayout {
                        id: appearanceSettingsColumn
                        x: Theme.spacingLarge
                        y: Theme.spacingLarge
                        width: Math.max(0, appearanceSettingsPage.availableWidth - 2 * Theme.spacingLarge)
                        spacing: Theme.spacingXLarge

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacing

                            Label {
                                Layout.fillWidth: true
                                font.bold: true
                                text: root.translator.tr("settings.section.display")
                            }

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
                                    currentIndex: root.pendingDarkMode ? 1 : 0
                                    onActivated: root.pendingDarkMode = currentIndex === 1
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetTheme()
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
                                    currentIndex: root.languageCodes.indexOf(root.pendingLanguage)
                                    onActivated: root.pendingLanguage = root.languageCodes[currentIndex]
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetLanguage()
                                }
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacing

                            Label {
                                Layout.fillWidth: true
                                font.bold: true
                                text: root.translator.tr("settings.section.audio")
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.translator.tr("settings.audioOutput")
                                }
                                ComboBox {
                                    id: audioOutputCombo
                                    Layout.preferredWidth: Theme.fieldWidthLarge
                                    model: root.audioOutputDeviceModel()
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: root.audioOutputDeviceIndex()
                                    onActivated: root.pendingAudioOutputDeviceId = currentValue
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetAudioOutputDevice()
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.hasExternalTools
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
                                        text: root.pendingFfmpegPath
                                        selectByMouse: true
                                        onTextEdited: root.pendingFfmpegPath = text
                                    }
                                    Button {
                                        text: root.translator.tr("settings.ffmpegPath.choose")
                                        onClicked: ffmpegFolderDialog.open()
                                    }
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetFfmpegPath()
                                }
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacing

                            Label {
                                Layout.fillWidth: true
                                font.bold: true
                                text: root.translator.tr("settings.section.behavior")
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.isDesktop
                                Label {
                                    Layout.fillWidth: true
                                    text: root.translator.tr("settings.updateCheckEnabled")
                                }
                                Switch {
                                    id: updateCheckSwitch
                                    Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                    checked: root.pendingUpdateCheckEnabled
                                    onToggled: root.pendingUpdateCheckEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetUpdateCheckEnabled()
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.isDesktop
                                Label {
                                    Layout.fillWidth: true
                                    text: root.translator.tr("settings.preReleaseUpdateCheckEnabled")
                                }
                                Switch {
                                    id: preReleaseUpdateSwitch
                                    Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                    checked: root.pendingPreReleaseUpdateCheckEnabled
                                    onToggled: root.pendingPreReleaseUpdateCheckEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetPreReleaseUpdateCheckEnabled()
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
                                    checked: root.pendingAutoPreviewEnabled
                                    onToggled: root.pendingAutoPreviewEnabled = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetAutoPreviewEnabled()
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
                                    checked: root.pendingExtendedDetailsVisible
                                    onToggled: root.pendingExtendedDetailsVisible = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetExtendedDetailsVisible()
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.translator.tr("settings.autoSplitSentences")
                                }
                                Switch {
                                    id: autoSplitSentencesSwitch
                                    Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                    checked: root.pendingAutoSplitSentences
                                    onToggled: root.pendingAutoSplitSentences = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetAutoSplitSentences()
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.translator.tr("settings.followPlayback")
                                }
                                Switch {
                                    id: followPlaybackSwitch
                                    Layout.alignment: Qt.AlignVCenter | Qt.AlignRight
                                    checked: root.pendingFollowPlayback
                                    onToggled: root.pendingFollowPlayback = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetFollowPlayback()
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
                                    checked: root.pendingCloseLogOnSuccess
                                    onToggled: root.pendingCloseLogOnSuccess = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetCloseLogOnSuccess()
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    text: root.translator.tr("settings.previewCacheFileCount")
                                    Layout.fillWidth: true
                                }
                                SpinBox {
                                    id: previewCacheSpin
                                    Layout.preferredWidth: Theme.fieldWidthLarge
                                    from: 1
                                    to: 256
                                    value: root.pendingPreviewCacheFileCount
                                    editable: true
                                    property string unitText: root.translator.tr("settings.previewCacheFileCount.unit")
                                    textFromValue: value => value + " " + previewCacheSpin.unitText
                                    Binding {
                                        target: previewCacheSpin.contentItem
                                        property: "text"
                                        value: previewCacheSpin.textFromValue(
                                                   previewCacheSpin.value,
                                                   previewCacheSpin.locale)
                                    }
                                    valueFromText: text => parseInt(text)
                                    onValueModified: root.pendingPreviewCacheFileCount = value
                                    TapHandler {
                                        acceptedButtons: Qt.LeftButton
                                        grabPermissions: PointerHandler.CanTakeOverFromAnything
                                        onDoubleTapped: root.resetPreviewCacheFileCount()
                                    }
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetPreviewCacheFileCount()
                                }
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacing

                            Label {
                                Layout.fillWidth: true
                                font.bold: true
                                text: root.translator.tr("settings.section.export")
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
                                    currentIndex: root.pendingExportTextEncoding === "shift_jis" ? 1 : 0
                                    onActivated: root.pendingExportTextEncoding = currentIndex === 1 ? "shift_jis" : "utf-8"
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetExportTextEncoding()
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
                                        text: root.pendingExportDirectory
                                        selectByMouse: true
                                        onTextEdited: root.pendingExportDirectory = text
                                    }
                                    Button {
                                        text: root.translator.tr("settings.exportDirectory.choose")
                                        onClicked: exportFolderDialog.open()
                                    }
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetExportDirectory()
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
                                    checked: root.pendingExportOverwrite
                                    onToggled: root.pendingExportOverwrite = checked
                                }
                                SettingsResetButton {
                                    translator: root.translator
                                    onResetRequested: root.resetExportOverwrite()
                                }
                            }
                        }
                    }
                }

                Item {
                    id: timingSettingsPage

                    ColumnLayout {
                        anchors.fill: parent
                        spacing: Theme.spacing

                        ScrollView {
                            id: synthesisSettingsPage
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            contentWidth: availableWidth
                            contentHeight: synthesisSettingsColumn.implicitHeight + 2 * Theme.spacingLarge
                            ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                            ScrollBar.vertical.policy: root.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

                            ColumnLayout {
                                id: synthesisSettingsColumn
                                x: Theme.spacingLarge
                                y: Theme.spacingLarge
                                width: Math.max(0, synthesisSettingsPage.availableWidth - 2 * Theme.spacingLarge)
                                spacing: Theme.spacingXLarge

                                ColumnLayout {
                                    Layout.fillWidth: true
                                    spacing: Theme.spacing

                                    Label {
                                        Layout.fillWidth: true
                                        text: root.translator.tr("settings.synthesisGeneral")
                                        font.bold: true
                                    }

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
                                                currentIndex: root.defaultVoicebankIndex()
                                                onActivated: root.pendingDefaultVoicebankId = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultVoicebank()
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
                                                onToneModified: tone => root.pendingDefaultTone = tone
                                                Binding on value {
                                                    value: defaultToneInput.toneToValue(root.pendingDefaultTone)
                                                }
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultTone()
                                            }
                                        }
                                        Repeater {
                                            model: root.commonSettings()
                                            delegate: settingRowComponent
                                        }
                                    }
                                    ColumnLayout {
                                        Layout.fillWidth: true
                                        spacing: Theme.spacing

                                        Label {
                                            Layout.fillWidth: true
                                            text: root.translator.tr("main.method.native")
                                            font.bold: true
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
                                                model: [
                                                    { id: "auto", display_name: root.translator.tr("main.aliasPolicy.auto") },
                                                    { id: "cvvc-enhanced", display_name: root.translator.tr("main.aliasPolicy.cvvcEnhanced") },
                                                    { id: "vcv-prefer", display_name: root.translator.tr("main.aliasPolicy.vcvPrefer") },
                                                    { id: "cvvc-prefer", display_name: root.translator.tr("main.aliasPolicy.cvvcPrefer") },
                                                    { id: "cv-only", display_name: root.translator.tr("main.aliasPolicy.cvOnly") }
                                                ]
                                                textRole: "display_name"
                                                valueRole: "id"
                                                currentIndex: count > 0 ? indexOfValue(root.pendingDefaultAliasPolicy) : -1
                                                onActivated: root.pendingDefaultAliasPolicy = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultAliasPolicy()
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
                                                }].concat(root.backend.models)
                                                textRole: "display_name"
                                                valueRole: "id"
                                                currentIndex: root.defaultModelIndex()
                                                onActivated: root.pendingDefaultModelId = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultModel()
                                            }
                                        }
                                        RowLayout {
                                            Layout.fillWidth: true
                                            readonly property var availableRenderers: root.hostWindow && typeof root.hostWindow.rendererOptionsFor === "function"
                                                                                      ? root.hostWindow.rendererOptionsFor(root.pendingDefaultRenderer) : []
                                            visible: availableRenderers.length > 1
                                            Label {
                                                text: root.translator.tr("settings.defaultRenderer")
                                                Layout.fillWidth: true
                                            }
                                            ComboBox {
                                                Layout.preferredWidth: Theme.fieldWidthLarge
                                                model: parent.availableRenderers
                                                textRole: "display_name"
                                                valueRole: "id"
                                                currentIndex: count > 0 ? Math.max(0, indexOfValue(root.hostWindow.normalizeRenderer(root.pendingDefaultRenderer))) : -1
                                                onActivated: root.pendingDefaultRenderer = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultRenderer()
                                            }
                                        }
                                        RowLayout {
                                            Layout.fillWidth: true
                                            visible: !!root.hostWindow && root.hostWindow.rendererUsesTools(root.pendingDefaultRenderer)
                                                     && root.hostWindow.rendererAvailable(root.pendingDefaultRenderer)
                                            Label {
                                                text: root.translator.tr("settings.defaultResampler")
                                                Layout.fillWidth: true
                                            }
                                            ComboBox {
                                                Layout.preferredWidth: Theme.fieldWidthLarge
                                                enabled: root.backend.resamplers && root.backend.resamplers.length > 0
                                                model: (root.backend.resamplers && root.backend.resamplers.length > 0)
                                                       ? root.backend.resamplers
                                                       : [{ id: "", display_name: root.translator.tr("main.param.noResamplers") }]
                                                textRole: "display_name"
                                                valueRole: "id"
                                                currentIndex: count > 0 ? Math.max(0, indexOfValue(root.hostWindow.normalizeResampler(root.pendingDefaultResampler))) : -1
                                                onActivated: root.pendingDefaultResampler = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultResampler()
                                            }
                                        }
                                        RowLayout {
                                            Layout.fillWidth: true
                                            visible: !!root.hostWindow && root.hostWindow.rendererUsesTools(root.pendingDefaultRenderer)
                                                     && root.hostWindow.rendererAvailable(root.pendingDefaultRenderer)
                                            Label {
                                                text: root.translator.tr("settings.defaultWavtool")
                                                Layout.fillWidth: true
                                            }
                                            ComboBox {
                                                Layout.preferredWidth: Theme.fieldWidthLarge
                                                model: root.backend.wavtools || []
                                                textRole: "display_name"
                                                valueRole: "id"
                                                currentIndex: count > 0 ? Math.max(0, indexOfValue(root.hostWindow.normalizeWavtool(root.pendingDefaultWavtool))) : -1
                                                onActivated: root.pendingDefaultWavtool = currentValue
                                            }
                                            SettingsResetButton {
                                                translator: root.translator
                                                onResetRequested: root.resetDefaultWavtool()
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
                                                rendererId: root.pendingDefaultRenderer
                                                resamplerId: root.pendingDefaultResampler
                                                descriptors: root.hostWindow && typeof root.hostWindow.activeFlagDescriptors === "function"
                                                             ? root.hostWindow.activeFlagDescriptors(root.pendingDefaultRenderer, root.pendingDefaultResampler)
                                                             : []
                                                target: "settings"
                                                entries: FlagUtils.decodeEntries(root.pendingDefaultFlagEntries)
                                                fallbackEntries: []
                                                showSliders: true
                                                onEntriesEdited: entries => {
                                                    root.pendingDefaultFlagEntries = FlagUtils.encodeEntries(entries);
                                                }
                                            }
                                        }
                                    }
                                    Repeater {
                                        model: root.settingGroups()
                                        delegate: ColumnLayout {
                                            id: settingGroup
                                            required property var modelData
                                            Layout.fillWidth: true
                                            spacing: Theme.spacing

                                            Label {
                                                Layout.fillWidth: true
                                                text: root.groupLabel(String(settingGroup.modelData.id))
                                                font.bold: true
                                            }

                                            Repeater {
                                                model: settingGroup.modelData.settings
                                                delegate: settingRowComponent
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                ScrollView {
                    id: shortcutSettingsPage
                    contentWidth: availableWidth
                    contentHeight: shortcutSettingsColumn.implicitHeight + 2 * Theme.spacingLarge
                    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                    ScrollBar.vertical.policy: root.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

                    ColumnLayout {
                        id: shortcutSettingsColumn
                        x: Theme.spacingLarge
                        y: Theme.spacingLarge
                        width: Math.max(0, shortcutSettingsPage.availableWidth - 2 * Theme.spacingLarge)
                        spacing: Theme.spacingLarge

                        Label {
                            Layout.fillWidth: true
                            text: root.translator.tr("settings.shortcutHint")
                            wrapMode: Text.WordWrap
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.undo")
                            }
                            TextField {
                                id: undoShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingUndoShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingUndoShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingUndoShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetUndoShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.redo")
                            }
                            TextField {
                                id: redoShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingRedoShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingRedoShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingRedoShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetRedoShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.synthesize")
                            }
                            TextField {
                                id: synthesizeShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingSynthesizeShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingSynthesizeShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingSynthesizeShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetSynthesizeShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.saveProject")
                            }
                            TextField {
                                id: saveProjectShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingSaveProjectShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingSaveProjectShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingSaveProjectShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetSaveProjectShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.reloadVoicebanks")
                            }
                            TextField {
                                id: reloadVoicebanksShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingReloadVoicebanksShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingReloadVoicebanksShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingReloadVoicebanksShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetReloadVoicebanksShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.addUtterance")
                            }
                            TextField {
                                id: addUtteranceShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingAddUtteranceShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingAddUtteranceShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingAddUtteranceShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetAddUtteranceShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.removeUtterance")
                            }
                            TextField {
                                id: removeUtteranceShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingRemoveUtteranceShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace) {
                                        root.pendingRemoveUtteranceShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingRemoveUtteranceShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetRemoveUtteranceShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.hasNativeFileDialog
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.export")
                            }
                            TextField {
                                id: exportShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingExportShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingExportShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingExportShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetExportShortcut()
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: Platform.hasNativeFileDialog
                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.shortcut.exportAll")
                            }
                            TextField {
                                id: exportAllShortcutField
                                Layout.preferredWidth: Theme.fieldWidth
                                text: root.pendingExportAllShortcut
                                readOnly: true
                                selectByMouse: false
                                onActiveFocusChanged: if (activeFocus) selectAll()
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) {
                                        root.pendingExportAllShortcut = "";
                                        event.accepted = true;
                                        return;
                                    }
                                    const sequence = root.shortcutFromEvent(event);
                                    if (sequence.length) {
                                        root.pendingExportAllShortcut = sequence;
                                        event.accepted = true;
                                    }
                                }
                            }
                            SettingsResetButton {
                                translator: root.translator
                                onResetRequested: root.resetExportAllShortcut()
                            }
                        }
                    }
                }

                Item {
                    id: referenceIndexesSettingsPage
                    readonly property var selectedIndex: referenceIndexTable.selectedRow >= 0
                            && referenceIndexTable.selectedRow < root.backend.referenceIndexes.length
                            ? root.backend.referenceIndexes[referenceIndexTable.selectedRow] : undefined
                    readonly property bool editable: !root.backend.busy && !root.backend.referenceIndexBuilding

                    function deleteSelected() {
                        if (selectedIndex && editable)
                            root.backend.deleteReferenceIndex(String(selectedIndex.name));
                    }

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: Theme.spacingLarge
                        spacing: Theme.spacing

                        GridLayout {
                            Layout.fillWidth: true
                            columns: root.compact ? 1 : 2
                            columnSpacing: Theme.spacingMedium
                            rowSpacing: Theme.spacingSmall

                            Label {
                                Layout.fillWidth: true
                                text: root.translator.tr("settings.referenceIndexes.title")
                                font.bold: true
                                wrapMode: Text.WordWrap
                            }
                            RowLayout {
                                Layout.fillWidth: root.compact
                                spacing: Theme.spacingMedium
                                ComboBox {
                                    id: referenceIndexVoicebankCombo
                                    Layout.fillWidth: root.compact
                                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthLarge
                                    model: root.backend.voicebanks
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: root.defaultVoicebankIndex()
                                }
                                Button {
                                    text: root.translator.tr("settings.referenceIndexes.create")
                                    enabled: !!referenceIndexVoicebankCombo.currentValue && referenceIndexesSettingsPage.editable
                                    onClicked: root.backend.buildReferenceIndex(String(referenceIndexVoicebankCombo.currentValue), "")
                                }
                                Button {
                                    text: root.translator.tr("settings.referenceIndexes.delete")
                                    enabled: !!referenceIndexesSettingsPage.selectedIndex && referenceIndexesSettingsPage.editable
                                    onClicked: referenceIndexesSettingsPage.deleteSelected()
                                }
                            }
                        }
                        ReferenceIndexProgress {
                            Layout.fillWidth: true
                            compact: root.compact
                            backend: root.backend
                            translator: root.translator
                        }
                        DataTable {
                            id: referenceIndexTable
                            objectName: "referenceIndexTable"
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            compact: root.compact
                            columns: [
                                {title: root.translator.tr("settings.referenceIndexes.voicebank"), width: 160},
                                {title: root.translator.tr("settings.referenceIndexes.model"), width: 190},
                                {title: root.translator.tr("settings.referenceIndexes.version"), width: 100},
                                {title: root.translator.tr("settings.referenceIndexes.size"), width: 80},
                                {title: root.translator.tr("settings.referenceIndexes.modified"), width: 160}
                            ]
                            model: root.backend.referenceIndexes
                            cellValue: (row, column) => {
                                const item = row || {};
                                switch (column) {
                                case 0: {
                                    const name = root.referenceIndexVoicebankName(item.voicebank);
                                    const detail = [item.color, item.tone].filter(value => !!value).join(" / ");
                                    return detail ? name + " (" + detail + ")" : name;
                                }
                                case 1: {
                                    const poolMode = String(item.pool_mode || "");
                                    const pool = poolMode + (poolMode && item.reversed ? "+rev" : "");
                                    const model = String(item.model || "");
                                    return pool ? pool + (model ? " · " + model : "") : model;
                                }
                                case 2: return item.stale === true
                                                ? root.translator.tr("settings.referenceIndexes.stale")
                                                : "v" + String(item.version ?? "")
                                                  + (Number(item.frames || 0) > 0 ? " · " + item.frames + "f" : "");
                                case 3: return root.translator.tr("settings.referenceIndexes.sizeMb",
                                                                  (Number(item.size_bytes || 0) / (1024 * 1024)).toFixed(1));
                                default: return Qt.formatDateTime(new Date(Number(item.modified_ms)), Qt.DefaultLocaleShortDate);
                                }
                            }
                            sortValue: (row, column) => {
                                switch (column) {
                                case 2: return row.stale === true ? -1 : Number(row.version ?? 0);
                                case 3: return Number(row.size_bytes || 0);
                                case 4: return Number(row.modified_ms || 0);
                                default: return referenceIndexTable.cellValue(row, column);
                                }
                            }
                            emptyText: root.translator.tr("settings.referenceIndexes.empty")
                            onDeleteRequested: referenceIndexesSettingsPage.deleteSelected()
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
