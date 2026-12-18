#include "backend.h"
#include "startuptrace.h"
#include "platform/android_platform.h"
#include "platform/engine.h"
#ifdef UTAUTTS_WASM
#include <emscripten.h>
#include <emscripten/val.h>
#endif

#include <QBuffer>
#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDateTime>
#include <QDesktopServices>
#include <QDir>
#include <QDrag>
#include <QFile>
#include <QFileInfo>
#include <QGuiApplication>
#include <QMimeData>
#include <QWindow>
#ifndef UTAUTTS_WASM
#include <QFutureWatcher>
#endif
#include <QJsonDocument>
#include <QJsonArray>
#include <QJsonObject>
#include <QLocale>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QNetworkRequest>
#ifndef UTAUTTS_WASM
#include <QPromise>
#endif
#ifndef UTAUTTS_WASM
#include <QProcess>
#endif
#include <QRegularExpression>
#include <QSaveFile>
#include <QStandardPaths>
#include <QSettings>
#include <QSysInfo>
#include <QTemporaryFile>
#include <QUuid>
#include <QTimer>
#include <QTranslator>
// Web版の一括書き出しでZIPを作る。Qtに公開APIが無いため内部実装を使う。
#include <private/qzipwriter_p.h>
#ifndef UTAUTTS_WASM
#include <QtConcurrent>
#endif
#include <algorithm>
#include <memory>
#include <stdexcept>
#include <string>
#include <utility>

#ifdef Q_OS_WIN
#include <windows.h>
#endif

namespace {
constexpr int maxRecentProjects = 10;
// 読み書きできるプロジェクト形式の版。ProjectIO.jsが書き出す値と合わせる。
// これより新しい版は、増えた項目を落として保存し直さないよう読み込みを拒否する。
constexpr int projectFormatVersion = 10;
constexpr int fallbackMoraDurationMS = 120;
constexpr int fallbackPauseDurationMS = 180;
constexpr int fallbackLeadingPreutteranceMS = 0;
constexpr double fallbackIntonationStrength = 4.0;

QDir resourceRoot();

// wasmのプレビューはGoの仮想FSにあり、QtのQFileでは読めない。
bool previewFileExists(const QString &path) {
#ifdef UTAUTTS_WASM
    const auto fs = emscripten::val::global("utauttsFs");
    return !fs.isUndefined() && fs.call<bool>("exists", path.toStdString());
#else
    return QFileInfo::exists(path);
#endif
}

void removePreviewFile(const QString &path) {
#ifdef UTAUTTS_WASM
    const auto remove = emscripten::val::global("utauttsRemoveFile");
    if (!remove.isUndefined())
        remove(path.toStdString());
#else
    QFile::remove(path);
#endif
}

QString sanitizeLanguageCode(const QString &code) {
    const QString lower = code.trimmed().toLower();
    return lower.isEmpty() ? QStringLiteral("auto") : lower;
}

QString normalizeAliasPolicySetting(const QString &value) {
    QString normalized = value.trimmed().toLower();
    if (normalized == QLatin1String("cvvc-enhanced"))
        normalized = QStringLiteral("cvvc-prefer");
    const QStringList supported{
        QStringLiteral("auto"), QStringLiteral("vcv-prefer"),
        QStringLiteral("cvvc-prefer"), QStringLiteral("cv-only"),
    };
    return supported.contains(normalized) ? normalized : QStringLiteral("auto");
}

QStringList availableLanguageCodes() {
    const QStringList files = QDir(QStringLiteral(":/lang"))
            .entryList({QStringLiteral("*.json")}, QDir::Files, QDir::Name);
    QStringList codes;
    for (const QString &file : files) {
        if (file.compare(QLatin1String("lang.json"), Qt::CaseInsensitive) == 0)
            continue;
        codes.append(file.left(file.size() - QStringLiteral(".json").size()).toLower());
    }
    return codes;
}

QString languageCodeForLocale(const QString &locale, const QStringList &available) {
    QString normalized = locale.trimmed().toLower();
    normalized.replace(QLatin1Char('-'), QLatin1Char('_'));
    if (available.contains(normalized))
        return normalized;
    const qsizetype separator = normalized.indexOf(QLatin1Char('_'));
    if (separator > 0) {
        const QString language = normalized.left(separator);
        if (available.contains(language))
            return language;
    }
    return QString();
}

bool hasResourceLayout(const QDir &root) {
    return root.exists("models") || root.exists("voice");
}

QString normalizeFfmpegPath(const QString &value) {
    const QString trimmed = QDir::fromNativeSeparators(value.trimmed());
    if (trimmed.isEmpty())
        return {};
    const QFileInfo info(trimmed);
    if (info.exists()) {
        if (info.isFile())
            return info.absolutePath();
        if (info.isDir())
            return info.absoluteFilePath();
    }
    return QDir::cleanPath(trimmed);
}

QString detectFfmpegPath() {
    const QStringList environmentNames{
        QStringLiteral("UTAUTTS_FFMPEG_PATH"),
        QStringLiteral("FFMPEG_PATH"),
        QStringLiteral("FFMPEG_DIR"),
        QStringLiteral("FFMPEG_ROOT"),
    };
    for (const QString &name : environmentNames) {
        const QString value = qEnvironmentVariable(name.toUtf8().constData()).trimmed();
        if (value.isEmpty())
            continue;
        const QString path = normalizeFfmpegPath(value);
        if (!path.isEmpty() && QFileInfo::exists(path))
            return path;
    }

    return {};
}


bool writeJSONFile(const QString &path, const QVariantMap &value, QString *error) {
    const QJsonDocument document = QJsonDocument::fromVariant(value);
    if (!document.isObject()) {
        if (error)
            *error = QStringLiteral("invalid JSON object");
        return false;
    }
    QDir().mkpath(QFileInfo(path).absolutePath());
    const QByteArray data = document.toJson(QJsonDocument::Indented);
    QSaveFile target(path);
    if (!target.open(QIODevice::WriteOnly) || target.write(data) != data.size() || !target.commit()) {
        if (error)
            *error = target.errorString();
        target.cancelWriting();
        return false;
    }
    return true;
}

bool writePendingUpdateLock(const QDir &root, const QString &version, QString *token, QString *error) {
    const QString lockToken = QUuid::createUuid().toString(QUuid::WithoutBraces);
    const QJsonObject state{
        {QStringLiteral("version"), version},
        {QStringLiteral("started_at"), QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs)},
        {QStringLiteral("updater_pid"), 0},
        {QStringLiteral("token"), lockToken},
    };
    const QByteArray data = QJsonDocument(state).toJson(QJsonDocument::Compact) + '\n';
    QStringList failures;
    const QStringList paths = updateLockPaths(root.absolutePath());
    for (const QString &path : paths) {
        if (QFileInfo::exists(path)) {
            failures.append(QStringLiteral("更新がすでに実行中です: ") + path);
            if (error)
                *error = failures.join(QStringLiteral("; "));
            return false;
        }
    }
    for (const QString &path : paths) {
        QFile file(path);
        if (!file.open(QIODevice::WriteOnly | QIODevice::NewOnly)) {
            if (QFileInfo::exists(path)) {
                failures.append(QStringLiteral("更新がすでに実行中です: ") + path);
                break;
            }
            failures.append(file.errorString());
            continue;
        }
        const bool writeSucceeded = file.write(data) == data.size() && file.flush();
        const QString fileError = file.errorString();
        file.close();
        if (writeSucceeded) {
            if (token)
                *token = lockToken;
            return true;
        }
        failures.append(fileError);
        QFile::remove(path);
    }
    if (error)
        *error = failures.join(QStringLiteral("; "));
    return false;
}

void removePendingUpdateLock(const QDir &root, const QString &token) {
    if (token.isEmpty())
        return;
    for (const QString &path : updateLockPaths(root.absolutePath())) {
        QFile file(path);
        if (!file.open(QIODevice::ReadOnly | QIODevice::Text))
            continue;
        const QJsonDocument document = QJsonDocument::fromJson(file.readAll());
        file.close();
        if (!document.isObject())
            continue;
        const QJsonObject state = document.object();
        if (state.value(QStringLiteral("token")).toString() == token
            && state.value(QStringLiteral("updater_pid")).toInteger() == 0) {
            QFile::remove(path);
        }
    }
}

QDir resourceRoot() {
#ifdef Q_OS_ANDROID
    const QString androidRoot = androidResourceRoot();
    if (!androidRoot.isEmpty()) {
        QDir().mkpath(androidRoot);
        return QDir(androidRoot);
    }
#endif
    QDir application(QCoreApplication::applicationDirPath());
    if (application.dirName().compare("app", Qt::CaseInsensitive) == 0) {
        application.cdUp();
    }
#ifdef Q_OS_MACOS
    // macOSの同梱資源は.appの外にあるため、配布ルートまで上がる。
    if (application.dirName().compare("MacOS", Qt::CaseInsensitive) == 0) {
        QDir packageRoot(application);
        if (packageRoot.cdUp() && packageRoot.cdUp() && packageRoot.cdUp()
                && hasResourceLayout(packageRoot)) {
            return packageRoot;
        }
    }
#endif
    if (hasResourceLayout(application)) {
        return application;
    }

    QDir candidate(QDir::current());
    for (int depth = 0; depth < 8; ++depth) {
        if (hasResourceLayout(candidate)) {
            return candidate;
        }
        if (!candidate.cdUp()) {
            break;
        }
    }
    return application;
}

QByteArray nativeConfigJSON() {
    const QDir root = resourceRoot();
    QJsonObject config{{"voice_dir", root.filePath("voice")}};
    config.insert("model_directories", QJsonArray{root.filePath("models")});
    const QString runtime = root.filePath("runtime");
#ifdef Q_OS_ANDROID
    const QString openJTalkPath =
            QDir(androidNativeLibraryDir()).filePath("libutautts-openjtalk-engine.so");
    if (QFileInfo(openJTalkPath).isFile()) {
        config.insert("openjtalk_path", openJTalkPath);
    }
    const QString worldEnginePath =
            QDir(androidNativeLibraryDir()).filePath("libutautts-world-engine.so");
    if (QFileInfo(worldEnginePath).isFile()) {
        config.insert("world_engine_path", worldEnginePath);
    }
    const QString tempDir = root.filePath(QStringLiteral("tmp"));
    QDir().mkpath(tempDir);
    config.insert("temp_dir", tempDir);
#else
    config.insert("tool_directories", QJsonArray{root.absolutePath()});
#if defined(Q_OS_WIN)
    const QString openJTalkName = QStringLiteral("utautts-openjtalk-engine.dll");
#elif defined(Q_OS_MACOS)
    const QString openJTalkName = QStringLiteral("utautts-openjtalk-engine.dylib");
#else
    const QString openJTalkName = QStringLiteral("utautts-openjtalk-engine.so");
#endif
    const QString openJTalkPath = QDir(runtime).filePath(openJTalkName);
    if (QFileInfo(openJTalkPath).isFile()) {
        config.insert("openjtalk_path", openJTalkPath);
    }
#endif
    const QString openJTalkDictionary = QDir(runtime).filePath("open_jtalk_dic_utf_8-1.11");
    if (QFileInfo(openJTalkDictionary).isDir()) {
        config.insert("openjtalk_dictionary", openJTalkDictionary);
    }
    return QJsonDocument(config).toJson(QJsonDocument::Compact);
}

QString portableSettingsPath() {
    const QString selfTestDirectory = qEnvironmentVariable("UTAUTTS_SELF_TEST_DIRECTORY");
    if (!selfTestDirectory.isEmpty())
        return QDir(selfTestDirectory).filePath(QStringLiteral("config.ini"));
    return resourceRoot().filePath(QStringLiteral("config.ini"));
}

void ensurePortableSettings() {
    static bool initialized = false;
    if (initialized)
        return;
    initialized = true;
    const QString path = portableSettingsPath();
    if (QFileInfo::exists(path))
        return;

    QSettings portable(path, QSettings::IniFormat);
    portable.setValue(QStringLiteral("format/version"), 1);
    portable.sync();
}

QVariant portableSettingValue(const QString &key, const QVariant &defaultValue = {}) {
    ensurePortableSettings();
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    return settings.value(key, defaultValue);
}

QString normalizeFlagEntriesJson(const QString &value) {
    const QJsonDocument document = QJsonDocument::fromJson(value.toUtf8());
    if (!document.isArray())
        return QStringLiteral("[]");
    return QString::fromUtf8(document.toJson(QJsonDocument::Compact));
}
}

QStringList updateLockPaths(const QString &target) {
    const QString absolute = QFileInfo(target).absoluteFilePath();
    QString normalized = QDir::cleanPath(absolute).replace('\\', '/');
#ifdef Q_OS_WIN
    normalized = normalized.toLower();
#endif
    const QByteArray hash = QCryptographicHash::hash(normalized.toUtf8(), QCryptographicHash::Sha256).toHex();
    const QString fallback = QDir(QDir::tempPath()).filePath(
        QStringLiteral("utautts-update-lock-%1.json").arg(QString::fromLatin1(hash)));
    return {absolute + QStringLiteral(".update-lock.json"), fallback};
}

#ifdef UTAUTTS_WASM
static Backend *g_wasmBackend = nullptr;
extern "C" EMSCRIPTEN_KEEPALIVE void utauttsRefreshMetadata() {
    if (g_wasmBackend) {
        g_wasmBackend->refreshMetadataFromWasm();
    }
}
extern "C" EMSCRIPTEN_KEEPALIVE void utauttsProjectFilePicked() {
    if (g_wasmBackend) {
        g_wasmBackend->handlePickedProject();
    }
}
extern "C" EMSCRIPTEN_KEEPALIVE void utauttsVoicebankArchivesPicked() {
    if (g_wasmBackend) {
        g_wasmBackend->handlePickedVoicebankArchives();
    }
}
extern "C" EMSCRIPTEN_KEEPALIVE void utauttsCallCompleted() {
    if (g_wasmBackend) {
        g_wasmBackend->handleWasmCallCompleted();
    }
}

static void wasmDownloadBytes(const QString &fileName, const QByteArray &data) {
    emscripten::val view = emscripten::val(emscripten::typed_memory_view(
            data.size(), reinterpret_cast<const unsigned char *>(data.constData())));
    emscripten::val bytes = emscripten::val::global("Uint8Array").new_(view);
    emscripten::val hostSave = emscripten::val::global("utauttsHostSave");
    if (!hostSave.isUndefined() && !hostSave.isNull()
            && hostSave.typeOf().as<std::string>() == "function") {
        hostSave(fileName.toStdString(), bytes);
        return;
    }
    emscripten::val parts = emscripten::val::array();
    parts.call<void>("push", bytes);
    emscripten::val blob = emscripten::val::global("Blob").new_(parts);
    emscripten::val document = emscripten::val::global("document");
    emscripten::val url = emscripten::val::global("URL").call<emscripten::val>(
            "createObjectURL", blob);
    emscripten::val anchor = document.call<emscripten::val>(
            "createElement", std::string("a"));
    anchor.set("href", url);
    anchor.set("download", fileName.toStdString());
    emscripten::val body = document["body"];
    body.call<void>("appendChild", anchor);
    anchor.call<void>("click");
    body.call<void>("removeChild", anchor);
    emscripten::val::global("URL").call<void>("revokeObjectURL", url);
}

static QByteArray readGoFsBytes(const QString &path) {
    emscripten::val fs = emscripten::val::global("utauttsFs");
    if (fs.isUndefined() || path.isEmpty()) {
        return {};
    }
    emscripten::val bytes = fs.call<emscripten::val>("readFile", path.toStdString());
    if (bytes.isUndefined() || bytes.isNull()) {
        return {};
    }
    const unsigned length = bytes["length"].as<unsigned>();
    QByteArray data;
    data.resize(static_cast<int>(length));
    emscripten::val view = emscripten::val(emscripten::typed_memory_view(
            length, reinterpret_cast<unsigned char *>(data.data())));
    view.call<void>("set", bytes);
    return data;
}

// タブを閉じたときの警告と自動保存のため、未保存の状態と内容をブラウザへ渡す。
// QMLの窓はC++から直接は見えないため、最上位の窓から読む。
void publishWasmProjectState() {
    QObject *root = nullptr;
    for (QWindow *window : QGuiApplication::topLevelWindows()) {
        if (window->property("projectDirty").isValid()) {
            root = window;
            break;
        }
    }
    if (!root) {
        return;
    }
    const bool dirty = root->property("projectDirty").toBool();
    emscripten::val setUnsaved = emscripten::val::global("utauttsSetUnsaved");
    if (!setUnsaved.isUndefined()) {
        setUnsaved(dirty);
    }
    if (!dirty) {
        return;
    }
    // 内容の書き出しは重いので、間隔を空ける。
    static qint64 lastSnapshotMS = 0;
    const qint64 now = QDateTime::currentMSecsSinceEpoch();
    if (now - lastSnapshotMS < 20000) {
        return;
    }
    lastSnapshotMS = now;
    QVariant data;
    if (!QMetaObject::invokeMethod(root, "projectData", Q_RETURN_ARG(QVariant, data))) {
        return;
    }
    const QByteArray json = QJsonDocument::fromVariant(data).toJson(QJsonDocument::Compact);
    emscripten::val autosave = emscripten::val::global("utauttsAutosave");
    if (!autosave.isUndefined() && !json.isEmpty()) {
        autosave(std::string(json.constData(), static_cast<size_t>(json.size())));
    }
}
#endif

