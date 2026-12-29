import QtQml
import "QmlCore.js" as QmlCore
import "SettingsIO.js" as SettingsIO

// SettingsDraftは、設定画面で編集中の値。保存するまでバックエンドへは書かない。
QtObject {
    property string defaultVoicebankId: ""
    property string defaultModelId: ""
    property string defaultAliasPolicy: "auto"
    property string defaultTone: ""
    property string defaultRenderer: ""
    property string defaultResampler: ""
    property string defaultWavtool: ""
    property string defaultFlagEntries: "[]"
    property var synthesisSettings: ({})
    property string exportTextEncoding: "utf-8"
    property bool exportTextWithWav: false
    property bool exportLabWithWav: false
    property string exportDirectory: ""
    property bool exportOverwrite: false
    property bool darkMode: false
    property string language: "auto"
    property string ffmpegPath: ""
    property string audioOutputDeviceId: ""
    property bool closeLogOnSuccess: true
    property bool updateCheckEnabled: true
    property bool preReleaseUpdateCheckEnabled: false
    property int previewCacheFileCount: 32
    property bool autoPreviewEnabled: true
    property bool extendedDetailsVisible: false
    property bool tachieVisible: true
    property string synthesizeShortcut: "Ctrl+Enter"
    property string saveProjectShortcut: "Ctrl+S"
    property string reloadVoicebanksShortcut: "Ctrl+O"
    property string addUtteranceShortcut: "Ctrl+D"
    property string removeUtteranceShortcut: "Delete"
    property string undoShortcut: "Ctrl+Z"
    property string redoShortcut: "Ctrl+Y"
    property string exportShortcut: "Ctrl+E"
    property string exportAllShortcut: "Ctrl+Shift+E"
    property var baseline: ({})

    required property var backend
    required property var translator
    required property var audioOutputDevices
    readonly property var commonSettingIds: ["intonation_strength", "mora_duration_ms"]
    readonly property var sections: {
        const common = [];
        const groups = [];
        for (const setting of backend.settingDefinitions || []) {
            if (!setting || !setting.id)
                continue;
            const order = commonSettingIds.indexOf(String(setting.id));
            if (order >= 0) {
                common[order] = setting;
                continue;
            }
            const id = String(setting.group || "");
            let group = groups.find(entry => entry.id === id);
            if (!group) {
                group = { id: id, settings: [] };
                groups.push(group);
            }
            group.settings.push(setting);
        }
        return { common: common.filter(setting => !!setting), groups: groups };
    }

    function groupLabel(group) {
        const key = "settings.group." + group;
        const text = translator.tr(key);
        return text === key ? group : text;
    }

    function setting(id, fallback) {
        return Object.prototype.hasOwnProperty.call(synthesisSettings, id) ? synthesisSettings[id] : fallback;
    }

    function setSetting(id, value) {
        if (synthesisSettings[id] === value)
            return;
        const next = Object.assign({}, synthesisSettings);
        next[id] = value;
        synthesisSettings = next;
    }

    readonly property int voicebankIndex: {
        const voices = backend.voicebanks || [];
        if (!defaultVoicebankId.length)
            return QmlCore.standardVoicebankIndex(voices);
        for (let index = 0; index < voices.length; ++index) {
            if (voices[index].id === defaultVoicebankId)
                return index;
        }
        return voices.length ? 0 : -1;
    }

    readonly property var audioOutputs: {
        const rows = [{ id: "", name: translator.tr("settings.audioOutput.default") }];
        for (const device of audioOutputDevices || []) {
            const id = SettingsIO.audioOutputDeviceKey(backend, device);
            if (id.length)
                rows.push({ id: id, name: String(device.description || id) });
        }
        return rows;
    }
    readonly property int audioOutputIndex: Math.max(0, audioOutputs.findIndex(row => row.id === audioOutputDeviceId))
}
