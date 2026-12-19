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

    SettingsDraft { id: settingsDraft }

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
                     || modelData.renderers.indexOf(settingsDraft.defaultRenderer || "world") >= 0

            property string settingType: String(mobileSettingRow.modelData.type || "integer")
            property bool scaled: mobileSettingRow.settingType === "number"
            property real factor: mobileSettingRow.scaled ? 100 : 1
            property string settingLabel: root.window.translator.tr(
                    mobileSettingRow.modelData.label || mobileSettingRow.modelData.id)

            function storedValue() {
                return settingsDialog.pendingSynthesisSetting(
                        String(mobileSettingRow.modelData.id), mobileSettingRow.modelData.default);
            }
            function minimum() {
                return mobileSettingRow.modelData.min !== undefined
                        ? Number(mobileSettingRow.modelData.min) : 0;
            }
            function maximum() {
                if (mobileSettingRow.modelData.max !== undefined)
                    return Number(mobileSettingRow.modelData.max);
                return mobileSettingRow.scaled ? 1 : 100;
            }
            function stepSize() {
                const step = mobileSettingRow.modelData.step !== undefined
                        ? Number(mobileSettingRow.modelData.step) : 1;
                const scaledStep = step * mobileSettingRow.factor;
                return scaledStep > 0 ? scaledStep : 1;
            }
            function scaledValue() {
                return Math.round(Number(mobileSettingRow.storedValue())
                                  * mobileSettingRow.factor);
            }
            function actualValue(value) {
                return mobileSettingRow.scaled
                        ? value / mobileSettingRow.factor : value;
            }
            function textValue(value) {
                return mobileSettingRow.scaled
                        ? (value / mobileSettingRow.factor).toFixed(2)
                        : String(value);
            }
            function parsedValue(text) {
                const parsed = mobileSettingRow.scaled
                        ? parseFloat(text) : parseInt(text);
                return isNaN(parsed)
                        ? 0
                        : Math.round(parsed * mobileSettingRow.factor);
            }
            function applyValue(value) {
                settingsDialog.setPendingSynthesisSetting(
                        String(mobileSettingRow.modelData.id),
                        mobileSettingRow.actualValue(value));
            }
            function enumModel() {
                const options = mobileSettingRow.modelData.options || [];
                const rows = [];
                for (let index = 0; index < options.length; ++index) {
                    const option = options[index];
                    rows.push({
                        value: String(option.value),
                        label: root.window.translator.tr(option.label || option.value)
                    });
                }
                return rows;
            }

            RowLayout {
                Layout.fillWidth: true
                visible: mobileSettingRow.settingType !== "boolean"
                Label {
                    Layout.fillWidth: true
                    text: mobileSettingRow.settingLabel
                    font.pixelSize: Theme.fontMedium
                }
                SettingsResetButton {
                    translator: root.window.translator
                    onResetRequested: settingsDialog.setPendingSynthesisSetting(
                        String(mobileSettingRow.modelData.id),
                        mobileSettingRow.modelData.default)
                }
            }
            RowLayout {
                Layout.fillWidth: true
                visible: mobileSettingRow.settingType === "boolean"
                CheckBox {
                    Layout.fillWidth: true
                    Layout.minimumHeight: Theme.mobileControlHeight
                    font.pixelSize: Theme.fontMobileBody
                    text: mobileSettingRow.settingLabel
                    checked: !!mobileSettingRow.storedValue()
                    onToggled: settingsDialog.setPendingSynthesisSetting(
                            String(mobileSettingRow.modelData.id), checked)
                }
                SettingsResetButton {
                    translator: root.window.translator
                    onResetRequested: settingsDialog.setPendingSynthesisSetting(
                        String(mobileSettingRow.modelData.id),
                        mobileSettingRow.modelData.default)
                }
            }
            ValueSpinBox {
                id: settingSpinBox
                visible: mobileSettingRow.settingType === "integer"
                         || mobileSettingRow.settingType === "number"
                Layout.fillWidth: true
                Layout.preferredHeight: Theme.mobileControlHeight
                font.pixelSize: Theme.fontMobileBody
                from: Math.round(mobileSettingRow.minimum()
                                 * mobileSettingRow.factor)
                to: Math.round(mobileSettingRow.maximum()
                               * mobileSettingRow.factor)
                stepSize: mobileSettingRow.stepSize()
                value: mobileSettingRow.scaledValue()
                textFromValue: value => mobileSettingRow.textValue(value)
                valueFromText: text => mobileSettingRow.parsedValue(text)
                onValueModified: mobileSettingRow.applyValue(value)
            }
            ComboBox {
                visible: mobileSettingRow.settingType === "enum"
                Layout.fillWidth: true
                Layout.preferredHeight: Theme.mobileControlHeight
                font.pixelSize: Theme.fontMobileBody
                model: mobileSettingRow.enumModel()
                textRole: "label"
                valueRole: "value"
                currentIndex: count > 0 ? indexOfValue(String(mobileSettingRow.storedValue())) : -1
                onActivated: settingsDialog.setPendingSynthesisSetting(
                        String(mobileSettingRow.modelData.id), currentValue)
            }
        }
    }

    function openMenu() { menuDrawer.open(); }
    function openSettings() { menuDrawer.close(); settingsDialog.open(); }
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
                    visible: (root.backend.recentProjects || []).length > 0
                    text: root.window.translator.tr("menu.file.recent.clear")
                    enabled: !root.backend.busy && !root.window.batchExportActive
                    onClicked: root.backend.clearRecentProjects()
                }
                SectionDivider {}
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
                    enabled: !root.backend.busy && !root.window.batchExportActive && root.window.hasUstxExportableText()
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
                    text: root.window.translator.tr("menu.help.exportDiagnostics")
                    onClicked: {
                        menuDrawer.close();
                        root.window.exportDiagnosticsTo(root.backend.defaultSaveFile("utautts-diagnostics.json"));
                    }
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

        readonly property var commonSettingIds: ["intonation_strength", "mora_duration_ms"]

        function pendingSynthesisSetting(id, fallback) {
            const map = settingsDraft.synthesisSettings || {};
            const key = String(id);
            return Object.prototype.hasOwnProperty.call(map, key) ? map[key] : fallback;
        }

        function setPendingSynthesisSetting(id, value) {
            const current = settingsDraft.synthesisSettings || {};
            const key = String(id);
            if (current[key] === value)
                return;
            const next = Object.assign({}, current);
            next[key] = value;
            settingsDraft.synthesisSettings = next;
        }

        function commonSettings() {
            const rows = [];
            const settings = root.backend.settingDefinitions || [];
            for (let order = 0; order < settingsDialog.commonSettingIds.length; ++order) {
                for (let index = 0; index < settings.length; ++index) {
                    if (String(settings[index].id) === settingsDialog.commonSettingIds[order])
                        rows.push(settings[index]);
                }
            }
            return rows;
        }

        function settingGroups() {
            const groups = [];
            const settings = root.backend.settingDefinitions || [];
            for (let index = 0; index < settings.length; ++index) {
                const setting = settings[index];
                if (settingsDialog.commonSettingIds.indexOf(String(setting.id)) >= 0)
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
                    entry = {id: group, settings: []};
                    groups.push(entry);
                }
                entry.settings.push(setting);
            }
            return groups;
        }

        function groupLabel(group) {
            const key = "settings.group." + group;
            const text = root.window.translator.tr(key);
            return text === key ? group : text;
        }

        function validDefaultVoicebankId(value) {
            const id = String(value || "");
            for (let index = 0; index < root.backend.voicebanks.length; ++index) {
                if (root.backend.voicebanks[index].id === id)
                    return id;
            }
            return "";
        }

        function defaultVoicebankIndex() {
            let id = String(settingsDraft.defaultVoicebankId || "");
            for (let index = 0; !id.length && index < root.backend.voicebanks.length; ++index) {
                const voice = root.backend.voicebanks[index];
                if (String(voice.id || "").indexOf("足立レイ") === 0
                        || String(voice.name || "").indexOf("足立レイ") >= 0)
                    id = String(voice.id);
            }
            for (let index = 0; index < root.backend.voicebanks.length; ++index) {
                if (root.backend.voicebanks[index].id === id)
                    return index;
            }
            return root.backend.voicebanks.length ? 0 : -1;
        }

        function validDefaultModelId(value) {
            const id = String(value || "none");
            if (id === "none")
                return id;
            for (let index = 0; index < root.backend.models.length; ++index) {
                if (root.backend.models[index].id === id)
                    return id;
            }
            return root.backend.models.length ? root.backend.models[0].id : "none";
        }

        function defaultModelIndex() {
            if (settingsDraft.defaultModelId === "none")
                return 0;
            for (let index = 0; index < root.backend.models.length; ++index) {
                if (root.backend.models[index].id === settingsDraft.defaultModelId)
                    return index + 1;
            }
            return root.backend.models.length ? 1 : 0;
        }

        function audioOutputDeviceModel() {
            const rows = [{
                id: "",
                name: root.window.translator.tr("settings.audioOutput.default")
            }];
            const devices = root.audioOutputDevices || [];
            for (let index = 0; index < devices.length; ++index) {
                const device = devices[index];
                const id = SettingsIO.audioOutputDeviceKey(root.backend, device);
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
            const id = String(settingsDraft.audioOutputDeviceId || "");
            if (!id.length)
                return 0;
            const rows = settingsDialog.audioOutputDeviceModel();
            for (let index = 1; index < rows.length; ++index) {
                if (rows[index].id === id)
                    return index;
            }
            return 0;
        }

        function loadCurrent() {
            SettingsIO.loadCurrent(settingsDraft, root.backend, {
                voicebank: value => settingsDialog.validDefaultVoicebankId(value),
                model: value => settingsDialog.validDefaultModelId(value)
            });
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
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
                                text: root.window.translator.tr("settings.section.display")
                                font.pixelSize: Theme.fontMedium
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.theme")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 180
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: [root.window.translator.tr("settings.theme.light"),
                                            root.window.translator.tr("settings.theme.dark")]
                                    currentIndex: settingsDraft.darkMode ? 1 : 0
                                    onActivated: settingsDraft.darkMode = (currentIndex === 1)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("darkMode")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.language")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 180
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: SettingsIO.languageOptions(root.backend, root.window.translator)
                                    textRole: "label"
                                    valueRole: "id"
                                    currentIndex: root.backend.languageCodes().indexOf(settingsDraft.language)
                                    onActivated: settingsDraft.language = String(currentValue)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("language")
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        visible: settingsDialog.audioOutputDeviceModel().length > 1
                        implicitHeight: audioCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: audioCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
                                text: root.window.translator.tr("settings.section.audio")
                                font.pixelSize: Theme.fontMedium
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.audioOutput")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 180
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: settingsDialog.audioOutputDeviceModel()
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: settingsDialog.audioOutputDeviceIndex()
                                    onActivated: settingsDraft.audioOutputDeviceId = String(currentValue)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("audioOutputDeviceId")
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
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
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
                                    text: root.window.translator.tr("settings.previewCacheFileCount")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ValueSpinBox {
                                    id: previewCacheSpin
                                    Layout.preferredWidth: 150
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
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
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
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
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.exportTextEncoding")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 180
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: ["UTF-8", "Shift_JIS (CP932)"]
                                    currentIndex: settingsDraft.exportTextEncoding === "shift_jis" ? 1 : 0
                                    onActivated: settingsDraft.exportTextEncoding = currentIndex === 1 ? "shift_jis" : "utf-8"
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("exportTextEncoding")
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
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
                                text: root.window.translator.tr("settings.page.synthesis")
                                font.pixelSize: Theme.fontMedium
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultVoicebank")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.backend.voicebanks
                                    textRole: "name"
                                    valueRole: "id"
                                    currentIndex: settingsDialog.defaultVoicebankIndex()
                                    onActivated: settingsDraft.defaultVoicebankId = String(currentValue)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultVoicebankId")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultTone")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ToneSpinBox {
                                    id: defaultToneInput
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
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
                                model: settingsDialog.commonSettings()
                                delegate: mobileSettingRowComponent
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultAliasPolicy")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: root.window.aliasPolicyOptions()
                                    textRole: "display_name"
                                    valueRole: "id"
                                    currentIndex: count > 0 ? indexOfValue(settingsDraft.defaultAliasPolicy) : -1
                                    onActivated: settingsDraft.defaultAliasPolicy = String(currentValue)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultAliasPolicy")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultModel")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    model: [{
                                        id: "none",
                                        display_name: root.window.translator.tr("main.modelNone")
                                    }].concat(root.backend.models)
                                    textRole: "display_name"
                                    valueRole: "id"
                                    currentIndex: settingsDialog.defaultModelIndex()
                                    onActivated: settingsDraft.defaultModelId = String(currentValue)
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultModelId")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                visible: Platform.hasExternalTools || rendererCombo.count > 1
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultRenderer")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ComboBox {
                                    id: rendererCombo
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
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
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultRenderer")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                visible: root.window.rendererUsesTools(settingsDraft.defaultRenderer)
                                         && root.window.rendererAvailable(settingsDraft.defaultRenderer)
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultResampler")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ToolComboBox {
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    hostWindow: root.window
                                    tool: "resampler"
                                    selectedId: settingsDraft.defaultResampler
                                    onSelected: toolId => settingsDraft.defaultResampler = toolId
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultResampler")
                                }
                            }
                            RowLayout {
                                Layout.fillWidth: true
                                visible: root.window.rendererUsesTools(settingsDraft.defaultRenderer)
                                         && root.window.rendererAvailable(settingsDraft.defaultRenderer)
                                Label {
                                    Layout.fillWidth: true
                                    text: root.window.translator.tr("settings.defaultWavtool")
                                    font.pixelSize: Theme.fontMobileBody
                                }
                                ToolComboBox {
                                    Layout.preferredWidth: 170
                                    Layout.minimumWidth: 0
                                    Layout.preferredHeight: Theme.mobileControlHeight
                                    font.pixelSize: Theme.fontMobileBody
                                    hostWindow: root.window
                                    tool: "wavtool"
                                    selectedId: settingsDraft.defaultWavtool
                                    onSelected: toolId => settingsDraft.defaultWavtool = toolId
                                }
                                SettingsResetButton {
                                    translator: root.window.translator
                                    onResetRequested: root.resetDraftField("defaultWavtool")
                                }
                            }
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: Theme.spacingSmall
                                RowLayout {
                                    Layout.fillWidth: true
                                    Label {
                                        Layout.fillWidth: true
                                        text: root.window.translator.tr("settings.defaultFlags")
                                        font.pixelSize: Theme.fontMedium
                                    }
                                    SettingsResetButton {
                                        translator: root.window.translator
                                        onResetRequested: root.resetDraftField("defaultFlagEntries")
                                    }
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
                                    showSliders: false
                                    mobileLayout: true
                                    onEntriesEdited: entries => {
                                        settingsDraft.defaultFlagEntries = FlagUtils.encodeEntries(entries);
                                    }
                                }
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: shortcutsCard.implicitHeight + Theme.spacingLarge * 2
                        radius: Theme.radiusLarge
                        color: Theme.view
                        border.width: 1
                        border.color: Theme.frameLine

                        ColumnLayout {
                            id: shortcutsCard
                            anchors.fill: parent
                            anchors.margins: Theme.spacingLarge
                            spacing: Theme.spacingMedium

                            Label {
                                Layout.fillWidth: true
                                text: root.window.translator.tr("settings.page.shortcuts")
                                font.pixelSize: Theme.fontMedium
                            }
                            Label {
                                Layout.fillWidth: true
                                text: root.window.translator.tr("settings.shortcutHint")
                                font.pixelSize: Theme.fontMobileBody
                                wrapMode: Text.WordWrap
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.undo")
                                fieldWidth: 132
                                value: settingsDraft.undoShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.undoShortcut = value
                                onResetRequested: root.resetDraftField("undoShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.redo")
                                fieldWidth: 132
                                value: settingsDraft.redoShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.redoShortcut = value
                                onResetRequested: root.resetDraftField("redoShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.synthesize")
                                fieldWidth: 132
                                value: settingsDraft.synthesizeShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.synthesizeShortcut = value
                                onResetRequested: root.resetDraftField("synthesizeShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.saveProject")
                                fieldWidth: 132
                                value: settingsDraft.saveProjectShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.saveProjectShortcut = value
                                onResetRequested: root.resetDraftField("saveProjectShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.reloadVoicebanks")
                                fieldWidth: 132
                                value: settingsDraft.reloadVoicebanksShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.reloadVoicebanksShortcut = value
                                onResetRequested: root.resetDraftField("reloadVoicebanksShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.addUtterance")
                                fieldWidth: 132
                                value: settingsDraft.addUtteranceShortcut
                                translator: root.window.translator
                                onValueEdited: settingsDraft.addUtteranceShortcut = value
                                onResetRequested: root.resetDraftField("addUtteranceShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.removeUtterance")
                                fieldWidth: 132
                                value: settingsDraft.removeUtteranceShortcut
                                clearOnDelete: false
                                translator: root.window.translator
                                onValueEdited: settingsDraft.removeUtteranceShortcut = value
                                onResetRequested: root.resetDraftField("removeUtteranceShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.export")
                                fieldWidth: 132
                                value: settingsDraft.exportShortcut
                                visible: Platform.hasNativeFileDialog
                                translator: root.window.translator
                                onValueEdited: settingsDraft.exportShortcut = value
                                onResetRequested: root.resetDraftField("exportShortcut")
                            }
                            ShortcutRow {
                                labelText: root.window.translator.tr("settings.shortcut.exportAll")
                                fieldWidth: 132
                                value: settingsDraft.exportAllShortcut
                                visible: Platform.hasNativeFileDialog
                                translator: root.window.translator
                                onValueEdited: settingsDraft.exportAllShortcut = value
                                onResetRequested: root.resetDraftField("exportAllShortcut")
                            }
                        }
                    }

                    Repeater {
                        model: settingsDialog.settingGroups()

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
                                spacing: Theme.spacingMedium

                                Label {
                                    Layout.fillWidth: true
                                    text: settingsDialog.groupLabel(String(settingGroupCard.modelData.id))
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