Backend::Backend(QObject *parent)
    : QObject(parent),
      m_darkMode(portableSettingValue("appearance/darkMode", false).toBool()),
      m_onboardingCompleted(portableSettingValue("appearance/onboardingCompleted", false).toBool()),
      m_language(portableSettingValue("appearance/language", QStringLiteral("auto")).toString()),
      m_translator(new QTranslator(this)),
      m_closeLogOnSuccess(portableSettingValue("logging/closeOnSuccess", true).toBool()),
      m_updateCheckEnabled(portableSettingValue("appearance/updateCheckEnabled", true).toBool()),
      m_preReleaseUpdateCheckEnabled(portableSettingValue(
          "appearance/preReleaseUpdateCheckEnabled", false).toBool()),
      m_previewCacheFileCount(portableSettingValue("performance/previewCacheFileCount", 32).toInt()),
      m_autoPreviewEnabled(portableSettingValue("editor/autoPreview", true).toBool()),
      m_extendedDetailsVisible(portableSettingValue("editor/extendedDetails", false).toBool()),
      m_tachieVisible(portableSettingValue("editor/tachieVisible", true).toBool()),
      m_tachieWidth(qBound(0, portableSettingValue("editor/tachieWidth", 0).toInt(), 720)),
      m_parameterWidth(qMax(0, portableSettingValue("editor/parameterWidth", 268).toInt())),
      m_ffmpegPath(normalizeFfmpegPath(
          portableSettingValue("media/ffmpegPath", QString()).toString())),
      m_audioOutputDeviceId(portableSettingValue(
          "media/audioOutputDeviceId", QString()).toString().trimmed()),
      m_defaultModelId(portableSettingValue("synthesis/defaultModelId",
                                         QStringLiteral("frame-intonation-tcn-v12")).toString().trimmed()),
      m_defaultVoicebankId(portableSettingValue("voicebank/defaultId", QString()).toString().trimmed()),
      m_defaultTone(portableSettingValue("synthesis/defaultBaseTone", QString()).toString().trimmed()),
      m_defaultAliasPolicy(normalizeAliasPolicySetting(
          portableSettingValue("synthesis/defaultAliasPolicy", QStringLiteral("auto")).toString())),
      m_defaultRenderer(portableSettingValue("synthesis/defaultRenderer", QString()).toString().trimmed()),
      m_defaultResampler(portableSettingValue("synthesis/defaultResampler", QString()).toString().trimmed()),
      m_defaultWavtool(portableSettingValue("synthesis/defaultWavtool", QString()).toString().trimmed()),
      m_defaultFlagEntries(normalizeFlagEntriesJson(
          portableSettingValue("synthesis/defaultFlagEntries", QString()).toString())),
      m_exportTextWithWav(portableSettingValue("export/writeTextWithWav", false).toBool()),
      m_exportLabWithWav(portableSettingValue("export/writeLabWithWav", false).toBool()),
      m_exportTextEncoding(portableSettingValue("export/textEncoding", QStringLiteral("utf-8")).toString().trimmed().toLower()),
      m_exportDirectory(portableSettingValue("export/directory", QString()).toString().trimmed()),
      m_exportOverwrite(portableSettingValue("export/overwrite", false).toBool()),
      m_synthesizeShortcut(portableSettingValue("shortcuts/synthesize", QStringLiteral("Ctrl+Enter")).toString()),
      m_saveProjectShortcut(portableSettingValue("shortcuts/saveProject", QStringLiteral("Ctrl+S")).toString()),
      m_reloadVoicebanksShortcut(portableSettingValue("shortcuts/reloadVoicebanks", QStringLiteral("Ctrl+O")).toString()),
      m_addUtteranceShortcut(portableSettingValue("shortcuts/addUtterance", QStringLiteral("Ctrl+D")).toString()),
      m_removeUtteranceShortcut(portableSettingValue("shortcuts/removeUtterance", QStringLiteral("Delete")).toString()),
      m_undoShortcut(portableSettingValue("shortcuts/undo", QStringLiteral("Ctrl+Z")).toString()),
      m_redoShortcut(portableSettingValue("shortcuts/redo", QStringLiteral("Ctrl+Y")).toString()),
      m_exportShortcut(portableSettingValue("shortcuts/export", QStringLiteral("Ctrl+E")).toString()),
      m_exportAllShortcut(portableSettingValue("shortcuts/exportAll", QStringLiteral("Ctrl+Shift+E")).toString()),
      m_recentProjects(portableSettingValue("projects/recent", QStringList()).toStringList()),
      m_updateNetwork(new QNetworkAccessManager(this)) {
#ifdef Q_OS_ANDROID
    m_updateCheckEnabled = false;
    m_androidPickTimer = new QTimer(this);
    m_androidPickTimer->setInterval(150);
    connect(m_androidPickTimer, &QTimer::timeout, this, &Backend::pollAndroidPick);
#endif
#ifdef UTAUTTS_WASM
    g_wasmBackend = this;
    emscripten::val asyncFlag = emscripten::val::global("utauttsAsyncMode");
    m_wasmAsync = !asyncFlag.isUndefined() && asyncFlag.as<bool>();
    // タブを閉じても作業を失わないよう、未保存の内容をブラウザへ定期的に渡す。
    auto *autosaveTimer = new QTimer(this);
    autosaveTimer->setInterval(2000);
    connect(autosaveTimer, &QTimer::timeout, this, [] { publishWasmProjectState(); });
    autosaveTimer->start();
#endif
    // C++側のtr()はQMLのJSONとは別に.qmを使う。起動時にも現在の言語を当てる。
    applyLanguage();
    // 旧設定のC4は指定なしの既定値だったので引き継がない。
    const QString legacyTone = portableSettingValue("synthesis/defaultTone", QString()).toString().trimmed();
    if (m_defaultTone.isEmpty() && legacyTone.compare(QStringLiteral("C4"), Qt::CaseInsensitive) != 0)
        m_defaultTone = legacyTone;
    m_previewCacheFileCount = qBound(1, m_previewCacheFileCount, 256);
    if (m_exportTextEncoding != QStringLiteral("shift_jis"))
        m_exportTextEncoding = QStringLiteral("utf-8");
    QStringList existingProjects;
    for (const QString &path : m_recentProjects) {
        const QString absolutePath = QFileInfo(path).absoluteFilePath();
        if (QFileInfo(absolutePath).isFile() && !existingProjects.contains(absolutePath))
            existingProjects.append(absolutePath);
        if (existingProjects.size() >= maxRecentProjects)
            break;
    }
    if (m_recentProjects != existingProjects) {
        m_recentProjects = existingProjects;
        QSettings settings(portableSettingsPath(), QSettings::IniFormat);
        settings.setValue(QStringLiteral("projects/recent"), m_recentProjects);
        settings.sync();
    }
    const QByteArray dictionaryJSON = portableSettingValue("dictionary/entries").toByteArray();
    QJsonParseError parseError;
    const QJsonDocument dictionaryDocument = QJsonDocument::fromJson(dictionaryJSON, &parseError);
    if (parseError.error == QJsonParseError::NoError && dictionaryDocument.isArray()) {
        for (const QJsonValue &value : dictionaryDocument.array()) {
            const QVariantMap entry = value.toObject().toVariantMap();
            const QString surface = entry.value("surface").toString().trimmed();
            const QString reading = entry.value("reading").toString().trimmed();
            if (!surface.isEmpty() && !reading.isEmpty()) {
                m_dictionaryEntries.append(QVariantMap{{"surface", surface}, {"reading", reading}});
            }
        }
    }
    const auto readSettingsMap = [](const char *key) {
        const QJsonDocument document = QJsonDocument::fromJson(portableSettingValue(key).toByteArray());
        return document.isObject() ? document.object().toVariantMap() : QVariantMap{};
    };
    m_synthesisSettings = readSettingsMap("synthesis/settings");
    // 以前はRendererごとに「<id>/<設定>」で保存し、共通の値だけ「common/<設定>」に置いていた。
    const QVariantMap legacySettings = readSettingsMap("synthesis/rendererSettings");
    if (!legacySettings.isEmpty()) {
        const QString legacyRenderer = portableSettingValue("synthesis/defaultRendererId",
                                                            QStringLiteral("utautts-world-phrase")).toString().trimmed();
        for (const QString &prefix : {QStringLiteral("common"), legacyRenderer, QStringLiteral("utautts-world-phrase")}) {
            for (auto it = legacySettings.cbegin(); it != legacySettings.cend(); ++it) {
                if (!it.key().startsWith(prefix + QLatin1Char('/')))
                    continue;
                const QString settingId = it.key().mid(prefix.size() + 1);
                if (!m_synthesisSettings.contains(settingId))
                    m_synthesisSettings.insert(settingId, it.value());
            }
        }
        QSettings settings(portableSettingsPath(), QSettings::IniFormat);
        settings.setValue("synthesis/settings",
                          QJsonDocument(QJsonObject::fromVariantMap(m_synthesisSettings)).toJson(QJsonDocument::Compact));
        settings.remove("synthesis/rendererSettings");
        settings.remove("synthesis/defaultRendererId");
        settings.sync();
    }
    runStartupMigrations();
#if !defined(Q_OS_LINUX) && !defined(Q_OS_ANDROID)
    if (m_ffmpegPath.isEmpty()) {
        m_ffmpegPath = detectFfmpegPath();
        if (!m_ffmpegPath.isEmpty()) {
            QSettings settings(portableSettingsPath(), QSettings::IniFormat);
            settings.setValue(QStringLiteral("media/ffmpegPath"), m_ffmpegPath);
            settings.sync();
        }
    }
    configureFfmpegPath(m_ffmpegPath);
#endif
}

void Backend::runStartupMigrations() {
    const int currentMigrationSchema = QStringLiteral(UTAUTTS_MIGRATION_SCHEMA).toInt();
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    const int previousSchema = settings.value(QStringLiteral("migration/schema"), 0).toInt();
    const QString pendingFrom = settings.value(QStringLiteral("migration/pending_from")).toString().trimmed();
    const QString pendingTo = settings.value(QStringLiteral("migration/pending_to")).toString().trimmed();
    const QString currentVersion = QCoreApplication::applicationVersion();

    // v1.2.2以前には移行履歴がないため、未実施の初期化を全て適用する。
    if (previousSchema < 1) {
        settings.setValue(QStringLiteral("migration/legacy_install"), true);
        settings.setValue(QStringLiteral("migration/schema"), currentMigrationSchema);
    }
    if (!settings.contains(QStringLiteral("appearance/preReleaseUpdateCheckEnabled"))) {
        settings.setValue(QStringLiteral("appearance/preReleaseUpdateCheckEnabled"), false);
    }

    // 更新時は初回起動ウィンドウを再表示しない。
    const QString lastAppVersion =
            settings.value(QStringLiteral("migration/last_app_version")).toString().trimmed();
    if (!lastAppVersion.isEmpty() && lastAppVersion != currentVersion
            && !settings.contains(QStringLiteral("appearance/onboardingCompleted"))) {
        settings.setValue(QStringLiteral("appearance/onboardingCompleted"), true);
        if (!m_onboardingCompleted) {
            m_onboardingCompleted = true;
            emit onboardingChanged();
        }
    }

    // 目標版が起動するまでconfig.iniにpendingを残し、起動失敗から復旧できるようにする。
    if (!pendingTo.isEmpty() && pendingTo == currentVersion) {
        settings.setValue(QStringLiteral("migration/last_from"), pendingFrom);
        settings.setValue(QStringLiteral("migration/last_to"), pendingTo);
        settings.setValue(QStringLiteral("migration/last_completed_at"),
                          QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs));
        settings.remove(QStringLiteral("migration/pending_from"));
        settings.remove(QStringLiteral("migration/pending_to"));
        settings.remove(QStringLiteral("migration/pending_started_at"));
    }
    settings.setValue(QStringLiteral("migration/last_app_version"),
                      QCoreApplication::applicationVersion());
    settings.sync();
    if (settings.status() != QSettings::NoError) {
        m_startupMigrationError = tr("起動時の移行状態を保存できませんでした");
    }
}
Backend::~Backend() {
    m_shuttingDown = true;
    if (m_referenceIndexTimer) {
        m_referenceIndexTimer->stop();
    }
#ifdef Q_OS_ANDROID
    if (m_androidPickTimer) {
        m_androidPickTimer->stop();
    }
#endif
    if (m_updateReply) {
        m_updateReply->abort();
    }
    if (m_handle && m_busy) {
        try { call("cancelSynthesis"); } catch (...) { }
    }
#ifndef UTAUTTS_WASM
    m_activeCalls.waitForFinished();
    if (m_initializationTask.isValid()) {
        m_initializationTask.waitForFinished();
    }
    if (!m_handle && m_initializationFuture.isValid()
            && m_initializationFuture.isFinished()) {
        const QVariantMap result = m_initializationFuture.result();
        const uintptr_t handle = static_cast<uintptr_t>(
            result.value(QStringLiteral("_handle")).toULongLong());
        if (handle) {
            try { callNative(handle, "shutdown", {}); } catch (...) { }
            destroyNative(handle);
        }
    }
#endif
    if (m_handle) {
        try { call("shutdown"); } catch (...) { }
        destroyNative(m_handle);
    }
}

void Backend::configureFfmpegPath(const QString &path) {
    const QString directoryPath = normalizeFfmpegPath(path);
    if (directoryPath.isEmpty())
        return;
    const QFileInfo directoryInfo(directoryPath);
    if (!directoryInfo.isDir())
        return;

    const QDir directory(directoryPath);
    QStringList libraryRoots;
    QStringList environmentRoots;
    const auto addLibraryRoot = [&libraryRoots](const QString &candidate) {
        const QString normalized = QFileInfo(candidate).absoluteFilePath();
        if (QFileInfo(normalized).isDir() && !libraryRoots.contains(normalized))
            libraryRoots.append(normalized);
    };
    const auto addEnvironmentRoot = [&environmentRoots](const QString &candidate) {
        const QString normalized = QFileInfo(candidate).absoluteFilePath();
        if (QFileInfo(normalized).isDir() && !environmentRoots.contains(normalized))
            environmentRoots.append(normalized);
    };
    addLibraryRoot(directoryPath);
    addEnvironmentRoot(directoryPath);
    if (directory.dirName().compare(QStringLiteral("multimedia"), Qt::CaseInsensitive) == 0)
        addLibraryRoot(directory.filePath(QStringLiteral("..")));
    if (directory.exists(QStringLiteral("multimedia")))
        addLibraryRoot(directoryPath);
    if (directory.exists(QStringLiteral("plugins/multimedia")))
        addLibraryRoot(directory.filePath(QStringLiteral("plugins")));
    if (directory.dirName().compare(QStringLiteral("plugins"), Qt::CaseInsensitive) == 0
            && directory.exists(QStringLiteral("multimedia"))) {
        addLibraryRoot(directoryPath);
    }
    QDir ancestor(directoryPath);
    for (int depth = 0; depth < 4; ++depth) {
        if (ancestor.exists(QStringLiteral("plugins/multimedia")))
            addLibraryRoot(ancestor.filePath(QStringLiteral("plugins")));
        if (ancestor.exists(QStringLiteral("multimedia")))
            addLibraryRoot(ancestor.absolutePath());
        for (const QString &name : {QStringLiteral("bin"), QStringLiteral("lib"),
                                    QStringLiteral("lib64")}) {
            if (ancestor.exists(name))
                addEnvironmentRoot(ancestor.filePath(name));
        }
        if (!ancestor.cdUp())
            break;
    }
    for (const QString &root : libraryRoots)
        QCoreApplication::addLibraryPath(root);

    const QString separator(QDir::listSeparator());
    const auto prependEnvironmentPath = [&separator](const char *name, const QString &path) {
        const QString current = QString::fromLocal8Bit(qgetenv(name));
        QStringList entries = current.split(separator, Qt::SkipEmptyParts);
        entries.removeAll(path);
        entries.prepend(path);
        qputenv(name, entries.join(separator).toLocal8Bit());
    };
    for (const QString &root : environmentRoots)
        prependEnvironmentPath("PATH", root);
#ifdef Q_OS_MACOS
    for (const QString &root : environmentRoots)
        prependEnvironmentPath("DYLD_LIBRARY_PATH", root);
#elif defined(Q_OS_UNIX)
    for (const QString &root : environmentRoots)
        prependEnvironmentPath("LD_LIBRARY_PATH", root);
#endif
}

// 設定の保存に失敗したことを画面へ伝える。次に保存できたら消す。
void Backend::reportSettingsStatus(QSettings &settings) {
    if (settings.status() == QSettings::NoError) {
        if (m_settingsError.isEmpty())
            return;
        m_settingsError.clear();
        emit settingsErrorChanged();
        return;
    }
    const QString message = tr("設定を保存できませんでした: %1").arg(portableSettingsPath());
    if (m_settingsError == message)
        return;
    m_settingsError = message;
    emit settingsErrorChanged();
}

