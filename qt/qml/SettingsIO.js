.pragma library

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
    const codes = backend.languageCodes();
    const labels = [];
    for (let index = 0; index < codes.length; ++index) {
        const code = codes[index];
        labels.push(code === "auto" ? translator.tr("settings.language.auto")
                                    : backend.languageDisplayName(code));
    }
    return labels;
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

function copyMap(map) {
    const result = {};
    const source = map || {};
    const keys = Object.keys(source);
    for (let index = 0; index < keys.length; ++index)
        result[keys[index]] = source[keys[index]];
    return result;
}

function snapshot(draft) {
    return {
        defaultVoicebankId: draft.defaultVoicebankId,
        defaultModelId: draft.defaultModelId,
        defaultAliasPolicy: draft.defaultAliasPolicy,
        defaultTone: draft.defaultTone,
        defaultRenderer: draft.defaultRenderer,
        defaultResampler: draft.defaultResampler,
        defaultWavtool: draft.defaultWavtool,
        defaultFlagEntries: draft.defaultFlagEntries,
        synthesisSettings: copyMap(draft.synthesisSettings),
        exportTextEncoding: draft.exportTextEncoding,
        exportTextWithWav: draft.exportTextWithWav,
        exportLabWithWav: draft.exportLabWithWav,
        exportDirectory: draft.exportDirectory,
        exportOverwrite: draft.exportOverwrite,
        darkMode: draft.darkMode,
        language: draft.language,
        ffmpegPath: draft.ffmpegPath,
        audioOutputDeviceId: draft.audioOutputDeviceId,
        closeLogOnSuccess: draft.closeLogOnSuccess,
        updateCheckEnabled: draft.updateCheckEnabled,
        preReleaseUpdateCheckEnabled: draft.preReleaseUpdateCheckEnabled,
        previewCacheFileCount: draft.previewCacheFileCount,
        autoPreviewEnabled: draft.autoPreviewEnabled,
        extendedDetailsVisible: draft.extendedDetailsVisible,
        tachieVisible: draft.tachieVisible,
        synthesizeShortcut: draft.synthesizeShortcut,
        saveProjectShortcut: draft.saveProjectShortcut,
        reloadVoicebanksShortcut: draft.reloadVoicebanksShortcut,
        addUtteranceShortcut: draft.addUtteranceShortcut,
        removeUtteranceShortcut: draft.removeUtteranceShortcut,
        undoShortcut: draft.undoShortcut,
        redoShortcut: draft.redoShortcut,
        exportShortcut: draft.exportShortcut,
        exportAllShortcut: draft.exportAllShortcut
    };
}

function changed(draft, baseline, field) {
    return !Object.prototype.hasOwnProperty.call(baseline, field)
            || draft[field] !== baseline[field];
}

