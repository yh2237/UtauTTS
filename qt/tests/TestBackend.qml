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
    property var referenceProviders: []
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
    signal updateDownloadFinished(bool success, string localZip)
    signal metadataReloadStarted()
    signal metadataReloadStageChanged(string stage)
    signal referenceIndexChanged()
    signal metadataChanged()
    signal analysisChanged()
    signal prosodyChanged()
    signal previewReady()
    signal synthesisCanceled()
    signal audioOutputSettingsChanged()
    signal flagsParsed(string requestId, var result)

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