void Backend::setDarkMode(bool value) {
    if (m_darkMode == value) {
        return;
    }
    m_darkMode = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("appearance/darkMode", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit themeChanged();
}

void Backend::setLanguage(const QString &value) {
    const QString normalized = sanitizeLanguageCode(value);
    if (m_language == normalized) {
        return;
    }
    m_language = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("appearance/language", normalized);
    settings.sync();
    reportSettingsStatus(settings);
    applyLanguage();
    emit languageChanged();
}

void Backend::setOnboardingCompleted(bool value) {
    if (m_onboardingCompleted == value) {
        return;
    }
    m_onboardingCompleted = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("appearance/onboardingCompleted", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit onboardingChanged();
}

QString Backend::loadLanguageFile(const QString &code) const {
    const QString selected = sanitizeLanguageCode(code);
    const QString cleaned = selected == QStringLiteral("auto") ? resolvedLanguage() : selected;
    QFile file(QStringLiteral(":/lang/%1.json").arg(cleaned));
    if (!file.open(QIODevice::ReadOnly | QIODevice::Text)) {
        QFile fallback(QStringLiteral(":/lang/en.json"));
        if (!fallback.open(QIODevice::ReadOnly | QIODevice::Text))
            return QString();
        return QString::fromUtf8(fallback.readAll());
    }
    return QString::fromUtf8(file.readAll());
}

QStringList Backend::languageCodes() const {
    QStringList codes = availableLanguageCodes();
    if (codes.isEmpty()) {
        codes = languageDisplayNames().keys();
        codes.sort();
    }
    codes.removeAll(QStringLiteral("auto"));
    codes.prepend(QStringLiteral("auto"));
    return codes;
}

QString Backend::resolvedLanguage() const {
    const QString selected = sanitizeLanguageCode(m_language);
    const QStringList available = availableLanguageCodes();
    if (selected != QStringLiteral("auto"))
        return available.contains(selected) ? selected : QStringLiteral("en");

    QStringList locales = QLocale::system().uiLanguages();
    locales.append(QLocale::system().name());
    for (const QString &locale : locales) {
        const QString matched = languageCodeForLocale(locale, available);
        if (!matched.isEmpty())
            return matched;
    }
    return QStringLiteral("en");
}

// 翻訳が無い言語・文言はQTranslatorの標準動作で原文のまま出る。
void Backend::applyLanguage() {
    if (!m_translator)
        return;
    QCoreApplication::removeTranslator(m_translator);
    if (m_translator->load(QStringLiteral(":/i18n/utautts_%1.qm").arg(resolvedLanguage())))
        QCoreApplication::installTranslator(m_translator);
}

QHash<QString, QString> Backend::languageDisplayNames() const {
    if (!m_languageNamesLoaded) {
        m_languageNamesLoaded = true;
        QFile file(QStringLiteral(":/lang/lang.json"));
        if (file.open(QIODevice::ReadOnly | QIODevice::Text)) {
            const QJsonDocument document = QJsonDocument::fromJson(file.readAll());
            if (document.isObject()) {
                const QJsonObject object = document.object();
                for (auto it = object.begin(); it != object.end(); ++it)
                    m_languageNames.insert(it.key(), it.value().toString());
            }
        }
    }
    return m_languageNames;
}

QString Backend::languageDisplayName(const QString &code) const {
    const QString cleaned = sanitizeLanguageCode(code);
    if (cleaned == QStringLiteral("auto"))
        return QStringLiteral("Automatic");
    return languageDisplayNames().value(cleaned, cleaned);
}

QString Backend::suppressedUpdateVersion() const {
    return portableSettingValue(QStringLiteral("appearance/suppressedUpdateVersion"), QString()).toString();
}

void Backend::setSuppressedUpdateVersion(const QString &version) {
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("appearance/suppressedUpdateVersion"), version);
    settings.sync();
    reportSettingsStatus(settings);
}

void Backend::setCloseLogOnSuccess(bool value) {
    if (m_closeLogOnSuccess == value) {
        return;
    }
    m_closeLogOnSuccess = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("logging/closeOnSuccess", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit logSettingsChanged();
}

void Backend::setUpdateCheckEnabled(bool value) {
    if (m_updateCheckEnabled == value) {
        return;
    }
    m_updateCheckEnabled = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("appearance/updateCheckEnabled", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit updateSettingsChanged();
}

void Backend::setPreReleaseUpdateCheckEnabled(bool value) {
    if (m_preReleaseUpdateCheckEnabled == value)
        return;
    m_preReleaseUpdateCheckEnabled = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("appearance/preReleaseUpdateCheckEnabled"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit updateSettingsChanged();
}

void Backend::setAutoPreviewEnabled(bool value) {
    if (m_autoPreviewEnabled == value)
        return;
    m_autoPreviewEnabled = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("editor/autoPreview"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setExtendedDetailsVisible(bool value) {
    if (m_extendedDetailsVisible == value)
        return;
    m_extendedDetailsVisible = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("editor/extendedDetails"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setTachieVisible(bool value) {
    if (m_tachieVisible == value)
        return;
    m_tachieVisible = value;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("editor/tachieVisible"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setTachieWidth(int value) {
    const int normalized = qBound(0, value, 720);
    if (m_tachieWidth == normalized)
        return;
    m_tachieWidth = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("editor/tachieWidth"), normalized);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setParameterWidth(int value) {
    const int normalized = qMax(0, value);
    if (m_parameterWidth == normalized)
        return;
    m_parameterWidth = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("editor/parameterWidth"), normalized);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setFfmpegPath(const QString &value) {
    const QString normalized = normalizeFfmpegPath(value);
    if (m_ffmpegPath == normalized)
        return;
    m_ffmpegPath = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    if (m_ffmpegPath.isEmpty())
        settings.remove(QStringLiteral("media/ffmpegPath"));
    else
        settings.setValue(QStringLiteral("media/ffmpegPath"), m_ffmpegPath);
    settings.sync();
    reportSettingsStatus(settings);
    configureFfmpegPath(m_ffmpegPath);
    emit ffmpegSettingsChanged();
}

void Backend::setAudioOutputDeviceId(const QString &value) {
    const QString normalized = value.trimmed();
    if (m_audioOutputDeviceId == normalized)
        return;
    m_audioOutputDeviceId = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    if (m_audioOutputDeviceId.isEmpty())
        settings.remove(QStringLiteral("media/audioOutputDeviceId"));
    else
        settings.setValue(QStringLiteral("media/audioOutputDeviceId"), m_audioOutputDeviceId);
    settings.sync();
    reportSettingsStatus(settings);
    emit audioOutputSettingsChanged();
}

QString Backend::audioOutputDeviceKey(const QVariant &id) const {
    QByteArray bytes = id.toByteArray();
    if (bytes.isEmpty())
        bytes = id.toString().toUtf8();
    return QString::fromLatin1(bytes.toHex());
}


void Backend::setDefaultVoicebank(const QString &value) {
    const QString normalized = value.trimmed();
    if (m_defaultVoicebankId == normalized) {
        return;
    }
    m_defaultVoicebankId = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("voicebank/defaultId", m_defaultVoicebankId);
    settings.sync();
    reportSettingsStatus(settings);
    emit voicebankSettingsChanged();
}

void Backend::setPreviewCacheFileCount(int value) {
    const int bounded = qBound(1, value, 256);
    if (m_previewCacheFileCount == bounded)
        return;
    m_previewCacheFileCount = bounded;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("performance/previewCacheFileCount"), bounded);
    settings.sync();
    reportSettingsStatus(settings);
    trimPreviewCache();
    emit cacheSettingsChanged();
}

void Backend::setExportTextEncoding(const QString &textEncoding) {
    setExportSettings(m_exportTextWithWav, m_exportLabWithWav, textEncoding);
}

void Backend::setExportSettings(bool writeText, bool writeLab, const QString &textEncoding) {
    const QString normalizedEncoding = textEncoding.trimmed().toLower() == QStringLiteral("shift_jis")
            ? QStringLiteral("shift_jis") : QStringLiteral("utf-8");
    if (m_exportTextWithWav == writeText
            && m_exportLabWithWav == writeLab
            && m_exportTextEncoding == normalizedEncoding) {
        return;
    }
    m_exportTextWithWav = writeText;
    m_exportLabWithWav = writeLab;
    m_exportTextEncoding = normalizedEncoding;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("export/writeTextWithWav", m_exportTextWithWav);
    settings.setValue("export/writeLabWithWav", m_exportLabWithWav);
    settings.setValue("export/textEncoding", m_exportTextEncoding);
    settings.sync();
    reportSettingsStatus(settings);
    emit exportSettingsChanged();
}

QString Backend::defaultExportDirectory() const {
#ifdef Q_OS_ANDROID
    return QDir::toNativeSeparators(resourceRoot().filePath(QStringLiteral("exports")));
#else
    QString documents = QStandardPaths::writableLocation(QStandardPaths::DocumentsLocation);
    if (documents.isEmpty())
        documents = QDir::homePath();
    return QDir::toNativeSeparators(QDir(documents).filePath(QStringLiteral("UtauTTS")));
#endif
}

// 初期値と同じ場所は保存しない（ドキュメントの場所が変わっても追従する）。
void Backend::setExportDirectory(const QString &path) {
    const QString trimmed = path.trimmed();
    QString normalized = trimmed.isEmpty() ? QString() : QDir::toNativeSeparators(QDir::cleanPath(trimmed));
#ifdef Q_OS_WIN
    constexpr Qt::CaseSensitivity pathCase = Qt::CaseInsensitive;
#else
    constexpr Qt::CaseSensitivity pathCase = Qt::CaseSensitive;
#endif
    if (QDir::cleanPath(normalized).compare(QDir::cleanPath(defaultExportDirectory()), pathCase) == 0)
        normalized.clear();
    if (m_exportDirectory == normalized)
        return;
    m_exportDirectory = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    if (m_exportDirectory.isEmpty())
        settings.remove(QStringLiteral("export/directory"));
    else
        settings.setValue(QStringLiteral("export/directory"), m_exportDirectory);
    settings.sync();
    reportSettingsStatus(settings);
    emit exportSettingsChanged();
}

void Backend::setExportOverwrite(bool overwrite) {
    if (m_exportOverwrite == overwrite)
        return;
    m_exportOverwrite = overwrite;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("export/overwrite"), m_exportOverwrite);
    settings.sync();
    reportSettingsStatus(settings);
    emit exportSettingsChanged();
}

void Backend::setSynthesisDefaults(const QString &modelId, const QString &tone,
                                   const QString &aliasPolicy) {
    const QString normalizedModelId = modelId.trimmed();
    const QString normalizedTone = tone.trimmed();
    const QString normalizedAliasPolicy = normalizeAliasPolicySetting(aliasPolicy);
    if (m_defaultModelId == normalizedModelId
            && m_defaultTone == normalizedTone
            && m_defaultAliasPolicy == normalizedAliasPolicy) {
        return;
    }
    m_defaultModelId = normalizedModelId;
    m_defaultTone = normalizedTone;
    m_defaultAliasPolicy = normalizedAliasPolicy;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.remove("synthesis/defaultMoraDuration");
    settings.remove("synthesis/defaultPauseDuration");
    settings.remove("synthesis/defaultLeadingPreutterance");
    settings.remove("synthesis/defaultIntonationStrength");
    settings.remove("synthesis/defaultApplyPitch");
    settings.setValue("synthesis/defaultModelId", m_defaultModelId);
    settings.remove("synthesis/defaultTone");
    settings.setValue("synthesis/defaultBaseTone", m_defaultTone);
    settings.setValue("synthesis/defaultAliasPolicy", m_defaultAliasPolicy);
    settings.sync();
    reportSettingsStatus(settings);
    emit synthesisDefaultsChanged();
}

// 空の値はエンジンの既定（WORLD、最初のリサンプラー、convergence）を指す。
void Backend::setRendererDefaults(const QString &renderer, const QString &resampler,
                                  const QString &wavtool, const QString &flagEntriesJson) {
    const QString normalizedRenderer = renderer.trimmed().toLower();
    const QString normalizedResampler = resampler.trimmed();
    const QString normalizedWavtool = wavtool.trimmed();
    const QString normalizedFlagEntries = normalizeFlagEntriesJson(flagEntriesJson);
    if (m_defaultRenderer == normalizedRenderer
            && m_defaultResampler == normalizedResampler
            && m_defaultWavtool == normalizedWavtool
            && m_defaultFlagEntries == normalizedFlagEntries) {
        return;
    }
    m_defaultRenderer = normalizedRenderer;
    m_defaultResampler = normalizedResampler;
    m_defaultWavtool = normalizedWavtool;
    m_defaultFlagEntries = normalizedFlagEntries;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("synthesis/defaultRenderer", m_defaultRenderer);
    settings.setValue("synthesis/defaultResampler", m_defaultResampler);
    settings.setValue("synthesis/defaultWavtool", m_defaultWavtool);
    settings.setValue("synthesis/defaultFlagEntries", m_defaultFlagEntries);
    settings.remove("synthesis/defaultFlags");
    settings.sync();
    reportSettingsStatus(settings);
    emit synthesisDefaultsChanged();
}

QVariantMap Backend::parseFlags(const QString &raw, const QString &renderer,
                                const QString &resampler) {
    const QVariantMap req{
        {QStringLiteral("raw"), raw},
        {QStringLiteral("renderer"), renderer},
        {QStringLiteral("resampler"), resampler},
    };
#ifdef UTAUTTS_WASM
    if (m_wasmAsync) {
        return QVariantMap{{QStringLiteral("_async"), true}};
    }
#endif
    if (m_handle == 0)
        return QVariantMap{{QStringLiteral("entries"), QVariantList{}}, {QStringLiteral("canonical"), QString()}};
    const QVariantMap res = call("parseFlags", req);
    if (res.contains(QStringLiteral("_error")))
        return res;
    return res;
}

void Backend::parseFlagsAsync(const QString &requestId, const QString &raw,
                              const QString &renderer, const QString &resampler) {
    const QVariantMap req{
        {QStringLiteral("raw"), raw},
        {QStringLiteral("renderer"), renderer},
        {QStringLiteral("resampler"), resampler},
    };
    callAsync("parseFlags", req, [this, requestId](const QVariantMap &result) {
        emit flagsParsed(requestId, result);
    });
}

int Backend::defaultMoraDuration() const {
    return qBound(20, settingOrDefault(QStringLiteral("mora_duration_ms"), fallbackMoraDurationMS).toInt(), 1000);
}

int Backend::defaultPauseDuration() const {
    return qBound(0, settingOrDefault(QStringLiteral("pause_duration_ms"), fallbackPauseDurationMS).toInt(), 3000);
}

int Backend::defaultLeadingPreutterance() const {
    return qBound(0, settingOrDefault(QStringLiteral("leading_preutterance_ms"), fallbackLeadingPreutteranceMS).toInt(), 300);
}

double Backend::defaultIntonationStrength() const {
    return qBound(0.0, settingOrDefault(QStringLiteral("intonation_strength"), fallbackIntonationStrength).toDouble(), 8.0);
}

QVariant Backend::settingOrDefault(const QString &settingId, const QVariant &fallback) const {
    if (m_synthesisSettings.contains(settingId))
        return m_synthesisSettings.value(settingId);
    for (const QVariant &value : m_settingDefinitions) {
        const QVariantMap setting = value.toMap();
        if (setting.value(QStringLiteral("id")).toString() == settingId)
            return setting.value(QStringLiteral("default"));
    }
    return fallback;
}

QVariant Backend::synthesisSetting(const QString &settingId, const QVariant &fallback) const {
    return m_synthesisSettings.value(settingId.trimmed(), fallback);
}

void Backend::setSynthesisSetting(const QString &settingId, const QVariant &value) {
    const QString cleanedSettingId = settingId.trimmed();
    if (cleanedSettingId.isEmpty() || m_synthesisSettings.value(cleanedSettingId) == value)
        return;
    m_synthesisSettings.insert(cleanedSettingId, value);
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("synthesis/settings",
                      QJsonDocument(QJsonObject::fromVariantMap(m_synthesisSettings))
                          .toJson(QJsonDocument::Compact));
    settings.sync();
    reportSettingsStatus(settings);
    emit synthesisSettingsChanged();
    emit synthesisDefaultsChanged();
}

void Backend::setShortcutSequences(const QString &synthesize,
                                   const QString &saveProject,
                                   const QString &reloadVoicebanks,
                                   const QString &addUtterance,
                                   const QString &removeUtterance,
                                   const QString &undo,
                                   const QString &redo,
                                   const QString &exportAudio,
                                   const QString &exportAllAudio) {
    if (m_synthesizeShortcut == synthesize.trimmed()
            && m_saveProjectShortcut == saveProject.trimmed()
            && m_reloadVoicebanksShortcut == reloadVoicebanks.trimmed()
            && m_addUtteranceShortcut == addUtterance.trimmed()
            && m_removeUtteranceShortcut == removeUtterance.trimmed()
            && m_undoShortcut == undo.trimmed()
            && m_redoShortcut == redo.trimmed()
            && m_exportShortcut == exportAudio.trimmed()
            && m_exportAllShortcut == exportAllAudio.trimmed()) {
        return;
    }
    m_synthesizeShortcut = synthesize.trimmed();
    m_saveProjectShortcut = saveProject.trimmed();
    m_reloadVoicebanksShortcut = reloadVoicebanks.trimmed();
    m_addUtteranceShortcut = addUtterance.trimmed();
    m_removeUtteranceShortcut = removeUtterance.trimmed();
    m_undoShortcut = undo.trimmed();
    m_redoShortcut = redo.trimmed();
    m_exportShortcut = exportAudio.trimmed();
    m_exportAllShortcut = exportAllAudio.trimmed();
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("shortcuts/synthesize", m_synthesizeShortcut);
    settings.setValue("shortcuts/saveProject", m_saveProjectShortcut);
    settings.setValue("shortcuts/reloadVoicebanks", m_reloadVoicebanksShortcut);
    settings.setValue("shortcuts/addUtterance", m_addUtteranceShortcut);
    settings.setValue("shortcuts/removeUtterance", m_removeUtteranceShortcut);
    settings.setValue("shortcuts/undo", m_undoShortcut);
    settings.setValue("shortcuts/redo", m_redoShortcut);
    settings.setValue("shortcuts/export", m_exportShortcut);
    settings.setValue("shortcuts/exportAll", m_exportAllShortcut);
    settings.sync();
    reportSettingsStatus(settings);
    emit shortcutSettingsChanged();
}

void Backend::setDictionaryEntries(const QVariantList &entries) {
    QVariantList normalized;
    for (const QVariant &value : entries) {
        const QVariantMap entry = value.toMap();
        const QString surface = entry.value("surface").toString().trimmed();
        const QString reading = entry.value("reading").toString().trimmed();
        if (!surface.isEmpty() && !reading.isEmpty()) {
            normalized.append(QVariantMap{{"surface", surface}, {"reading", reading}});
        }
    }
    if (m_dictionaryEntries == normalized) {
        return;
    }
    m_dictionaryEntries = normalized;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue("dictionary/entries", QJsonDocument(QJsonArray::fromVariantList(m_dictionaryEntries)).toJson(QJsonDocument::Compact));
    settings.sync();
    reportSettingsStatus(settings);
    emit dictionaryChanged();
}

void Backend::appendLog(const QString &message) {
    if (message.trimmed().isEmpty()) {
        return;
    }
    const QString timestamp = QDateTime::currentDateTime().toString("HH:mm:ss");
    m_logLines.append(QStringLiteral("[%1] %2").arg(timestamp, message));
    constexpr int maxLogLines = 500;
    while (m_logLines.size() > maxLogLines) {
        m_logLines.removeFirst();
    }
    emit logsChanged();
}

void Backend::clearLogs() {
    if (!m_busy)
        setLogOperation({}, {});
    if (m_logLines.isEmpty()) {
        return;
    }
    m_logLines.clear();
    emit logsChanged();
}

bool Backend::showNativeAboutDialog() {
#ifdef Q_OS_WIN
    const QString title = tr("About UtauTTS");
    const QString text = tr(
        "UtauTTS %1\n\n"
        "Developed by yh\n\n"
        "UTAUボイスバンクの原音接続とフレーム選択に、学習ベースのイントネーション調整を用いたTTS"
        ).arg(QCoreApplication::applicationVersion());
    MessageBoxW(GetActiveWindow(),
                reinterpret_cast<LPCWSTR>(text.utf16()),
                reinterpret_cast<LPCWSTR>(title.utf16()),
                MB_OK | MB_ICONINFORMATION);
    return true;
#else
    return false;
#endif
}

bool Backend::startUpdateDownload(const QString &downloadUrl, const QString &version) {
    if (downloadUrl.isEmpty()) {
        const QString message = tr("ダウンロードURLを取得できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    QString safeVersion = version.trimmed();
    safeVersion.replace(QRegularExpression(QStringLiteral("[^A-Za-z0-9._-]")), QStringLiteral("_"));
    const QString fileName = safeVersion.isEmpty()
        ? QStringLiteral("utautts-update.zip")
        : QStringLiteral("utautts-update-%1.zip").arg(safeVersion);
    const QString zipPath = QDir(QDir::tempPath()).filePath(fileName);

    if (m_updateReply) {
        m_updateReply->abort();
        m_updateReply->deleteLater();
        m_updateReply = nullptr;
    }
    delete m_updateFile;
    m_updateFile = nullptr;
    m_updateCancelled = false;
    m_updateWriteError.clear();
    QFile::remove(zipPath);
    m_updateFile = new QFile(zipPath, this);
    if (!m_updateFile->open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        delete m_updateFile;
        m_updateFile = nullptr;
        const QString message = tr("ダウンロード先の一時ファイルを開けませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }

    QNetworkRequest request{QUrl(downloadUrl)};
    request.setTransferTimeout(10 * 60 * 1000);
    QNetworkReply *reply = m_updateNetwork->get(request);
    m_updateReply = reply;
    connect(reply, &QNetworkReply::readyRead, this, [this, reply] {
        if (m_updateReply == reply && m_updateFile) {
            const QByteArray data = reply->readAll();
            if (!data.isEmpty() && m_updateFile->write(data) != data.size()) {
                m_updateWriteError = m_updateFile->errorString();
                if (m_updateWriteError.isEmpty())
                    m_updateWriteError = tr("更新ファイルを一時ディレクトリへ書き込めませんでした。");
                reply->abort();
            }
        }
    });
    connect(reply, &QNetworkReply::downloadProgress, this, [this, reply](qint64 received, qint64 total) {
        if (m_updateReply == reply) {
            emit updateDownloadProgress(received, total);
        }
    });
    connect(reply, &QNetworkReply::finished, this, [this, reply] {
        if (m_updateReply != reply || !m_updateFile) {
            return;
        }
        const QNetworkReply::NetworkError networkError = reply->error();
        const bool cancelled = m_updateCancelled && networkError == QNetworkReply::OperationCanceledError;
        const QString errorText = reply->errorString();
        const QString path = m_updateFile->fileName();
        if (!m_updateFile->flush() && m_updateWriteError.isEmpty())
            m_updateWriteError = m_updateFile->errorString();
        const QString writeError = m_updateWriteError;
        delete m_updateFile;
        m_updateFile = nullptr;
        m_updateReply = nullptr;
        m_updateCancelled = false;
        m_updateWriteError.clear();
        reply->deleteLater();
        if (cancelled) {
            QFile::remove(path);
            return;
        }
        if (networkError == QNetworkReply::NoError && writeError.isEmpty()) {
            emit updateDownloadFinished(true, path);
            return;
        }
        QFile::remove(path);
        const QString detail = !writeError.isEmpty()
            ? writeError
            : networkError == QNetworkReply::OperationCanceledError
            ? tr("タイムアウトしました。通信環境を確認して、再度お試しください。")
            : errorText;
        setError(tr("更新ファイルのダウンロードに失敗しました: %1").arg(detail));
        showUpdateError(tr("更新に失敗しました"), tr("更新ファイルのダウンロードに失敗しました。\n%1\n\nリリースページから手動で更新するか、時間をおいて再度お試しください。").arg(detail));
        emit updateDownloadFinished(false, QString());
    });
    return true;
}

bool Backend::installUpdate(const QString &localZip, const QString &version) {
    const QDir root = resourceRoot();
#ifdef Q_OS_WIN
    const QString updaterName = QStringLiteral("utautts-updater.exe");
#else
    const QString updaterName = QStringLiteral("utautts-updater");
#endif
    const QString updaterPath = root.filePath(QStringLiteral("tools/") + updaterName);
    if (!QFileInfo::exists(updaterPath)) {
        const QString message = tr("アップデータが同梱されていません。リリースページから手動で更新してください。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    if (localZip.isEmpty() || !QFileInfo::exists(localZip)) {
        const QString message = tr("ダウンロードした更新ファイルが見つかりません。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    const QString tempUpdater = QDir(QDir::tempPath()).filePath(
        QStringLiteral("utautts-updater-%1%2").arg(QCoreApplication::applicationPid())
#ifdef Q_OS_WIN
        .arg(QStringLiteral(".exe")));
#else
        .arg(QString()));
#endif
    QFile::remove(tempUpdater);
    if (!QFile::copy(updaterPath, tempUpdater)) {
        const QString message = tr("アップデータを一時ディレクトリに配置できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
#ifndef Q_OS_WIN
    if (!QFile::setPermissions(tempUpdater, QFileDevice::ReadOwner | QFileDevice::WriteOwner
                              | QFileDevice::ExeOwner | QFileDevice::ReadGroup | QFileDevice::ExeGroup
                              | QFileDevice::ReadOther | QFileDevice::ExeOther)) {
        QFile::remove(tempUpdater);
        const QString message = tr("アップデーターへ実行権限を設定できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
#endif
    QStringList arguments{
        QStringLiteral("-target"), QDir::toNativeSeparators(root.absolutePath()),
        QStringLiteral("-zip"), QDir::toNativeSeparators(localZip),
        QStringLiteral("-delete-zip"),
        QStringLiteral("-pid"), QString::number(QCoreApplication::applicationPid()),
        QStringLiteral("-version"), version,
    };
    QString lockToken;
    QString lockError;
    if (!writePendingUpdateLock(root, version, &lockToken, &lockError)) {
        const QString message = tr("更新中ロックを作成できませんでした: %1").arg(lockError);
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    QSettings migrationSettings(portableSettingsPath(), QSettings::IniFormat);
    migrationSettings.setValue(QStringLiteral("migration/pending_from"),
                               QCoreApplication::applicationVersion());
    migrationSettings.setValue(QStringLiteral("migration/pending_to"), version.trimmed());
    migrationSettings.setValue(QStringLiteral("migration/pending_started_at"),
                               QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs));
    migrationSettings.sync();
    if (migrationSettings.status() != QSettings::NoError) {
        removePendingUpdateLock(root, lockToken);
        const QString message = tr("更新後の移行情報を保存できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    arguments.append(QStringLiteral("-lock-token"));
    arguments.append(lockToken);
    qint64 updaterPid = 0;
    if (!startDetachedProcess(tempUpdater, arguments, QDir::tempPath(), &updaterPid)) {
        removePendingUpdateLock(root, lockToken);
        QSettings failedMigrationSettings(portableSettingsPath(), QSettings::IniFormat);
        failedMigrationSettings.remove(QStringLiteral("migration/pending_from"));
        failedMigrationSettings.remove(QStringLiteral("migration/pending_to"));
        failedMigrationSettings.remove(QStringLiteral("migration/pending_started_at"));
        failedMigrationSettings.sync();
        const QString message = tr("アップデータを起動できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    setError({});
    return true;
}

void Backend::cancelUpdateDownload() {
    m_updateCancelled = true;
    if (m_updateReply) {
        m_updateReply->abort();
    }
}

void Backend::showUpdateError(const QString &title, const QString &text) {
#ifdef Q_OS_WIN
    MessageBoxW(GetActiveWindow(),
                reinterpret_cast<LPCWSTR>(text.utf16()),
                reinterpret_cast<LPCWSTR>(title.utf16()),
                MB_OK | MB_ICONWARNING);
#endif
}

void Backend::initialize() {
    if (m_handle) {
        destroyNative(m_handle);
        m_handle = 0;
        emit connectedChanged();
    }
    try {
        const QVariantMap result = initializeNative(nativeConfigJSON(), nullptr);
        if (result.contains(QStringLiteral("_error"))) {
            setEngineError(result);
            return;
        }
        m_handle = static_cast<uintptr_t>(
            result.value(QStringLiteral("_handle")).toULongLong());
        emit connectedChanged();
        applyMetadata(
            QVariantMap{{QStringLiteral("voicebanks"), result.value(QStringLiteral("voicebanks"))}},
            QVariantMap{{QStringLiteral("models"), result.value(QStringLiteral("models"))}},
            QVariantMap{
                {QStringLiteral("settings"), result.value(QStringLiteral("settings"))},
                {QStringLiteral("problems"), result.value(QStringLiteral("problems"))},
                {QStringLiteral("reference_providers"), result.value(QStringLiteral("reference_providers"))},
                {QStringLiteral("renderers"), result.value(QStringLiteral("renderers"))},
            });
        if (!m_startupMigrationError.isEmpty())
            setError(m_startupMigrationError);
        else
            setError({});
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
    }
}
void Backend::initializeAsync() {
#ifdef UTAUTTS_WASM
    if (m_handle || m_busy || m_activeCallCount != 0) {
        return;
    }
    setBusy(true);
    setError({});
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    if (m_wasmAsync) {
        m_handle = 1;
        emit connectedChanged();
        callAsync("voicebanks", {}, [this](const QVariantMap &voices) {
            callAsync("models", {}, [this, voices](const QVariantMap &models) {
                callAsync("settings", {}, [this, voices, models](const QVariantMap &settings) {
                    callAsync("referenceProviders", {}, [this, voices, models, settings](const QVariantMap &providers) {
                        callAsync("renderers", {}, [this, voices, models, settings, providers](const QVariantMap &renderers) {
                            setBusy(false);
                            if (voices.contains("_error") || models.contains("_error") || settings.contains("_error")) {
                                setEngineError(voices.contains("_error") ? voices
                                        : models.contains("_error") ? models : settings);
                            } else {
                                QVariantMap merged = settings;
                                merged.insert(QStringLiteral("reference_providers"),
                                              providers.value(QStringLiteral("reference_providers")));
                                merged.insert(QStringLiteral("renderers"), renderers);
                                applyMetadata(voices, models, merged);
                                setError({});
                            }
                            emit metadataChanged();
                        });
                    });
                });
            });
        });
        return;
    }
    initialize();
    setBusy(false);
    emit metadataChanged();
#else
    if (m_handle || m_busy || m_activeCallCount != 0) {
        return;
    }
    setBusy(true);
    setError({});
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));

    const QByteArray encoded = nativeConfigJSON();
    auto *watcher = new QFutureWatcher<QVariantMap>(this);
    const QStringList stages{
        QStringLiteral("voicebanks"), QStringLiteral("models"),
        QStringLiteral("settings"),
    };
    connect(watcher, &QFutureWatcher<QVariantMap>::progressValueChanged, this,
            [this, stages](int value) {
                if (value >= 0 && value < stages.size()) {
                    emit metadataReloadStageChanged(stages.at(value));
                }
            });
    connect(watcher, &QFutureWatcher<QVariantMap>::finished, this, [this, watcher]() {
        const QVariantMap result = watcher->result();
        if (result.contains(QStringLiteral("_error"))) {
            setEngineError(result);
        } else {
            m_handle = static_cast<uintptr_t>(
                result.value(QStringLiteral("_handle")).toULongLong());
            emit connectedChanged();
            applyMetadata(
                QVariantMap{{QStringLiteral("voicebanks"), result.value(QStringLiteral("voicebanks"))}},
                QVariantMap{{QStringLiteral("models"), result.value(QStringLiteral("models"))}},
                QVariantMap{
                    {QStringLiteral("settings"), result.value(QStringLiteral("settings"))},
                    {QStringLiteral("problems"), result.value(QStringLiteral("problems"))},
                    {QStringLiteral("reference_providers"), result.value(QStringLiteral("reference_providers"))},
                    {QStringLiteral("renderers"), result.value(QStringLiteral("renderers"))},
                });
            if (!m_startupMigrationError.isEmpty()) {
                setError(m_startupMigrationError);
            } else {
                setError({});
            }
            startReferenceIndexTracking();
        }
        setBusy(false);
        startupTrace("backend metadata applied");
        watcher->deleteLater();
        m_initializationFuture = {};
        if (--m_activeCallCount == 0) {
            m_activeCalls.clearFutures();
        }
    });
    QPromise<QVariantMap> promise;
    promise.start();
    promise.setProgressRange(0, stages.size() - 1);
    m_initializationFuture = promise.future();
    m_initializationTask = QtConcurrent::run([encoded, promise = std::move(promise)]() mutable {
        QVariantMap result;
        try {
            result = initializeNative(encoded, [&promise](int value) {
                promise.setProgressValue(value);
            });
        } catch (const std::exception &exception) {
            result = {{"_error", QString::fromUtf8(exception.what())}};
        }
        promise.addResult(result);
        promise.finish();
    });
    ++m_activeCallCount;
    m_activeCalls.addFuture(m_initializationFuture);
    watcher->setFuture(m_initializationFuture);
#endif
}

QVariantMap Backend::call(const QByteArray &method, const QVariantMap &request) {
    return callNative(m_handle, method, request);
}

void Backend::runNativeAsync(std::function<QVariantMap()> work,
                             std::function<void(const QVariantMap &)> completed) {
    if (m_shuttingDown) {
        return;
    }
#ifdef UTAUTTS_WASM
    // 同期処理でUIを塞ぐ前に、ログ窓などを描画させる。
    QTimer::singleShot(30, this, [this, work = std::move(work), completed = std::move(completed)]() mutable {
        if (m_shuttingDown) {
            return;
        }
        QVariantMap result;
        try {
            result = work();
        } catch (const std::exception &exception) {
            result = {{"_error", QString::fromUtf8(exception.what())}};
        }
        try {
            completed(result);
        } catch (...) {
            // コールバックの例外で wasm を abort させない。
        }
    });
#else
    auto *watcher = new QFutureWatcher<QVariantMap>(this);
    connect(watcher, &QFutureWatcher<QVariantMap>::finished, this,
            [this, watcher, completed = std::move(completed)]() mutable {
                if (!m_shuttingDown) {
                    completed(watcher->result());
                }
                watcher->deleteLater();
                if (--m_activeCallCount == 0)
                    m_activeCalls.clearFutures();
            });
    const auto future = QtConcurrent::run([work = std::move(work)]() mutable {
        try {
            return work();
        } catch (const std::exception &exception) {
            return QVariantMap{{"_error", QString::fromUtf8(exception.what())}};
        }
    });
    ++m_activeCallCount;
    m_activeCalls.addFuture(future);
    watcher->setFuture(future);
#endif
}

void Backend::callAsync(const QByteArray &method, const QVariantMap &request,
                        std::function<void(const QVariantMap &)> completed) {
#ifdef UTAUTTS_WASM
    if (m_wasmAsync) {
        emscripten::val function = emscripten::val::global("utauttsCallAsync");
        if (function.isUndefined()) {
            if (completed) {
                completed(QVariantMap{{QStringLiteral("_error"),
                                       tr("エンジンを非同期で呼び出せません")}});
            }
            return;
        }
        const qulonglong id = ++m_wasmCallSerial;
        m_wasmCallbacks.insert(id, std::move(completed));
        const QByteArray requestJSON =
            QJsonDocument::fromVariant(request).toJson(QJsonDocument::Compact);
        function(std::string(method.constData()), std::string(requestJSON.constData()),
                 static_cast<double>(id));
        return;
    }
#endif
    runNativeAsync([this, method, request]() { return call(method, request); },
                   std::move(completed));
}

void Backend::handleWasmCallCompleted() {
#ifdef UTAUTTS_WASM
    emscripten::val idValue = emscripten::val::global("utauttsPendingResultId");
    if (idValue.isUndefined()) {
        return;
    }
    emscripten::val jsonValue = emscripten::val::global("utauttsPendingResultJson");
    const qulonglong id = static_cast<qulonglong>(idValue.as<double>());
    const QString json = jsonValue.isUndefined()
            ? QString() : QString::fromStdString(jsonValue.as<std::string>());
    auto callback = m_wasmCallbacks.take(id);
    if (!callback) {
        return;
    }
    QVariantMap result;
    const QJsonDocument document = QJsonDocument::fromJson(json.toUtf8());
    if (!document.isObject()) {
        result = {{QStringLiteral("_error"), tr("エンジンの応答を読み取れませんでした")}};
    } else {
        const QJsonObject object = document.object();
        if (!object.value(QStringLiteral("ok")).toBool()) {
            result = {{QStringLiteral("_error"), object.value(QStringLiteral("error")).toString()}};
        } else {
            result = object.value(QStringLiteral("result")).toObject().toVariantMap();
        }
    }
    callback(result);
#endif
}

void Backend::applyMetadata(const QVariantMap &voices, const QVariantMap &models,
                            const QVariantMap &settings) {
    m_voicebanks = voices.value("voicebanks").toList();
    m_models = models.value("models").toList();
    m_retiredModels = models.value("retired_models").toMap();
    m_settingDefinitions = settings.value("settings").toList();
    for (const QVariant &problem : settings.value("problems").toList())
        appendLog(problem.toString());
    m_referenceProviders = settings.value("reference_providers").toList();
    applyRendererCatalog(settings.value(QStringLiteral("renderers")).toMap());
    const auto containsId = [](const QVariantList &items, const QString &id) {
        return std::any_of(items.cbegin(), items.cend(), [&id](const QVariant &item) {
            return item.toMap().value(QStringLiteral("id")).toString() == id;
        });
    };
    if (m_defaultModelId != QStringLiteral("none") && !containsId(m_models, m_defaultModelId))
        m_defaultModelId = m_models.isEmpty()
                ? QStringLiteral("none") : m_models.constFirst().toMap().value(QStringLiteral("id")).toString();
#ifdef Q_OS_ANDROID
    QStringList modelIds;
    for (const QVariant &value : m_models)
        modelIds.append(value.toMap().value(QStringLiteral("id")).toString());
    QStringList rendererIds;
    for (const QVariant &value : m_renderers)
        rendererIds.append(value.toMap().value(QStringLiteral("id"), value.toString()).toString());
    qInfo().noquote() << "UtauTTS metadata loaded"
                      << "voicebanks=" + QString::number(m_voicebanks.size())
                      << "models=" + modelIds.join(QLatin1Char(','))
                      << "default_model_id=" + m_defaultModelId
                      << "renderers=" + rendererIds.join(QLatin1Char(','));
#endif
    emit synthesisDefaultsChanged();
    emit metadataChanged();
}

void Backend::refreshMetadata() {
    QVariantMap settings = call("settings");
    settings.insert(QStringLiteral("reference_providers"),
                    call("referenceProviders").value(QStringLiteral("reference_providers")));
    settings.insert(QStringLiteral("renderers"), call("renderers"));
    applyMetadata(call("voicebanks"), call("models"), settings);
}

void Backend::refreshMetadataFromWasm() {
#ifdef UTAUTTS_WASM
    if (m_wasmAsync) {
        callAsync("voicebanks", {}, [this](const QVariantMap &voices) {
            callAsync("models", {}, [this, voices](const QVariantMap &models) {
                callAsync("settings", {}, [this, voices, models](const QVariantMap &settings) {
                    callAsync("renderers", {}, [this, voices, models, settings](const QVariantMap &renderers) {
                        QVariantMap merged = settings;
                        merged.insert(QStringLiteral("renderers"), renderers);
                        applyMetadata(voices, models, merged);
                        emit metadataChanged();
                    });
                });
            });
        });
        return;
    }
#endif
    try {
        refreshMetadata();
        emit metadataChanged();
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
    }
}

QString Backend::localFileUrl(const QString &path) const {
    if (path.isEmpty()) {
        return QString();
    }
#ifdef UTAUTTS_WASM
    emscripten::val function = emscripten::val::global("utauttsFileUrl");
    if (function.isUndefined()) {
        return QString();
    }
    return QString::fromStdString(function(path.toStdString()).as<std::string>());
#else
    return QUrl::fromLocalFile(path).toString();
#endif
}

QString Backend::localFilePath(const QUrl &url) const {
    if (!url.isLocalFile()) {
        return QString();
    }
    const QString path = url.toLocalFile();
    if (path.isEmpty()) {
        return QString();
    }
    return QDir::toNativeSeparators(QDir::cleanPath(path));
}

void Backend::applyRendererCatalog(const QVariantMap &catalog) {
    if (catalog.isEmpty())
        return;
    m_renderers = catalog.value(QStringLiteral("renderer_info")).toList();
    m_resamplers = catalog.value(QStringLiteral("resamplers")).toList();
    m_wavtools = catalog.value(QStringLiteral("wavtools")).toList();
}

void Backend::reloadVoicebanks() {
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    callAsync("reloadVoicebanks", {}, [this](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            setEngineError(result);
        } else {
            clearPreviewCache();
            m_voicebanks = result.value("voicebanks").toList();
            applyRendererCatalog(result.value(QStringLiteral("renderers")).toMap());
            emit metadataChanged();
            startReferenceIndexTracking();
        }
    });
}

void Backend::reloadRenderers() {
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    callAsync("reloadRenderers", {}, [this](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            setEngineError(result);
            return;
        }
        clearPreviewCache();
        applyRendererCatalog(result);
        emit metadataChanged();
    });
}

void Backend::refreshReferenceIndexes() {
    callAsync("listReferenceIndexes", {}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            setEngineError(result);
            return;
        }
        m_referenceIndexes = result.value("indexes").toList();
        emit referenceIndexesChanged();
    });
}

void Backend::deleteReferenceIndex(const QString &name) {
    if (m_busy) {
        return;
    }
    setError({});
    callAsync("deleteReferenceIndex", {{"name", name}}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            setEngineError(result);
        } else if (!result.value("deleted").toBool()) {
            setError(tr("参照索引を削除できませんでした"));
        } else {
            refreshReferenceIndexes();
        }
    });
}

void Backend::buildReferenceIndex(const QString &voicebankId, const QString &color) {
    if (m_busy) {
        return;
    }
#ifdef UTAUTTS_WASM
    // Web版は索引を作れない。押しても何も起きないより、理由を出す。
    setError(tr("Web版では参照索引を作成できません"));
    return;
#endif
    setError({});
    const bool wasBuilding = m_referenceIndexBuilding;
    m_referenceIndexBuildPending = true;
    if (!m_referenceIndexBuilding) {
        m_referenceIndexBuilding = true;
        m_referenceIndexProgress = 0.0;
    }
    setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("running"));
    if (!wasBuilding)
        emit referenceIndexChanged();
    callAsync("buildReferenceIndex", {{"voicebank_id", voicebankId}, {"color", color}},
              [this, wasBuilding](const QVariantMap &result) {
        if (result.contains("_error")) {
            m_referenceIndexBuildPending = false;
            if (!wasBuilding) {
                m_referenceIndexBuilding = false;
                emit referenceIndexChanged();
            }
            const QString error = setEngineError(result);
            appendLog(tr("参照索引を作成できませんでした: %1").arg(error));
            setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
        } else if (!result.value("started").toBool()) {
            m_referenceIndexBuildPending = false;
            if (!wasBuilding) {
                m_referenceIndexBuilding = false;
                emit referenceIndexChanged();
            }
            const QString error = tr("参照索引の作成を開始できませんでした");
            setError(error);
            appendLog(error);
            setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
        } else {
            startReferenceIndexTracking();
        }
    });
}

void Backend::cancelReferenceIndex(const QString &jobId) {
#ifndef UTAUTTS_WASM
    callAsync("cancelReferenceIndex", {{"id", jobId}}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            appendLog(tr("参照索引の作成を中止できませんでした: %1").arg(error));
        } else if (!result.value("canceled").toBool()) {
            const QString error = tr("参照索引の作成を中止できませんでした");
            setError(error);
            appendLog(error);
        }
        startReferenceIndexTracking();
        refreshReferenceIndexes();
    });
#endif
}

void Backend::setLogOperation(const QString &kind, const QString &state) {
    if (m_logOperationKind == kind && m_logOperationState == state)
        return;
    m_logOperationKind = kind;
    m_logOperationState = state;
    emit logOperationChanged();
}

void Backend::startReferenceIndexTracking() {
#ifndef UTAUTTS_WASM
    if (!m_referenceIndexTimer) {
        m_referenceIndexTimer = new QTimer(this);
        m_referenceIndexTimer->setInterval(250);
        connect(m_referenceIndexTimer, &QTimer::timeout, this, &Backend::checkReferenceIndexes);
    }
    if (!m_referenceIndexTimer->isActive())
        m_referenceIndexTimer->start();
    checkReferenceIndexes();
#endif
}

void Backend::checkReferenceIndexes() {
#ifndef UTAUTTS_WASM
    if (m_shuttingDown || m_referenceIndexPollInFlight)
        return;
    m_referenceIndexPollInFlight = true;
    callAsync("referenceIndexes", {}, [this](const QVariantMap &result) {
        m_referenceIndexPollInFlight = false;
        if (m_shuttingDown)
            return;
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            if (m_referenceIndexBuildPending && !m_busy) {
                setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
                appendLog(tr("参照索引を作成できませんでした: %1").arg(error));
            }
            m_referenceIndexBuildPending = false;
            if (m_referenceIndexBuilding) {
                m_referenceIndexBuilding = false;
                m_referenceIndexProgress = 0.0;
                emit referenceIndexChanged();
            }
            if (m_referenceIndexTimer && !m_busy)
                m_referenceIndexTimer->stop();
            return;
        }
        applyReferenceIndexSnapshot(result);
        if (m_busy || m_referenceIndexBuilding || m_referenceIndexBuildPending) {
            if (m_referenceIndexTimer && !m_referenceIndexTimer->isActive())
                m_referenceIndexTimer->start();
        } else if (m_referenceIndexTimer) {
            m_referenceIndexTimer->stop();
        }
    });
#endif
}

void Backend::applyReferenceIndexSnapshot(const QVariantMap &result) {
    const bool building = result.value("building").toBool();
    const double progress = result.value("progress").toDouble();
    const QVariantList jobs = result.value("jobs").toList();
    const bool changed = building != m_referenceIndexBuilding || progress != m_referenceIndexProgress
            || jobs != m_referenceIndexJobs;
    if (changed) {
        m_referenceIndexBuilding = building;
        m_referenceIndexProgress = progress;
        m_referenceIndexJobs = jobs;
    }
    const QString device = result.value("device").toString();
    if (!device.isEmpty() && device != m_synthesisDevice) {
        m_synthesisDevice = device;
        appendLog(tr("使用デバイス: %1").arg(device));
    }
    bool completed = false, canceled = false, failed = false;
    for (const QVariant &value : jobs) {
        const QVariantMap job = value.toMap();
        const QString id = job.value("id").toString();
        const QString state = job.value("state").toString();
        const QString voicebankId = job.value("voicebank_id", job.value("voicebank")).toString();
        QString name = voicebankId;
        for (const QVariant &voice : m_voicebanks) {
            const QVariantMap bank = voice.toMap();
            if (bank.value("id").toString() == voicebankId) {
                name = bank.value("name", voicebankId).toString();
                break;
            }
        }
        if (name.isEmpty())
            name = voicebankId;
        if (state == QStringLiteral("queued") || state == QStringLiteral("building")) {
            m_referenceIndexTrackedJobs.insert(id);
            m_referenceIndexFinishedJobs.remove(id);
            if (!m_busy && (m_logOperationKind != QStringLiteral("referenceIndex")
                    || m_logOperationState != QStringLiteral("running")))
                setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("running"));
            const QString stage = job.value("stage").toString();
            const int percent = qBound(0, qRound(job.value("progress").toDouble() * 100), 100);
            const QString marker = stage + QStringLiteral(":") + QString::number(percent);
            if (m_referenceIndexLoggedProgress.value(id) != marker) {
                m_referenceIndexLoggedProgress.insert(id, marker);
                QString stageLabel;
                if (stage == QStringLiteral("scan")) stageLabel = tr("走査");
                else if (stage == QStringLiteral("analyze")) stageLabel = tr("解析");
                else if (stage == QStringLiteral("classify")) stageLabel = tr("分類");
                else if (stage == QStringLiteral("babble")) stageLabel = tr("Babble");
                else if (stage == QStringLiteral("encode")) stageLabel = tr("符号化");
                else if (stage == QStringLiteral("write")) stageLabel = tr("書き込み");
                else stageLabel = stage;
                appendLog(stageLabel.isEmpty()
                          ? tr("[%1] 参照索引を作成中: %2%").arg(name).arg(percent)
                          : tr("[%1] 参照索引を作成中 (%2): %3%").arg(name, stageLabel).arg(percent));
            }
            continue;
        }
        if (!m_referenceIndexTrackedJobs.contains(id) || m_referenceIndexFinishedJobs.contains(id)
                || (state != QStringLiteral("ready") && state != QStringLiteral("canceled")
                    && state != QStringLiteral("failed")))
            continue;
        m_referenceIndexFinishedJobs.insert(id);
        m_referenceIndexLoggedProgress.remove(id);
        const QString error = job.value("error").toString();
        emit referenceIndexJobFinished(id, name, state, error);
        if (state == QStringLiteral("ready")) {
            completed = true;
            appendLog(tr("[%1] 参照索引を作成しました").arg(name));
            refreshReferenceIndexes();
        } else if (state == QStringLiteral("canceled")) {
            canceled = true;
            appendLog(tr("[%1] 参照索引の作成を中止しました").arg(name));
            refreshReferenceIndexes();
        } else {
            failed = true;
            const QString message = tr("[%1] 参照索引を作成できませんでした: %2").arg(name, error);
            appendLog(message);
            setError(message);
        }
    }
    if (!building && m_referenceIndexBuildPending) {
        m_referenceIndexBuildPending = false;
        refreshReferenceIndexes();
    }
    if (!m_busy && m_logOperationKind == QStringLiteral("referenceIndex") && !building
            && (failed || canceled || completed || m_logOperationState == QStringLiteral("running"))) {
        setLogOperation(QStringLiteral("referenceIndex"), failed ? QStringLiteral("failed")
                        : canceled ? QStringLiteral("canceled") : QStringLiteral("completed"));
    }
    if (changed)
        emit referenceIndexChanged();
}

bool Backend::openVoiceDirectory() {
#ifdef UTAUTTS_WASM
    emscripten::val function = emscripten::val::global("utauttsPickVoiceDirectory");
    if (!function.isUndefined()) {
        function();
    }
    return true;
#else
    return openResourceDirectory(QStringLiteral("voice"), tr("音源フォルダを作成できませんでした"),
                                 tr("音源フォルダを開けませんでした"));
#endif
}

bool Backend::openToolDirectory(const QString &name) {
    if (name != QStringLiteral("resamplers") && name != QStringLiteral("wavtools"))
        return false;
    return openResourceDirectory(name, tr("%1フォルダを作成できませんでした").arg(name),
                                 tr("%1フォルダを開けませんでした").arg(name));
}

bool Backend::openResourceDirectory(const QString &name, const QString &createError, const QString &openError) {
#ifdef UTAUTTS_WASM
    Q_UNUSED(name);
    Q_UNUSED(createError);
    Q_UNUSED(openError);
    return false;
#else
    const QDir directory(resourceRoot().filePath(name));
    if (!directory.exists() && !QDir().mkpath(directory.absolutePath())) {
        setError(createError);
        return false;
    }
    if (!QDesktopServices::openUrl(QUrl::fromLocalFile(directory.absolutePath()))) {
        setError(openError);
        return false;
    }
    setError({});
    return true;
#endif
}

void Backend::startAndroidPick(const QString &kind) {
#ifdef Q_OS_ANDROID
    if (m_busy) {
        return;
    }
    QString pickError;
    if (!androidPickFile(kind, QString(), &pickError)) {
        setError(pickError.isEmpty() ? tr("ファイルを選択できませんでした") : pickError);
        return;
    }
    m_androidPickKind = kind;
    if (m_androidPickTimer) {
        m_androidPickTimer->start();
    }
#else
    Q_UNUSED(kind);
#endif
}

void Backend::pollAndroidPick() {
#ifdef Q_OS_ANDROID
    const QString raw = androidTakePickResult();
    if (raw.isEmpty() || raw == QStringLiteral("pending")) {
        return;
    }
    if (m_androidPickTimer) {
        m_androidPickTimer->stop();
    }
    finishAndroidPick(raw);
#else
#endif
}

void Backend::finishAndroidPick(const QString &raw) {
#ifdef Q_OS_ANDROID
    QJsonParseError parseError;
    const QJsonDocument document = QJsonDocument::fromJson(raw.toUtf8(), &parseError);
    if (parseError.error != QJsonParseError::NoError || !document.isObject()) {
        setError(tr("ファイルを選択できませんでした"));
        return;
    }
    const QJsonObject object = document.object();
    if (!object.value(QStringLiteral("ok")).toBool()) {
        if (object.value(QStringLiteral("canceled")).toBool()) {
            return;
        }
        setError(object.value(QStringLiteral("error")).toString(tr("ファイルを選択できませんでした")));
        return;
    }
    const QString path = object.value(QStringLiteral("path")).toString();
    const QString kind = m_androidPickKind;
    m_androidPickKind.clear();
    if (kind == QStringLiteral("voicebank")) {
        installVoicebankArchives(QVariantList{QUrl::fromLocalFile(path)});
        return;
    }
    if (kind == QStringLiteral("project")) {
        QFile file(path);
        QVariantMap project;
        if (!file.open(QIODevice::ReadOnly)) {
            setError(tr("プロジェクトファイルを開けませんでした"));
            return;
        }
        const QByteArray data = file.readAll();
        file.close();
        QFile::remove(path);
        if (!validateProject(data, &project)) {
            appendLog(error());
            return;
        }
        emit projectPicked(project);
    }
#else
    Q_UNUSED(raw);
#endif
}

void Backend::beginAddVoicebanks() {
#ifdef UTAUTTS_WASM
    emscripten::val function = emscripten::val::global("utauttsPickVoicebankArchives");
    if (!function.isUndefined()) {
        function();
    } else {
        setError(tr("音源のZIPを選択できませんでした"));
    }
#elif defined(Q_OS_ANDROID)
    startAndroidPick(QStringLiteral("voicebank"));
#else
    setError(tr("音源のZIPを選択できませんでした"));
#endif
}

void Backend::handlePickedVoicebankArchives() {
#ifdef UTAUTTS_WASM
    emscripten::val paths = emscripten::val::global("utauttsVoicebankZipPaths");
    if (paths.isUndefined()) {
        return;
    }
    QVariantList archives;
    const unsigned length = paths["length"].as<unsigned>();
    for (unsigned index = 0; index < length; ++index) {
        archives.append(QString::fromStdString(paths[index].as<std::string>()));
    }
    installVoicebankArchives(archives);
#endif
}

void Backend::installVoicebankArchives(const QVariantList &archives) {
    if (m_busy) {
        return;
    }
    QStringList paths;
    for (const QVariant &value : archives) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        const QString path = url.isLocalFile() ? url.toLocalFile() : value.toString();
        if (!path.isEmpty() && !paths.contains(path)) {
            paths.append(path);
        }
    }
    if (paths.isEmpty()) {
        setError(tr("音源のZIPが選択されていません"));
        return;
    }
    setBusy(true);
    setError({});
    setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("running"));
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    appendLog(tr("音源を追加しています..."));
    auto completed = std::make_shared<std::function<void(const QVariantMap &)>>(
        [this, paths](const QVariantMap &result) {
            setBusy(false);
#ifdef Q_OS_ANDROID
            for (const QString &path : paths) {
                if (QDir::fromNativeSeparators(path).contains(QStringLiteral("/cache/picked/"))) {
                    QFile::remove(path);
                }
            }
#endif
            if (result.contains("_error")) {
                const QString error = setEngineError(result);
                appendLog(tr("音源を追加できませんでした: %1").arg(error));
                setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("failed"));
                return;
            }
            m_voicebanks = result.value("voicebanks").toList();
            emit metadataChanged();
            startReferenceIndexTracking();
            appendLog(tr("音源を追加しました。"));
            setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("completed"));
#ifdef UTAUTTS_WASM
            refreshMetadataFromWasm();
#endif
        });
    auto index = std::make_shared<int>(0);
    auto step = std::make_shared<std::function<void(const QVariantMap &)>>();
    *step = [this, paths, index, step, completed](const QVariantMap &previous) {
        if (previous.contains("_error") || *index >= paths.size()) {
            (*completed)(previous);
            return;
        }
        const QString path = paths.at((*index)++);
        callAsync("installVoicebank", QVariantMap{{"zip_path", path}},
                  [step](const QVariantMap &result) { (*step)(result); });
    };
    (*step)(QVariantMap{});
}

void Backend::analyze(const QString &text, const QString &requestId) {
    analyzeSpeech(text, requestId, QStringLiteral("ja"), QStringLiteral("ja-kana"), {});
}

void Backend::analyzeSpeech(const QString &text, const QString &requestId,
                            const QString &language, const QString &phonemizer,
                            const QString &voicebankId) {
    if (m_busy) {
        return;
    }
    const quint64 generation = ++m_nextAnalysisGeneration;
    m_analysisGenerations.insert(requestId, generation);
    const QVariantList dictionary = m_dictionaryEntries;
    const QVariantMap analyzeRequest{{"text", text}, {"language", language},
                                     {"phonemizer", phonemizer}, {"voicebank_id", voicebankId},
                                     {"dictionary", dictionary}};
    callAsync("analyze", analyzeRequest, [this, generation, requestId, text](const QVariantMap &value) {
                if (m_analysisGenerations.value(requestId) == generation) {
                    m_analysisGenerations.remove(requestId);
                    if (value.contains("_error")) {
                        setEngineError(value);
                    } else {
                        m_analysisRequestId = requestId;
                        m_analysisSourceText = text;
                        m_analysisJson = QString::fromUtf8(
                            QJsonDocument::fromVariant(value).toJson(QJsonDocument::Compact));
                        emit analysisChanged();
                        setError({});
                    }
                }
            });
}

void Backend::predictProsody(const QVariantMap &request) {
    if (m_busy) {
        return;
    }
#ifdef UTAUTTS_WASM
    static bool wasmIndexFallbackLogged = false;
#endif
    QString requestId = request.value("request_id").toString();
    if (requestId.isEmpty()) {
        requestId = QUuid::createUuid().toString(QUuid::WithoutBraces);
    }
    const quint64 generation = ++m_nextProsodyGeneration;
    QVariantMap callRequest = request;
    callRequest.insert("request_id", requestId);
    callAsync("predictProsody", callRequest, [this, generation, requestId, callRequest](const QVariantMap &value) {
                if (generation == m_nextProsodyGeneration) {
                    if (value.contains("_error")) {
                        setEngineError(value);
                    } else {
#ifdef UTAUTTS_WASM
                        // Web版は索引を作れない。進捗のモーダルを開かず、索引を使わない方式で予測し直す。
                        if (value.value("reference_index_building").toBool()) {
                            if (callRequest.value("method").toString() != QStringLiteral("waveform-synthesis")) {
                                if (!wasmIndexFallbackLogged) {
                                    wasmIndexFallbackLogged = true;
                                    appendLog(tr("Web版では参照索引を作成できないため、波形合成で抑揚を予測します。"));
                                }
                                QVariantMap fallback = callRequest;
                                fallback.insert("method", QStringLiteral("waveform-synthesis"));
                                predictProsody(fallback);
                            }
                            return;
                        }
#endif
                        if (value.value("reference_index_building").toBool()) {
                            m_referenceIndexBuildPending = true;
                            startReferenceIndexTracking();
                        }
                        m_prosodyRequestId = requestId;
                        m_prosodyJson = QString::fromUtf8(
                            QJsonDocument::fromVariant(value).toJson(QJsonDocument::Compact));
                        emit prosodyChanged();
                        setError({});
                    }
                }
            });
}

void Backend::synthesize(const QVariantMap &input) {
    if (m_busy)
        return;
    if (!m_previewDirectory.isValid()) {
        setError(tr("プレビュー用の一時ディレクトリを作成できませんでした"));
        return;
    }
    QVariantMap request = input;
    request.remove(QStringLiteral("output_path"));
    const QByteArray cacheKey = previewCacheKey(request);
    const QString requestedModelId = request.value(QStringLiteral("model_id")).toString();
    if (restorePreviewCache(cacheKey)) {
        setLogOperation(QStringLiteral("synthesis"), QStringLiteral("completed"));
        return;
    }
    if (m_busy) {
        return;
    }
    const QString previewText = request.value("text").toString().isEmpty()
            ? request.value("kana").toString() : request.value("text").toString();
    const QString outputPath = m_previewDirectory.filePath(
        "utautts-" + QUuid::createUuid().toString(QUuid::WithoutBraces) + ".wav");
    request.insert("output_path", outputPath);
    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("running"));
    appendLog(tr("音声合成を開始しました: %1").arg(request.value("text").toString()));
    // 方式が要求に入っていれば、合成を始める前に出す。空なら言語で決まるので完了時に出す。
    const QString requestedMethod = request.value("method").toString();
    const auto methodName = [](const QString &method) {
        if (method == QStringLiteral("waveform-synthesis")) return tr("波形合成");
        if (method == QStringLiteral("reference-matching")) return tr("参照照合");
        return method;
    };
    if (!requestedMethod.isEmpty())
        appendLog(tr("方式: %1").arg(methodName(requestedMethod)));
    m_synthesisCancelRequested = false;
    setBusy(true);
    setError({});
    startReferenceIndexTracking();
    callAsync("synthesize", request, [this, outputPath, previewText, cacheKey, requestedMethod, requestedModelId](const QVariantMap &result) {
                const bool canceled = std::exchange(m_synthesisCancelRequested, false);
                setBusy(false);
                if (result.contains("_error") && canceled) {
                    appendLog(tr("音声合成を中止しました"));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("canceled"));
                    emit synthesisCanceled();
                } else if (result.contains("_error")) {
                    const QString error = setEngineError(result);
                    appendLog(tr("音声合成に失敗しました: %1").arg(error));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("failed"));
                } else {
                    m_previewPath = outputPath;
                    m_previewText = previewText;
                    m_previewLab = result.value("lab").toString();
                    m_previewUrl = QUrl::fromLocalFile(outputPath);
                    m_synthesisJson = QString::fromUtf8(
                        QJsonDocument::fromVariant(result).toJson(QJsonDocument::Compact));
                    storePreviewCache(cacheKey, PreviewCacheEntry{
                        outputPath, previewText, m_previewLab, m_synthesisJson});
                    emit synthesisChanged();
                    for (const QVariant &line : result.value("logs").toList()) {
                        const QString text = line.toString();
                        if (!text.isEmpty())
                            appendLog(text);
                    }
                    const QString method = result.value("method").toString();
                    if (requestedMethod.isEmpty() && !method.isEmpty())
                        appendLog(tr("方式: %1").arg(method == QStringLiteral("waveform-synthesis") ? tr("波形合成")
                                : method == QStringLiteral("reference-matching") ? tr("参照照合") : method));
                    const QString device = result.value("feature_device").toString();
                    if (!device.isEmpty() && device != m_synthesisDevice) {
                        m_synthesisDevice = device;
                        appendLog(tr("使用デバイス: %1").arg(device));
                    }
#ifdef Q_OS_ANDROID
                    qInfo().noquote() << "UtauTTS synthesis completed"
                                      << "model_id=" + requestedModelId
                                      << "prosody_model_applied=" + (result.value(QStringLiteral("prosody_model_applied")).toBool() ? QStringLiteral("true") : QStringLiteral("false"))
                                      << "duration_ms=" + QString::number(result.value(QStringLiteral("duration_ms")).toDouble(), 'f', 1)
                                      << "sample_rate=" + QString::number(result.value(QStringLiteral("waveform_sample_rate")).toInt());
#endif
                    appendLog(tr("音声合成が完了しました。"));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("completed"));
                    emit previewReady();
                }
                if (m_referenceIndexBuilding || m_referenceIndexBuildPending)
                    startReferenceIndexTracking();
            });
}

