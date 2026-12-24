pragma ComponentBehavior: Bound

import QtQuick
import "UnitOverrides.js" as UnitOverrides
import "EditorValues.js" as EditorValues
import "QmlCore.js" as QmlCore
import "ProjectIO.js" as ProjectIO
import "SynthesisRequest.js" as SynthesisRequest
import "SettingsIO.js" as SettingsIO
import "UtteranceCore.js" as UtteranceCore
import "HistoryCore.js" as HistoryCore
import "IntonationLab.js" as IntonationLab
import "SelfTest.js" as SelfTest
import "UpdateCheck.js" as UpdateCheck
import "UtteranceEdit.js" as UtteranceEdit
import "ProjectFlow.js" as ProjectFlow
import "SynthesisFlow.js" as SynthesisFlow
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0
import UtauTTS.Media

ApplicationWindow {
    id: window
    required property var injectedBackend
    required property var injectedLegalDocuments
    required property string injectedAppName
    required property url injectedRepositoryUrl
    required property bool injectedSelfTest
    required property bool injectedIntonationLab
    required property string injectedIntonationLabExamples
    width: 1240
    height: 850
    minimumWidth: Platform.isWeb || Platform.isMobile ? 0 : 880
    minimumHeight: Platform.isWeb || Platform.isMobile ? 0 : 600
    visible: !injectedSelfTest
    title: intonationLab ? "UtauTTS Intonation Lab"
                         : (projectDirty ? "*" : "") + projectNameWithoutSuffix() + " - " + injectedAppName
    color: palette.window
    palette: Palette {
        window: Theme.window
        base: Theme.view
        alternateBase: Theme.viewAlternate
        highlightedText: Theme.selectionText
        placeholderText: Theme.placeholderText
        mid: Theme.border
        light: Theme.light
        midlight: Theme.midlight
        dark: Theme.shade
        shadow: Theme.shadow
        toolTipBase: Theme.toolTipBase
        toolTipText: Theme.toolTipText
        // 最上位の色は全ての群に入り、disabled との評価順で上書きし合うため、群ごとに書く。
        active.windowText: Theme.windowText
        active.text: Theme.viewText
        active.buttonText: Theme.buttonText
        inactive.windowText: Theme.windowText
        inactive.text: Theme.viewText
        inactive.buttonText: Theme.buttonText
        active.button: Theme.button
        inactive.button: Theme.button
        active.highlight: Theme.selection
        inactive.highlight: Theme.selection
        disabled.windowText: Theme.disabledText
        disabled.text: Theme.disabledText
        disabled.buttonText: Theme.disabledText
        disabled.button: Theme.disabledButton
        disabled.highlight: Theme.selectionDisabled
    }
    Binding {
        target: Theme
        property: "dark"
        value: window.darkMode
    }

    readonly property url repositoryUrl: injectedRepositoryUrl
    readonly property var appBackend: injectedBackend
    readonly property bool darkMode: appBackend.darkMode
    readonly property bool intonationLab: injectedIntonationLab
    readonly property bool mobileLayout: Platform.isMobile && !window.intonationLab
    onWidthChanged: Platform.updateViewportWidth(width)
    onMobileLayoutChanged: {
        if (!mobileLayout && window.showOnboarding && onboardingWindowLoader)
            onboardingWindowLoader.active = true;
        if (mobileLayout && window.menuBar) {
            for (const menu of window.menuBar.menus)
                menu.close();
        }
        if (mobileLayout && synthesisLogWindowLoader.item)
            synthesisLogWindowLoader.item.close();
    }
    readonly property bool showOnboarding: !window.injectedSelfTest && !window.intonationLab
                                             && !window.appBackend.onboardingCompleted
    readonly property var licenseDocuments: injectedLegalDocuments
    readonly property real defaultIntonationStrength: appBackend.defaultIntonationStrength
    readonly property real maxIntonationStrength: 8.0
    readonly property string defaultLanguage: core.defaultLanguage
    readonly property string waveformMethod: core.waveformMethod
    readonly property string referenceMethod: core.referenceMethod
    readonly property string projectDisplayName: {
        const name = window.projectFileName(window.displayPath(window.projectFile));
        return name.length ? name : window.translator.tr("main.untitled") + ".utautts";
    }

    property var translator: translatorInstance
    property string updateAvailableVersion: ""
    property string updateReleaseNotes: ""
    property url updateReleaseUrl: ""
    property url updateDownloadUrl: ""
    property bool updateAvailablePreRelease: false
    property double updateDownloadReceived: 0
    property double updateDownloadTotal: 0
    property bool updateSuppressVersion: false
    property bool metadataReloadActive: false
    property string metadataReloadStage: "voicebanks"
    property int flagRevision: 0
    // 索引の作成中ダイアログは、作成が始まったときだけ開く。閉じたあとは開き直さない。
    property bool referenceIndexDialogShown: false
    property var synthesisUnits: []
    property var synthesisWaveformMin: []
    property var synthesisWaveformMax: []
    property var synthesisPitchBase: null
    property real synthesisDurationMs: 0
    property real synthesisLeadingMarginMs: 0
    property string synthesisViewUtteranceId: ""
    property int synthesisViewRevision: -1
    property bool synthesisViewStale: false
    property bool autoplayPreview: true
    property bool autoPreviewPending: false

    Timer {
        id: autoPreviewTimer
        interval: 260
        repeat: false
        onTriggered: window.refreshPreview()
    }

    Timer {
        id: textAnalysisTimer
        interval: 350
        repeat: false
        property string utteranceId: ""
        onTriggered: {
            const currentIndex = window.utteranceIndex(utteranceId);
            if (currentIndex < 0)
                return;
            if (!utterances.get(currentIndex).content.trim()) {
                window.appBackend.clearError();
                return;
            }
            if (window.appBackend.busy) {
                restart();
                return;
            }
            window.analyzeUtterance(currentIndex);
        }
    }

    Timer {
        id: intonationLabPrepareTimer
        interval: 100
        repeat: false
        onTriggered: {
            if (!window.intonationLab || window.intonationLabPendingIndex < 0)
                return;
            if (window.appBackend.busy || !window.metadataInitialized) {
                intonationLabPrepareTimer.restart();
                return;
            }
            const index = window.intonationLabPendingIndex;
            window.intonationLabPendingIndex = -1;
            window.prepareIntonationLabEntry(index);
        }
    }

    Timer {
        id: timingProsodyTimer
        interval: 120
        repeat: false
        property string utteranceId: ""
        onTriggered: {
            const index = window.utteranceIndex(utteranceId);
            if (index === window.selectedIndex)
                window.requestProsodyPreview(index);
        }
    }

    Timer {
        id: prosodyPreviewTimer
        interval: 90
        repeat: false
        onTriggered: window.flushProsodyPreviewRequest()
    }

    property alias utterancesModel: utterances
    property alias playerMedia: player
    readonly property var settingsWindowRef: settingsWindowLoader.item
    readonly property bool settingsWindowVisible: settingsWindowRef !== null && settingsWindowRef.visible

    Translator {
        id: translatorInstance
        backend: window.appBackend
    }

    AppCore {
        id: core
        backend: window.appBackend
        translator: window.translator
    }

    property int selectedIndex: 0
    property int nextUtteranceId: 1
    property int draggedUtteranceIndex: -1
    property string audioUtteranceId: ""
    property int audioRevision: -1
    property string pendingUtteranceId: ""
    property int pendingRevision: -1
    property string pendingProsodyRequestId: ""
    property bool pendingProsodyInFlight: false
    property string pendingProsodyUtteranceId: ""
    property int pendingProsodyRevision: -1
    property int pendingProsodyPreviewIndex: -1
    property bool pendingProsodyPreviewRefresh: false
    property var pendingAnalysisById: ({})
    property bool saveRequestPending: false
    property bool saveWithSidecars: false
    property bool saveToExportDirectory: false
    property bool saveAllWithSidecars: false
    property bool webSavePending: false
    property string webSaveName: ""
    property bool batchExportWithSidecars: false
    property bool batchArchiveWaiting: false
    property bool playbackRequested: false
    property string playbackError: ""
    // 窓の中央に文字だけで出す短い通知。書き出しの結果とエラーに使う。
    property string statusNotice: ""
    onPlaybackErrorChanged: {
        if (playbackError.length)
            showStatusNotice(playbackError);
    }
    property bool batchExportActive: false
    property string batchAnalysisUtteranceId: ""
    property int batchExportIndex: -1
    property int batchExportOriginalIndex: 0
    property int batchExportCompleted: 0
    property string batchExportMode: ""
    property var batchExportQueue: []
    property bool batchExportCancelRequested: false
    // Web版の一括書き出しをZIPにまとめているか。デスクトップでは常にfalse。
    property bool batchArchiveActive: false
    property url batchExportDirectory
    // 書き出し先への一括書き出しで、ファイル名ごとに使った数。
    property var batchExportNameCounts: ({})
    property var dragExportFiles: []
    property bool dragExportSelectedOnly: false
    property int dragExportFrameRate: 60
    property bool dragExportReady: false
    property bool playbackQueueActive: false
    property var playbackQueue: []
    property int playbackQueueIndex: -1
    property bool projectDirty: false
    property url projectFile
    property var undoStack: []
    property var redoStack: []
    property string historyMergeKey: ""
    property bool historyRestoring: false
    property string historyGroupKey: ""
    property bool historyGroupStarted: false
    property string savedProjectFingerprint: ""
    readonly property bool canUndo: undoStack.length > 0
    readonly property bool canRedo: redoStack.length > 0
    property bool metadataInitialized: false
    property bool closeAfterProjectSave: false
    property bool loadAfterProjectSave: false
    property url pendingProjectSource
    property var pendingProjectData: null
    property bool pendingNewProject: false
    property bool audioOutputDeviceChosen: false
    property bool closeBypass: false
    property bool intonationLabInitialized: false
    property string intonationLabStatus: ""
    property int intonationLabPendingIndex: -1

    function audioOutputDeviceKey(device) {
        return SettingsIO.audioOutputDeviceKey(window.appBackend, device);
    }

    function applyAudioOutputDevice() {
        const requested = String(window.appBackend.audioOutputDeviceId || "");
        // 既定の出力先のままなら、時間のかかる出力先の一覧を読まない。
        if (!requested.length && !window.audioOutputDeviceChosen)
            return;
        window.audioOutputDeviceChosen = requested.length > 0;
        const devices = mediaDevices.audioOutputs || [];
        let selected = mediaDevices.defaultAudioOutput;
        if (requested.length) {
            for (let index = 0; index < devices.length; ++index) {
                if (window.audioOutputDeviceKey(devices[index]) === requested) {
                    selected = devices[index];
                    break;
                }
            }
        }
        if (selected !== undefined && selected !== null)
            previewAudioOutput.device = selected;
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.synthesizeShortcut)
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
                 && utterances.count > 0 && window.current().reading.length > 0
        onActivated: window.synthesizeCurrent()
    }



    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.exportShortcut)
        enabled: Platform.hasNativeFileDialog && !window.settingsWindowVisible && !window.appBackend.busy
                 && !window.batchExportActive && utterances.count > 0 && window.current().reading.length > 0
        onActivated: window.exportCurrentAudio()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.exportAllShortcut)
        enabled: Platform.hasNativeFileDialog && !window.settingsWindowVisible && !window.appBackend.busy
                 && !window.batchExportActive && window.hasPlayableTextFrom(0)
        onActivated: window.exportAllAudio()
    }

    Shortcut {
        sequence: StandardKey.New
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
        onActivated: window.requestNewProject()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.saveProjectShortcut)
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
        onActivated: window.saveCurrentProject()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.reloadVoicebanksShortcut)
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
        onActivated: window.reloadVoicebanks()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.addUtteranceShortcut)
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
                 && !window.playbackQueueActive
        onActivated: window.addUtterance()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.removeUtteranceShortcut)
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
                 && !window.playbackQueueActive
                 && utterances.count > 0
        onActivated: window.removeUtterance()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.undoShortcut)
        context: Qt.ApplicationShortcut
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
                 && !window.playbackQueueActive
        onActivated: window.undo()
        onActivatedAmbiguously: window.undo()
    }

    Shortcut {
        sequence: window.qtShortcutSequence(window.appBackend.redoShortcut)
        context: Qt.ApplicationShortcut
        enabled: !window.settingsWindowVisible && !window.appBackend.busy && !window.batchExportActive
                 && !window.playbackQueueActive
        onActivated: window.redo()
        onActivatedAmbiguously: window.redo()
    }

    ListModel {
        id: utterances
    }

    Timer {
        id: analyzeTimer
        interval: 180
        onTriggered: {
            if (utterances.count && window.current().content.trim()) {
                if (window.appBackend.busy) {
                    analyzeTimer.restart();
                    return;
                }
                const item = window.current();
                window.analyzeUtterance(window.selectedIndex);
            }
        }
    }

    MediaDevices {
        id: mediaDevices
    }

    AudioOutput {
        id: previewAudioOutput
        volume: 1.0
        muted: false
    }

    MediaPlayer {
        id: player
        audioOutput: previewAudioOutput
        onMediaStatusChanged: {
            if (window.playbackRequested && (mediaStatus === MediaPlayer.LoadedMedia || mediaStatus === MediaPlayer.BufferedMedia)) {
                window.playbackRequested = false;
                play();
            } else if (window.playbackQueueActive && mediaStatus === MediaPlayer.EndOfMedia) {
                ++window.playbackQueueIndex;
                window.playNextPlaybackItem();
            }
        }
        onErrorOccurred: (error, errorString) => {
            window.playbackRequested = false;
            window.playbackError = errorString;
        }
    }

    MainDialogs { id: dialogs; objectName: "mainDialogs"; host: window }
    Loader {
        id: dragTargetWindowLoader
        active: Platform.hasNativeFileDialog
        sourceComponent: DragSourceWindow {
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            files: window.dragExportFiles
            exportDirectory: window.batchExportDirectory
            ready: window.dragExportReady
            onDragError: window.showLogWindow(true)
        }
    }

    Loader {
        id: synthesisLogWindowLoader
        active: false
        sourceComponent: SynthesisLogWindow {
            hostWindow: window
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            onClosed: {
                if (Platform.isWeb)
                    synthesisLogWindowLoader.active = false;
            }
        }
        onLoaded: {
            if (item)
                window.showAuxiliaryWindow(item);
        }
    }

    Loader {
        id: settingsWindowLoader
        active: false
        sourceComponent: SettingsWindow {
            hostWindow: window
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            audioOutputDevices: mediaDevices.audioOutputs
            onApplyRequested: closeAfter => window.saveSettings(closeAfter)
            onClosed: window.settingsWindowClosed()
        }
        onLoaded: {
            if (item) {
                item.loadCurrent();
                window.showAuxiliaryWindow(item);
            }
        }
    }

    Loader {
        id: dictionaryWindowLoader
        active: false
        sourceComponent: DictionaryWindow {
            hostWindow: window
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            onClosed: {
                if (Platform.isWeb)
                    dictionaryWindowLoader.active = false;
            }
        }
        onLoaded: {
            if (item) {
                item.loadCurrent();
                window.showAuxiliaryWindow(item);
            }
        }
    }

    Loader {
        id: licenseWindowLoader
        active: false
        sourceComponent: LicenseWindow {
            hostWindow: window
            hostPalette: window.palette
            translator: window.translator
            documents: window.licenseDocuments
            onClosed: {
                if (Platform.isWeb)
                    licenseWindowLoader.active = false;
            }
        }
        onLoaded: {
            if (item)
                window.showAuxiliaryWindow(item);
        }
    }

    Loader {
        id: voicebankDetailsWindowLoader
        active: false
        sourceComponent: VoicebankDetailsWindow {
            hostWindow: window
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            onClosed: {
                if (Platform.isWeb)
                    voicebankDetailsWindowLoader.active = false;
            }
        }
        onLoaded: {
            if (item) {
                item.currentIndex = Math.max(0, Math.min(item.currentIndex,
                                                          window.appBackend.voicebanks.length - 1));
                window.showAuxiliaryWindow(item);
            }
        }
    }

    Loader {
        id: onboardingWindowLoader
        active: Platform.isDesktop
        sourceComponent: OnboardingWindow {
            hostWindow: window
            hostPalette: window.palette
            backend: window.appBackend
            translator: window.translator
            visible: window.showOnboarding && !window.mobileLayout
        }
    }

    Timer {
        id: historyMergeTimer
        interval: 700
        onTriggered: window.historyMergeKey = ""
    }

    Connections {
        target: window.appBackend

        function onBusyChanged() {
            if (!window.appBackend.busy) {
                // 完了通知を反映してから、保留中の編集を処理する。
                Qt.callLater(function() {
                    if (window.autoPreviewPending && !autoPreviewTimer.running)
                        window.refreshPreview();
                    if (!prosodyPreviewTimer.running)
                        window.flushProsodyPreviewRequest();
                });
            }
        }

        function onProjectPicked(project) {
            window.requestPickedProject(project);
        }

        function onLanguageChanged() {
            window.translator.load(window.appBackend.resolvedLanguage());
        }

        function onUstxExportFinished(success, detail) {
            window.showStatusNotice(window.translator.tr(
                    success ? "main.ustxExportSuccess" : "main.ustxExportFailed",
                    success ? window.projectFileName(detail) : detail));
        }

        function onUpdateDownloadProgress(bytesReceived, bytesTotal) {
            window.updateDownloadReceived = bytesReceived;
            window.updateDownloadTotal = bytesTotal;
        }

        function onUpdateDownloadFinished(success, downloadedPath) {
            dialogs.updateProgressDialog.close();
            if (success && downloadedPath.length
                    && window.appBackend.installUpdate(downloadedPath, window.updateAvailableVersion))
                Qt.quit();
        }

        function onMetadataReloadStarted() {
            window.metadataReloadActive = true;
            window.metadataReloadStage = "voicebanks";
            dialogs.metadataReloadDialog.open();
        }

        function onMetadataReloadStageChanged(stage) {
            window.metadataReloadStage = stage;
        }

        function onMetadataChanged() {
            if (window.metadataReloadActive) {
                window.metadataReloadActive = false;
                dialogs.metadataReloadDialog.close();
            }
            const suppressDirty = !window.metadataInitialized;
            window.assignDefaultVoicebank(suppressDirty);
            window.assignDefaultSynthesisSettings(suppressDirty);
            window.metadataInitialized = true;
            if (suppressDirty)
                window.resetHistory(window.projectDirty);
            if (window.intonationLab && !window.intonationLabInitialized)
                Qt.callLater(window.initializeIntonationLab);
        }

        function onReferenceIndexJobFinished(jobId, voicebankName, state, error) {
            if (state === "ready") {
                window.showStatusNotice(window.translator.tr("log.referenceIndex.completed"));
                return;
            }
            if (state === "canceled" || state === "failed") {
                window.showStatusNotice(window.translator.tr(
                    state === "canceled" ? "log.referenceIndex.canceled" : "log.referenceIndex.failed"));
            }
        }

        function onReferenceIndexChanged() {
            if (window.appBackend.referenceIndexBuilding) {
                window.showReferenceIndexDialog();
                return;
            }
            window.referenceIndexDialogShown = false;
            if (!window.metadataReloadActive && window.metadataReloadStage === "referenceIndex")
                dialogs.metadataReloadDialog.close();
        }

        function onAnalysisChanged() {
            const requestId = window.appBackend.analysisRequestId;
            const sourceText = window.appBackend.analysisSourceText;
            const index = window.utteranceIndex(requestId);
            if (index < 0)
                return;
            const item = utterances.get(index);
            if (item.content !== sourceText)
                return;
            const expected = (window.pendingAnalysisById || {})[requestId];
            if (expected) {
                const remaining = Object.assign({}, window.pendingAnalysisById);
                delete remaining[requestId];
                window.pendingAnalysisById = remaining;
                if (expected.invalidated
                        || QmlCore.normalizeLanguage(item.language) !== expected.language
                        || window.resolvedPhonemizer(item.language, item.phonemizer, item.voicebankId) !== expected.phonemizer
                        || String(item.voicebankId || "") !== expected.voicebankId)
                    return;
            }
            const analysis = JSON.parse(window.appBackend.analysisJson);
            const pronunciationChanged = window.applyPronunciation(index, analysis.reading,
                                                                   window.copySequence(analysis.morae));
            if (window.batchExportActive && requestId === window.batchAnalysisUtteranceId) {
                window.batchAnalysisUtteranceId = "";
                if (!analysis.reading) {
                    window.playbackError = window.translator.tr("main.batchExport.readingEmpty");
                    window.finishBatchExport(false);
                    return;
                }
                Qt.callLater(window.synthesizeBatchItem);
                return;
            }
            if (!window.batchExportActive && index === window.selectedIndex
                    && (pronunciationChanged
                        || !window.automaticProsodyReady(utterances.get(index))))
                window.requestProsodyPreview(index);
        }

        function onProsodyChanged() {
            UtteranceCore.handleProsodyChanged(window.utteranceCoreContext);
        }

        function onPreviewReady() {
            UtteranceCore.handlePreviewReady(window.utteranceCoreContext);
        }

        function onSynthesisCanceled() {
            window.autoplayPreview = false;
            window.saveRequestPending = false;
            window.stopPlaybackQueue();
        }

        function onErrorChanged() {
            if (window.appBackend.error.length) {
                window.showStatusNotice(window.appBackend.error);
                window.pendingProsodyInFlight = false;
                window.pendingProsodyUtteranceId = "";
                if (!window.metadataReloadActive && window.metadataReloadStage === "referenceIndex") {
                    window.referenceIndexDialogShown = false;
                    dialogs.metadataReloadDialog.close();
                }
            }
            if (window.metadataReloadActive && window.appBackend.error.length) {
                window.metadataReloadActive = false;
                dialogs.metadataReloadDialog.close();
            }
            if (window.batchExportActive && !window.appBackend.busy
                    && (window.pendingUtteranceId.length || window.batchAnalysisUtteranceId.length)
                    && window.appBackend.error.length)
                window.finishBatchExport(false);
            else if (window.playbackQueueActive && window.pendingUtteranceId.length && window.appBackend.error.length)
                window.stopPlaybackQueue();
            else if (window.saveRequestPending && window.pendingUtteranceId.length && window.appBackend.error.length) {
                window.saveRequestPending = false;
                window.pendingUtteranceId = "";
                window.pendingRevision = -1;
            }
        }

        function onAudioOutputSettingsChanged() {
            window.applyAudioOutputDevice();
        }

        function onSavePreviewFinished(success, fileName, error) {
            SynthesisFlow.handleSavePreviewFinished(window.synthesisContext, success, fileName, error);
        }

        function onBatchArchiveFinished(success, fileName, error) {
            SynthesisFlow.handleBatchArchiveFinished(window.synthesisContext, success, fileName, error);
        }
    }

    Connections {
        target: mediaDevices
        function onAudioOutputsChanged() {
            window.applyAudioOutputDevice();
        }
    }

    // 通信の初期化で最初の画面が遅れないよう、更新の確認は起動の後に行う。
    Timer {
        id: updateCheckTimer
        interval: 3000
        onTriggered: UpdateCheck.check(window, dialogs, Qt)
    }

    Component.onCompleted: {
        Platform.updateViewportWidth(width);
        if (!window.mobileLayout && window.showOnboarding)
            onboardingWindowLoader.active = true;
        window.translator.load(window.appBackend.resolvedLanguage());
        window.applyAudioOutputDevice();
        if (window.intonationLab)
            Qt.callLater(window.initializeIntonationLab);
        else
            addUtterance(false);
        window.resetHistory(false);
        if (!window.injectedSelfTest && Platform.supportsUpdateCheck
                && window.appBackend.updateCheckEnabled)
            updateCheckTimer.start();
    }

    onClosing: close => {
        if (window.closeBypass) {
            window.closeBypass = false;
            return;
        }
        if (!window.projectDirty && !window.appBackend.busy && !window.batchExportActive)
            return;
        close.accepted = false;
        dialogs.closeWarningDialog.open();
    }

    menuBar: MainMenuBar {
        objectName: "mainMenuBar"
        host: window
    }

    header: ToolBar {
        visible: window.intonationLab || window.mobileLayout
        contentHeight: Theme.touchTarget
        background: Rectangle {
            color: Theme.window
            Rectangle {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: 1
                color: Theme.frameLine
            }
        }

        RowLayout {
            id: mobileToolRow
            anchors.fill: parent
            anchors.leftMargin: Theme.spacingSmall
            anchors.rightMargin: Theme.spacingSmall
            visible: window.mobileLayout
            spacing: Theme.spacingXSmall
            IconButton {
                glyph: "\ue5d2"
                glyphSize: Theme.icon
                Layout.preferredWidth: Theme.mobileControlHeight
                Layout.preferredHeight: Theme.mobileControlHeight
                onClicked: mobileChromeLoader.item.openMenu()
            }
            Label {
                Layout.fillWidth: true
                Layout.leftMargin: Theme.spacingSmall
                text: (window.projectDirty ? "*" : "") + window.projectDisplayName
                font.pixelSize: Theme.fontMobileBody
                elide: Text.ElideRight
            }
            Repeater {
                model: [
                    { icon: "\ue166", tip: "menu.edit.undo", redo: false },
                    { icon: "\ue15a", tip: "menu.edit.redo", redo: true }
                ]
                delegate: IconButton {
                    id: historyButton
                    required property var modelData
                    Layout.preferredWidth: Theme.mobileControlHeight
                    Layout.preferredHeight: Theme.mobileControlHeight
                    enabled: (historyButton.modelData.redo ? window.canRedo : window.canUndo)
                             && !window.appBackend.busy && !window.batchExportActive && !window.playbackQueueActive
                    glyph: historyButton.modelData.icon
                    glyphSize: Theme.icon
                    Accessible.name: window.translator.tr(historyButton.modelData.tip)
                    onClicked: historyButton.modelData.redo ? window.redo() : window.undo()
                }
            }
        }

        RowLayout {
            visible: window.intonationLab
            anchors.fill: parent
            anchors.leftMargin: Theme.spacingLarge
            anchors.rightMargin: Theme.spacingLarge
            spacing: Theme.spacing

            Label {
                text: "イントネーション調整"
                font.bold: true
            }
            Label {
                text: {
                    let completed = 0;
                    for (let index = 0; index < window.utterancesModel.count; ++index) {
                        if (window.utterancesModel.get(index).trainingAccepted)
                            ++completed;
                    }
                    return completed + " / " + window.utterancesModel.count;
                }
                color: Theme.inactiveText
            }
            Item { Layout.fillWidth: true }
            Label {
                Layout.maximumWidth: 360
                visible: text.length > 0
                text: window.intonationLabStatus
                color: window.appBackend.error.length ? Theme.negative : Theme.inactiveText
                elide: Text.ElideRight
            }
            Button {
                text: "完了して次へ"
                enabled: !window.appBackend.busy && window.utterancesModel.count > 0
                         && window.current().reading.length > 0
                onClicked: window.completeIntonationLabEntry()
            }
        }
    }

    EditorContent {
        id: editorContent
        window: window
        anchors.fill: parent
        anchors.topMargin: -1
    }

    Loader {
        id: mobileChromeLoader
        anchors.fill: parent
        active: window.mobileLayout
        sourceComponent: MobileChrome {
            objectName: "mobileChrome"
            window: window
            audioOutputDevices: mediaDevices.audioOutputs
        }
    }

    Label {
        id: statusNoticeLabel
        anchors.centerIn: parent
        width: Math.min(implicitWidth, parent.width - Theme.spacingXLarge * 2)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        maximumLineCount: 4
        elide: Text.ElideRight
        text: window.statusNotice
        opacity: 0
        visible: opacity > 0
    }

    SequentialAnimation {
        id: statusNoticeAnimation
        PropertyAction { target: statusNoticeLabel; property: "opacity"; value: 1 }
        // 長いエラーも読み切れるよう、文字数に応じて最長6秒まで残す。
        PauseAnimation { duration: Math.min(6000, Math.max(2000, window.statusNotice.length * 60)) }
        NumberAnimation { target: statusNoticeLabel; property: "opacity"; to: 0; duration: 400 }
        ScriptAction { script: window.statusNotice = "" }
    }

    function current() {
        return QmlCore.currentUtterance(utterances, selectedIndex);
    }

    function synthesisSettingContext() {
        return SynthesisRequest.settingContext(window);
    }

    function addSynthesisSettings(request) {
        return SynthesisRequest.addSettings(request, window);
    }

    function qtShortcutSequence(sequence) {
        const parts = String(sequence || "").split("+");
        if (parts.length && parts[parts.length - 1] === "Enter")
            parts[parts.length - 1] = "Return";
        return parts.join("+");
    }

    function projectFileName(path) {
        return ProjectIO.fileName(path);
    }

    function recentProjectLabel(path) {
        return ProjectIO.fileName(path);
    }

    function displayPath(value) {
        return ProjectIO.displayPath(value);
    }

    function loadRecentProject(path) {
        const normalized = String(path || "").replace(/\\/g, "/");
        if (!normalized.length)
            return;
        const encoded = normalized.split("/").map(segment => encodeURIComponent(segment)).join("/");
        const url = normalized.startsWith("/") ? "file://" + encoded : "file:///" + encoded;
        window.requestProjectLoad(url);
    }

    function showVoicebankDetails() {
        if (!window.appBackend.voicebanks.length)
            return;
        if (voicebankDetailsWindowLoader.item) {
            const details = voicebankDetailsWindowLoader.item;
            details.currentIndex = Math.max(0, Math.min(details.currentIndex,
                                                        window.appBackend.voicebanks.length - 1));
            window.showAuxiliaryWindow(details);
        } else {
            voicebankDetailsWindowLoader.active = true;
        }
    }

    function openLicense() {
        if (licenseWindowLoader.item)
            window.showAuxiliaryWindow(licenseWindowLoader.item);
        else
            licenseWindowLoader.active = true;
    }

    function showAbout() {
        if (!window.appBackend.showNativeAboutDialog())
            dialogs.aboutDialog.open();
    }

    function addVoicebanks() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (Platform.hasNativeFileDialog)
            dialogs.voicebankAddDialog.open();
        else
            window.appBackend.beginAddVoicebanks();
    }

    function applySettingsDraft(draft) {
        if (!draft)
            return false;
        if (SettingsIO.shortcutConflict([
                draft.synthesizeShortcut,
                draft.saveProjectShortcut,
                draft.reloadVoicebanksShortcut,
                draft.addUtteranceShortcut,
                draft.removeUtteranceShortcut,
                draft.undoShortcut,
                draft.redoShortcut,
                draft.exportShortcut,
                draft.exportAllShortcut
            ], shortcut => window.qtShortcutSequence(shortcut).toLowerCase())) {
            dialogs.shortcutConflictDialog.open();
            return false;
        }
        SettingsIO.applySettings(draft, window.appBackend);
        return true;
    }

    function applySettingsFrom(view) {
        if (!view || !view.draft)
            return false;
        return window.applySettingsDraft(view.draft);
    }

    function saveSettings(closeAfter) {
        if (!window.applySettingsFrom(settingsWindowRef.view))
            return;
        if (closeAfter) {
            Qt.callLater(() => {
                const settingsWindow = window.settingsWindowRef;
                if (settingsWindow && settingsWindow.visible) {
                    settingsWindow.close();
                    settingsWindow.visible = false;
                }
            });
        }
    }

    function showAuxiliaryWindow(auxiliaryWindow) {
        if (auxiliaryWindow.open !== undefined) {
            auxiliaryWindow.open();
            return;
        }
        auxiliaryWindow.visible = true;
        auxiliaryWindow.raise();
        auxiliaryWindow.requestActivate();
    }

    function showLogWindow(onError) {
        if (window.mobileLayout) {
            if (onError === true && mobileChromeLoader.item)
                mobileChromeLoader.item.openSynthesisLog();
            return;
        }
        if (synthesisLogWindowLoader.item)
            window.showAuxiliaryWindow(synthesisLogWindowLoader.item);
        else
            synthesisLogWindowLoader.active = true;
    }

    function closeLogWindow() {
        if (mobileChromeLoader.item)
            mobileChromeLoader.item.closeSynthesisLog();
        if (synthesisLogWindowLoader.item)
            synthesisLogWindowLoader.item.close();
    }

    function performUpdate() {
        UpdateCheck.perform(window, dialogs, Qt);
    }

    function openSettings() {
        if (window.settingsWindowRef) {
            window.settingsWindowRef.loadCurrent();
            window.showAuxiliaryWindow(window.settingsWindowRef);
        } else {
            settingsWindowLoader.active = true;
        }
    }

    function settingsWindowClosed() {
        if (Platform.isWeb)
            settingsWindowLoader.active = false;
    }

    function openDictionarySettings() {
        if (dictionaryWindowLoader.item) {
            dictionaryWindowLoader.item.loadCurrent();
            window.showAuxiliaryWindow(dictionaryWindowLoader.item);
        } else {
            dictionaryWindowLoader.active = true;
        }
    }

    function voicebankById(id) { return core.voicebankById(id); }

    function reloadVoicebanks() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        window.clearPlayback();
        window.appBackend.reloadVoicebanks();
    }

    function reloadRenderers() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        window.clearPlayback();
        if (window.synthesisViewUtteranceId.length)
            window.synthesisViewStale = true;
        window.appBackend.reloadRenderers();
    }

    function voicebankTypeOptions(id, selectedColor) { return core.voicebankTypeOptions(id, selectedColor); }

    function voicebankTypeOptionAt(id, index, selectedColor) { return core.voicebankTypeOptionAt(id, index, selectedColor); }

    function voicebankHasColor(id, color) { return core.voicebankHasColor(id, color); }

    function typeIdForColor(id, color) { return core.typeIdForColor(id, color); }

    function defaultVoicebank() { return core.defaultVoicebank(); }

    function modelById(id) { return core.modelById(id); }
    function modelMatchesLanguage(model, language) { return core.modelMatchesLanguage(model, language); }

    function defaultModelIdForLanguage(language) { return core.defaultModelIdForLanguage(language); }
    function modelsForLanguage(language) { return core.modelsForLanguage(language); }

    function normalizeAliasPolicy(value) { return core.normalizeAliasPolicy(value); }
    function aliasPolicyOptions() { return core.aliasPolicyOptions(); }
    function availableRendererOptions() { return core.availableRendererOptions(); }
    function rendererAvailable(value) { return core.rendererAvailable(value); }
    function normalizeRenderer(value) { return core.normalizeRenderer(value); }
    function effectiveRenderer(value) { return core.effectiveRenderer(value); }
    function rendererUsesTools(value) { return core.rendererUsesTools(value); }
    function rendererOptionsFor(selectedId) { return core.rendererOptionsFor(selectedId); }
    function toolOptions(tool, selectedId) { return core.toolOptions(tool, selectedId); }
    function activeFlagDescriptors(rendererId, resamplerId) {
        return core.activeFlagDescriptors(rendererId, resamplerId);
    }

    function utteranceFlagEntries(item) {
        return UtteranceEdit.utteranceFlagEntries(item);
    }

    function editorUnits() {
        return UtteranceEdit.editorUnits(window.editContext);
    }

    function updateUtteranceFlags(entries, utteranceId) {
        UtteranceEdit.updateUtteranceFlags(window.editContext, entries, utteranceId);
    }

    function updateUnitFlags(targets, before, after) {
        UtteranceEdit.updateUnitFlags(window.editContext, targets, before, after);
    }

    function utteranceIndex(id) {
        return QmlCore.utteranceIndex(utterances, id);
    }

    function voicebankName(id) { return core.voicebankName(id); }

    function voicebankEntry(id) { return core.voicebankById(id); }

    function audioFileName(item) { return core.audioFileName(item); }

    function dragAudioFileName(item, index) { return core.dragAudioFileName(item, index); }

    function saveCurrentAudio(withSidecars, toExportDirectory) {
        SynthesisFlow.saveCurrentAudio(window.synthesisContext, withSidecars, toExportDirectory);
    }

    function exportCurrentAudio() {
        SynthesisFlow.saveCurrentAudio(window.synthesisContext, true, true);
    }

    function exportAllAudio() {
        SynthesisFlow.exportAllAudio(window.synthesisContext);
    }

    function saveAudioTo(destination, withSidecars) {
        return SynthesisFlow.saveAudioTo(window.synthesisContext, destination, withSidecars);
    }

    function showStatusNotice(text) {
        window.statusNotice = String(text || "");
        statusNoticeAnimation.restart();
    }

    function openSaveAllDialog(withSidecars) {
        SynthesisFlow.openSaveAllDialog(window.synthesisContext, withSidecars);
    }

    function openDragExportDialog(selectedOnly) {
        SynthesisFlow.openDragExportDialog(window.synthesisContext, selectedOnly);
    }

    function projectNumber(value, fallback, minimum, maximum, integer) {
        const parsed = Number(value);
        if (!Number.isFinite(parsed))
            return fallback;
        const normalized = integer ? Math.round(parsed) : parsed;
        return Math.max(minimum, Math.min(maximum, normalized));
    }

    function editableFingerprint() {
        return HistoryCore.editableFingerprint(window.historyCoreContext);
    }

    function beginHistoryChange(key, merge) {
        HistoryCore.beginHistoryChange(window.historyCoreContext, key, merge);
    }

    function endHistoryGesture() {
        HistoryCore.endHistoryGesture(window.historyCoreContext);
    }

    function groupHistoryChange(key, change) {
        if (window.historyGroupKey.length) {
            change();
            return;
        }
        window.historyGroupKey = key;
        window.historyGroupStarted = false;
        try {
            change();
        } finally {
            window.historyGroupKey = "";
            window.historyGroupStarted = false;
        }
    }

    function resetHistory(markDirty) {
        HistoryCore.resetHistory(window.historyCoreContext, markDirty);
    }

    function clearEditHistory() {
        HistoryCore.clearEditHistory(window.historyCoreContext);
    }

    function undo() {
        HistoryCore.undo(window.historyCoreContext);
    }

    function redo() {
        HistoryCore.redo(window.historyCoreContext);
    }
    function runInterfaceSelfTest() {
        return SelfTest.run(window.selfTestContext);
    }
    function intonationLabBaseModelPath() {
        return IntonationLab.baseModelPath(window.intonationLabContext);
    }

    function intonationLabFirstIncomplete() {
        return IntonationLab.firstIncomplete(window.intonationLabContext);
    }

    function prepareIntonationLabEntry(index) {
        IntonationLab.prepareEntry(window.intonationLabContext, index);
    }

    function initializeIntonationLab() {
        IntonationLab.initialize(window.intonationLabContext);
    }

    function completeIntonationLabEntry() {
        IntonationLab.completeEntry(window.intonationLabContext);
    }
    function projectData() {
        return ProjectIO.projectData({
            utterances: utterances,
            selectedIndex: selectedIndex,
            host: window,
            appVersion: Qt.application.version
        });
    }

    function reanalyzeAll() {
        ProjectFlow.reanalyzeAll(window.projectFlowContext);
    }

    function openProjectSaveDialog() {
        ProjectFlow.openProjectSaveDialog(window.projectFlowContext);
    }

    // 保存名の入力欄に出す名前を返す。
    function projectNameWithoutSuffix() {
        return ProjectFlow.projectNameWithoutSuffix(window);
    }

    function saveProjectAsNamed(name) {
        ProjectFlow.saveProjectAsNamed(window.projectFlowContext, name);
    }

    function saveCurrentProject() {
        ProjectFlow.saveCurrentProject(window.projectFlowContext);
    }

    function openUstxExportDialog() {
        ProjectFlow.openUstxExportDialog(window.projectFlowContext);
    }

    function exportUstxTo(destination) {
        ProjectFlow.exportUstxTo(window.projectFlowContext, destination);
    }

    function saveProjectTo(destination) {
        ProjectFlow.saveProjectTo(window.projectFlowContext, destination);
    }

    function cancelProjectSave() {
        ProjectFlow.cancelProjectSave(window.projectFlowContext);
    }

    function requestProjectLoad(source) {
        ProjectFlow.requestProjectLoad(window.projectFlowContext, source);
    }

    function requestPickedProject(project) {
        ProjectFlow.requestPickedProject(window.projectFlowContext, project);
    }

    function requestNewProject() {
        ProjectFlow.requestNewProject(window.projectFlowContext);
    }

    function cancelPendingProjectLoad() {
        ProjectFlow.cancelPendingProjectLoad(window.projectFlowContext);
    }

    function finishPendingProjectLoad(closeDialog) {
        ProjectFlow.finishPendingProjectLoad(window.projectFlowContext, closeDialog);
    }

    function saveAndContinueProjectLoad() {
        ProjectFlow.saveAndContinueProjectLoad(window.projectFlowContext);
    }

    function loadProjectFrom(source) {
        ProjectFlow.loadProjectFrom(window.projectFlowContext, source);
    }

    function openProject() {
        ProjectFlow.openProject(window.projectFlowContext);
    }

    function applyLoadedProject(project, source) {
        ProjectFlow.applyLoadedProject(window.projectFlowContext, project, source);
    }

    function localImageUrl(path) {
        return path ? window.appBackend.localFileUrl(path) : "";
    }

    function defaultPhonemizer(language) { return core.defaultPhonemizer(language); }

    function defaultMethod(language, voicebankId) { return core.defaultMethod(language, voicebankId); }
    function normalizeMethod(method, language) { return core.normalizeMethod(method, language); }
    function normalizeModelId(id, language) { return core.normalizeModelId(id, language); }

    function methodOptions() { return core.methodOptions(); }

    function languageOptions(method) { return core.languageOptions(method); }
    function referenceLanguages() { return core.referenceLanguages(); }

    function phonemizerOptions(language, method) { return core.phonemizerOptions(language, method); }
    function modelOptions(language) { return core.modelOptions(language); }

    function resolvedPhonemizer(language, phonemizer, voicebankId) { return core.resolvedPhonemizer(language, phonemizer, voicebankId); }

    function analyzeUtterance(index) {
        textAnalysisTimer.stop();
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        if (!item.content.trim())
            return;
        const resolved = window.resolvedPhonemizer(item.language, item.phonemizer, item.voicebankId);
        const pending = Object.assign({}, window.pendingAnalysisById || {});
        pending[item.utteranceId] = {
            content: item.content,
            language: QmlCore.normalizeLanguage(item.language),
            phonemizer: resolved,
            voicebankId: String(item.voicebankId || "")
        };
        window.pendingAnalysisById = pending;
        window.appBackend.analyzeSpeech(item.content, item.utteranceId,
                                        item.language,
                                        resolved,
                                        item.voicebankId || "");
    }

    function updateSpeechLanguage(language, phonemizer) {
        UtteranceEdit.updateSpeechLanguage(window.editContext, language, phonemizer);
    }

    function updateVoicebank(voicebankId) {
        UtteranceEdit.updateVoicebank(window.editContext, voicebankId);
    }

    function updateSpeechMethod(method) {
        UtteranceEdit.updateSpeechMethod(window.editContext, method);
    }

    function updateUtteranceField(name, value) {
        UtteranceEdit.updateUtteranceField(window.editContext, name, value);
    }

    function updateUtteranceText(index, text) {
        UtteranceEdit.updateUtteranceText(window.editContext, index, text);
    }

    function updatePitchPoints(points) {
        UtteranceEdit.updatePitchPoints(window.editContext, points);
    }

    function updatePitchFrames(frames) {
        UtteranceEdit.updatePitchFrames(window.editContext, frames);
    }

    function applyAutomaticFramePitch(index, automaticFrames, frameMs) {
        UtteranceEdit.applyAutomaticFramePitch(window.editContext, index, automaticFrames, frameMs);
    }

    function updateMoraTiming(durations, positions) {
        UtteranceEdit.updateMoraTiming(window.editContext, durations, positions);
    }

    function updateTimingAndPitch(durations, positions, points) {
        UtteranceEdit.updateTimingAndPitch(window.editContext, durations, positions, points);
    }

    function updateMoraStart(position, startMs) {
        UtteranceEdit.updateMoraStart(window.editContext, position, startMs);
    }

    function updateMoraDuration(position, durationMs) {
        UtteranceEdit.updateMoraDuration(window.editContext, position, durationMs);
    }

    readonly property var selfTestContext: ({window: window, utterances: utterances, editorContent: editorContent, analyzeTimer: analyzeTimer, textAnalysisTimer: textAnalysisTimer})

    readonly property var intonationLabContext: ({window: window, utterances: utterances, prepareTimer: intonationLabPrepareTimer, qt: Qt})

    readonly property var editContext: ({
        window: window,
        utterances: utterances,
        editorContent: editorContent,
        qt: Qt,
        listContain: ListView.Contain,
        textAnalysisTimer: textAnalysisTimer
    })

    readonly property var projectFlowContext: ({
        window: window,
        utterances: utterances,
        editorContent: editorContent,
        dialogs: dialogs,
        qt: Qt,
        platform: Platform,
        listContain: ListView.Contain
    })

    readonly property var synthesisContext: ({
        window: window,
        utterances: utterances,
        editorContent: editorContent,
        player: player,
        dialogs: dialogs,
        qt: Qt,
        platform: Platform,
        playingState: MediaPlayer.PlayingState,
        dragTargetLoader: dragTargetWindowLoader,
        timers: ({
            autoPreview: autoPreviewTimer,
            timingProsody: timingProsodyTimer,
            prosodyPreview: prosodyPreviewTimer
        })
    })

    readonly property var historyCoreContext: ({window: window, utterances: utterances,
                                                mergeTimer: historyMergeTimer,
                                                textAnalysisTimer: textAnalysisTimer})

    readonly property var utteranceCoreContext: ({
        window: window,
        utterances: utterances,
        player: player,
        overrides: UnitOverrides,
        qt: Qt,
        platform: Platform,
        saveDialog: dialogs.saveDialog
    })

    function updateUnitOverride(unitIndex, key, value) {
        UtteranceCore.updateUnitOverride(window.utteranceCoreContext, unitIndex, key, value);
    }

    function clearUnitOverride(unitIndex) {
        UtteranceCore.clearUnitOverride(window.utteranceCoreContext, unitIndex);
    }

    function updateAllUnitVolume(units, value) {
        UtteranceCore.updateAllUnitOverrides(window.utteranceCoreContext, units, EditorValues.voicedUnitIndices(units),
                                             "resampler_volume", Math.round(value));
    }

    function resetAllUnitVolume() {
        UtteranceCore.clearAllUnitOverrides(window.utteranceCoreContext, "resampler_volume");
    }

    function commonUnitVolume(units, overrides) {
        return EditorValues.commonUnitValue(units, overrides, "resampler_volume", UnitOverrides.findByUnit);
    }

    function updateAllUnitPan(units, value) {
        UtteranceCore.updateAllUnitOverrides(window.utteranceCoreContext, units, EditorValues.voicedUnitIndices(units),
                                             "pan", Math.round(value));
    }

    function resetAllUnitPan() {
        UtteranceCore.clearAllUnitOverrides(window.utteranceCoreContext, "pan");
    }

    function commonUnitPan(units, overrides) {
        return EditorValues.commonUnitValue(units, overrides, "pan", UnitOverrides.findByUnit);
    }

    function clearSynthesisView() {
        SynthesisFlow.clearSynthesisView(window.synthesisContext);
    }

    function updateSynthesisViewFromBackend(utteranceId, revision) {
        SynthesisFlow.updateSynthesisViewFromBackend(window.synthesisContext, utteranceId, revision);
    }

    function hasCurrentSynthesisView() {
        return SynthesisFlow.hasCurrentSynthesisView(window.synthesisContext);
    }

    function hasCurrentSynthesisLayout() {
        return SynthesisFlow.hasCurrentSynthesisLayout(window.synthesisContext);
    }

    function extendedEditorUnits(morae, durations, positions,
                                 defaultMoraDuration, defaultPauseDuration) {
        return SynthesisFlow.extendedEditorUnits(window.synthesisContext, morae, durations, positions,
                                                defaultMoraDuration, defaultPauseDuration);
    }

    function markUtteranceDirty(index, markProject) {
        UtteranceEdit.markUtteranceDirty(window.editContext, index, markProject);
    }

    function hasCurrentAudio() {
        return SynthesisFlow.hasCurrentAudio(window.synthesisContext);
    }

    function hasCachedAudio() {
        return SynthesisFlow.hasCachedAudio(window.synthesisContext);
    }

    function stopPlaybackQueue() {
        SynthesisFlow.stopPlaybackQueue(window.synthesisContext);
    }

    function replayCachedAudio() {
        SynthesisFlow.replayCachedAudio(window.synthesisContext);
    }

    function clearPlayback(stopQueue) {
        SynthesisFlow.clearPlayback(window.synthesisContext, stopQueue);
    }

    function assignDefaultVoicebank(suppressDirty) {
        UtteranceEdit.assignDefaultVoicebank(window.editContext, suppressDirty);
    }

    function assignDefaultSynthesisSettings(suppressDirty) {
        UtteranceEdit.assignDefaultSynthesisSettings(window.editContext, suppressDirty);
    }

    function selectCombo(combo, value) {
        return UtteranceEdit.selectCombo(combo, value);
    }

    function selectUtterance(index, preservePlaybackQueue) {
        UtteranceEdit.selectUtterance(window.editContext, index, preservePlaybackQueue);
    }

    function copySequence(sequence) {
        return QmlCore.copySequence(sequence);
    }

    function decodeSequence(json) {
        return QmlCore.decodeSequence(json);
    }

    function hasManualPitch(item) {
        return UtteranceEdit.hasManualPitch(window.editContext, item);
    }

    function hasManualMoraDurations(item) {
        return UtteranceEdit.hasManualMoraDurations(item);
    }

    function automaticSequence(item, name) {
        return UtteranceEdit.automaticSequence(item, name);
    }

    function automaticProsodyReady(item) {
        return UtteranceEdit.automaticProsodyReady(window, item);
    }

    function requestMissingProsodyPreview(index) {
        SynthesisFlow.requestMissingProsodyPreview(window.synthesisContext, index);
    }

    function flushProsodyPreviewRequest() {
        SynthesisFlow.flushProsodyPreviewRequest(window.synthesisContext);
    }

    function displayedMoraDurations(item) {
        return UtteranceEdit.displayedMoraDurations(item);
    }

    function displayedMoraPositions(item) {
        return UtteranceEdit.displayedMoraPositions(item);
    }

    function normalizedMoraPositions(positions) {
        return UtteranceEdit.normalizedMoraPositions(positions);
    }

    function moraStartsFromCenters(centers, durations) {
        return UtteranceEdit.moraStartsFromCenters(centers, durations);
    }

    function clearEditors() {
        UtteranceEdit.clearEditors(window.editContext);
    }

    function syncSpeechCombos() {
        UtteranceEdit.syncSpeechCombos(window.editContext);
    }

    function applyPronunciation(index, reading, morae) {
        return UtteranceEdit.applyPronunciation(window.editContext, index, reading, morae);
    }

    function clearAutomaticArrays(index) {
        UtteranceEdit.clearAutomaticArrays(window.editContext, index);
    }

    function applyAutomaticProsody(index, automaticPoints, automaticDurations, automaticPositions) {
        UtteranceEdit.applyAutomaticProsody(window.editContext, index, automaticPoints, automaticDurations, automaticPositions);
    }

    function clearAutomaticProsody(index) {
        UtteranceEdit.clearAutomaticProsody(window.editContext, index);
    }

    function resetMoraDuration() {
        UtteranceEdit.resetMoraDuration(window.editContext);
    }

    function resetIntonation() {
        UtteranceEdit.resetIntonation(window.editContext);
    }

    function resetPauseDuration() {
        UtteranceEdit.resetPauseDuration(window.editContext);
    }

    function resetTone() {
        UtteranceEdit.resetTone(window.editContext);
    }

    function resetLeadingPreutterance() {
        UtteranceEdit.resetLeadingPreutterance(window.editContext);
    }

    function addUtterance(markDirty) {
        UtteranceEdit.addUtterance(window.editContext, markDirty);
    }

    function focusedUtteranceText() {
        return UtteranceEdit.focusedUtteranceText(window.editContext);
    }

    function removeUtterance() {
        UtteranceEdit.removeUtterance(window.editContext);
    }

    function duplicateUtterance(index) {
        UtteranceEdit.duplicateUtterance(window.editContext, index);
    }

    function moveUtterance(delta) {
        UtteranceEdit.moveUtterance(window.editContext, delta);
    }

    function moveUtteranceTo(from, to) {
        UtteranceEdit.moveUtteranceTo(window.editContext, from, to);
    }

    function hasPlayableTextFrom(startIndex) {
        return UtteranceEdit.hasPlayableTextFrom(window.editContext, startIndex);
    }

    function hasExportableText() {
        return UtteranceEdit.hasExportableText(window.editContext);
    }

    function hasUstxExportableText() {
        return UtteranceEdit.hasUstxExportableText(window.editContext);
    }

    function startPlaybackQueue(startIndex) {
        SynthesisFlow.startPlaybackQueue(window.synthesisContext, startIndex);
    }

    function playNextPlaybackItem() {
        SynthesisFlow.playNextPlaybackItem(window.synthesisContext);
    }

    function synthesizeCurrent() {
        SynthesisFlow.synthesizeCurrent(window.synthesisContext);
    }

    function cancelSynthesis() {
        SynthesisFlow.cancelSynthesis(window.synthesisContext);
    }

    function scheduleAutoPreview() {
        SynthesisFlow.scheduleAutoPreview(window.synthesisContext);
    }

    function scheduleExtendedEditorWaveform() {
        SynthesisFlow.scheduleExtendedEditorWaveform(window.synthesisContext);
    }

    function scheduleTimingProsodyPreview(index) {
        SynthesisFlow.scheduleTimingProsodyPreview(window.synthesisContext, index);
    }

    function refreshPreview() {
        SynthesisFlow.refreshPreview(window.synthesisContext);
    }

    function seekPreview(positionMs) {
        SynthesisFlow.seekPreview(window.synthesisContext, positionMs);
    }

    function quitWithoutWarning() {
        window.closeBypass = true;
        Qt.quit();
    }

    function buildSynthesisRequest(item) {
        return SynthesisRequest.synthesis(item, {
            host: window,
            voicebankFallback: editorContent.voiceCombo.currentValue
        });
    }

    function buildProsodyRequest(item, requestId) {
        return SynthesisRequest.prosody(item, requestId, {
            host: window,
            voicebankFallback: editorContent.voiceCombo.currentValue
        });
    }

    function showReferenceIndexDialog() {
        SynthesisFlow.showReferenceIndexDialog(window.synthesisContext);
    }

    function cancelActiveReferenceIndexes() {
        SynthesisFlow.cancelActiveReferenceIndexes(window.synthesisContext);
    }

    function requestProsodyPreview(index) {
        UtteranceCore.requestProsodyPreview(window.utteranceCoreContext, index);
    }

    function startBatchExport(directory, withSidecars, mode) {
        SynthesisFlow.startBatchExport(window.synthesisContext, directory, withSidecars, mode);
    }

    function startDragExport(directory) {
        SynthesisFlow.startDragExport(window.synthesisContext, directory);
    }

    function synthesizeBatchItem() {
        SynthesisFlow.synthesizeBatchItem(window.synthesisContext);
    }

    function cancelBatchExport() {
        SynthesisFlow.cancelBatchExport(window.synthesisContext);
    }

    function finishBatchExport(success) {
        SynthesisFlow.finishBatchExport(window.synthesisContext, success);
    }
}
