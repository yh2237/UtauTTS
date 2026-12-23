#pragma once

#include <QObject>
#include <QByteArray>
#ifndef UTAUTTS_WASM
#include <QFuture>
#include <QFutureSynchronizer>
#endif
#include <QHash>
#include <QList>
#include <QSet>
#include <QTemporaryDir>
#include <QTimer>
#include <QUrl>
#include <QStringList>
#include <QVariantList>
#include <QVariantMap>
#include <cstdint>
#include <functional>
#include <utility>

class QBuffer;
class QFile;
class QNetworkAccessManager;
class QNetworkReply;
class QSettings;
class QTranslator;
class QZipWriter;

QStringList updateLockPaths(const QString &target);
bool updateInProgress();

class Backend final : public QObject {
    Q_OBJECT
    Q_PROPERTY(bool connected READ connected NOTIFY connectedChanged)
    Q_PROPERTY(bool busy READ busy NOTIFY busyChanged)
    Q_PROPERTY(QVariantList referenceIndexes READ referenceIndexes NOTIFY referenceIndexesChanged)
    Q_PROPERTY(QVariantList referenceIndexJobs READ referenceIndexJobs NOTIFY referenceIndexChanged)
    Q_PROPERTY(bool referenceIndexBuilding READ referenceIndexBuilding NOTIFY referenceIndexChanged)
    Q_PROPERTY(double referenceIndexProgress READ referenceIndexProgress NOTIFY referenceIndexChanged)
    Q_PROPERTY(QString logOperationKind READ logOperationKind NOTIFY logOperationChanged)
    Q_PROPERTY(QString logOperationState READ logOperationState NOTIFY logOperationChanged)
    Q_PROPERTY(QString error READ error NOTIFY errorChanged)
    Q_PROPERTY(QVariantList voicebanks READ voicebanks NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList models READ models NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList languages READ languages NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList renderers READ renderers NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList resamplers READ resamplers NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList wavtools READ wavtools NOTIFY metadataChanged)
    Q_PROPERTY(QVariantMap retiredModels READ retiredModels NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList referenceProviders READ referenceProviders NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList settingDefinitions READ settingDefinitions NOTIFY metadataChanged)
    Q_PROPERTY(QVariantList dictionaryEntries READ dictionaryEntries NOTIFY dictionaryChanged)
    Q_PROPERTY(QString defaultModelId READ defaultModelId NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultVoicebankId READ defaultVoicebankId NOTIFY voicebankSettingsChanged)
    Q_PROPERTY(QString analysisRequestId READ analysisRequestId NOTIFY analysisChanged)
    Q_PROPERTY(QString analysisSourceText READ analysisSourceText NOTIFY analysisChanged)
    Q_PROPERTY(QString analysisJson READ analysisJson NOTIFY analysisChanged)
    Q_PROPERTY(QString prosodyRequestId READ prosodyRequestId NOTIFY prosodyChanged)
    Q_PROPERTY(QString prosodyJson READ prosodyJson NOTIFY prosodyChanged)
    Q_PROPERTY(QString synthesisJson READ synthesisJson NOTIFY synthesisChanged)
    Q_PROPERTY(QUrl previewUrl READ previewUrl NOTIFY previewReady)
    Q_PROPERTY(bool darkMode READ darkMode NOTIFY themeChanged)
    Q_PROPERTY(QString language READ language NOTIFY languageChanged)
    Q_PROPERTY(bool onboardingCompleted READ onboardingCompleted NOTIFY onboardingChanged)
    Q_PROPERTY(bool closeLogOnSuccess READ closeLogOnSuccess NOTIFY logSettingsChanged)
    Q_PROPERTY(bool updateCheckEnabled READ updateCheckEnabled NOTIFY updateSettingsChanged)
    Q_PROPERTY(bool preReleaseUpdateCheckEnabled READ preReleaseUpdateCheckEnabled NOTIFY updateSettingsChanged)
    Q_PROPERTY(int previewCacheFileCount READ previewCacheFileCount NOTIFY cacheSettingsChanged)
    Q_PROPERTY(bool autoPreviewEnabled READ autoPreviewEnabled NOTIFY editorSettingsChanged)
    Q_PROPERTY(bool extendedDetailsVisible READ extendedDetailsVisible NOTIFY editorSettingsChanged)
    Q_PROPERTY(bool tachieVisible READ tachieVisible NOTIFY editorSettingsChanged)
    Q_PROPERTY(int tachieWidth READ tachieWidth NOTIFY editorSettingsChanged)
    Q_PROPERTY(int parameterWidth READ parameterWidth NOTIFY editorSettingsChanged)
    Q_PROPERTY(QString ffmpegPath READ ffmpegPath NOTIFY ffmpegSettingsChanged)
    Q_PROPERTY(QString audioOutputDeviceId READ audioOutputDeviceId NOTIFY audioOutputSettingsChanged)
    Q_PROPERTY(int defaultMoraDuration READ defaultMoraDuration NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(int defaultPauseDuration READ defaultPauseDuration NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(int defaultLeadingPreutterance READ defaultLeadingPreutterance NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(double defaultIntonationStrength READ defaultIntonationStrength NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QVariantMap synthesisSettings READ synthesisSettings NOTIFY synthesisSettingsChanged)
    Q_PROPERTY(QString defaultTone READ defaultTone NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultAliasPolicy READ defaultAliasPolicy NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultRenderer READ defaultRenderer NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultResampler READ defaultResampler NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultWavtool READ defaultWavtool NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(QString defaultFlagEntries READ defaultFlagEntries NOTIFY synthesisDefaultsChanged)
    Q_PROPERTY(bool exportTextWithWav READ exportTextWithWav NOTIFY exportSettingsChanged)
    Q_PROPERTY(bool exportLabWithWav READ exportLabWithWav NOTIFY exportSettingsChanged)
    Q_PROPERTY(QString exportTextEncoding READ exportTextEncoding NOTIFY exportSettingsChanged)
    Q_PROPERTY(QString exportDirectory READ exportDirectory NOTIFY exportSettingsChanged)
    Q_PROPERTY(QString defaultExportDirectory READ defaultExportDirectory CONSTANT)
    Q_PROPERTY(bool exportOverwrite READ exportOverwrite NOTIFY exportSettingsChanged)
    Q_PROPERTY(QString synthesizeShortcut READ synthesizeShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString saveProjectShortcut READ saveProjectShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString reloadVoicebanksShortcut READ reloadVoicebanksShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString addUtteranceShortcut READ addUtteranceShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString removeUtteranceShortcut READ removeUtteranceShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString undoShortcut READ undoShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString redoShortcut READ redoShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString exportShortcut READ exportShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QString exportAllShortcut READ exportAllShortcut NOTIFY shortcutSettingsChanged)
    Q_PROPERTY(QStringList recentProjects READ recentProjects NOTIFY recentProjectsChanged)
    Q_PROPERTY(QStringList logLines READ logLines NOTIFY logsChanged)
    Q_PROPERTY(QString settingsError READ settingsError NOTIFY settingsErrorChanged)
public:
    explicit Backend(QObject *parent = nullptr);
    ~Backend() override;
    bool connected() const { return m_handle != 0; }
    bool busy() const { return m_busy; }
    QString error() const { return m_error; }
    QVariantList voicebanks() const { return m_voicebanks; }
    QVariantList models() const { return m_models; }
    QVariantList languages() const { return m_languages; }
    QVariantList renderers() const { return m_renderers; }
    QVariantList resamplers() const { return m_resamplers; }
    QVariantList wavtools() const { return m_wavtools; }
    QVariantMap retiredModels() const { return m_retiredModels; }
    QVariantList referenceProviders() const { return m_referenceProviders; }
    QVariantList settingDefinitions() const { return m_settingDefinitions; }
    QVariantList dictionaryEntries() const { return m_dictionaryEntries; }
    QString defaultModelId() const { return m_defaultModelId; }
    QString defaultVoicebankId() const { return m_defaultVoicebankId; }
    QString analysisRequestId() const { return m_analysisRequestId; }
    QString analysisSourceText() const { return m_analysisSourceText; }
    QString analysisJson() const { return m_analysisJson; }
    QString prosodyRequestId() const { return m_prosodyRequestId; }
    QString prosodyJson() const { return m_prosodyJson; }
    QString synthesisJson() const { return m_synthesisJson; }
    QUrl previewUrl() const { return m_previewUrl; }
    QVariantList referenceIndexes() const { return m_referenceIndexes; }
    QVariantList referenceIndexJobs() const { return m_referenceIndexJobs; }
    bool referenceIndexBuilding() const { return m_referenceIndexBuilding; }
    double referenceIndexProgress() const { return m_referenceIndexProgress; }
    QString logOperationKind() const { return m_logOperationKind; }
    QString logOperationState() const { return m_logOperationState; }
    bool darkMode() const { return m_darkMode; }
    QString language() const { return m_language; }
    bool onboardingCompleted() const { return m_onboardingCompleted; }
    bool closeLogOnSuccess() const { return m_closeLogOnSuccess; }
    bool updateCheckEnabled() const { return m_updateCheckEnabled; }
    bool preReleaseUpdateCheckEnabled() const { return m_preReleaseUpdateCheckEnabled; }
    int previewCacheFileCount() const { return m_previewCacheFileCount; }
    bool autoPreviewEnabled() const { return m_autoPreviewEnabled; }
    bool extendedDetailsVisible() const { return m_extendedDetailsVisible; }
    bool tachieVisible() const { return m_tachieVisible; }
    int tachieWidth() const { return m_tachieWidth; }
    int parameterWidth() const { return m_parameterWidth; }
    QString ffmpegPath() const { return m_ffmpegPath; }
    QString audioOutputDeviceId() const { return m_audioOutputDeviceId; }
    int defaultMoraDuration() const;
    int defaultPauseDuration() const;
    int defaultLeadingPreutterance() const;
    double defaultIntonationStrength() const;
    QVariantMap synthesisSettings() const { return m_synthesisSettings; }
    QString defaultTone() const { return m_defaultTone; }
    QString defaultAliasPolicy() const { return m_defaultAliasPolicy; }
    QString defaultRenderer() const { return m_defaultRenderer; }
    QString defaultResampler() const { return m_defaultResampler; }
    QString defaultWavtool() const { return m_defaultWavtool; }
    QString defaultFlagEntries() const { return m_defaultFlagEntries; }
    bool exportTextWithWav() const { return m_exportTextWithWav; }
    bool exportLabWithWav() const { return m_exportLabWithWav; }
    QString exportTextEncoding() const { return m_exportTextEncoding; }
    QString exportDirectory() const { return m_exportDirectory.isEmpty() ? defaultExportDirectory() : m_exportDirectory; }
    QString defaultExportDirectory() const;
    bool exportOverwrite() const { return m_exportOverwrite; }
    QString synthesizeShortcut() const { return m_synthesizeShortcut; }
    QString saveProjectShortcut() const { return m_saveProjectShortcut; }
    QString reloadVoicebanksShortcut() const { return m_reloadVoicebanksShortcut; }
    QString addUtteranceShortcut() const { return m_addUtteranceShortcut; }
    QString removeUtteranceShortcut() const { return m_removeUtteranceShortcut; }
    QString undoShortcut() const { return m_undoShortcut; }
    QString redoShortcut() const { return m_redoShortcut; }
    QString exportShortcut() const { return m_exportShortcut; }
    QString exportAllShortcut() const { return m_exportAllShortcut; }
    QStringList recentProjects() const { return m_recentProjects; }
    QStringList logLines() const { return m_logLines; }
    QString settingsError() const { return m_settingsError; }

    Q_INVOKABLE void initialize();
    void initializeAsync();
    Q_INVOKABLE void reloadVoicebanks();
    Q_INVOKABLE void reloadRenderers();
    Q_INVOKABLE void refreshReferenceIndexes();
    Q_INVOKABLE void deleteReferenceIndex(const QString &name);
    Q_INVOKABLE void buildReferenceIndex(const QString &voicebankId, const QString &color);
    Q_INVOKABLE void cancelReferenceIndex(const QString &jobId);
    void refreshMetadataFromWasm();
    Q_INVOKABLE bool openVoiceDirectory();
    Q_INVOKABLE bool openToolDirectory(const QString &name);
    Q_INVOKABLE void beginAddVoicebanks();
    Q_INVOKABLE void installVoicebankArchives(const QVariantList &archives);
    void handlePickedVoicebankArchives();
    void handleWasmCallCompleted();
    Q_INVOKABLE void analyzeSpeech(const QString &text, const QString &requestId,
                                   const QString &language, const QString &phonemizer,
                                   const QString &voicebankId);
    Q_INVOKABLE void predictProsody(const QVariantMap &request);
    Q_INVOKABLE void synthesize(const QVariantMap &request);
    Q_INVOKABLE void cancelSynthesis();
    Q_INVOKABLE bool savePreview(const QUrl &destination, bool withSidecars = false);
    Q_INVOKABLE bool beginBatchArchive(const QString &fileName);
    Q_INVOKABLE bool addPreviewToBatchArchive(const QString &fileName, bool withSidecars);
    Q_INVOKABLE bool finishBatchArchive();
    Q_INVOKABLE void cancelBatchArchive();
    Q_INVOKABLE bool startFileDrag(const QVariantList &files);
    Q_INVOKABLE QUrl writeDragExo(const QUrl &directory, const QVariantList &files, int frameRate);
    Q_INVOKABLE QUrl defaultSaveFile(const QString &fileName) const;
    Q_INVOKABLE QUrl fileInDirectory(const QUrl &directory, const QString &fileName) const;
    Q_INVOKABLE QUrl exportFile(const QString &directory, const QString &fileName, int skip = 0) const;
    Q_INVOKABLE QString localFileUrl(const QString &path) const;
    Q_INVOKABLE QString localFilePath(const QUrl &url) const;
    Q_INVOKABLE bool saveProject(const QUrl &destination, const QVariantMap &project);
    Q_INVOKABLE void exportUstx(const QUrl &destination, const QVariantMap &project, const QVariantList &requests);
    Q_INVOKABLE QVariantMap loadProject(const QUrl &source);
    Q_INVOKABLE void beginOpenProject();
    void handlePickedProject();
    Q_INVOKABLE void rememberRecentProject(const QUrl &source);
    Q_INVOKABLE void clearRecentProjects();
    Q_INVOKABLE bool exportDiagnosticReport(const QUrl &destination, const QVariantMap &context);
    Q_INVOKABLE QString dictionaryFingerprint() const;
    Q_INVOKABLE QVariantMap importDictionary(const QUrl &source) const;
    Q_INVOKABLE bool exportDictionary(const QUrl &destination, const QVariantList &entries) const;
    Q_INVOKABLE void setDarkMode(bool value);
    Q_INVOKABLE void setLanguage(const QString &value);
    Q_INVOKABLE void setOnboardingCompleted(bool value);
    Q_INVOKABLE QString resolvedLanguage() const;
    Q_INVOKABLE QString loadLanguageFile(const QString &code) const;
    Q_INVOKABLE QStringList languageCodes() const;
    Q_INVOKABLE QString languageDisplayName(const QString &code) const;
    Q_INVOKABLE QVariant defaultSettingValue(const QString &field) const;
    Q_INVOKABLE QString suppressedUpdateVersion() const;
    Q_INVOKABLE void setSuppressedUpdateVersion(const QString &version);
    Q_INVOKABLE bool showNativeAboutDialog();
    Q_INVOKABLE bool startUpdateDownload(const QString &downloadUrl, const QString &version);
    Q_INVOKABLE bool installUpdate(const QString &downloadedPath, const QString &version);
    Q_INVOKABLE void cancelUpdateDownload();
    void showUpdateError(const QString &title, const QString &text);
    Q_INVOKABLE void clearLogs();
    Q_INVOKABLE void clearError();
    Q_INVOKABLE void setCloseLogOnSuccess(bool value);
    Q_INVOKABLE void setUpdateCheckEnabled(bool value);
    Q_INVOKABLE void setPreReleaseUpdateCheckEnabled(bool value);
    Q_INVOKABLE void setPreviewCacheFileCount(int value);
    Q_INVOKABLE void setAutoPreviewEnabled(bool value);
    Q_INVOKABLE void setExtendedDetailsVisible(bool value);
    Q_INVOKABLE void setTachieVisible(bool value);
    Q_INVOKABLE void setTachieWidth(int value);
    Q_INVOKABLE void setParameterWidth(int value);
    Q_INVOKABLE void setFfmpegPath(const QString &value);
    Q_INVOKABLE void setAudioOutputDeviceId(const QString &value);
    Q_INVOKABLE QString audioOutputDeviceKey(const QVariant &id) const;
    Q_INVOKABLE void setSynthesisDefaults(const QString &modelId, const QString &tone,
                                          const QString &aliasPolicy);
    Q_INVOKABLE void setRendererDefaults(const QString &renderer, const QString &resampler,
                                         const QString &wavtool, const QString &flagEntriesJson);
    Q_INVOKABLE QVariantMap parseFlags(const QString &raw, const QString &renderer = {},
                                       const QString &resampler = {});
    Q_INVOKABLE void parseFlagsAsync(const QString &requestId, const QString &raw,
                                     const QString &renderer = {}, const QString &resampler = {});
    Q_INVOKABLE QVariant synthesisSetting(const QString &settingId, const QVariant &fallback = {}) const;
    Q_INVOKABLE void setSynthesisSetting(const QString &settingId, const QVariant &value);
    Q_INVOKABLE void setDefaultVoicebank(const QString &value);
    Q_INVOKABLE void setExportSettings(bool writeText, bool writeLab, const QString &textEncoding);
    Q_INVOKABLE void setExportTextEncoding(const QString &textEncoding);
    Q_INVOKABLE void setExportDirectory(const QString &path);
    Q_INVOKABLE void setExportOverwrite(bool overwrite);
    Q_INVOKABLE void setShortcutSequences(const QString &synthesize,
                                          const QString &saveProject,
                                          const QString &reloadVoicebanks,
                                          const QString &addUtterance,
                                          const QString &removeUtterance,
                                          const QString &undo,
                                          const QString &redo,
                                          const QString &exportAudio,
                                          const QString &exportAllAudio);
    Q_INVOKABLE bool setDictionaryEntries(const QVariantList &entries);

signals:
    void connectedChanged();
    void busyChanged();
    void errorChanged();
    void metadataReloadStarted();
    void metadataReloadStageChanged(const QString &stage);
    void referenceIndexChanged();
    void referenceIndexJobFinished(const QString &jobId, const QString &voicebankName,
                                   const QString &state, const QString &error);
    void logOperationChanged();
    void referenceIndexesChanged();
    void metadataChanged();
    void flagsParsed(const QString &requestId, const QVariantMap &result);
    void analysisChanged();
    void prosodyChanged();
    void synthesisChanged();
    void previewReady();
    void synthesisCanceled();
    void themeChanged();
    void languageChanged();
    void onboardingChanged();
    void logSettingsChanged();
    void updateSettingsChanged();
    void cacheSettingsChanged();
    void editorSettingsChanged();
    void ffmpegSettingsChanged();
    void audioOutputSettingsChanged();
    void synthesisDefaultsChanged();
    void synthesisSettingsChanged();
    void exportSettingsChanged();
    void voicebankSettingsChanged();
    void ustxExportFinished(bool success, const QString &detail);
    void shortcutSettingsChanged();
    void recentProjectsChanged();
    void projectPicked(const QVariantMap &project);
    void dictionaryChanged();
    void logsChanged();
    void settingsErrorChanged();
    void updateDownloadProgress(qint64 bytesReceived, qint64 bytesTotal);
    void updateDownloadFinished(bool success, const QString &downloadedPath);
    void savePreviewFinished(bool success, const QString &fileName, const QString &error);
    void batchArchiveFinished(bool success, const QString &fileName, const QString &error);

private:
    bool validateProject(const QByteArray &data, QVariantMap *project);

    struct PreviewCacheEntry {
        QString path;
        QString text;
        QString lab;
        QString synthesisJson;
    };

    QVariantMap call(const QByteArray &method, const QVariantMap &request = {});
    void runNativeAsync(std::function<QVariantMap()> work,
                        std::function<void(const QVariantMap &)> completed);
    void callAsync(const QByteArray &method, const QVariantMap &request,
                   std::function<void(const QVariantMap &)> completed);
    void fetchMetadata(std::function<void(const QVariantMap &)> completed,
                       const QVariantMap &metadata = {}, qsizetype index = 0);
    void applyMetadata(const QVariantMap &metadata);
    bool finishInitialization(const QVariantMap &metadata);
    void setBusy(bool value);
    void setError(const QString &value);
    // Goエンジンは英語のメッセージだけを返すため、既知のものを訳す。
    QString translateEngineError(const QString &message);
    QString setEngineError(const QVariantMap &result);
    void reportSettingsStatus(QSettings &settings);
    void runStartupMigrations();
    QByteArray previewCacheKey(const QVariantMap &request) const;
    QVariant settingOrDefault(const QString &settingId, const QVariant &fallback) const;
    bool restorePreviewCache(const QByteArray &key);
    void storePreviewCache(const QByteArray &key, const PreviewCacheEntry &entry);
    void trimPreviewCache();
    void clearPreviewCache();
    void applyRendererCatalog(const QVariantMap &catalog);
    bool openResourceDirectory(const QString &name, const QString &createError, const QString &openError);
    void checkReferenceIndexes();
    void startReferenceIndexTracking();
    void applyReferenceIndexSnapshot(const QVariantMap &result);
    void setLogOperation(const QString &kind, const QString &state);
    uintptr_t m_handle = 0;
    bool m_busy = false;
    bool m_shuttingDown = false;
    bool m_synthesisCancelRequested = false;
    QVariantList m_referenceIndexes;
    QVariantList m_referenceIndexJobs;
    bool m_referenceIndexBuildPending = false;
    bool m_referenceIndexBuilding = false;
    double m_referenceIndexProgress = 0;
    QTimer *m_referenceIndexTimer = nullptr;
    bool m_referenceIndexPollInFlight = false;
    QHash<QString, QString> m_referenceIndexLoggedProgress;
    QSet<QString> m_referenceIndexTrackedJobs;
    QSet<QString> m_referenceIndexFinishedJobs;
    QString m_logOperationKind;
    QString m_logOperationState;
    QString m_synthesisDevice;
    QString m_error;
    QString m_previewPath;
    QString m_previewText;
    QString m_previewLab;
    QTemporaryDir m_previewDirectory;
    QHash<QByteArray, PreviewCacheEntry> m_previewCache;
    QList<QByteArray> m_previewCacheOrder;
    std::unique_ptr<QBuffer> m_batchArchiveBuffer;
    std::unique_ptr<QZipWriter> m_batchArchiveWriter;
    QString m_batchArchiveName;
    int m_batchArchivePending = 0;
    bool m_batchArchiveFinishRequested = false;
    bool m_batchArchiveFailed = false;
    QString m_batchArchiveError;
    quint64 m_batchArchiveGeneration = 0;
#ifndef UTAUTTS_WASM
    QFutureSynchronizer<QVariantMap> m_activeCalls;
    QFuture<QVariantMap> m_initializationFuture;
    QFuture<void> m_initializationTask;
#endif
    bool m_wasmAsync = false;
    qulonglong m_wasmCallSerial = 0;
    QHash<qulonglong, std::function<void(const QVariantMap &)>> m_wasmCallbacks;
    int m_activeCallCount = 0;
    QVariantList m_voicebanks, m_models, m_languages, m_settingDefinitions, m_dictionaryEntries;
    QVariantList m_renderers, m_resamplers, m_wavtools;
    QVariantMap m_retiredModels;
    QVariantList m_referenceProviders;
    QString m_defaultModelId;
    QString m_defaultVoicebankId;
    QString m_analysisRequestId, m_analysisSourceText, m_analysisJson;
    QString m_prosodyRequestId, m_prosodyJson;
    QString m_synthesisJson;
    QUrl m_previewUrl;
    bool m_darkMode = false;
    bool m_onboardingCompleted = false;
    QString m_language;
    QTranslator *m_translator = nullptr;
    mutable QHash<QString, QString> m_languageNames;
    mutable bool m_languageNamesLoaded = false;
    bool m_closeLogOnSuccess = true;
    bool m_updateCheckEnabled = true;
    bool m_preReleaseUpdateCheckEnabled = false;
    QString m_startupMigrationError;
    int m_previewCacheFileCount = 32;
    bool m_autoPreviewEnabled = true;
    bool m_extendedDetailsVisible = false;
    bool m_tachieVisible = true;
    int m_tachieWidth = 0;
    int m_parameterWidth = 268;
    QString m_ffmpegPath;
    QString m_audioOutputDeviceId;
    QVariantMap m_synthesisSettings;
    QString m_defaultTone;
    QString m_defaultAliasPolicy = QStringLiteral("auto");
    QString m_defaultRenderer;
    QString m_defaultResampler;
    QString m_defaultWavtool;
    QString m_defaultFlagEntries = QStringLiteral("[]");
    bool m_exportTextWithWav = false;
    bool m_exportLabWithWav = false;
    QString m_exportTextEncoding = QStringLiteral("utf-8");
    QString m_exportDirectory;
    bool m_exportOverwrite = false;
    QString m_synthesizeShortcut;
    QString m_saveProjectShortcut;
    QString m_reloadVoicebanksShortcut;
    QString m_addUtteranceShortcut;
    QString m_removeUtteranceShortcut;
    QString m_undoShortcut;
    QString m_redoShortcut;
    QString m_exportShortcut;
    QString m_exportAllShortcut;
    QStringList m_recentProjects;
    QStringList m_logLines;
    QString m_settingsError;
    // 訳せなかったエラーを毎回ログに出さないための控え。
    QSet<QString> m_loggedEngineErrors;
    QNetworkAccessManager *m_updateNetwork = nullptr;
    QNetworkReply *m_updateReply = nullptr;
    QFile *m_updateFile = nullptr;
    QObject *m_updatePrepare = nullptr;
    bool m_updateCancelled = false;
    QString m_updateWriteError;
    QHash<QString, quint64> m_analysisGenerations;
    quint64 m_nextAnalysisGeneration = 0;
    quint64 m_nextProsodyGeneration = 0;

    void appendLog(const QString &message);
    bool startDeltaUpdate(const QString &downloadUrl, const QString &version);
    bool startFullUpdateDownload(const QString &downloadUrl, const QString &version);
    QHash<QString, QString> languageDisplayNames() const;
    void applyLanguage();
    void configureFfmpegPath(const QString &path);
    void startFilePick(const QString &kind);
    void pollFilePick();
    void finishFilePick(const QString &result);
    bool savePreviewAndroid(const QUrl &destination, bool withSidecars);
    QTimer *m_filePickTimer = nullptr;
    QString m_filePickKind;
};