void Backend::cancelSynthesis() {
    if (!m_busy)
        return;
    m_synthesisCancelRequested = true;
    callAsync("cancelSynthesis", {}, [](const QVariantMap &) {});
}

QByteArray Backend::previewCacheKey(const QVariantMap &request) const {
    return QCryptographicHash::hash(
        QJsonDocument::fromVariant(request).toJson(QJsonDocument::Compact),
        QCryptographicHash::Sha256);
}

bool Backend::restorePreviewCache(const QByteArray &key) {
    const auto found = m_previewCache.constFind(key);
    if (found == m_previewCache.cend())
        return false;
    const PreviewCacheEntry entry = found.value();
    if (!previewFileExists(entry.path)) {
        m_previewCache.remove(key);
        m_previewCacheOrder.removeAll(key);
        return false;
    }
    m_previewCacheOrder.removeAll(key);
    m_previewCacheOrder.append(key);
    m_previewPath = entry.path;
    m_previewText = entry.text;
    m_previewLab = entry.lab;
    m_previewUrl = QUrl::fromLocalFile(entry.path);
    m_synthesisJson = entry.synthesisJson;
    setError({});
    appendLog(tr("キャッシュ済みの音声を使用しました。"));
    emit synthesisChanged();
    QMetaObject::invokeMethod(this, [this] { emit previewReady(); }, Qt::QueuedConnection);
    return true;
}

