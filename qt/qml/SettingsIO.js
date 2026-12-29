.pragma library
.import "QmlCore.js" as QmlCore

function audioOutputDeviceKey(backend, device) {
    if (!device)
        return "";
    let key = "";
    if (device.id !== undefined && device.id !== null)
        key = String(backend.audioOutputDeviceKey(device.id) || "");
    if (!key.length && device.description)
        key = "description:" + String(device.description);
    return key;
}

function languageLabels(backend, translator) {
    return languageOptions(backend, translator).map(option => option.label);
}

function languageOptions(backend, translator) {
    const codes = backend.languageCodes();
    const options = [];
    for (let index = 0; index < codes.length; ++index) {
        const code = codes[index];
        options.push({
            id: code,
            label: code === "auto" ? translator.tr("settings.language.auto")
                                   : backend.languageDisplayName(code)
        });
    }
    return options;
}

function shortcutConflict(shortcuts, normalize) {
    const used = [];
    for (let index = 0; index < shortcuts.length; ++index) {
        const shortcut = String(shortcuts[index] || "").trim();
        if (!shortcut.length)
            continue;
        const key = normalize(shortcut);
        if (used.indexOf(key) >= 0)
            return true;
        used.push(key);
    }
    return false;
}

const shortcutFields = [
    "synthesizeShortcut", "saveProjectShortcut", "reloadVoicebanksShortcut",
    "addUtteranceShortcut", "removeUtteranceShortcut", "undoShortcut",
    "redoShortcut", "exportShortcut", "exportAllShortcut"
];

const settingWrites = [
    ["setSynthesisDefaults", ["defaultModelId", "defaultTone", "defaultAliasPolicy"]],
    ["setRendererDefaults", ["defaultRenderer", "defaultResampler", "defaultWavtool", "defaultFlagEntries"]],
    ["setDarkMode", ["darkMode"]],
    ["setLanguage", ["language"]],
    ["setFfmpegPath", ["ffmpegPath"]],
    ["setAudioOutputDeviceId", ["audioOutputDeviceId"]],
    ["setCloseLogOnSuccess", ["closeLogOnSuccess"]],
    ["setUpdateCheckEnabled", ["updateCheckEnabled"]],
    ["setPreReleaseUpdateCheckEnabled", ["preReleaseUpdateCheckEnabled"]],
    ["setPreviewCacheFileCount", ["previewCacheFileCount"]],
    ["setAutoPreviewEnabled", ["autoPreviewEnabled"]],
    ["setExtendedDetailsVisible", ["extendedDetailsVisible"]],
    ["setTachieVisible", ["tachieVisible"]],
    ["setDefaultVoicebank", ["defaultVoicebankId"]],
    ["setExportSettings", ["exportTextWithWav", "exportLabWithWav", "exportTextEncoding"]],
    ["setExportDirectory", ["exportDirectory"]],
    ["setExportOverwrite", ["exportOverwrite"]],
    ["setShortcutSequences", shortcutFields]
];

function shortcuts(draft) {
    return shortcutFields.map(field => draft[field]);
}

function snapshot(draft) {
    const result = { synthesisSettings: Object.assign({}, draft.synthesisSettings) };
    for (const group of settingWrites) {
        for (const field of group[1])
            result[field] = draft[field];
    }
    return result;
}

function applySettings(draft, backend) {
    const baseline = draft.baseline || {};
    const synthesisSettings = draft.synthesisSettings || {};
    const baselineSettings = baseline.synthesisSettings || {};
    for (const group of settingWrites) {
        const setter = group[0];
        const fields = group[1];
        if (setter === "setRendererDefaults" && !backend.setRendererDefaults)
            continue;
        if (fields.some(field => !Object.prototype.hasOwnProperty.call(baseline, field)
                        || draft[field] !== baseline[field]))
            backend[setter](...fields.map(field => draft[field]));
    }
    const settingIds = Object.keys(synthesisSettings);
    for (let index = 0; index < settingIds.length; ++index) {
        const id = settingIds[index];
        if (!Object.prototype.hasOwnProperty.call(baselineSettings, id)
                || synthesisSettings[id] !== baselineSettings[id])
            backend.setSynthesisSetting(id, synthesisSettings[id]);
    }
    draft.baseline = snapshot(draft);
}

function loadCurrent(draft, backend) {
    for (const group of settingWrites) {
        for (const field of group[1]) {
            let value = backend[field];
            if (field === "defaultVoicebankId")
                value = Array.from(backend.voicebanks || []).some(bank => bank.id === value) ? value : "";
            else if (field === "defaultModelId")
                value = validDefaultModelId(backend, value);
            else if (field === "defaultFlagEntries" && !value)
                value = "[]";
            else if (value === undefined || value === null)
                continue;
            draft[field] = value;
        }
    }
    const synthesisSettings = {};
    const definitions = backend.settingDefinitions || [];
    for (let index = 0; index < definitions.length; ++index) {
        const setting = definitions[index] || {};
        const id = String(setting.id || "");
        if (!id.length)
            continue;
        synthesisSettings[id] = backend.synthesisSetting(id, setting.default);
    }
    draft.synthesisSettings = synthesisSettings;
    draft.baseline = snapshot(draft);
}

function defaultModels(backend) {
    return Array.from(backend.models || []).filter(
                model => !!model && QmlCore.normalizeLanguage(model.language) === "ja");
}

function validDefaultModelId(backend, value) {
    return QmlCore.defaultModelId(defaultModels(backend), value);
}

function reset(draft, field, backend) {
    if (field === "exportDirectory") {
        draft.exportDirectory = backend && backend.defaultExportDirectory !== undefined
                ? backend.defaultExportDirectory : "";
        return;
    }
    if (field === "defaultModelId") {
        draft.defaultModelId = validDefaultModelId(backend, "");
        return;
    }
    if (backend && typeof backend.defaultSettingValue === "function") {
        const value = backend.defaultSettingValue(field);
        if (value !== undefined && value !== null) {
            draft[field] = value;
        }
    }
}
