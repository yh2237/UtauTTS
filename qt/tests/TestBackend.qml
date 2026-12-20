import QtQuick

QtObject {
    property bool busy: false
    property bool darkMode: false
    property string language: "ja"
    property bool onboardingCompleted: true
    property bool updateCheckEnabled: false
    property bool autoPreviewEnabled: false
    property bool extendedDetailsVisible: false
    property bool tachieVisible: false
    property int tachieWidth: 0
    property int parameterWidth: 268
    property string audioOutputDeviceId: ""
    property string error: ""
    property var voicebanks: []
    property var models: []
    property var renderers: [{ id: "world", display_name: "UtauTTS WORLD", available: true, flags: [] }]
    property var resamplers: []
    property var wavtools: [
        { id: "convergence", display_name: "convergence", built_in: true },
        { id: "simple", display_name: "simple", built_in: true }
    ]
    property var retiredModels: ({})
    property var settingDefinitions: []
    property var synthesisSettings: ({})
    property var referenceProviders: [{id: "kokoro-en", language: "en", display_name: "Kokoro-82M"}]
    property var referenceIndexes: []
    property var referenceIndexJobs: []
    property bool referenceIndexBuilding: false
    property real referenceIndexProgress: 0
    property string defaultVoicebankId: ""
    property string defaultModelId: "none"
    property string defaultAliasPolicy: "auto"
    property string defaultTone: ""
    property string defaultRenderer: ""
    property string defaultResampler: ""
    property string defaultWavtool: ""
    property string defaultFlagEntries: "[]"
    property string exportTextEncoding: "utf-8"
    property string exportDirectory: ""
    property string defaultExportDirectory: ""
    property bool exportOverwrite: false
    property bool exportTextWithWav: false
    property bool exportLabWithWav: false
    property bool closeLogOnSuccess: true
    property bool preReleaseUpdateCheckEnabled: false
    property int previewCacheFileCount: 32
    property string ffmpegPath: ""
    property string exportShortcut: "Ctrl+E"
    property string exportAllShortcut: "Ctrl+Shift+E"
    property int defaultMoraDuration: 120
    property int defaultPauseDuration: 180
    property int defaultLeadingPreutterance: 0
    property real defaultIntonationStrength: 1
    property string synthesizeShortcut: "Ctrl+Return"
    property string saveProjectShortcut: "Ctrl+S"
    property string reloadVoicebanksShortcut: "Ctrl+R"
    property string addUtteranceShortcut: "Ctrl+Shift+N"
    property string removeUtteranceShortcut: "Delete"
    property string undoShortcut: "Ctrl+Z"
    property string redoShortcut: "Ctrl+Y"
    property var recentProjects: []

    signal projectPicked(var project)
    signal ustxExportFinished(bool success, string detail)
    signal updateDownloadProgress(real bytesReceived, real bytesTotal)
    signal updateDownloadFinished(bool success, string downloadedPath)
    signal metadataReloadStarted()
    signal metadataReloadStageChanged(string stage)
    signal referenceIndexChanged()
    signal referenceIndexJobFinished(string jobId, string voicebankName, string state, string error)
    signal metadataChanged()
    signal analysisChanged()
    signal prosodyChanged()
    signal previewReady()
    signal synthesisCanceled()
    signal audioOutputSettingsChanged()
    signal flagsParsed(string requestId, var result)
    signal savePreviewFinished(bool success, string fileName, string error)
    signal batchArchiveFinished(bool success, string fileName, string error)
    property var logLines: []
    property string logOperationKind: ""
    property string logOperationState: ""
    function defaultSaveFile(name) { return String(name || ""); }

    // asyncParseのときはWebと同じく、parseFlagsは_asyncを返し、結果は後からflagsParsedで届く。
    property bool asyncParse: false
    property var parseRequests: []
    function parseFlagsAsync(requestId, raw, renderer, resampler) {
        parseRequests = parseRequests.concat([{ id: requestId, raw: raw }]);
    }

    function parseFlags(raw, renderer, resampler) {
        if (asyncParse)
            return { _async: true };
        const s = String(raw || "").trim();
        if (!s.length)
            return { entries: [], canonical: "" };
        const entries = [];
        const re = /(Mt|Mb|Mo|ME|Mr|VO|eb|MG|MC|Mp|Ht|Ho|Hb|Hv|Hg|gw|[A-Za-z])([+-]?\d+)?/g;
        let m;
        while ((m = re.exec(s)) !== null) {
            const hasVal = m[2] !== undefined && m[2].length > 0;
            entries.push({
                key: m[1],
                value: hasVal ? parseInt(m[2], 10) : 0,
                raw_value: hasVal ? m[2] : "",
                has_value: hasVal
            });
        }
        return { entries: entries, canonical: s };
    }

    property var openedToolDirectories: []
    property int rendererReloads: 0
    function openToolDirectory(name) { openedToolDirectories = openedToolDirectories.concat([name]); return true; }
    function reloadRenderers() { ++rendererReloads; metadataChanged(); }
    function setTachieVisible(value) { tachieVisible = value; }
    function setOnboardingCompleted(value) { onboardingCompleted = value; }
    property bool nativeAboutResult: false
    function showNativeAboutDialog() { return nativeAboutResult; }
    function setDarkMode(value) { darkMode = value; }
    function setLanguage(value) { language = value; }
    function setFfmpegPath(value) { ffmpegPath = value; }
    function setAudioOutputDeviceId(value) { audioOutputDeviceId = value; }
    function setCloseLogOnSuccess(value) { closeLogOnSuccess = value; }
    function setUpdateCheckEnabled(value) { updateCheckEnabled = value; }
    function setPreReleaseUpdateCheckEnabled(value) { preReleaseUpdateCheckEnabled = value; }
    function setPreviewCacheFileCount(value) { previewCacheFileCount = value; }
    function setAutoPreviewEnabled(value) { autoPreviewEnabled = value; }
    function setExtendedDetailsVisible(value) { extendedDetailsVisible = value; }
    function setDefaultVoicebank(value) { defaultVoicebankId = value; }
    function setExportTextEncoding(value) { exportTextEncoding = value; }
    function setExportDirectory(value) { exportDirectory = value; }
    function setExportOverwrite(value) { exportOverwrite = value; }
    function setExportSettings(writeText, writeLab, encoding) {
        exportTextWithWav = writeText;
        exportLabWithWav = writeLab;
        exportTextEncoding = encoding;
    }
    function setSynthesisDefaults(modelId, tone, aliasPolicy) {
        defaultModelId = modelId;
        defaultTone = tone;
        defaultAliasPolicy = aliasPolicy;
    }
    function setRendererDefaults(renderer, resampler, wavtool, flags) {
        defaultRenderer = renderer;
        defaultResampler = resampler;
        defaultWavtool = wavtool;
        defaultFlagEntries = flags;
    }
    function setShortcutSequences(synthesize, saveProject, reloadVoicebanks, addUtterance,
                                 removeUtterance, undo, redo, exportShortcut,
                                 exportAllShortcut) {
        synthesizeShortcut = synthesize;
        saveProjectShortcut = saveProject;
        reloadVoicebanksShortcut = reloadVoicebanks;
        addUtteranceShortcut = addUtterance;
        removeUtteranceShortcut = removeUtterance;
        undoShortcut = undo;
        redoShortcut = redo;
        this.exportShortcut = exportShortcut;
        this.exportAllShortcut = exportAllShortcut;
    }
    function synthesisSetting(id, fallback) {
        return Object.prototype.hasOwnProperty.call(synthesisSettings, id)
                ? synthesisSettings[id] : fallback;
    }
    function setSynthesisSetting(id, value) {
        const next = Object.assign({}, synthesisSettings);
        next[String(id)] = value;
        synthesisSettings = next;
    }
    function refreshReferenceIndexes() {}
    function audioOutputDeviceKey(id) { return String(id || ""); }

    property var savedPreviews: []
    function savePreview(destination, withSidecars) {
        savedPreviews = savedPreviews.concat([{ destination: String(destination || ""),
                                                withSidecars: withSidecars === true }]);
        return true;
    }
    property var batchArchiveFiles: []
    function beginBatchArchive(fileName) {
        batchArchiveFiles = [];
        return true;
    }
    function addPreviewToBatchArchive(fileName, withSidecars) {
        batchArchiveFiles = batchArchiveFiles.concat([{ name: String(fileName || ""),
                                                         withSidecars: withSidecars === true }]);
        return true;
    }
    function finishBatchArchive() { return true; }
    function cancelBatchArchive() { batchArchiveFiles = []; }
    function rememberRecentProject(source) {
        const path = String(source || "");
        if (path.length && recentProjects.indexOf(path) < 0)
            recentProjects = [path].concat(recentProjects);
    }
    function clearRecentProjects() { recentProjects = []; }

    function defaultSettingValue(field) {
        const values = {
            darkMode: false, language: "auto", closeLogOnSuccess: true,
            updateCheckEnabled: true, preReleaseUpdateCheckEnabled: false,
            previewCacheFileCount: 32, autoPreviewEnabled: true,
            extendedDetailsVisible: false, tachieVisible: true,
            ffmpegPath: "", audioOutputDeviceId: "",
            defaultVoicebankId: "", defaultModelId: "frame-intonation-tcn-v12",
            defaultTone: "", defaultAliasPolicy: "auto", defaultRenderer: "",
            defaultResampler: "", defaultWavtool: "", defaultFlagEntries: "[]",
            exportTextEncoding: "utf-8", exportDirectory: defaultExportDirectory,
            exportOverwrite: false, exportTextWithWav: false, exportLabWithWav: false,
            synthesizeShortcut: "Ctrl+Enter", saveProjectShortcut: "Ctrl+S",
            reloadVoicebanksShortcut: "Ctrl+O", addUtteranceShortcut: "Ctrl+D",
            removeUtteranceShortcut: "Delete", undoShortcut: "Ctrl+Z",
            redoShortcut: "Ctrl+Y", exportShortcut: "Ctrl+E",
            exportAllShortcut: "Ctrl+Shift+E"
        };
        return values[field];
    }

    function languageCodes() { return ["ja"]; }
    function languageDisplayName(code) { return code; }
    function resolvedLanguage() { return "ja"; }
    function dictionaryFingerprint() { return ""; }
    function loadLanguageFile(code) {
        return JSON.stringify({
            "main.ustxExportSuccess": "USTX exported.\n{0}",
            "main.ustxExportFailed": "Failed to export USTX.\n{0}"
        });
    }
    function clearError() { error = ""; }
    function cancelReferenceIndex(jobId) {}
    function analyzeSpeech() {}
    function predictProsody() {}
    property var synthesisRequests: []
    function synthesize(request) { synthesisRequests = synthesisRequests.concat([request]); }
    function localFileUrl(path) { return path; }
    function localFilePath(url) { return String(url || "").replace(/^file:\/\/\/([A-Za-z]:)/, "$1").replace(/^file:\/\//, ""); }
}