void Backend::storePreviewCache(const QByteArray &key, const PreviewCacheEntry &entry) {
    const auto existing = m_previewCache.constFind(key);
    if (existing != m_previewCache.cend() && existing->path != entry.path)
        removePreviewFile(existing->path);
    m_previewCache.insert(key, entry);
    m_previewCacheOrder.removeAll(key);
    m_previewCacheOrder.append(key);
    trimPreviewCache();
}

void Backend::trimPreviewCache() {
    while (m_previewCacheOrder.size() > m_previewCacheFileCount) {
        const QByteArray oldest = m_previewCacheOrder.takeFirst();
        const PreviewCacheEntry entry = m_previewCache.take(oldest);
        if (!entry.path.isEmpty() && entry.path != m_previewPath)
            removePreviewFile(entry.path);
    }
}

void Backend::clearPreviewCache() {
    for (auto iterator = m_previewCache.cbegin(); iterator != m_previewCache.cend(); ++iterator) {
        const PreviewCacheEntry &entry = iterator.value();
        if (!entry.path.isEmpty())
            removePreviewFile(entry.path);
    }
    m_previewCache.clear();
    m_previewCacheOrder.clear();
    m_previewPath.clear();
    m_previewText.clear();
    m_previewLab.clear();
    m_previewUrl = QUrl{};
    m_synthesisJson.clear();
    emit synthesisChanged();
}

