pragma ComponentBehavior: Bound

import QtQuick
import "UnitOverrides.js" as UnitOverrides
import "EditorValues.js" as EditorValues
import "MoraPositions.js" as MoraPositions
import "QmlCore.js" as QmlCore
import "UtteranceData.js" as UtteranceData
import "ProjectIO.js" as ProjectIO
import "SynthesisRequest.js" as SynthesisRequest
import "SettingsIO.js" as SettingsIO
import "UtteranceCore.js" as UtteranceCore
import "HistoryCore.js" as HistoryCore
import "IntonationLab.js" as IntonationLab
import "SelfTest.js" as SelfTest
import "FlagUtils.js" as FlagUtils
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
    property string referenceIndexPreviewUtteranceId: ""
    property int referenceIndexPreviewRevision: -1
    property string referenceIndexRetriedUtteranceId: ""
    property int referenceIndexRetriedRevision: -1

    Timer {
        id: referenceIndexPreviewTimer
        interval: 500
        repeat: true
        onTriggered: {
            window.retryReferenceIndexPreview();
        }
    }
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
    property bool saveRequestPending: false
    property bool saveWithSidecars: false
    property bool saveToExportDirectory: false
    property bool saveAllWithSidecars: false
    property bool batchExportWithSidecars: false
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
        if (!device)
            return "";
        let key = "";
        if (device.id !== undefined && device.id !== null)
            key = String(window.appBackend.audioOutputDeviceKey(device.id) || "");
        if (!key.length && device.description)
            key = "description:" + String(device.description);
        return key;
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
        active: !Platform.isWeb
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

        function onUpdateDownloadFinished(success, localZip) {
            dialogs.updateProgressDialog.close();
            if (success && localZip.length
                    && window.appBackend.installUpdate(localZip, window.updateAvailableVersion))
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
                referenceIndexPreviewTimer.stop();
                window.referenceIndexPreviewUtteranceId = "";
                window.referenceIndexPreviewRevision = -1;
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
            if (window.referenceIndexPreviewUtteranceId.length)
                window.retryReferenceIndexPreview();
        }

        function onAnalysisChanged() {
            const requestId = window.appBackend.analysisRequestId;
            const sourceText = window.appBackend.analysisSourceText;
            const index = window.utteranceIndex(requestId);
            if (index < 0 || utterances.get(index).content !== sourceText)
                return;
            const analysis = JSON.parse(window.appBackend.analysisJson);
            window.applyPronunciation(index, analysis.reading, window.copySequence(analysis.morae));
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
            if (!window.batchExportActive && index === window.selectedIndex)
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
                referenceIndexPreviewTimer.stop();
                window.referenceIndexPreviewUtteranceId = "";
                window.referenceIndexPreviewRevision = -1;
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
        onTriggered: window.checkForUpdates()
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
        if (!window.injectedSelfTest && window.appBackend.updateCheckEnabled)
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
                font.bold: true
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

    function diagnosticContext() {
        if (!utterances.count)
            return {};
        const item = window.current();
        const context = {
            voicebank_id: item.voicebankId || "",
            model_id: window.normalizeModelId(item.modelId, item.language || "ja"),
            alias_policy: window.normalizeAliasPolicy(item.aliasPolicy),
            renderer: String(item.renderer || ""),
            resampler: String(item.resampler || ""),
            wavtool: String(item.wavtool || ""),
            flag_entries: FlagUtils.decodeEntries(item.flagEntriesJson),
            tone: item.tone || "",
            color: item.color || "",
            mora_duration_ms: item.moraDuration,
            pause_duration_ms: item.pauseDuration,
            leading_preutterance_ms: item.leadingPreutterance,
            intonation_strength: item.intonation,
            apply_pitch: item.applyPitch,
            unit_overrides: window.decodeSequence(item.phonemeOverridesJson)
        };
        window.addSynthesisSettings(context);
        return context;
    }

    function qtShortcutSequence(sequence) {
        const parts = String(sequence || "").split("+");
        if (parts.length && parts[parts.length - 1] === "Enter")
            parts[parts.length - 1] = "Return";
        return parts.join("+");
    }

    function projectFileName(path) {
        const normalized = String(path || "").replace(/\\/g, "/");
        const slash = normalized.lastIndexOf("/");
        return slash >= 0 ? normalized.slice(slash + 1) : normalized;
    }

    function recentProjectLabel(path) {
        return window.projectFileName(path);
    }

    function displayPath(value) {
        let text = String(value || "");
        if (text.indexOf("file:///") === 0)
            text = text.slice(8);
        else if (text.indexOf("file://") === 0)
            text = text.slice(7);
        try {
            text = decodeURIComponent(text);
        } catch (error) {
        }
        return text;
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

    function addVoicebanks() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (Platform.hasNativeFileDialog)
            dialogs.voicebankAddDialog.open();
        else
            window.appBackend.beginAddVoicebanks();
    }

    function saveSettings(closeAfter) {
        if (SettingsIO.shortcutConflict([
                settingsWindowRef.view.pendingSynthesizeShortcut,
                settingsWindowRef.view.pendingSaveProjectShortcut,
                settingsWindowRef.view.pendingReloadVoicebanksShortcut,
                settingsWindowRef.view.pendingAddUtteranceShortcut,
                settingsWindowRef.view.pendingRemoveUtteranceShortcut,
                settingsWindowRef.view.pendingUndoShortcut,
                settingsWindowRef.view.pendingRedoShortcut,
                settingsWindowRef.view.pendingExportShortcut,
                settingsWindowRef.view.pendingExportAllShortcut
            ], shortcut => window.qtShortcutSequence(shortcut).toLowerCase())) {
            dialogs.shortcutConflictDialog.open();
            return;
        }
        SettingsIO.applySettings(settingsWindowRef.view.draft, window.appBackend);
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

    // 4番目は正式版1・ベータ版0、5番目はベータ番号。同じ版ではベータ版を正式版より前に並べる。
    function versionParts(version) {
        const match = /(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:-beta\.(\d+))?/.exec(String(version));
        if (!match)
            return null;
        const parts = [];
        for (let index = 1; index <= 3; ++index)
            parts.push(match[index] ? parseInt(match[index], 10) : 0);
        parts.push(match[4] ? 0 : 1);
        parts.push(match[4] ? parseInt(match[4], 10) : 0);
        return parts;
    }

    function compareVersions(a, b) {
        const partsA = window.versionParts(a);
        const partsB = window.versionParts(b);
        if (!partsA || !partsB)
            return 0;
        const length = Math.max(partsA.length, partsB.length);
        for (let index = 0; index < length; ++index) {
            const valueA = partsA[index] || 0;
            const valueB = partsB[index] || 0;
            if (valueA !== valueB)
                return valueA < valueB ? -1 : 1;
        }
        return 0;
    }

    function releaseAssetURL(release) {
        const packageName = Qt.platform.os === "linux"
                ? "UtauTTS-linux-x64.zip"
                : Qt.platform.os === "osx"
                ? "UtauTTS-mac-arm64.zip"
                : "UtauTTS-win-x64.zip";
        const assets = release && Array.isArray(release.assets) ? release.assets : [];
        for (const asset of assets) {
            if (asset && asset.name === packageName && asset.browser_download_url)
                return String(asset.browser_download_url);
        }
        return "";
    }

    function isNewerRelease(left, right) {
        const versionOrder = window.compareVersions(left.tag_name, right.tag_name);
        if (versionOrder !== 0)
            return versionOrder > 0;
        if (!!left.prerelease !== !!right.prerelease)
            return !left.prerelease;
        const leftDate = Date.parse(String(left.published_at || left.created_at || ""));
        const rightDate = Date.parse(String(right.published_at || right.created_at || ""));
        return Number.isFinite(leftDate) && leftDate > rightDate;
    }

    function selectUpdateRelease(data, allowPreRelease) {
        const releases = Array.isArray(data) ? data : [data];
        let selected = null;
        for (const release of releases) {
            if (!release || release.draft || (!allowPreRelease && release.prerelease))
                continue;
            if (!release.tag_name || window.compareVersions(release.tag_name, Qt.application.version) <= 0)
                continue;
            if (!window.releaseAssetURL(release))
                continue;
            if (!selected || window.isNewerRelease(release, selected))
                selected = release;
        }
        return selected;
    }

    function checkForUpdates() {
        const request = new XMLHttpRequest();
        request.timeout = 10000;
        const allowPreRelease = window.appBackend.preReleaseUpdateCheckEnabled;
        const endpoint = allowPreRelease
                ? "https://api.github.com/repos/yh2237/UtauTTS/releases?per_page=100"
                : "https://api.github.com/repos/yh2237/UtauTTS/releases/latest";
        request.open("GET", endpoint);
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE)
                return;
            if (request.status !== 200)
                return;
            let data;
            try {
                data = JSON.parse(request.responseText);
            } catch (error) {
                return;
            }
            const release = window.selectUpdateRelease(data, allowPreRelease);
            if (!release)
                return;
            const latest = String(release.tag_name);
            const suppressed = window.appBackend.suppressedUpdateVersion();
            if (suppressed && window.compareVersions(latest, suppressed) <= 0)
                return;
            window.updateSuppressVersion = false;
            window.updateAvailableVersion = latest;
            window.updateReleaseNotes = release.body ? String(release.body) : "";
            window.updateReleaseUrl = release.html_url ? String(release.html_url) : "";
            window.updateDownloadUrl = window.releaseAssetURL(release);
            window.updateAvailablePreRelease = !!release.prerelease;
            dialogs.updateDialog.open();
        };
        request.send();
    }

    function performUpdate() {
        if (!window.updateDownloadUrl) {
            Qt.openUrlExternally(window.updateReleaseUrl);
            return;
        }
        window.updateDownloadReceived = 0;
        window.updateDownloadTotal = 0;
        if (window.appBackend.startUpdateDownload(window.updateDownloadUrl, window.updateAvailableVersion)) {
            dialogs.updateDialog.close();
            dialogs.updateProgressDialog.open();
        } else {
            dialogs.updateDialog.close();
            Qt.openUrlExternally(window.updateReleaseUrl);
        }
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

    function defaultModelId() { return core.defaultModelId(); }

    function defaultModelIdForLanguage(language) { return core.defaultModelIdForLanguage(language); }
    function modelsForLanguage(language) { return core.modelsForLanguage(language); }

    function normalizeAliasPolicy(value) { return core.normalizeAliasPolicy(value); }
    function rendererOptions() { return core.rendererOptions(); }
    function availableRendererOptions() { return core.availableRendererOptions(); }
    function rendererAvailable(value) { return core.rendererAvailable(value); }
    function normalizeRenderer(value) { return core.normalizeRenderer(value); }
    function effectiveRenderer(value) { return core.effectiveRenderer(value); }
    function rendererUsesTools(value) { return core.rendererUsesTools(value); }
    function rendererOptionsFor(selectedId) { return core.rendererOptionsFor(selectedId); }
    function resamplerOptions() { return core.resamplerOptions(); }
    function resamplerOptionsFor(selectedId) { return core.resamplerOptionsFor(selectedId); }
    function resamplerExists(value) { return core.resamplerExists(value); }
    function preserveResampler(value) { return core.preserveResampler(value); }
    function normalizeResampler(value) { return core.normalizeResampler(value); }
    function wavtoolOptions() { return core.wavtoolOptions(); }
    function normalizeWavtool(value) { return core.normalizeWavtool(value); }
    function activeFlagDescriptors(rendererId, resamplerId) {
        return core.activeFlagDescriptors(rendererId, resamplerId);
    }

    function utteranceFlagEntries(item) {
        return item ? FlagUtils.decodeEntries(item.flagEntriesJson) : [];
    }

    function editorUnits() {
        return editorContent.phonemeEditor.units || [];
    }

    function updateUtteranceFlags(entries, utteranceId) {
        const index = utteranceId ? window.utteranceIndex(utteranceId) : selectedIndex;
        if (index < 0 || index >= utterances.count)
            return;
        const encoded = FlagUtils.encodeEntries(FlagUtils.normalizeEntries(entries));
        const item = utterances.get(index);
        if (String(item.flagEntriesJson || "[]") === encoded)
            return;
        window.beginHistoryChange("flags:" + item.utteranceId, true);
        utterances.setProperty(index, "flagEntriesJson", encoded);
        window.flagRevision += 1;
        markUtteranceDirty(index, true);
        if (index === selectedIndex)
            window.scheduleAutoPreview();
    }

    function updateUnitFlags(targets, before, after) {
        if (!utterances.count || selectedIndex < 0 || selectedIndex >= utterances.count)
            return;
        const indices = (typeof targets === "number" ? [targets] : FlagUtils.toArray(targets))
                .map(Number).filter(i => Number.isInteger(i) && i >= 0);
        if (!indices.length)
            return;
        const item = utterances.get(selectedIndex);
        const units = window.editorUnits();
        const descriptors = window.activeFlagDescriptors(item.renderer, item.resampler);
        let overrides = UnitOverrides.normalize(window.decodeSequence(item.phonemeOverridesJson));
        for (const index of indices) {
            const current = UnitOverrides.find(overrides, units, index);
            const next = FlagUtils.applyChanges(current ? current.flag_entries : [], before, after, descriptors);
            overrides = next.length
                    ? UnitOverrides.update(overrides, units, index, "flag_entries", next)
                    : UnitOverrides.removeField(overrides, units, index, "flag_entries");
        }
        const encoded = JSON.stringify(overrides);
        if (encoded === JSON.stringify(UnitOverrides.normalize(window.decodeSequence(item.phonemeOverridesJson))))
            return;
        window.beginHistoryChange("unit-flags:" + item.utteranceId, true);
        utterances.setProperty(selectedIndex, "phonemeOverridesJson", encoded);
        window.flagRevision += 1;
        markUtteranceDirty(selectedIndex, true);
        window.scheduleAutoPreview();
    }

    function utteranceIndex(id) {
        return QmlCore.utteranceIndex(utterances, id);
    }

    function voicebankName(id) { return core.voicebankName(id); }

    function voicebankEntry(id) { return core.voicebankById(id); }

    function fileNamePart(value, fallback) { return core.fileNamePart(value, fallback); }

    function audioFileName(item) { return core.audioFileName(item); }

    function dragAudioFileName(item, index) { return core.dragAudioFileName(item, index); }

    function saveCurrentAudio(withSidecars, toExportDirectory) {
        if (!utterances.count || window.appBackend.busy || window.batchExportActive || !window.current().reading.length)
            return;
        const item = window.current();
        window.clearPlayback();
        window.saveWithSidecars = withSidecars === true;
        window.saveToExportDirectory = toExportDirectory === true;
        window.saveRequestPending = true;
        window.pendingUtteranceId = item.utteranceId;
        window.pendingRevision = item.revision;
        window.appBackend.clearLogs();
        window.showLogWindow();
        window.appBackend.synthesize(window.buildSynthesisRequest(item));
    }

    function exportCurrentAudio() {
        window.saveCurrentAudio(true, true);
    }

    function exportAllAudio() {
        if (!utterances.count || window.appBackend.busy || window.batchExportActive)
            return;
        const directory = window.appBackend.exportDirectory;
        // 書き出し先を作れないときは、合成を始める前に知らせる。
        if (!window.appBackend.exportFile(directory, "utautts.wav").toString().length) {
            window.showStatusNotice(window.translator.tr("main.exportDirectoryUnavailable", directory));
            return;
        }
        window.startBatchExport(window.appBackend.localFileUrl(directory), true, "export");
    }

    // WAVの保存は、できたときだけファイル名を知らせる。失敗の理由はエラーの通知とログに出る。
    function saveAudioTo(destination, withSidecars) {
        if (!destination || !destination.toString().length)
            return false;
        if (window.appBackend.savePreview(destination, withSidecars === true)) {
            window.showStatusNotice(window.translator.tr("main.saveWavDone",
                                                         window.projectFileName(window.displayPath(destination))));
            return true;
        }
        return false;
    }

    function showStatusNotice(text) {
        window.statusNotice = String(text || "");
        statusNoticeAnimation.restart();
    }

    function openSaveAllDialog(withSidecars) {
        if (!utterances.count || window.appBackend.busy || window.batchExportActive)
            return;
        window.saveAllWithSidecars = withSidecars === true;
        if (Platform.hasNativeFileDialog) {
            dialogs.saveAllDialog.open();
        } else {
            window.startBatchExport(window.appBackend.defaultSaveFile("utautts.wav"), window.saveAllWithSidecars);
        }
    }

    function openDragExportDialog(selectedOnly) {
        if (!utterances.count || window.appBackend.busy || window.batchExportActive)
            return;
        if (selectedOnly && !window.current().reading.length)
            return;
        window.dragExportSelectedOnly = selectedOnly;
        dialogs.frameRateDialog.open();
    }

    function projectNumber(value, fallback, minimum, maximum, integer) {
        const parsed = Number(value);
        if (!Number.isFinite(parsed))
            return fallback;
        const normalized = integer ? Math.round(parsed) : parsed;
        return Math.max(minimum, Math.min(maximum, normalized));
    }

    function historySnapshot() {
        return HistoryCore.historySnapshot(window.historyCoreContext);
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
        return IntonationLab.baseModelPath();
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
        window.clearPlayback();
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            utterances.setProperty(index, "reading", "");
            utterances.setProperty(index, "moraeJson", "[]");
            utterances.setProperty(index, "phonemeOverridesJson", "[]");
            if (item.content.trim())
                window.analyzeUtterance(index);
        }
        if (utterances.count)
            window.selectUtterance(window.selectedIndex);
    }

    function openProjectSaveDialog() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (Platform.hasNativeFileDialog) {
            const destination = window.projectFile.toString().length
                    ? window.projectFile : window.appBackend.defaultSaveFile("untitled.utautts");
            dialogs.projectSaveDialog.currentFile = destination;
            dialogs.projectSaveDialog.open();
            return;
        }
        // Web版は保存先を選べないため、名前を決めてからダウンロードする。
        dialogs.projectNameDialog.projectName = window.projectNameWithoutSuffix();
        dialogs.projectNameDialog.open();
    }

    // projectNameWithoutSuffixは、保存名の入力欄に出す名前を返す。
    function projectNameWithoutSuffix() {
        const name = window.projectDisplayName;
        return name.toLowerCase().endsWith(".utautts") ? name.slice(0, -8) : name;
    }

    // saveProjectAsNamedは、Web版の保存名から保存先を作る。ファイル名に使えない文字は置き換える。
    function saveProjectAsNamed(name) {
        let base = String(name || "").replace(/[\\/:*?"<>|]/g, "_").trim();
        if (base.toLowerCase().endsWith(".utautts"))
            base = base.slice(0, -8).trim();
        if (!base.length)
            base = window.translator.tr("main.untitled");
        window.saveProjectTo(window.appBackend.defaultSaveFile(base + ".utautts"));
    }

    function saveCurrentProject() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (!window.projectFile.toString().length) {
            window.openProjectSaveDialog();
            return;
        }
        window.saveProjectTo(window.projectFile);
    }

    function openUstxExportDialog() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        const destination = window.appBackend.defaultSaveFile("untitled.ustx");
        if (Platform.hasNativeFileDialog) {
            dialogs.ustxExportFileDialog.currentFile = destination;
            dialogs.ustxExportFileDialog.open();
        } else {
            window.exportUstxTo(destination);
        }
    }

    function exportUstxTo(destination) {
        if (!destination || !destination.toString().length)
            return;
        const requests = [];
        for (let index = 0; index < utterances.count; ++index)
            requests.push(window.buildSynthesisRequest(utterances.get(index)));
        window.appBackend.exportUstx(destination, window.projectData(), requests);
    }

    function exportDiagnosticsTo(destination) {
        if (!destination || !destination.toString().length)
            return;
        const success = window.appBackend.exportDiagnosticReport(
                destination, window.diagnosticContext());
        dialogs.diagnosticResultDialog.title = window.translator.tr(
                success ? "diagnostics.successTitle" : "diagnostics.errorTitle");
        dialogs.diagnosticResultDialog.text = success
                ? window.translator.tr("diagnostics.success")
                : window.appBackend.error;
        dialogs.diagnosticResultDialog.open();
    }

    function saveProjectTo(destination) {
        if (!destination || !destination.toString().length)
            return;
        const saved = window.appBackend.saveProject(destination, window.projectData());
        if (!saved) {
            window.closeAfterProjectSave = false;
            window.loadAfterProjectSave = false;
            window.clearPendingProjectLoad();
            dialogs.projectSaveErrorDialog.text = window.translator.tr(
                    "main.projectSaveError", window.displayPath(destination));
            dialogs.projectSaveErrorDialog.open();
            return;
        }
        window.projectFile = destination;
        window.appBackend.rememberRecentProject(destination);
        window.endHistoryGesture();
        window.savedProjectFingerprint = window.editableFingerprint();
        window.projectDirty = false;
        if (window.closeAfterProjectSave) {
            window.closeAfterProjectSave = false;
            window.quitWithoutWarning();
            return;
        }
        if (window.loadAfterProjectSave) {
            window.loadAfterProjectSave = false;
            window.finishPendingProjectLoad(false);
        }
    }

    function cancelProjectSave() {
        window.closeAfterProjectSave = false;
        window.loadAfterProjectSave = false;
        window.clearPendingProjectLoad();
    }

    // 未保存の変更があるときは、読み込みの前に保存するか尋ねる。
    function requestProjectLoad(source) {
        if (!source || !source.toString().length || window.appBackend.busy || window.batchExportActive)
            return;
        if (!window.projectDirty) {
            window.loadProjectFrom(source);
            return;
        }
        window.pendingProjectSource = source;
        window.pendingProjectData = null;
        dialogs.projectOpenWarningDialog.open();
    }

    function requestPickedProject(project) {
        if (!project)
            return;
        if (!window.projectDirty) {
            window.applyLoadedProject(project);
            return;
        }
        window.pendingProjectSource = "";
        window.pendingProjectData = project;
        dialogs.projectOpenWarningDialog.open();
    }

    function clearPendingProjectLoad() {
        window.pendingProjectSource = "";
        window.pendingProjectData = null;
        window.pendingNewProject = false;
    }

    function requestNewProject() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (!window.projectDirty) {
            window.newProject();
            return;
        }
        window.clearPendingProjectLoad();
        window.pendingNewProject = true;
        dialogs.projectOpenWarningDialog.open();
    }

    function newProject() {
        window.projectDirty = false;
        window.clearPlayback();
        window.clearSynthesisView();
        utterances.clear();
        window.projectFile = "";
        window.addUtterance(false);
        window.resetHistory(false);
    }

    function cancelPendingProjectLoad() {
        if (window.loadAfterProjectSave)
            return;
        window.clearPendingProjectLoad();
    }

    // finishPendingProjectLoadは、保留していた読み込みを実行する。closeDialogは確認ダイアログを閉じるか。
    function finishPendingProjectLoad(closeDialog) {
        const source = window.pendingProjectSource;
        const project = window.pendingProjectData;
        const createNew = window.pendingNewProject;
        window.clearPendingProjectLoad();
        if (closeDialog)
            dialogs.projectOpenWarningDialog.close();
        if (createNew)
            window.newProject();
        else if (project)
            window.applyLoadedProject(project);
        else if (source.toString().length)
            window.loadProjectFrom(source);
    }

    function saveAndContinueProjectLoad() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        window.loadAfterProjectSave = true;
        dialogs.projectOpenWarningDialog.close();
        window.saveCurrentProject();
    }

    function loadProjectFrom(source) {
        if (!source || !source.toString().length || window.appBackend.busy || window.batchExportActive)
            return;
        const project = window.appBackend.loadProject(source);
        if (!project || project._error !== undefined) {
            dialogs.projectLoadErrorDialog.text = project && project._error !== undefined
                    ? String(project._error) : window.translator.tr("main.projectLoadError");
            dialogs.projectLoadErrorDialog.open();
            return;
        }
        window.applyLoadedProject(project, source);
    }

    function openProject() {
        if (window.appBackend.busy || window.batchExportActive)
            return;
        if (Platform.hasNativeFileDialog)
            dialogs.projectOpenDialog.open();
        else
            window.appBackend.beginOpenProject();
    }

    function applyLoadedProject(project, source) {
        if (!project || project.utterances === undefined || project.utterances === null) {
            dialogs.projectLoadErrorDialog.text = window.translator.tr("main.projectNoUtterances");
            dialogs.projectLoadErrorDialog.open();
            return;
        }
        const loadedUtterances = window.copySequence(project.utterances);
        const missingVoicebanks = ProjectIO.missingVoicebanks(loadedUtterances, window);

        window.projectDirty = false;
        window.clearPlayback();
        window.clearSynthesisView();
        utterances.clear();
        const projectFormatVersion = Number(project.format_version) || 1;
        const analysisContext = ProjectIO.analysisInputContext(window, Qt.application.version);
        for (let index = 0; index < loadedUtterances.length; ++index) {
            const saved = loadedUtterances[index] || {};
            const voicebankId = String(saved.voicebank_id || "");
            utterances.append(ProjectIO.utteranceFromSaved(saved, {
                host: window,
                voicebank: window.voicebankById(voicebankId),
                id: window.nextUtteranceId++,
                formatVersion: projectFormatVersion,
                analysisContext: analysisContext
            }));
        }
        window.flagRevision += 1;
        if (missingVoicebanks.length)
            Qt.callLater(function() { window.showMissingVoicebanks(missingVoicebanks); });

        window.projectDirty = false;
        window.projectFile = source || "";
        if (source && source.toString().length)
            window.appBackend.rememberRecentProject(source);

        if (!utterances.count) {
            selectedIndex = 0;
            window.clearEditors();
            window.resetHistory(false);
            return;
        }
        selectedIndex = Math.max(0, Math.min(Number(project.selected_index) || 0, utterances.count - 1));
        window.selectUtterance(selectedIndex);
        if (window.intonationLab) {
            const next = window.intonationLabFirstIncomplete();
            if (next >= 0) {
                window.selectedIndex = next;
                window.prepareIntonationLabEntry(next);
            } else {
                window.intonationLabStatus = "全ての例文を書き出しました。";
            }
        } else {
            for (let index = 0; index < utterances.count; ++index) {
                const item = utterances.get(index);
                // 解析キャッシュを使えた発話は読みが入っている。解析し直すと自動抑揚が消える。
                if (item.content.trim() && !item.reading.length)
                    window.analyzeUtterance(index);
            }
        }
        editorContent.utteranceList.positionViewAtIndex(selectedIndex, ListView.Contain);
        window.resetHistory(false);
    }

    // showMissingVoicebanksは、読み込んだプロジェクトで見つからなかった音源を知らせる。
    function showMissingVoicebanks(ids) {
        if (!ids.length)
            return;
        dialogs.missingVoicebankDialog.text = window.translator.tr(
                "main.missingVoicebanks", ids.join("\n"));
        dialogs.missingVoicebankDialog.open();
    }

    function localImageUrl(path) {
        return path ? window.appBackend.localFileUrl(path) : "";
    }

    function defaultPhonemizer(language) { return core.defaultPhonemizer(language); }

    function defaultMethod(language) { return core.defaultMethod(language); }
    function normalizeMethod(method, language) { return core.normalizeMethod(method, language); }
    function normalizeModelId(id, language) { return core.normalizeModelId(id, language); }

    function methodOptions() { return core.methodOptions(); }

    function languageOptions(method) { return core.languageOptions(method); }

    function phonemizerOptions(language) { return core.phonemizerOptions(language); }

    function resolvedPhonemizer(language, phonemizer, voicebankId) { return core.resolvedPhonemizer(language, phonemizer, voicebankId); }

    function analyzeUtterance(index) {
        textAnalysisTimer.stop();
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        if (!item.content.trim())
            return;
        window.appBackend.analyzeSpeech(item.content, item.utteranceId,
                                        item.language || "ja",
                                        window.resolvedPhonemizer(item.language, item.phonemizer,
                                                                 item.voicebankId),
                                        item.voicebankId || "");
    }

    function updateSpeechLanguage(language, phonemizer) {
        if (!utterances.count)
            return;
        const item = current();
        if (item.language === language && item.phonemizer === phonemizer)
            return;
        window.beginHistoryChange("speech:" + item.utteranceId, true);
        const languageChanged = item.language !== language;
        utterances.setProperty(selectedIndex, "language", language);
        utterances.setProperty(selectedIndex, "phonemizer", phonemizer);
        utterances.setProperty(selectedIndex, "modelId", window.defaultModelIdForLanguage(language));
        utterances.setProperty(selectedIndex, "reading", "");
        utterances.setProperty(selectedIndex, "moraeJson", "[]");
        utterances.setProperty(selectedIndex, "phonemeOverridesJson", "[]");
        // 言語が変わるとモーラが別物になるので、モーラごとの手動の編集は引き継がない。
        if (languageChanged) {
            utterances.setProperty(selectedIndex, "pointsJson", "[]");
            utterances.setProperty(selectedIndex, "pitchFramesJson", "[]");
            utterances.setProperty(selectedIndex, "moraDurationsJson", "[]");
            utterances.setProperty(selectedIndex, "moraPositionsJson", "[]");
            utterances.setProperty(selectedIndex, "manualPitchEdited", false);
            utterances.setProperty(selectedIndex, "manualMoraDurationEdited", false);
            window.clearSynthesisView();
        }
        clearAutomaticProsody(selectedIndex);
        markUtteranceDirty(selectedIndex);
        if (languageChanged)
            window.syncEditors(current());
        Qt.callLater(function() {
            window.selectCombo(editorContent.modelCombo, window.current().modelId);
        });
        window.analyzeUtterance(selectedIndex);
    }

    function updateSpeechMethod(method) {
        if (!utterances.count)
            return;
        const item = current();
        const normalized = String(method || window.defaultMethod(item.language || "ja"));
        if (item.method !== normalized)
            window.beginHistoryChange("speech:" + item.utteranceId, true);
        utterances.setProperty(selectedIndex, "method", normalized);
        const options = window.languageOptions(normalized);
        const language = String(item.language || "ja");
        let supported = false;
        for (let index = 0; index < options.length; ++index) {
            if (options[index].id === language) {
                supported = true;
                break;
            }
        }
        if (!supported && options.length) {
            window.updateSpeechLanguage(options[0].id, "auto");
            selectCombo(editorContent.phonemizerCombo, "auto");
        }
        Qt.callLater(function() {
            window.selectCombo(editorContent.speechLanguageCombo, window.current().language || "ja");
            window.selectCombo(editorContent.phonemizerCombo, window.current().phonemizer || "auto");
        });
    }

    function updateUtteranceField(name, value) {
        if (!utterances.count)
            return;
        const item = current();
        if (item[name] === value)
            return;
        window.beginHistoryChange("field:" + item.utteranceId + ":" + name, true);
        const timing = name === "moraDuration" || name === "pauseDuration"
                ? window.scaledManualTiming(item, name, Number(item[name]), Number(value)) : null;
        if (timing) {
            window.setFollowingFrames(window.framesFollowingNotes(item, window.decodeSequence(item.pointsJson),
                                                                  timing.durations, timing.positions));
            utterances.setProperty(selectedIndex, "moraDurationsJson", JSON.stringify(timing.durations));
            utterances.setProperty(selectedIndex, "moraPositionsJson", JSON.stringify(timing.positions));
        }
        utterances.setProperty(selectedIndex, name, value);
        if (["voicebankId", "modelId", "aliasPolicy", "phonemizer", "tone", "color", "moraDuration", "pauseDuration",
             "intonation", "applyPitch"].indexOf(name) >= 0)
            clearAutomaticProsody(selectedIndex);
        if (name === "moraDuration")
            editorContent.pitchEditor.defaultMoraDuration = value;
        else if (name === "pauseDuration")
            editorContent.pitchEditor.defaultPauseDuration = value;
        markUtteranceDirty(selectedIndex);
        if (name === "phonemizer") {
            utterances.setProperty(selectedIndex, "reading", "");
            utterances.setProperty(selectedIndex, "moraeJson", "[]");
            utterances.setProperty(selectedIndex, "phonemeOverridesJson", "[]");
            window.analyzeUtterance(selectedIndex);
        }
        if (name === "voicebankId") {
            utterances.setProperty(selectedIndex, "reading", "");
            utterances.setProperty(selectedIndex, "moraeJson", "[]");
            utterances.setProperty(selectedIndex, "phonemeOverridesJson", "[]");
            window.analyzeUtterance(selectedIndex);
        }
        if (["voicebankId", "modelId", "aliasPolicy", "phonemizer"].indexOf(name) >= 0)
            utterances.setProperty(selectedIndex, "phonemeOverridesJson", "[]");
        if (["renderer", "resampler", "wavtool"].indexOf(name) >= 0)
            window.flagRevision += 1;
        if (["voicebankId", "aliasPolicy", "modelId", "tone", "color", "moraDuration",
             "pauseDuration", "intonation", "applyPitch"].indexOf(name) >= 0) {
            window.requestMissingProsodyPreview(selectedIndex);
        }
        window.scheduleAutoPreview();
    }

    // ノートを動かすと全モーラの長さを手動で持つ。モーラ長と休止の長さを変えたら、その比で手動の長さも伸縮する。
    // 参照照合のモーラ長は話速なので、休止も伸縮する。
    function scaledManualTiming(item, name, previous, value) {
        if (!window.hasManualMoraDurations(item) || !(value >= 0))
            return null;
        const morae = window.decodeSequence(item.moraeJson);
        const durations = window.decodeSequence(item.moraDurationsJson);
        if (!morae.length || durations.length !== morae.length)
            return null;
        const editor = editorContent.pitchEditor;
        const speed = window.normalizeMethod(item.method, item.language || "ja") === "reference-matching";
        const scaled = durations.map((duration, index) => {
            const pause = !!morae[index].pause;
            if (!(Number(duration) > 0) || (name === "moraDuration" ? pause && !speed : !pause))
                return duration;
            const next = previous > 0 ? Number(duration) * value / previous : value;
            return Math.max(editor.minimumDurationAt(index), Math.min(editor.maximumDurationAt(index), next));
        });
        const starts = editor.currentPositionValues();
        const positions = [0];
        for (let index = 1; index < morae.length; ++index) {
            const gap = starts[index] - starts[index - 1];
            const before = Number(durations[index - 1]);
            positions.push(positions[index - 1] + (before > 0 ? gap * scaled[index - 1] / before : gap));
        }
        return {durations: scaled, positions: positions};
    }

    function updateUtteranceText(index, text) {
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        if (item.content === text)
            return;
        // 連続した入力を1回の取り消しにまとめる。
        window.beginHistoryChange("text:" + item.utteranceId, true);
        // 書き換える前の文章の合成は使わないので、待たずに止めて解析と次のプレビューを先に進める。
        if (window.pendingUtteranceId === item.utteranceId && !window.playbackQueueActive
                && !window.saveRequestPending)
            window.cancelSynthesis();
        if (index === window.selectedIndex)
            window.clearSynthesisView();
        utterances.setProperty(index, "content", text);
        utterances.setProperty(index, "reading", "");
        utterances.setProperty(index, "moraeJson", "[]");
        utterances.setProperty(index, "pointsJson", "[]");
        utterances.setProperty(index, "pitchFramesJson", "[]");
        utterances.setProperty(index, "moraDurationsJson", "[]");
        utterances.setProperty(index, "moraPositionsJson", "[]");
        utterances.setProperty(index, "autoPointsJson", "[]");
        utterances.setProperty(index, "autoMoraDurationsJson", "[]");
        utterances.setProperty(index, "autoMoraPositionsJson", "[]");
        utterances.setProperty(index, "autoPitchFramesJson", "[]");
        utterances.setProperty(index, "phonemeOverridesJson", "[]");
        utterances.setProperty(index, "manualPitchEdited", false);
        utterances.setProperty(index, "manualMoraDurationEdited", false);
        markUtteranceDirty(index);
        selectUtterance(index);
        window.appBackend.clearError();
        textAnalysisTimer.utteranceId = utterances.get(index).utteranceId;
        textAnalysisTimer.restart();
        window.requestMissingProsodyPreview(index);
    }

    // ノートの音程や時間を変えた後の、描いた線のフレーム。変わらなければ null。
    function framesFollowingNotes(item, points, durations, positions) {
        const editor = editorContent.phonemeEditor;
        const frames = editor.trimmedFrames(window.decodeSequence(item.pitchFramesJson));
        const next = editor.trimmedFrames(editor.framesFollowingNotes(frames, {
            points: window.decodeSequence(item.pointsJson),
            positions: window.displayedMoraPositions(item),
            durations: window.displayedMoraDurations(item)
        }, {points: points, positions: positions, durations: durations}));
        return JSON.stringify(next) === JSON.stringify(frames) ? null : next;
    }

    function setFollowingFrames(frames) {
        if (!frames)
            return;
        utterances.setProperty(selectedIndex, "pitchFramesJson", JSON.stringify(frames));
        editorContent.phonemeEditor.manualFrames = frames;
    }

    function updatePitchPoints(points) {
        if (!utterances.count)
            return;
        const pointsJson = JSON.stringify(points);
        if (current().pointsJson === pointsJson && current().manualPitchEdited)
            return;
        const frames = window.framesFollowingNotes(current(), points,
                window.displayedMoraDurations(current()), window.displayedMoraPositions(current()));
        window.beginHistoryChange("pitch:" + current().utteranceId, false);
        window.setFollowingFrames(frames);
        utterances.setProperty(selectedIndex, "pointsJson", pointsJson);
        utterances.setProperty(selectedIndex, "manualPitchEdited", true);
        if (!current().applyPitch) {
            utterances.setProperty(selectedIndex, "applyPitch", true);
        }
        markUtteranceDirty(selectedIndex);
        window.scheduleAutoPreview();
    }

    function hasManualPitchFrames(item) {
        return window.decodeSequence(item ? item.pitchFramesJson : "")
                .some(value => Math.abs(Number(value)) > .1);
    }

    function updatePitchFrames(frames) {
        if (!utterances.count)
            return;
        const framesJson = JSON.stringify(frames);
        if (current().pitchFramesJson === framesJson && current().manualPitchEdited)
            return;
        window.beginHistoryChange("pitchframes:" + current().utteranceId, false);
        utterances.setProperty(selectedIndex, "pitchFramesJson", framesJson);
        utterances.setProperty(selectedIndex, "manualPitchEdited", true);
        if (!current().applyPitch) {
            utterances.setProperty(selectedIndex, "applyPitch", true);
        }
        markUtteranceDirty(selectedIndex);
        window.scheduleAutoPreview();
    }

    function applyAutomaticFramePitch(index, automaticFrames, frameMs) {
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        const step = Number(frameMs) > 0 ? Number(frameMs) : 10;
        const previousStep = Number(item.autoFrameMs) > 0 ? Number(item.autoFrameMs) : 10;
        // 描いた線は自動の曲線と同じ間隔で持つ。方式によって間隔が違う（参照照合は 5 ms）ので、変わったら同じ時刻に並べ直す。
        let manualFrames = null;
        if (step !== previousStep) {
            const frames = window.decodeSequence(item.pitchFramesJson);
            if (frames.some(value => Number(value) !== 0)) {
                manualFrames = editorContent.phonemeEditor.framesAtStep(frames, previousStep, step);
                utterances.setProperty(index, "pitchFramesJson", JSON.stringify(manualFrames));
            }
        }
        utterances.setProperty(index, "autoPitchFramesJson", JSON.stringify(automaticFrames));
        utterances.setProperty(index, "autoFrameMs", step);
        if (index === window.selectedIndex && editorContent.phonemeEditor) {
            const editor = editorContent.phonemeEditor;
            editor.frameMs = step;
            if (manualFrames)
                editor.manualFrames = manualFrames;
            editor.autoFrames = automaticFrames.slice();
        }
    }

    function updateMoraTiming(durations, positions) {
        if (!utterances.count)
            return;
        const item = current();
        const durationsJson = JSON.stringify(durations);
        const positionsJson = JSON.stringify(window.normalizedMoraPositions(positions));
        if (item.moraDurationsJson === durationsJson
                && item.moraPositionsJson === positionsJson
                && item.manualMoraDurationEdited)
            return;
        const frames = window.framesFollowingNotes(item, window.decodeSequence(item.pointsJson),
                durations, window.normalizedMoraPositions(positions));
        window.beginHistoryChange("timing:" + item.utteranceId, true);
        window.setFollowingFrames(frames);
        utterances.setProperty(selectedIndex, "moraDurationsJson", durationsJson);
        utterances.setProperty(selectedIndex, "moraPositionsJson", positionsJson);
        utterances.setProperty(selectedIndex, "manualMoraDurationEdited", true);
        markUtteranceDirty(selectedIndex);
        window.scheduleTimingProsodyPreview(selectedIndex);
        window.scheduleAutoPreview();
    }

    function updateTimingAndPitch(durations, positions, points) {
        if (!utterances.count)
            return;
        const item = current();
        const durationsJson = JSON.stringify(durations);
        const positionsJson = JSON.stringify(window.normalizedMoraPositions(positions));
        const pointsJson = JSON.stringify(points);
        const timingChanged = item.moraDurationsJson !== durationsJson
                || item.moraPositionsJson !== positionsJson;
        const pitchChanged = item.pointsJson !== pointsJson;
        if (!timingChanged && !pitchChanged)
            return;
        const frames = window.framesFollowingNotes(item, points, durations,
                window.normalizedMoraPositions(positions));
        window.beginHistoryChange("note:" + item.utteranceId, false);
        window.setFollowingFrames(frames);
        if (timingChanged) {
            utterances.setProperty(selectedIndex, "moraDurationsJson", durationsJson);
            utterances.setProperty(selectedIndex, "moraPositionsJson", positionsJson);
            utterances.setProperty(selectedIndex, "manualMoraDurationEdited", true);
        }
        if (pitchChanged) {
            utterances.setProperty(selectedIndex, "pointsJson", pointsJson);
            utterances.setProperty(selectedIndex, "manualPitchEdited", true);
            if (!item.applyPitch)
                utterances.setProperty(selectedIndex, "applyPitch", true);
        }
        markUtteranceDirty(selectedIndex);
        if (timingChanged)
            window.scheduleTimingProsodyPreview(selectedIndex);
        window.scheduleAutoPreview();
    }

    function updateMoraStart(position, startMs) {
        if (!utterances.count || position < 0 || position >= editorContent.pitchEditor.morae.length)
            return;
        if (position === 0)
            return;
        if (!Number.isFinite(Number(startMs)))
            return;
        editorContent.pitchEditor.setPositionAtMS(position, Number(startMs), false);
    }

    function updateMoraDuration(position, durationMs) {
        if (!utterances.count || position < 0 || position >= editorContent.pitchEditor.morae.length)
            return;
        if (!Number.isFinite(Number(durationMs)))
            return;
        editorContent.pitchEditor.setDurationAtMS(position, Number(durationMs));
    }

    readonly property var menuDialogs: ({about: dialogs.aboutDialog})

    readonly property var selfTestContext: ({window: window, utterances: utterances, editorContent: editorContent, analyzeTimer: analyzeTimer, textAnalysisTimer: textAnalysisTimer})

    readonly property var intonationLabContext: ({window: window, utterances: utterances, prepareTimer: intonationLabPrepareTimer, qt: Qt})

    readonly property var historyCoreContext: ({window: window, utterances: utterances, mergeTimer: historyMergeTimer})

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
        window.synthesisUnits = [];
        window.synthesisWaveformMin = [];
        window.synthesisWaveformMax = [];
        window.synthesisPitchBase = null;
        window.synthesisDurationMs = 0;
        window.synthesisLeadingMarginMs = 0;
        window.synthesisViewUtteranceId = "";
        window.synthesisViewRevision = -1;
        window.synthesisViewStale = false;
    }

    function updateSynthesisViewFromBackend(utteranceId, revision) {
        let result;
        try {
            result = JSON.parse(window.appBackend.synthesisJson || "{}");
        } catch (error) {
            window.clearSynthesisView();
            return;
        }
        if (!result || !Array.isArray(result.units)) {
            window.clearSynthesisView();
            return;
        }
        window.synthesisUnits = window.copySequence(result.units);
        window.synthesisWaveformMin = window.copySequence(result.waveform_min);
        window.synthesisWaveformMax = window.copySequence(result.waveform_max);
        window.synthesisPitchBase = result.pitch_base && Array.isArray(result.pitch_base.hz)
                ? result.pitch_base : null;
        window.synthesisDurationMs = Number(result.duration_ms) || 0;
        window.synthesisLeadingMarginMs = Number(result.leading_margin_ms) || 0;
        window.synthesisViewUtteranceId = String(utteranceId || "");
        window.synthesisViewRevision = Number(revision);
        window.synthesisViewStale = false;
    }

    function hasCurrentSynthesisView() {
        if (!utterances.count || !window.synthesisUnits.length || window.synthesisViewStale)
            return false;
        const item = window.current();
        return !!item
                && window.synthesisViewUtteranceId === item.utteranceId
                && window.synthesisViewRevision === item.revision;
    }

    function hasCurrentSynthesisLayout() {
        if (!utterances.count || window.synthesisViewRevision < 0)
            return false;
        const item = window.current();
        return !!item && window.synthesisViewUtteranceId === item.utteranceId;
    }

    function extendedEditorUnits(morae, durations, positions,
                                 defaultMoraDuration, defaultPauseDuration) {
        if (window.hasCurrentSynthesisView())
            return window.synthesisUnits;

        const source = window.copySequence(morae);
        const durationValues = window.copySequence(durations);
        const positionValues = window.copySequence(positions);
        const hasPositions = positionValues.length >= source.length
                && source.every((value, index) =>
                                    Number.isFinite(Number(positionValues[index])));
        const units = [];
        let fallbackStart = 0;
        for (let index = 0; index < source.length; ++index) {
            const mora = source[index] || {};
            const pause = !!mora.pause;
            const defaultDuration = Math.max(20, Number(pause
                    ? defaultPauseDuration : defaultMoraDuration) || 120);
            const start = hasPositions
                    ? Math.max(0, Number(positionValues[index]))
                    : fallbackStart;
            let duration = defaultDuration;
            if (hasPositions && index + 1 < source.length)
                duration = Math.max(20, Number(positionValues[index + 1]) - start);
            else if (!hasPositions && Number.isFinite(Number(durationValues[index]))
                     && Number(durationValues[index]) > 0)
                duration = Math.max(20, Number(durationValues[index]));
            if (!pause) {
                const text = String(mora.mora || "");
                units.push({
                    position: index,
                    role: "mora",
                    mora: text,
                    alias: text,
                    note_start_ms: start,
                    duration_ms: duration
                });
            }
            fallbackStart = Math.max(fallbackStart, start + duration);
        }
        return units;
    }

    function markUtteranceDirty(index, markProject) {
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        utterances.setProperty(index, "revision", item.revision + 1);
        if (markProject !== false)
            window.projectDirty = true;
        if (window.synthesisViewUtteranceId === item.utteranceId
                && window.synthesisViewRevision >= 0)
            window.synthesisViewStale = true;
        if (window.audioUtteranceId === item.utteranceId)
            clearPlayback();
    }

    function hasCurrentAudio() {
        if (!utterances.count || !window.audioUtteranceId || !player.source.toString().length)
            return false;
        const item = current();
        return item.utteranceId === window.audioUtteranceId && item.revision === window.audioRevision;
    }

    function hasCachedAudio() {
        if (!window.audioUtteranceId || !player.source.toString().length)
            return false;
        const index = window.utteranceIndex(window.audioUtteranceId);
        return index >= 0 && utterances.get(index).revision === window.audioRevision;
    }

    function stopPlaybackQueue() {
        window.playbackQueueActive = false;
        window.playbackQueue = [];
        window.playbackQueueIndex = -1;
        window.pendingUtteranceId = "";
        window.pendingRevision = -1;
    }

    function replayCachedAudio() {
        if (!window.hasCachedAudio())
            return;
        window.stopPlaybackQueue();
        window.playbackRequested = false;
        window.playbackError = "";
        player.stop();
        if (player.duration > 0)
            player.position = 0;
        player.play();
    }

    function clearPlayback(stopQueue) {
        if (stopQueue !== false)
            window.stopPlaybackQueue();
        window.playbackRequested = false;
        window.playbackError = "";
        player.stop();
        player.source = "";
        window.audioUtteranceId = "";
        window.audioRevision = -1;
    }

    function assignDefaultVoicebank(suppressDirty) {
        const voice = window.defaultVoicebank();
        if (!utterances.count || !voice)
            return;
        for (let i = 0; i < utterances.count; ++i) {
            const item = utterances.get(i);
            const resolved = window.voicebankById(item.voicebankId);
            if (resolved && resolved.id !== item.voicebankId) {
                utterances.setProperty(i, "voicebankId", resolved.id);
                utterances.setProperty(i, "imagePath", resolved.image_path || "");
                markUtteranceDirty(i, suppressDirty !== true);
            } else if (!item.voicebankId) {
                utterances.setProperty(i, "voicebankId", voice.id);
                utterances.setProperty(i, "imagePath", voice.image_path || "");
                if (!String(item.content || "").trim().length && voice.suggested_language) {
                    const language = String(voice.suggested_language);
                    utterances.setProperty(i, "language", language);
                    utterances.setProperty(i, "phonemizer", "auto");
                    utterances.setProperty(i, "modelId", window.defaultModelIdForLanguage(language));
                }
                markUtteranceDirty(i, suppressDirty !== true);
            }
        }
        selectUtterance(selectedIndex);
    }

    function assignDefaultSynthesisSettings(suppressDirty) {
        if (!utterances.count)
            return;
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            let changed = false;
            const modelId = String(item.modelId || "");
            if (modelId !== "none" && !window.modelById(modelId)) {
                utterances.setProperty(index, "modelId",
                                       window.defaultModelIdForLanguage(item.language || "ja"));
                changed = true;
            }
            if (!item.aliasPolicy) {
                utterances.setProperty(index, "aliasPolicy", "auto");
                changed = true;
            }
            if (changed)
                markUtteranceDirty(index, suppressDirty !== true);
        }
        selectUtterance(selectedIndex);
    }

    function selectCombo(combo, value) {
        for (let i = 0; i < combo.count; ++i) {
            if (combo.valueAt(i) === value) {
                combo.currentIndex = i;
                return true;
            }
        }
        combo.currentIndex = -1;
        return false;
    }

    function selectUtterance(index, preservePlaybackQueue) {
        if (index < 0 || index >= utterances.count)
            return;
        const changed = index !== selectedIndex;
        if (changed) {
            if (preservePlaybackQueue === true)
                clearPlayback(false);
            else
                clearPlayback();
            window.clearSynthesisView();
        }
        selectedIndex = index;
        const item = current();
        editorContent.toneSlider.value = editorContent.toneInput.toneToValue(item.tone);
        editorContent.moraSlider.value = item.moraDuration;
        editorContent.pauseSlider.value = item.pauseDuration;
        editorContent.leadingPreutteranceSlider.value = item.leadingPreutterance;
        editorContent.intonationSlider.value = item.intonation;
        window.syncEditors(item);
        selectCombo(editorContent.voiceCombo, item.voicebankId);
        selectCombo(editorContent.speechLanguageCombo, item.language || "ja");
        selectCombo(editorContent.methodCombo,
                    window.normalizeMethod(item.method, item.language || "ja"));
        selectCombo(editorContent.phonemizerCombo,
                    item.phonemizer || window.defaultPhonemizer(item.language || "ja"));
        Qt.callLater(function() {
            if (window.selectedIndex !== index || !utterances.count)
                return;
            const selected = window.current();
            window.selectCombo(editorContent.colorCombo,
                    window.typeIdForColor(selected.voicebankId, selected.color || ""));
        });
        selectCombo(editorContent.aliasPolicyCombo, window.normalizeAliasPolicy(item.aliasPolicy));
        selectCombo(editorContent.modelCombo, item.modelId);
        editorContent.syncRendererControls();
        window.requestMissingProsodyPreview(index);
    }

    function copySequence(sequence) {
        return QmlCore.copySequence(sequence);
    }

    function decodeSequence(json) {
        return QmlCore.decodeSequence(json);
    }

    function hasManualPitch(item) {
        if (item && item.manualPitchEdited)
            return true;
        if (decodeSequence(item ? item.pointsJson : "").some(value => Math.abs(Number(value)) > .1))
            return true;
        return window.hasManualPitchFrames(item);
    }

    function hasManualMoraDurations(item) {
        return UtteranceData.hasManualMoraDurations(item);
    }

    function automaticSequence(item, name) {
        return UtteranceData.sequence(item, name);
    }

    function automaticProsodyReady(item) {
        const moraCount = decodeSequence(item ? item.moraeJson : "[]").length;
        return moraCount > 0
                && automaticSequence(item, "autoPointsJson").length === moraCount
                && automaticSequence(item, "autoMoraDurationsJson").length === moraCount
                && automaticSequence(item, "autoMoraPositionsJson").length === moraCount;
    }

    function requestMissingProsodyPreview(index) {
        if (index < 0 || index >= utterances.count)
            return;
        window.pendingProsodyPreviewIndex = index;
        prosodyPreviewTimer.restart();
    }

    function flushProsodyPreviewRequest() {
        const index = window.pendingProsodyPreviewIndex;
        if (window.batchExportActive || index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        if (!item.content.trim() || (!window.pendingProsodyPreviewRefresh && window.automaticProsodyReady(item)))
            return;
        if (window.pendingProsodyInFlight && window.pendingProsodyUtteranceId === item.utteranceId
                && window.pendingProsodyRevision === item.revision)
            return;
        const utteranceId = item.utteranceId;
        const revision = item.revision;
        Qt.callLater(function() {
            const currentIndex = window.utteranceIndex(utteranceId);
            if (currentIndex !== window.selectedIndex || currentIndex < 0)
                return;
            const selected = utterances.get(currentIndex);
            if (selected.revision !== revision
                    || (!window.pendingProsodyPreviewRefresh && window.automaticProsodyReady(selected)))
                return;
            if (window.pendingProsodyInFlight && window.pendingProsodyUtteranceId === utteranceId
                    && window.pendingProsodyRevision === revision)
                return;
            window.requestProsodyPreview(currentIndex);
        });
    }

    function syncEditors(item) {
        if (!item)
            return clearEditors();
        editorContent.pitchEditor.points = window.decodeSequence(item.pointsJson);
        editorContent.pitchEditor.autoPoints = window.automaticSequence(item, "autoPointsJson");
        editorContent.pitchEditor.morae = window.decodeSequence(item.moraeJson);
        editorContent.pitchEditor.defaultMoraDuration = item.moraDuration;
        editorContent.pitchEditor.defaultPauseDuration = item.pauseDuration;
        editorContent.pitchEditor.moraDurations = window.displayedMoraDurations(item);
        editorContent.pitchEditor.moraPositions = window.displayedMoraPositions(item);
        editorContent.phonemeEditor.manualFrames = window.decodeSequence(item.pitchFramesJson);
        editorContent.phonemeEditor.autoFrames = window.automaticSequence(item, "autoPitchFramesJson");
        editorContent.phonemeEditor.frameMs = Number(item.autoFrameMs) > 0 ? Number(item.autoFrameMs) : 10;
    }

    function clearEditors() {
        editorContent.pitchEditor.points = [];
        editorContent.pitchEditor.autoPoints = [];
        editorContent.pitchEditor.morae = [];
        editorContent.pitchEditor.moraDurations = [];
        editorContent.pitchEditor.moraPositions = [];
        editorContent.phonemeEditor.manualFrames = [];
        editorContent.phonemeEditor.autoFrames = [];
    }

    function displayedMoraDurations(item) {
        return UtteranceData.displayedMoraDurations(item);
    }

    function displayedMoraPositions(item) {
        return UtteranceData.displayedMoraPositions(item);
    }

    function normalizedMoraPositions(positions) {
        return MoraPositions.normalizedMoraPositions(positions);
    }

    function moraStartsFromCenters(centers, durations) {
        return MoraPositions.moraStartsFromCenters(centers, durations);
    }

    function applyPronunciation(index, reading, morae) {
        const old = utterances.get(index);
        const oldPoints = window.decodeSequence(old.pointsJson);
        const oldDurations = window.decodeSequence(old.moraDurationsJson);
        const oldPositions = window.decodeSequence(old.moraPositionsJson);
        if (index === window.selectedIndex)
            window.clearSynthesisView();
        const values = [];
        const durations = [];
        const positions = oldPositions.length === morae.length ? oldPositions.slice() : [];
        for (let i = 0; i < morae.length; ++i)
            values.push(i < oldPoints.length ? oldPoints[i] : 0);
        for (let i = 0; i < morae.length; ++i)
            durations.push(i < oldDurations.length ? oldDurations[i] : 0);
        utterances.setProperty(index, "reading", reading);
        utterances.setProperty(index, "moraeJson", JSON.stringify(morae));
        utterances.setProperty(index, "pointsJson", JSON.stringify(values));
        utterances.setProperty(index, "moraDurationsJson", JSON.stringify(durations));
        utterances.setProperty(index, "moraPositionsJson", JSON.stringify(positions));
        window.clearAutomaticArrays(index);
        if (index === window.selectedIndex) {
            editorContent.pitchEditor.points = values.slice();
            editorContent.pitchEditor.autoPoints = [];
            editorContent.pitchEditor.morae = morae.slice();
            editorContent.pitchEditor.moraDurations = durations.slice();
            editorContent.pitchEditor.moraPositions = positions.slice();
        }
    }

    function clearAutomaticArrays(index) {
        if (index < 0 || index >= utterances.count)
            return;
        utterances.setProperty(index, "autoPointsJson", "[]");
        utterances.setProperty(index, "autoMoraDurationsJson", "[]");
        utterances.setProperty(index, "autoMoraPositionsJson", "[]");
        utterances.setProperty(index, "autoPitchFramesJson", "[]");
        // 線にだけ前の自動の曲線を残すと、自動の音程と長さを消したノートとずれる。
        if (index === window.selectedIndex && editorContent.phonemeEditor)
            editorContent.phonemeEditor.autoFrames = [];
    }

    function applyAutomaticProsody(index, automaticPoints, automaticDurations, automaticPositions) {
        if (index < 0 || index >= utterances.count)
            return;
        const automaticStarts = window.moraStartsFromCenters(automaticPositions, automaticDurations);
        utterances.setProperty(index, "autoPointsJson", JSON.stringify(automaticPoints));
        utterances.setProperty(index, "autoMoraDurationsJson", JSON.stringify(automaticDurations));
        utterances.setProperty(index, "autoMoraPositionsJson", JSON.stringify(automaticStarts));
        if (index === window.selectedIndex) {
            const item = utterances.get(index);
            editorContent.pitchEditor.autoPoints = automaticPoints.slice();
            editorContent.pitchEditor.moraDurations = hasManualMoraDurations(item)
                    ? decodeSequence(item.moraDurationsJson) : automaticDurations.slice();
            editorContent.pitchEditor.moraPositions = window.displayedMoraPositions(item);
        }
    }

    function clearAutomaticProsody(index) {
        window.clearAutomaticArrays(index);
        if (index === window.selectedIndex) {
            const item = utterances.get(index);
            editorContent.pitchEditor.autoPoints = [];
            editorContent.pitchEditor.moraDurations = hasManualMoraDurations(item)
                    ? decodeSequence(item.moraDurationsJson) : [];
            editorContent.pitchEditor.moraPositions = window.displayedMoraPositions(item);
        }
    }

    function resetMoraDuration() {
        editorContent.moraSlider.value = 120;
        window.updateUtteranceField("moraDuration", 120);
    }

    function resetIntonation() {
        editorContent.intonationSlider.value = window.defaultIntonationStrength;
        window.updateUtteranceField("intonation", window.defaultIntonationStrength);
    }

    function resetPauseDuration() {
        editorContent.pauseSlider.value = 180;
        window.updateUtteranceField("pauseDuration", 180);
    }

    function resetTone() {
        editorContent.toneSlider.value = editorContent.toneInput.automaticValue;
        window.updateUtteranceField("tone", "");
    }

    function resetLeadingPreutterance() {
        editorContent.leadingPreutteranceSlider.value = 0;
        window.updateUtteranceField("leadingPreutterance", 0);
    }

    function addUtterance(markDirty) {
        const voice = window.defaultVoicebank();
        const language = voice && voice.suggested_language
                ? String(voice.suggested_language) : "ja";
        const phonemizer = "auto";
        const defaultFlagEntries = FlagUtils.decodeEntries(window.appBackend.defaultFlagEntries);
        utterances.append({
            utteranceId: "utterance-" + nextUtteranceId++,
            content: "",
            language: language,
            phonemizer: phonemizer,
            method: window.defaultMethod(language),
            reading: "",
            moraeJson: "[]",
            pointsJson: "[]",
            pitchFramesJson: "[]",
            moraDurationsJson: "[]",
            moraPositionsJson: "[]",
            autoPointsJson: "[]",
            autoPitchFramesJson: "[]",
            autoFrameMs: 10,
            autoMoraDurationsJson: "[]",
            autoMoraPositionsJson: "[]",
            phonemeOverridesJson: "[]",
            manualPitchEdited: false,
            manualMoraDurationEdited: false,
            trainingAccepted: false,
            labEntryId: "",
            voicebankId: voice ? voice.id : "",
            imagePath: voice ? voice.image_path || "" : "",
            modelId: window.metadataInitialized ? window.defaultModelIdForLanguage(language) : "",
            aliasPolicy: window.appBackend.defaultAliasPolicy,
            renderer: String(window.appBackend.defaultRenderer || ""),
            resampler: String(window.appBackend.defaultResampler || ""),
            wavtool: String(window.appBackend.defaultWavtool || ""),
            flagEntriesJson: FlagUtils.encodeEntries(defaultFlagEntries),
            tone: window.appBackend.defaultTone,
            color: "",
            moraDuration: window.appBackend.defaultMoraDuration,
            pauseDuration: window.appBackend.defaultPauseDuration,
            leadingPreutterance: window.appBackend.defaultLeadingPreutterance,
            intonation: window.defaultIntonationStrength,
            applyPitch: true,
            revision: 0
        });
        if (markDirty !== false)
            window.projectDirty = true;
        const newIndex = utterances.count - 1;
        selectUtterance(newIndex);
        editorContent.utteranceList.positionViewAtEnd();
        Qt.callLater(() => {
            const newCard = editorContent.utteranceList.itemAtIndex(newIndex);
            if (!newCard || !newCard.textEditor)
                return;
            newCard.textEditor.forceActiveFocus();
            newCard.textEditor.selectAll();
        });
    }

    // focusedUtteranceTextは、焦点のある発話のテキスト欄を返す。
    function focusedUtteranceText() {
        let item = window.activeFocusItem;
        while (item) {
            if (String(item.objectName || "").indexOf("utteranceText") === 0)
                return item;
            item = item.parent;
        }
        return null;
    }

    function removeUtterance() {
        if (!utterances.count)
            return;
        // テキスト欄のDeleteは文字削除に譲る。発話は消さない。
        const editor = window.focusedUtteranceText();
        if (editor && String(editor.text || "").length)
            return;
        window.beginHistoryChange("remove:" + window.current().utteranceId, false);
        clearPlayback();
        utterances.remove(selectedIndex);
        window.projectDirty = true;
        if (!utterances.count) {
            selectedIndex = 0;
            window.clearEditors();
            window.endHistoryGesture();
            return;
        }
        selectedIndex = Math.min(selectedIndex, utterances.count - 1);
        selectUtterance(selectedIndex);
        window.endHistoryGesture();
    }

    function duplicateUtterance(index) {
        if (index < 0 || index >= utterances.count)
            return;
        const source = utterances.get(index);
        window.beginHistoryChange("duplicate:" + source.utteranceId, false);
        const copy = HistoryCore.savedUtteranceItem(HistoryCore.historyUtterance(source));
        copy.utteranceId = "utterance-" + nextUtteranceId++;
        utterances.insert(index + 1, copy);
        window.projectDirty = true;
        window.endHistoryGesture();
        selectUtterance(index + 1);
        editorContent.utteranceList.positionViewAtIndex(index + 1, ListView.Contain);
    }

    function moveUtterance(delta) {
        const target = selectedIndex + delta;
        if (target < 0 || target >= utterances.count)
            return;
        window.clearPlayback();
        utterances.move(selectedIndex, target, 1);
        window.projectDirty = true;
        selectedIndex = target;
        editorContent.utteranceList.positionViewAtIndex(target, ListView.Contain);
    }

    function hasPlayableTextFrom(startIndex) {
        const first = Math.max(0, Number(startIndex) || 0);
        for (let index = first; index < utterances.count; ++index) {
            if (utterances.get(index).reading.length)
                return true;
        }
        return false;
    }

    function hasExportableText() {
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            if (item.reading.length || item.content.trim().length)
                return true;
        }
        return false;
    }

    function hasUstxExportableText() {
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            if (item.method === "waveform-synthesis" && (item.reading.length || item.content.trim().length))
                return true;
        }
        return false;
    }

    function startPlaybackQueue(startIndex) {
        if (window.appBackend.busy || window.batchExportActive || window.playbackQueueActive)
            return;
        const first = Math.max(0, Number(startIndex) || 0);
        const queue = [];
        for (let index = first; index < utterances.count; ++index) {
            if (utterances.get(index).reading.length)
                queue.push(index);
        }
        if (!queue.length)
            return;

        window.stopPlaybackQueue();
        window.clearPlayback(false);
        window.playbackQueue = queue;
        window.playbackQueueIndex = 0;
        window.playbackQueueActive = true;
        window.appBackend.clearLogs();
        window.showLogWindow();
        window.playNextPlaybackItem();
    }

    function playNextPlaybackItem() {
        if (!window.playbackQueueActive)
            return;
        if (window.playbackQueueIndex >= window.playbackQueue.length) {
            window.finishPlaybackQueue();
            return;
        }

        const index = Number(window.playbackQueue[window.playbackQueueIndex]);
        if (index < 0 || index >= utterances.count || !utterances.get(index).reading.length) {
            ++window.playbackQueueIndex;
            Qt.callLater(window.playNextPlaybackItem);
            return;
        }

        window.selectUtterance(index, true);
        window.clearPlayback(false);
        const item = utterances.get(index);
        window.pendingUtteranceId = item.utteranceId;
        window.pendingRevision = item.revision;
        window.appBackend.synthesize(window.buildSynthesisRequest(item));
    }

    function finishPlaybackQueue() {
        const closeLog = window.appBackend.closeLogOnSuccess;
        window.stopPlaybackQueue();
        if (closeLog)
            window.closeLogWindow();
    }

    function synthesizeCurrent() {
        const item = current();
        if (!item || !item.reading)
            return;
        autoPreviewTimer.stop();
        window.autoPreviewPending = false;
        if (window.appBackend.busy) {
            // 生成中のプレビューを使い、二重合成を避ける。
            if (window.pendingUtteranceId === item.utteranceId
                    && window.pendingRevision === item.revision)
                window.autoplayPreview = true;
            return;
        }
        clearPlayback();
        window.autoplayPreview = true;
        window.pendingUtteranceId = item.utteranceId;
        window.pendingRevision = item.revision;
        window.appBackend.clearLogs();
        window.showLogWindow();
        window.appBackend.synthesize(window.buildSynthesisRequest(item));
    }

    function cancelSynthesis() {
        if (!window.appBackend.busy || window.batchExportActive || !window.pendingUtteranceId.length)
            return;
        autoPreviewTimer.stop();
        window.autoPreviewPending = false;
        window.autoplayPreview = false;
        window.appBackend.cancelSynthesis();
    }

    function scheduleAutoPreview() {
        if (!window.appBackend.autoPreviewEnabled || window.batchExportActive
                || window.saveRequestPending || window.playbackQueueActive || !utterances.count)
            return;
        const item = current();
        if (!item || !item.reading)
            return;
        window.autoPreviewPending = true;
        autoPreviewTimer.restart();
    }

    function scheduleExtendedEditorWaveform() {
        if (!editorContent.extendedPitchEditorVisible || window.hasCurrentSynthesisView())
            return;
        window.scheduleAutoPreview();
    }

    function scheduleTimingProsodyPreview(index) {
        if (window.batchExportActive || index < 0 || index >= utterances.count)
            return;
        timingProsodyTimer.utteranceId = utterances.get(index).utteranceId;
        timingProsodyTimer.restart();
    }

    function refreshPreview() {
        if (!window.appBackend.autoPreviewEnabled || window.batchExportActive
                || window.saveRequestPending || window.playbackQueueActive || !utterances.count) {
            window.autoPreviewPending = false;
            return;
        }
        if (window.appBackend.busy)
            return;
        window.autoPreviewPending = false;
        const item = current();
        if (!item || !item.reading || window.hasCurrentAudio())
            return;
        window.autoplayPreview = false;
        window.pendingUtteranceId = item.utteranceId;
        window.pendingRevision = item.revision;
        window.appBackend.synthesize(window.buildSynthesisRequest(item));
    }

    function seekPreview(positionMs) {
        if (!window.hasCurrentAudio())
            return;
        if (window.playerMedia.playbackState === MediaPlayer.PlayingState)
            window.playerMedia.pause();
        const duration = window.playerMedia.duration;
        const clamped = Math.max(0, Math.min(duration > 0 ? duration : positionMs, positionMs));
        window.playerMedia.position = clamped;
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
        return SynthesisRequest.prosody(item, requestId, { host: window });
    }

    function onReferenceIndexBuilding(index) {
        if (index < 0 || index >= utterances.count)
            return;
        const item = utterances.get(index);
        window.referenceIndexPreviewUtteranceId = item.utteranceId;
        window.referenceIndexPreviewRevision = item.revision;
        window.showReferenceIndexDialog();
        referenceIndexPreviewTimer.restart();
    }

    function showReferenceIndexDialog() {
        if (window.metadataReloadActive)
            return;
        window.metadataReloadStage = "referenceIndex";
        if (window.referenceIndexDialogShown)
            return;
        window.referenceIndexDialogShown = true;
        dialogs.metadataReloadDialog.open();
    }

    function cancelActiveReferenceIndexes() {
        const jobs = window.appBackend.referenceIndexJobs || [];
        for (const job of jobs) {
            if (job.state === "queued" || job.state === "building")
                window.appBackend.cancelReferenceIndex(String(job.id));
        }
    }

    function retryReferenceIndexPreview() {
        if (window.appBackend.referenceIndexBuilding || !window.referenceIndexPreviewUtteranceId.length)
            return;
        referenceIndexPreviewTimer.stop();
        const utteranceId = window.referenceIndexPreviewUtteranceId;
        const revision = window.referenceIndexPreviewRevision;
        window.referenceIndexPreviewUtteranceId = "";
        window.referenceIndexPreviewRevision = -1;
        if (window.appBackend.error.length)
            return;
        const index = window.utteranceIndex(utteranceId);
        if (index < 0 || utterances.get(index).revision !== revision
                || (window.referenceIndexRetriedUtteranceId === utteranceId
                    && window.referenceIndexRetriedRevision === revision))
            return;
        window.referenceIndexRetriedUtteranceId = utteranceId;
        window.referenceIndexRetriedRevision = revision;
        window.requestProsodyPreview(index);
    }

    function requestProsodyPreview(index) {
        UtteranceCore.requestProsodyPreview(window.utteranceCoreContext, index);
    }

    function buildExportQueue(selectedOnly) {
        const queue = [];
        if (selectedOnly) {
            if (utterances.count && window.current().reading.length)
                queue.push(window.selectedIndex);
            return queue;
        }
        for (let index = 0; index < utterances.count; ++index) {
            if (utterances.get(index).reading.length)
                queue.push(index);
        }
        return queue;
    }

    function beginBatchExport(directory, mode, queue, withSidecars) {
        if (!directory || !directory.toString().length || !queue.length || window.appBackend.busy)
            return;
        // Web版は1件ずつダウンロードせず、ZIPにまとめて最後に1回だけ保存する。
        // デスクトップではbeginBatchArchiveがfalseを返すので、フォルダへ保存する。
        window.batchArchiveActive = mode === "save"
                && window.appBackend.beginBatchArchive("utautts-wav.zip");
        window.batchExportDirectory = directory;
        window.batchExportMode = mode;
        window.batchExportWithSidecars = withSidecars === true;
        window.batchExportQueue = queue;
        window.batchExportNameCounts = ({});
        window.batchExportOriginalIndex = window.selectedIndex;
        window.batchExportIndex = 0;
        window.batchExportCompleted = 0;
        window.batchExportCancelRequested = false;
        window.dragExportFiles = [];
        window.batchExportActive = true;
        window.batchAnalysisUtteranceId = "";
        window.clearPlayback();
        window.pendingUtteranceId = "";
        window.pendingRevision = -1;
        window.pendingProsodyRequestId = "";
        window.pendingProsodyInFlight = false;
        window.pendingProsodyUtteranceId = "";
        window.pendingProsodyRevision = -1;
        window.appBackend.clearLogs();
        window.showLogWindow();
        dialogs.batchExportProgressDialog.open();
        Qt.callLater(function() { window.synthesizeBatchItem(); });
    }

    function startBatchExport(directory, withSidecars, mode) {
        const queue = [];
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            if (item.reading.length || item.content.trim().length)
                queue.push(index);
        }
        window.beginBatchExport(directory, mode || "save", queue, withSidecars);
    }

    function startDragExport(directory) {
        if (!directory || !directory.toString().length)
            return;
        const queue = window.buildExportQueue(window.dragExportSelectedOnly);
        if (!queue.length)
            return;
        window.batchExportDirectory = directory;
        window.dragExportReady = false;
        window.beginBatchExport(window.batchExportDirectory, "drag", queue);
    }

    function synthesizeBatchItem() {
        if (!window.batchExportActive)
            return;
        if (window.batchExportCancelRequested) {
            window.finishBatchExport(false);
            return;
        }
        if (window.batchAnalysisUtteranceId.length)
            return;
        if (window.appBackend.busy) {
            Qt.callLater(function() { window.synthesizeBatchItem(); });
            return;
        }
        while (window.batchExportIndex < window.batchExportQueue.length) {
            const index = window.batchExportQueue[window.batchExportIndex];
            const item = utterances.get(index);
            if (!item.reading.length) {
                window.batchAnalysisUtteranceId = item.utteranceId;
                window.analyzeUtterance(index);
                return;
            }
            ++window.batchExportIndex;
            window.selectUtterance(index);
            const requestItem = utterances.get(index);
            window.pendingUtteranceId = requestItem.utteranceId;
            window.pendingRevision = requestItem.revision;
            window.appBackend.synthesize(window.buildSynthesisRequest(requestItem));
            return;
        }
        window.finishBatchExport(true);
    }

    // cancelBatchExportは、書き出しの途中で止める。合成中の1件は終わってから止める。
    function cancelBatchExport() {
        if (!window.batchExportActive)
            return;
        window.batchExportCancelRequested = true;
        if (!window.appBackend.busy)
            window.finishBatchExport(false);
    }

    function finishBatchExport(success) {
        if (!window.batchExportActive)
            return;
        const cancelled = window.batchExportCancelRequested;
        const wasDragExport = window.batchExportMode === "drag";
        // Web版の一括書き出しは、ここでZIPを1回だけ保存する。
        if (window.batchArchiveActive) {
            window.batchArchiveActive = false;
            if (success && !window.appBackend.finishBatchArchive())
                success = false;
            else if (!success)
                window.appBackend.cancelBatchArchive();
        }
        const dragExportSucceeded = success && wasDragExport;
        const files = window.dragExportFiles.slice();
        window.batchExportActive = false;
        dialogs.batchExportProgressDialog.close();
        window.batchExportCancelRequested = false;
        window.batchAnalysisUtteranceId = "";
        window.batchExportMode = "";
        window.batchExportQueue = [];
        window.pendingUtteranceId = "";
        window.pendingRevision = -1;
        const failureDetail = success || cancelled ? ""
                : window.appBackend.error.length ? window.appBackend.error : window.playbackError;
        window.showStatusNotice(window.translator.tr(success ? "main.batchExport.done"
                                                     : cancelled ? "main.batchExport.cancelled"
                                                                 : "main.batchExport.failed")
                                + (failureDetail.length ? "\n" + failureDetail : ""));
        if (utterances.count)
            window.selectUtterance(Math.min(window.batchExportOriginalIndex, utterances.count - 1));
        if (success && (window.appBackend.closeLogOnSuccess || wasDragExport))
            window.closeLogWindow();
        if (dragExportSucceeded && files.length) {
            window.dragExportFiles = window.dragFilesWithExo(files);
            window.dragExportReady = true;
            if (dragTargetWindowLoader.item)
                window.showAuxiliaryWindow(dragTargetWindowLoader.item);
        } else if (!success && wasDragExport) {
            window.dragExportReady = false;
        }
    }

    function dragFilesWithExo(files) {
        const exo = window.appBackend.writeDragExo(window.batchExportDirectory, files, window.dragExportFrameRate);
        return exo && exo.toString().length ? [exo] : files;
    }
}