function applySettings(draft, backend) {
    const baseline = draft.baseline || {};
    const synthesisSettings = draft.synthesisSettings || {};
    const baselineSettings = baseline.synthesisSettings || {};
    if (changed(draft, baseline, "defaultModelId")
            || changed(draft, baseline, "defaultTone")
            || changed(draft, baseline, "defaultAliasPolicy")) {
        backend.setSynthesisDefaults(draft.defaultModelId,
                                     draft.defaultTone,
                                     draft.defaultAliasPolicy);
    }
    if (changed(draft, baseline, "defaultRenderer")
            || changed(draft, baseline, "defaultResampler")
            || changed(draft, baseline, "defaultWavtool")
            || changed(draft, baseline, "defaultFlagEntries")) {
        if (backend.setRendererDefaults) {
            backend.setRendererDefaults(draft.defaultRenderer,
                                        draft.defaultResampler,
                                        draft.defaultWavtool,
                                        draft.defaultFlagEntries);
        }
    }
    if (changed(draft, baseline, "darkMode"))
        backend.setDarkMode(draft.darkMode);
    if (changed(draft, baseline, "language"))
        backend.setLanguage(draft.language);
    if (changed(draft, baseline, "ffmpegPath"))
        backend.setFfmpegPath(draft.ffmpegPath);
    if (changed(draft, baseline, "audioOutputDeviceId"))
        backend.setAudioOutputDeviceId(draft.audioOutputDeviceId);
    if (changed(draft, baseline, "closeLogOnSuccess"))
        backend.setCloseLogOnSuccess(draft.closeLogOnSuccess);
    if (changed(draft, baseline, "updateCheckEnabled"))
        backend.setUpdateCheckEnabled(draft.updateCheckEnabled);
    if (changed(draft, baseline, "preReleaseUpdateCheckEnabled"))
        backend.setPreReleaseUpdateCheckEnabled(draft.preReleaseUpdateCheckEnabled);
    if (changed(draft, baseline, "previewCacheFileCount"))
        backend.setPreviewCacheFileCount(draft.previewCacheFileCount);
    if (changed(draft, baseline, "autoPreviewEnabled"))
        backend.setAutoPreviewEnabled(draft.autoPreviewEnabled);
    if (changed(draft, baseline, "extendedDetailsVisible"))
        backend.setExtendedDetailsVisible(draft.extendedDetailsVisible);
    if (changed(draft, baseline, "tachieVisible"))
        backend.setTachieVisible(draft.tachieVisible);
    if (changed(draft, baseline, "defaultVoicebankId"))
        backend.setDefaultVoicebank(draft.defaultVoicebankId);
    if (changed(draft, baseline, "exportTextEncoding")
            || changed(draft, baseline, "exportTextWithWav")
            || changed(draft, baseline, "exportLabWithWav")) {
        backend.setExportSettings(draft.exportTextWithWav,
                                  draft.exportLabWithWav,
                                  draft.exportTextEncoding);
    }
    if (changed(draft, baseline, "exportDirectory"))
        backend.setExportDirectory(draft.exportDirectory);
    if (changed(draft, baseline, "exportOverwrite"))
        backend.setExportOverwrite(draft.exportOverwrite);
    if (changed(draft, baseline, "synthesizeShortcut")
            || changed(draft, baseline, "saveProjectShortcut")
            || changed(draft, baseline, "reloadVoicebanksShortcut")
            || changed(draft, baseline, "addUtteranceShortcut")
            || changed(draft, baseline, "removeUtteranceShortcut")
            || changed(draft, baseline, "undoShortcut")
            || changed(draft, baseline, "redoShortcut")
            || changed(draft, baseline, "exportShortcut")
            || changed(draft, baseline, "exportAllShortcut")) {
        backend.setShortcutSequences(draft.synthesizeShortcut,
                                     draft.saveProjectShortcut,
                                     draft.reloadVoicebanksShortcut,
                                     draft.addUtteranceShortcut,
                                     draft.removeUtteranceShortcut,
                                     draft.undoShortcut,
                                     draft.redoShortcut,
                                     draft.exportShortcut,
                                     draft.exportAllShortcut);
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

function loadCurrent(draft, backend, valid) {
    draft.defaultVoicebankId = valid.voicebank(backend.defaultVoicebankId);
    draft.defaultModelId = valid.model(backend.defaultModelId);
    draft.defaultAliasPolicy = backend.defaultAliasPolicy;
    draft.defaultTone = backend.defaultTone;
    draft.defaultRenderer = backend.defaultRenderer || "";
    draft.defaultResampler = backend.defaultResampler || "";
    draft.defaultWavtool = backend.defaultWavtool || "";
    draft.defaultFlagEntries = backend.defaultFlagEntries || "[]";
    draft.exportTextEncoding = backend.exportTextEncoding;
    draft.exportTextWithWav = !!backend.exportTextWithWav;
    draft.exportLabWithWav = !!backend.exportLabWithWav;
    draft.exportDirectory = backend.exportDirectory;
    draft.exportOverwrite = backend.exportOverwrite;
    draft.darkMode = backend.darkMode;
    draft.language = backend.language;
    draft.ffmpegPath = backend.ffmpegPath;
    draft.audioOutputDeviceId = backend.audioOutputDeviceId;
    draft.closeLogOnSuccess = backend.closeLogOnSuccess;
    draft.updateCheckEnabled = backend.updateCheckEnabled;
    draft.preReleaseUpdateCheckEnabled = backend.preReleaseUpdateCheckEnabled;
    draft.previewCacheFileCount = backend.previewCacheFileCount;
    draft.autoPreviewEnabled = backend.autoPreviewEnabled;
    draft.extendedDetailsVisible = backend.extendedDetailsVisible;
    draft.tachieVisible = backend.tachieVisible;
    draft.synthesizeShortcut = backend.synthesizeShortcut;
    draft.saveProjectShortcut = backend.saveProjectShortcut;
    draft.reloadVoicebanksShortcut = backend.reloadVoicebanksShortcut;
    draft.addUtteranceShortcut = backend.addUtteranceShortcut;
    draft.removeUtteranceShortcut = backend.removeUtteranceShortcut;
    draft.undoShortcut = backend.undoShortcut;
    draft.redoShortcut = backend.redoShortcut;
    draft.exportShortcut = backend.exportShortcut;
    draft.exportAllShortcut = backend.exportAllShortcut;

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

const defaults = {
    defaultVoicebankId: "",
    defaultModelId: "frame-intonation-tcn-v12",
    defaultAliasPolicy: "auto",
    defaultTone: "",
    defaultRenderer: "",
    defaultResampler: "",
    defaultWavtool: "",
    defaultFlagEntries: "[]",
    exportTextEncoding: "utf-8",
    exportTextWithWav: false,
    exportLabWithWav: false,
    exportOverwrite: false,
    darkMode: false,
    language: "auto",
    ffmpegPath: "",
    audioOutputDeviceId: "",
    closeLogOnSuccess: true,
    updateCheckEnabled: true,
    preReleaseUpdateCheckEnabled: false,
    previewCacheFileCount: 32,
    autoPreviewEnabled: true,
    extendedDetailsVisible: false,
    tachieVisible: true,
    synthesizeShortcut: "Ctrl+Enter",
    saveProjectShortcut: "Ctrl+S",
    reloadVoicebanksShortcut: "Ctrl+O",
    addUtteranceShortcut: "Ctrl+D",
    removeUtteranceShortcut: "Delete",
    undoShortcut: "Ctrl+Z",
    redoShortcut: "Ctrl+Y",
    exportShortcut: "Ctrl+E",
    exportAllShortcut: "Ctrl+Shift+E"
};

function defaultModels(backend) {
    return Array.from(backend.models || []).filter(
                model => !String(model.language || "").length || String(model.language).toLowerCase() === "ja");
}

function reset(draft, field, backend) {
    if (field === "exportDirectory") {
        draft.exportDirectory = backend && backend.defaultExportDirectory !== undefined
                ? backend.defaultExportDirectory : "";
        return;
    }
    if (backend && typeof backend.defaultSettingValue === "function") {
        const value = backend.defaultSettingValue(field);
        if (value !== undefined && value !== null) {
            if (field === "defaultModelId" && String(value) !== "none") {
                const models = backend.models || [];
                let found = !models.length;
                for (let index = 0; index < models.length; ++index) {
                    if (String(models[index].id) === String(value)) {
                        found = true;
                        break;
                    }
                }
                draft.defaultModelId = found ? String(value)
                                             : (models.length ? String(models[0].id) : "none");
            } else {
                draft[field] = value;
            }
            return;
        }
    }
    if (Object.prototype.hasOwnProperty.call(defaults, field))
        draft[field] = defaults[field];
}