bool Backend::savePreviewAndroid(const QUrl &destination, bool withSidecars) {
#ifdef Q_OS_ANDROID
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
    if (m_previewPath.isEmpty()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QString name = destination.fileName();
    if (name.isEmpty()) {
        name = QStringLiteral("utautts.wav");
    }
    QString location;
    QString saveError;
    if (!androidSaveFile(m_previewPath, name, QStringLiteral("audio/wav"),
                         &location, &saveError, true)) {
        setError(saveError.isEmpty() ? tr("WAVを保存できませんでした") : saveError);
        return false;
    }
    if (writeText || writeLab) {
        QString sidecarPath = destination.isLocalFile() && !destination.toLocalFile().isEmpty()
                ? destination.toLocalFile()
                : QDir(resourceRoot().filePath(QStringLiteral("documents"))).filePath(name);
        QDir().mkpath(QFileInfo(sidecarPath).absolutePath());
        try {
            call("writeSidecars", QVariantMap{
                {"wav_path", sidecarPath},
                {"text", m_previewText},
                {"lab", m_previewLab},
                {"encoding", m_exportTextEncoding},
                {"write_text", writeText},
                {"write_lab", writeLab},
            });
        } catch (const std::exception &exception) {
            setError(tr("付随するTXT／LABファイルを保存できませんでした: %1")
                         .arg(QString::fromUtf8(exception.what())));
            return false;
        }
        const int sidecarDot = sidecarPath.lastIndexOf('.');
        const QString sidecarBase = sidecarDot > 0 ? sidecarPath.left(sidecarDot) : sidecarPath;
        const int nameDot = name.lastIndexOf('.');
        const QString nameBase = nameDot > 0 ? name.left(nameDot) : name;
        if (writeText && QFileInfo::exists(sidecarBase + QStringLiteral(".txt"))) {
            QString ignoredLocation, ignoredError;
            if (!androidSaveFile(sidecarBase + QStringLiteral(".txt"), nameBase + QStringLiteral(".txt"),
                                 QStringLiteral("text/plain"), &ignoredLocation, &ignoredError, false)) {
                setError(ignoredError);
                return false;
            }
        }
        if (writeLab && QFileInfo::exists(sidecarBase + QStringLiteral(".lab"))) {
            QString ignoredLocation, ignoredError;
            if (!androidSaveFile(sidecarBase + QStringLiteral(".lab"), nameBase + QStringLiteral(".lab"),
                                 QStringLiteral("text/plain"), &ignoredLocation, &ignoredError, false)) {
                setError(ignoredError);
                return false;
            }
        }
    }
    setError({});
    return true;
#else
    Q_UNUSED(destination);
    Q_UNUSED(withSidecars);
    return false;
#endif
}

bool Backend::savePreview(const QUrl &destination, bool withSidecars) {
#ifdef Q_OS_ANDROID
    return savePreviewAndroid(destination, withSidecars);
#endif
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
#ifdef UTAUTTS_WASM
    if (m_previewPath.isEmpty()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QString name = destination.fileName();
    if (name.isEmpty())
        name = QStringLiteral("utautts.wav");
    {
        const QByteArray data = readGoFsBytes(m_previewPath);
        if (data.isEmpty()) {
            setError(tr("プレビューWAVを読み込めませんでした"));
            return false;
        }
        wasmDownloadBytes(name, data);
    }
    if (writeText || writeLab) {
        const QString sidecarBase = m_previewPath.left(m_previewPath.lastIndexOf('.'));
        const QString downloadBase = name.left(name.lastIndexOf('.'));
        callAsync("writeSidecars", QVariantMap{
            {"wav_path", m_previewPath},
            {"text", m_previewText},
            {"lab", m_previewLab},
            {"encoding", m_exportTextEncoding},
            {"write_text", writeText},
            {"write_lab", writeLab},
        }, [writeText, writeLab, sidecarBase, downloadBase](const QVariantMap &result) {
            if (result.contains("_error"))
                return;
            if (writeText) {
                const QByteArray text = readGoFsBytes(sidecarBase + QStringLiteral(".txt"));
                if (!text.isEmpty())
                    wasmDownloadBytes(downloadBase + QStringLiteral(".txt"), text);
            }
            if (writeLab) {
                const QByteArray lab = readGoFsBytes(sidecarBase + QStringLiteral(".lab"));
                if (!lab.isEmpty())
                    wasmDownloadBytes(downloadBase + QStringLiteral(".lab"), lab);
            }
        });
    }
    setError({});
    return true;
#endif
    if (m_previewPath.isEmpty() || !destination.isLocalFile()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QFile source(m_previewPath);
    QSaveFile target(destination.toLocalFile());
    if (!source.open(QIODevice::ReadOnly) || !target.open(QIODevice::WriteOnly)) {
        setError(tr("WAVの保存先を開けませんでした"));
        return false;
    }
    constexpr qint64 chunkSize = 1024 * 1024;
    while (!source.atEnd()) {
        const QByteArray chunk = source.read(chunkSize);
        if (chunk.isEmpty() && source.error() != QFileDevice::NoError) {
            target.cancelWriting();
            setError(tr("プレビューWAVを読み込めませんでした"));
            return false;
        }
        if (target.write(chunk) != chunk.size()) {
            target.cancelWriting();
            setError(tr("WAVを保存できませんでした"));
            return false;
        }
    }
    if (!target.commit()) {
        setError(tr("WAVを保存できませんでした"));
        return false;
    }
    if (writeText || writeLab) {
        try {
            call("writeSidecars", QVariantMap{
                {"wav_path", destination.toLocalFile()},
                {"text", m_previewText},
                {"lab", m_previewLab},
                {"encoding", m_exportTextEncoding},
                {"write_text", writeText},
                {"write_lab", writeLab},
            });
        } catch (const std::exception &exception) {
            setError(tr("付随するTXT／LABファイルを保存できませんでした: %1")
                         .arg(QString::fromUtf8(exception.what())));
            return false;
        }
    }
    setError({});
    return true;
}

#ifdef UTAUTTS_WASM
static QByteArray readPreviewBytes(const QString &path) {
    return readGoFsBytes(path);
}
#else
static QByteArray readPreviewBytes(const QString &path) {
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly)) {
        return {};
    }
    return file.readAll();
}
#endif

bool Backend::beginBatchArchive(const QString &fileName) {
#if !defined(UTAUTTS_WASM) && !defined(Q_OS_ANDROID)
    Q_UNUSED(fileName);
    return false;
#else
    cancelBatchArchive();
    m_batchArchiveName = fileName.trimmed();
    if (m_batchArchiveName.isEmpty())
        m_batchArchiveName = QStringLiteral("utautts-wav.zip");
    m_batchArchiveBuffer = std::make_unique<QBuffer>();
    if (!m_batchArchiveBuffer->open(QIODevice::WriteOnly)) {
        cancelBatchArchive();
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    m_batchArchiveWriter = std::make_unique<QZipWriter>(m_batchArchiveBuffer.get());
    m_batchArchiveWriter->setCompressionPolicy(QZipWriter::AutoCompress);
    setError({});
    return true;
#endif
}

bool Backend::addPreviewToBatchArchive(const QString &fileName, bool withSidecars) {
#if !defined(UTAUTTS_WASM) && !defined(Q_OS_ANDROID)
    Q_UNUSED(fileName);
    Q_UNUSED(withSidecars);
    return false;
#else
    if (!m_batchArchiveWriter) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    if (m_previewPath.isEmpty()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QString name = fileName.trimmed();
    if (name.isEmpty())
        name = QStringLiteral("utautts.wav");
    const QByteArray data = readPreviewBytes(m_previewPath);
    if (data.isEmpty()) {
        setError(tr("プレビューWAVを読み込めませんでした"));
        return false;
    }
    m_batchArchiveWriter->addFile(name, data);
    if (m_batchArchiveWriter->status() != QZipWriter::NoError) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
    if (!writeText && !writeLab)
        return true;
    // 付随ファイルはGo側で文字コードを変換して書くため、書き終わりを待ってから読む。
    const QString sidecarBase = m_previewPath.left(m_previewPath.lastIndexOf('.'));
    const QString downloadBase = name.left(name.lastIndexOf('.'));
    const quint64 generation = m_batchArchiveGeneration;
    ++m_batchArchivePending;
    callAsync("writeSidecars", QVariantMap{
        {"wav_path", m_previewPath},
        {"text", m_previewText},
        {"lab", m_previewLab},
        {"encoding", m_exportTextEncoding},
        {"write_text", writeText},
        {"write_lab", writeLab},
    }, [this, generation, writeText, writeLab, sidecarBase, downloadBase](const QVariantMap &result) {
        if (generation != m_batchArchiveGeneration)
            return;
        if (!result.contains("_error") && m_batchArchiveWriter) {
            if (writeText) {
                const QByteArray text = readPreviewBytes(sidecarBase + QStringLiteral(".txt"));
                if (!text.isEmpty())
                    m_batchArchiveWriter->addFile(downloadBase + QStringLiteral(".txt"), text);
            }
            if (writeLab) {
                const QByteArray lab = readPreviewBytes(sidecarBase + QStringLiteral(".lab"));
                if (!lab.isEmpty())
                    m_batchArchiveWriter->addFile(downloadBase + QStringLiteral(".lab"), lab);
            }
        }
        --m_batchArchivePending;
        if (m_batchArchiveFinishRequested && m_batchArchivePending == 0)
            finishBatchArchive();
    });
    return true;
#endif
}

bool Backend::finishBatchArchive() {
#if !defined(UTAUTTS_WASM) && !defined(Q_OS_ANDROID)
    return false;
#else
    if (!m_batchArchiveWriter)
        return false;
    // 付随ファイルの書き込みが残っていれば、終わってから保存する。
    if (m_batchArchivePending > 0) {
        m_batchArchiveFinishRequested = true;
        return true;
    }
    m_batchArchiveWriter->close();
    const bool written = m_batchArchiveWriter->status() == QZipWriter::NoError;
    m_batchArchiveWriter.reset();
    const QByteArray data = m_batchArchiveBuffer ? m_batchArchiveBuffer->data() : QByteArray();
    m_batchArchiveBuffer.reset();
    if (!written || data.isEmpty()) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
#ifdef Q_OS_ANDROID
    QString location;
    QString saveError;
    if (!androidSaveBytes(data, m_batchArchiveName, QStringLiteral("application/zip"),
                          &location, &saveError, true)) {
        setError(saveError.isEmpty() ? tr("書き出し用のZIPを作成できませんでした") : saveError);
        return false;
    }
    setError({});
    return true;
#else
    wasmDownloadBytes(m_batchArchiveName, data);
    setError({});
    return true;
#endif
#endif
}

void Backend::cancelBatchArchive() {
    ++m_batchArchiveGeneration;
    m_batchArchivePending = 0;
    m_batchArchiveFinishRequested = false;
    m_batchArchiveWriter.reset();
    m_batchArchiveBuffer.reset();
    m_batchArchiveName.clear();
}

bool Backend::startFileDrag(const QVariantList &files) {
    QList<QUrl> urls;
    urls.reserve(files.size());
    for (const QVariant &value : files) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        if (!url.isLocalFile() || url.toLocalFile().isEmpty() || !QFileInfo::exists(url.toLocalFile())) {
            setError(tr("ドラッグするWAVファイルが見つかりません"));
            return false;
        }
        urls.append(QUrl::fromLocalFile(QFileInfo(url.toLocalFile()).absoluteFilePath()));
    }
    if (urls.isEmpty()) {
        setError(tr("ドラッグするWAVファイルがありません"));
        return false;
    }

    auto *mimeData = new QMimeData;
    mimeData->setUrls(urls);
    auto *drag = new QDrag(this);
    drag->setMimeData(mimeData);
    drag->exec(Qt::CopyAction);
    setError({});
    return true;
}

QUrl Backend::writeDragExo(const QUrl &directory, const QVariantList &files, int frameRate) {
    if (!directory.isLocalFile() || files.isEmpty()) {
        setError(tr("ドラッグ用のexoファイルを作成できません"));
        return {};
    }
    QStringList paths;
    paths.reserve(files.size());
    for (const QVariant &value : files) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        if (!url.isLocalFile() || url.toLocalFile().isEmpty() || !QFileInfo::exists(url.toLocalFile())) {
            setError(tr("ドラッグするWAVファイルが見つかりません"));
            return {};
        }
        paths.append(QFileInfo(url.toLocalFile()).absoluteFilePath());
    }
    const int boundedFrameRate = qBound(1, frameRate, 240);
    const QString exoPath = QDir(directory.toLocalFile()).filePath(QStringLiteral("utautts.exo"));
    const QVariantMap request{{"output_path", QDir::toNativeSeparators(exoPath)}, {"files", paths}, {"frame_rate", boundedFrameRate}};
    try {
        call("writeExo", request);
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
        return {};
    }
    setError({});
    return QUrl::fromLocalFile(exoPath);
}

QUrl Backend::defaultSaveFile(const QString &fileName) const {
    const QFileInfo fileInfo(fileName);
    if (fileName.isEmpty() || fileInfo.fileName() != fileName) {
        return {};
    }
#ifdef Q_OS_ANDROID
    const QString directoryPath = resourceRoot().filePath(QStringLiteral("documents"));
    QDir().mkpath(directoryPath);
    return QUrl::fromLocalFile(QDir(directoryPath).filePath(fileName));
#else
    QString directoryPath = QStandardPaths::writableLocation(QStandardPaths::DocumentsLocation);
    if (directoryPath.isEmpty()) {
        directoryPath = QDir::homePath();
    }
    return QUrl::fromLocalFile(QDir(directoryPath).filePath(fileName));
#endif
}

QUrl Backend::fileInDirectory(const QUrl &directory, const QString &fileName) const {
    const QFileInfo fileInfo(fileName);
    if (!directory.isLocalFile() || fileName.isEmpty() || fileInfo.fileName() != fileName) {
        return {};
    }
    return QUrl::fromLocalFile(QDir(directory.toLocalFile()).filePath(fileName));
}

// skipは、同じ一括書き出しで先に使った同名の数。上書きするときも、その数だけ番号を進める。
QUrl Backend::exportFile(const QString &directory, const QString &fileName, int skip) const {
    const QFileInfo fileInfo(fileName);
    const QDir dir(directory);
    if (directory.trimmed().isEmpty() || fileName.isEmpty() || fileInfo.fileName() != fileName
            || (!dir.exists() && !QDir().mkpath(directory)))
        return {};
    const QString base = fileInfo.completeBaseName();
    for (int number = qMax(1, skip + 1); number < 10000; ++number) {
        const QString name = number == 1 ? base : QStringLiteral("%1 (%2)").arg(base).arg(number);
        bool used = false;
        for (const QString &suffix : {QStringLiteral(".wav"), QStringLiteral(".lab"), QStringLiteral(".txt")})
            used = used || (!m_exportOverwrite && QFileInfo::exists(dir.filePath(name + suffix)));
        if (!used)
            return QUrl::fromLocalFile(dir.filePath(name + QStringLiteral(".wav")));
    }
    return {};
}

bool Backend::saveProject(const QUrl &destination, const QVariantMap &project) {
#ifdef UTAUTTS_WASM
    const QJsonDocument wasmDocument = QJsonDocument::fromVariant(project);
    if (!wasmDocument.isObject()) {
        setError(tr("プロジェクトのデータが無効です"));
        return false;
    }
    QString wasmName = destination.fileName();
    if (wasmName.isEmpty())
        wasmName = QStringLiteral("untitled.utautts");
    wasmDownloadBytes(wasmName, wasmDocument.toJson(QJsonDocument::Indented));
    // 保存できたので、再読み込み時の復元提案は出さない。
    emscripten::val clearAutosave = emscripten::val::global("utauttsClearAutosave");
    if (!clearAutosave.isUndefined())
        clearAutosave();
    setError({});
    return true;
#endif
    if (!destination.isLocalFile()) {
        setError(tr("プロジェクトの保存先が無効です"));
        return false;
    }
    const QJsonDocument document = QJsonDocument::fromVariant(project);
    if (!document.isObject()) {
        setError(tr("プロジェクトのデータが無効です"));
        return false;
    }
    const QByteArray data = document.toJson(QJsonDocument::Indented);
    QSaveFile target(destination.toLocalFile());
    if (!target.open(QIODevice::WriteOnly) || target.write(data) != data.size() || !target.commit()) {
        target.cancelWriting();
        setError(tr("プロジェクトを保存できませんでした"));
        return false;
    }
    setError({});
    return true;
}

void Backend::exportUstx(const QUrl &destination, const QVariantMap &project, const QVariantList &requests) {
    if (!destination.isLocalFile()) {
        emit ustxExportFinished(false, tr("USTXの保存先が無効です"));
        return;
    }
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    const QString outputPath = QDir::toNativeSeparators(destination.toLocalFile());
    const QVariantMap request{{"output_path", outputPath}, {"project", project}, {"requests", requests}};
    callAsync("exportUstx", request, [this, outputPath](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            emit ustxExportFinished(false, error);
        } else {
#ifdef UTAUTTS_WASM
            const QByteArray data = readGoFsBytes(outputPath);
            if (!data.isEmpty())
                wasmDownloadBytes(QFileInfo(outputPath).fileName(), data);
#endif
            emit ustxExportFinished(true, outputPath);
        }
    });
}

bool Backend::validateProject(const QByteArray &data, QVariantMap *project) {
    QJsonParseError parseError;
    const QJsonDocument document = QJsonDocument::fromJson(data, &parseError);
    if (parseError.error != QJsonParseError::NoError || !document.isObject()) {
        setError(tr("プロジェクトファイルの形式が正しくありません"));
        return false;
    }
    const QVariantMap parsed = document.toVariant().toMap();
    if (parsed.value("format").toString() != "utautts-project"
            || parsed.value("format_version").toInt() < 1 || !parsed.contains("utterances")) {
        setError(tr("対応していないプロジェクト形式です"));
        return false;
    }
    // 新しい版で増えた項目を落として保存し直さないよう、読めない版は開かない。
    if (parsed.value("format_version").toInt() > projectFormatVersion) {
        setError(tr("このファイルは新しい版のUtauTTSで作成されています"));
        return false;
    }
    *project = parsed;
    setError({});
    return true;
}

QVariantMap Backend::loadProject(const QUrl &source) {
    if (!source.isLocalFile()) {
        setError(tr("プロジェクトファイルが無効です"));
        return {{"_error", error()}};
    }
    QFile file(source.toLocalFile());
    if (!file.open(QIODevice::ReadOnly)) {
        setError(tr("プロジェクトファイルを開けませんでした"));
        return {{"_error", error()}};
    }
    QVariantMap project;
    if (!validateProject(file.readAll(), &project))
        return {{"_error", error()}};
    return project;
}

void Backend::beginOpenProject() {
#ifdef UTAUTTS_WASM
    emscripten::val pick = emscripten::val::global("utauttsPickProjectFile");
    if (pick.isUndefined()) {
        setError(tr("プロジェクトを開けませんでした"));
        return;
    }
    pick();
#elif defined(Q_OS_ANDROID)
    startAndroidPick(QStringLiteral("project"));
#else
    setError(tr("プロジェクトを開けませんでした"));
#endif
}

void Backend::handlePickedProject() {
#ifdef UTAUTTS_WASM
    const QByteArray data = readGoFsBytes(QStringLiteral("/tmp/utautts-open-project.utautts"));
    QVariantMap project;
    if (!validateProject(data, &project)) {
        // 理由はvalidateProjectが設定済み。ログにも残して、開けなかったことを分かるようにする。
        appendLog(error());
        return;
    }
    emit projectPicked(project);
#endif
}

void Backend::rememberRecentProject(const QUrl &source) {
#ifdef UTAUTTS_WASM
    // ブラウザからは保存したファイルを開き直せないため、最近使った一覧には残さない。
    return;
#endif
    if (!source.isLocalFile())
        return;
    const QString path = QFileInfo(source.toLocalFile()).absoluteFilePath();
    if (path.isEmpty())
        return;

    QStringList updated{path};
    for (const QString &existing : m_recentProjects) {
        const QString absolutePath = QFileInfo(existing).absoluteFilePath();
        if (!QFileInfo(absolutePath).isFile() || absolutePath == path || updated.size() >= maxRecentProjects)
            continue;
        updated.append(absolutePath);
    }
    if (m_recentProjects == updated)
        return;
    m_recentProjects = updated;
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.setValue(QStringLiteral("projects/recent"), m_recentProjects);
    settings.sync();
    reportSettingsStatus(settings);
    emit recentProjectsChanged();
}

void Backend::clearRecentProjects() {
    if (m_recentProjects.isEmpty())
        return;
    m_recentProjects.clear();
    QSettings settings(portableSettingsPath(), QSettings::IniFormat);
    settings.remove(QStringLiteral("projects/recent"));
    settings.sync();
    reportSettingsStatus(settings);
    emit recentProjectsChanged();
}

bool Backend::exportDiagnosticReport(const QUrl &destination, const QVariantMap &context) {
    if (!destination.isLocalFile()) {
        setError(tr("診断情報の保存先が無効です"));
        return false;
    }

    QVariantList voicebanks;
    for (const QVariant &value : m_voicebanks) {
        const QVariantMap source = value.toMap();
        voicebanks.append(QVariantMap{
            {"id", source.value("id")},
            {"name", source.value("name")},
            {"alias_counts", source.value("alias_counts")},
            {"vcv_contexts", source.value("vcv_contexts")},
            {"vc_contexts", source.value("vc_contexts")},
            {"has_vc", source.value("has_vc")},
            {"has_initial_vcv", source.value("has_initial_vcv")},
            {"has_n_context_vcv", source.value("has_n_context_vcv")},
        });
    }

    QVariantList models;
    for (const QVariant &value : m_models) {
        const QVariantMap source = value.toMap();
        models.append(QVariantMap{
            {"id", source.value("id")},
            {"display_name", source.value("display_name")},
            {"description", source.value("description")},
            {"language", source.value("language")},
            {"version", source.value("version")},
            {"format", source.value("format")},
            {"license", source.value("license")},
        });
    }

    const QString homePath = QDir::toNativeSeparators(QDir::homePath());
    const QString applicationPath = QDir::toNativeSeparators(resourceRoot().absolutePath());
    QStringList logs;
    // 見出しは翻訳されるため、伏せ字の対象は翻訳後の文言から作る。
    QString synthesisHeading = tr("音声合成を開始しました: %1");
    synthesisHeading.remove(QStringLiteral("%1"));
    const QRegularExpression synthesisText(
        QStringLiteral("^(\\[[^\\]]+\\]\\s+%1\\s*).*$")
            .arg(QRegularExpression::escape(synthesisHeading.trimmed())));
    for (QString line : m_logLines) {
        line.replace(synthesisText, QStringLiteral("\\1<redacted>"));
        if (!homePath.isEmpty())
            line.replace(homePath, QStringLiteral("<home>"), Qt::CaseInsensitive);
        if (!applicationPath.isEmpty())
            line.replace(applicationPath, QStringLiteral("<application>"), Qt::CaseInsensitive);
        logs.append(line);
    }

    const QStringList contextKeys{
        QStringLiteral("voicebank_id"), QStringLiteral("model_id"),
        QStringLiteral("alias_policy"), QStringLiteral("tone"), QStringLiteral("color"),
        QStringLiteral("mora_duration_ms"), QStringLiteral("pause_duration_ms"),
        QStringLiteral("intonation_strength"), QStringLiteral("apply_pitch"),
    };
    QVariantMap selection;
    for (const QString &key : contextKeys) {
        if (context.contains(key))
            selection.insert(key, context.value(key));
    }

    const QVariantMap report{
        {"format", QStringLiteral("utautts-diagnostic-report")},
        {"format_version", 1},
        {"exported_at", QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs)},
        {"application", QVariantMap{
            {"name", QCoreApplication::applicationName()},
            {"version", QCoreApplication::applicationVersion()},
        }},
        {"environment", QVariantMap{
            {"qt_version", QString::fromLatin1(qVersion())},
            {"os", QSysInfo::prettyProductName()},
            {"kernel_type", QSysInfo::kernelType()},
            {"kernel_version", QSysInfo::kernelVersion()},
            {"cpu_architecture", QSysInfo::currentCpuArchitecture()},
            {"build_abi", QSysInfo::buildAbi()},
            {"locale", QLocale::system().name()},
        }},
        {"settings", QVariantMap{
            {"language", m_language},
            {"resolved_language", resolvedLanguage()},
            {"dark_mode", m_darkMode},
            {"default_voicebank_id", m_defaultVoicebankId},
            {"default_model_id", m_defaultModelId},
            {"synthesis_settings", m_synthesisSettings},
            {"default_tone", m_defaultTone},
            {"default_alias_policy", m_defaultAliasPolicy},
            {"export_text_with_wav", m_exportTextWithWav},
            {"export_lab_with_wav", m_exportLabWithWav},
            {"export_text_encoding", m_exportTextEncoding},
            {"close_log_on_success", m_closeLogOnSuccess},
            {"update_check_enabled", m_updateCheckEnabled},
            {"pre_release_update_check_enabled", m_preReleaseUpdateCheckEnabled},
            {"ffmpeg_path", m_ffmpegPath},
        }},
        {"current_selection", selection},
        {"catalog", QVariantMap{
            {"voicebanks", voicebanks},
            {"models", models},
        }},
        {"logs", logs},
        {"privacy", QVariantMap{
            {"includes_input_text", false},
            {"includes_audio", false},
            {"includes_absolute_voicebank_paths", false},
        }},
    };

    QString writeError;
#ifdef UTAUTTS_WASM
    QString diagnosticName = destination.fileName();
    if (diagnosticName.isEmpty())
        diagnosticName = QStringLiteral("utautts-diagnostics.json");
    wasmDownloadBytes(diagnosticName, QJsonDocument::fromVariant(report).toJson(QJsonDocument::Indented));
#else
    if (!writeJSONFile(destination.toLocalFile(), report, &writeError)) {
        setError(tr("診断情報を書き出せませんでした: %1").arg(writeError));
        return false;
    }
#endif
    setError({});
    return true;
}






namespace {
// 表記と読みの2列の CSV（RFC 4180 の引用符）。
QStringList splitCsvLine(const QString &line) {
    QStringList fields;
    QString field;
    bool quoted = false;
    for (qsizetype index = 0; index < line.size(); ++index) {
        const QChar character = line.at(index);
        if (quoted) {
            if (character == u'"' && index + 1 < line.size() && line.at(index + 1) == u'"') {
                field += u'"';
                ++index;
            } else if (character == u'"') {
                quoted = false;
            } else {
                field += character;
            }
        } else if (character == u'"') {
            quoted = true;
        } else if (character == u',') {
            fields.append(field);
            field.clear();
        } else {
            field += character;
        }
    }
    fields.append(field);
    return fields;
}

QString csvField(QString value) {
    if (!value.contains(u',') && !value.contains(u'"') && !value.contains(u'\n'))
        return value;
    return u'"' + value.replace(u'"', QStringLiteral("\"\"")) + u'"';
}
}

QVariantMap Backend::importDictionary(const QUrl &source) const {
    QFile file(source.toLocalFile());
    if (!file.open(QIODevice::ReadOnly))
        return {{QStringLiteral("_error"), file.errorString()}};
    QString text = QString::fromUtf8(file.readAll());
    if (text.startsWith(QChar(0xfeff)))
        text.remove(0, 1);
    QVariantList entries;
    for (const QString &rawLine : text.split(u'\n')) {
        const QString line = rawLine.endsWith(u'\r') ? rawLine.chopped(1) : rawLine;
        if (line.trimmed().isEmpty())
            continue;
        const QStringList fields = splitCsvLine(line);
        const QString surface = fields.value(0).trimmed();
        const QString reading = fields.value(1).trimmed();
        if (surface.isEmpty() || reading.isEmpty())
            continue;
        entries.append(QVariantMap{{QStringLiteral("surface"), surface}, {QStringLiteral("reading"), reading}});
    }
    return {{QStringLiteral("entries"), entries}};
}

bool Backend::exportDictionary(const QUrl &destination, const QVariantList &entries) const {
    QSaveFile file(destination.toLocalFile());
    if (!file.open(QIODevice::WriteOnly))
        return false;
    QString text;
    for (const QVariant &value : entries) {
        const QVariantMap entry = value.toMap();
        text += csvField(entry.value(QStringLiteral("surface")).toString()) + u','
                + csvField(entry.value(QStringLiteral("reading")).toString()) + QStringLiteral("\r\n");
    }
    file.write(text.toUtf8());
    return file.commit();
}

QString Backend::dictionaryFingerprint() const {
    const QByteArray data = QJsonDocument::fromVariant(m_dictionaryEntries).toJson(QJsonDocument::Compact);
    return QString::fromLatin1(QCryptographicHash::hash(data, QCryptographicHash::Sha256).toHex());
}

void Backend::setBusy(bool value) {
    if (m_busy == value) {
        return;
    }
    m_busy = value;
    emit busyChanged();
}

void Backend::clearError() {
    setError({});
}

void Backend::setError(const QString &value) {
    if (m_error == value) {
        return;
    }
    m_error = value;
    emit errorChanged();
}

// Goエンジンは英語のメッセージだけを返す。UIは日本語なので、既知のメッセージを
// パターンで分類して訳す。分類できないものは原文のまま出し、ログに残す。
QString Backend::translateEngineError(const QString &message) {
    if (message.isEmpty())
        return message;
    // Go側の "unavailable: " は分類用の接頭辞で、利用者には意味がない。
    static const QString unavailablePrefix = QStringLiteral("unavailable: ");
    const QString detail = message.startsWith(unavailablePrefix)
            ? message.mid(unavailablePrefix.size()) : message;
    // Go側は "load voicebank: ..." のように包むことがあるため、末尾で照合する。
    const auto endsWith = [&detail](const char *leaf) {
        return detail.endsWith(QLatin1String(leaf));
    };
    // 前置きの後ろに詳細が続くメッセージから、詳細だけを取り出す。
    const auto after = [&detail](const char *prefix) {
        const int index = detail.indexOf(QLatin1String(prefix));
        return index < 0 ? QString() : detail.mid(index + int(qstrlen(prefix)));
    };

    // 入力の不足。利用者が直せる。
    if (endsWith("text is required"))
        return tr("テキストを入力してください");
    if (endsWith("text or reading is required"))
        return tr("テキストまたは読みを入力してください");
    if (endsWith("empty text"))
        return tr("テキストが入力されていません");
    if (endsWith("output_path is required"))
        return tr("出力先が指定されていません");
    if (endsWith("zip_path is required"))
        return tr("音源のZIPが選択されていません");
    if (endsWith("language is required: ja, en, zh, es, or pt"))
        return tr("言語が指定されていません");
    if (endsWith("voicebank_id is required"))
        return tr("音源が選択されていません");
    if (detail.contains(QStringLiteral("method is required:")))
        return tr("合成方法が指定されていません");
    static const QRegularExpression unknownMethod(
            QStringLiteral("unknown method \"(.+?)\":"));
    if (const auto match = unknownMethod.match(detail); match.hasMatch())
        return tr("合成方法「%1」は使えません").arg(match.captured(1));

    // 音源とモデル。
    if (endsWith("voicebank not found"))
        return tr("音源が見つかりません");
    if (endsWith("voicebank resolver is not configured")
            || endsWith("voicebank library is not configured"))
        return tr("音源フォルダが設定されていません");
    if (endsWith("model catalog is not initialized"))
        return tr("モデルの一覧を読み込めていません");
    if (endsWith("voicebank contains no oto.ini"))
        return tr("音源に oto.ini がありません");
    static const QRegularExpression prosodyModelRetired(
            QStringLiteral("prosody model \"(.+?)\" was retired; use \"(.+?)\"$"));
    if (const auto match = prosodyModelRetired.match(detail); match.hasMatch())
        return tr("抑揚モデル「%1」は廃止されました。「%2」を使ってください")
                .arg(match.captured(1), match.captured(2));
    static const QRegularExpression prosodyModelNotFound(
            QStringLiteral("prosody model \"(.+?)\" not found$"));
    if (const auto match = prosodyModelNotFound.match(detail); match.hasMatch())
        return tr("抑揚モデル「%1」が見つかりません").arg(match.captured(1));
    static const QRegularExpression referenceModelsMissing(
            QStringLiteral("reference synthesis models are not installed in models/(.+)$"));
    if (const auto match = referenceModelsMissing.match(detail); match.hasMatch())
        return tr("参照合成のモデルが models/%1 にありません").arg(match.captured(1));
    static const QRegularExpression referenceTTSMissing(
            QStringLiteral("reference TTS \"(.+?)\" is not installed$"));
    if (const auto match = referenceTTSMissing.match(detail); match.hasMatch())
        return tr("参照TTS「%1」がインストールされていません").arg(match.captured(1));
    static const QRegularExpression referenceUnavailable(
            QStringLiteral("reference synthesis is not available for \"(.+?)\"$"));
    if (const auto match = referenceUnavailable.match(detail); match.hasMatch())
        return tr("%1 では参照合成を使えません").arg(match.captured(1));

    // 音源ZIPの取り込み。
    if (const QString archive = after("open voicebank archive: "); !archive.isEmpty())
        return tr("音源のZIPを開けませんでした: %1").arg(archive);
    if (endsWith("voicebank archive is empty"))
        return tr("音源のZIPが空です");
    if (endsWith("could not determine voicebank folder name"))
        return tr("音源のフォルダ名を決められませんでした");

    // 合成。
    if (endsWith("synthesis result contains no audio"))
        return tr("音声が生成されませんでした");
    if (detail.contains(QStringLiteral("synthesis canceled: ")))
        return tr("合成を中止しました");

    // 索引。
    if (endsWith("reference indexes are building"))
        return tr("参照索引を作成中です");

    // 分類できないものは原文のまま出し、訳せなかったことをログに残す。
    if (!m_loggedEngineErrors.contains(message)) {
        m_loggedEngineErrors.insert(message);
        appendLog(tr("未翻訳のエラー: %1").arg(message));
    }
    return message;
}

// Goエンジンのエラーを訳して設定する。訳せなかったものは原文のまま返す。
QString Backend::setEngineError(const QVariantMap &result) {
    const QString message =
            translateEngineError(result.value(QStringLiteral("_error")).toString());
    setError(message);
    return message;
}
