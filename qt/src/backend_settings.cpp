#include "backend.h"
#include "backend_internal.h"
#include "platform/host.h"
#include "platform/platform.h"

#include <QBuffer>
#include <QCoreApplication>
#include <QDateTime>
#include <QDir>
#include <QFileInfo>
#include <QHash>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocale>
#include <QNetworkAccessManager>
#include <QRegularExpression>
#include <QSettings>
#include <QStandardPaths>
#include <QTimer>
#include <QTranslator>

#include <private/qzipwriter_p.h>

#include <algorithm>
#include <limits>
#include <memory>
#include <tuple>

namespace {
int maxRecentProjects() {
    return platformIsAndroid() ? std::numeric_limits<int>::max() : 10;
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

void ensurePortableSettings() {
    static bool initialized = false;
    if (initialized)
        return;
    initialized = true;
    auto settings = createPortableSettings();
    if (!settings->contains(QStringLiteral("format/version"))) {
        settings->setValue(QStringLiteral("format/version"), 1);
        settings->sync();
    }
}

QString normalizeFlagEntriesJson(const QString &value) {
    const QJsonDocument document = QJsonDocument::fromJson(value.toUtf8());
    if (!document.isArray())
        return QStringLiteral("[]");
    return QString::fromUtf8(document.toJson(QJsonDocument::Compact));
}
} // namespace

QString portableSettingsPath() {
    const QString selfTestDirectory = qEnvironmentVariable("UTAUTTS_SELF_TEST_DIRECTORY");
    if (!selfTestDirectory.isEmpty())
        return QDir(selfTestDirectory).filePath(QStringLiteral("config.ini"));
    return platformResourceRoot().filePath(QStringLiteral("config.ini"));
}

std::unique_ptr<QSettings> createPortableSettings() {
#ifdef Q_OS_WASM
    if (qEnvironmentVariableIsEmpty("UTAUTTS_SELF_TEST_DIRECTORY")) {
        return std::make_unique<QSettings>(
                QSettings::WebLocalStorageFormat, QSettings::UserScope,
                QCoreApplication::organizationName(), QCoreApplication::applicationName());
    }
#endif
    return std::make_unique<QSettings>(portableSettingsPath(), QSettings::IniFormat);
}

QVariant portableSettingValue(const QString &key, const QVariant &defaultValue) {
    ensurePortableSettings();
    auto settings = createPortableSettings();
    return settings->value(key, defaultValue);
}

namespace {
struct Preference {
    QString key;
    QVariant fallback;

    QVariant load() const { return portableSettingValue(key, fallback); }
};

const QHash<QString, Preference> &preferences() {
    static const QHash<QString, Preference> entries{
        {"darkMode", {"appearance/darkMode", false}},
        {"language", {"appearance/language", QStringLiteral("auto")}},
        {"closeLogOnSuccess", {"logging/closeOnSuccess", true}},
        {"updateCheckEnabled", {"appearance/updateCheckEnabled", true}},
        {"preReleaseUpdateCheckEnabled", {"appearance/preReleaseUpdateCheckEnabled", false}},
        {"previewCacheFileCount", {"performance/previewCacheFileCount", 32}},
        {"autoPreviewEnabled", {"editor/autoPreview", true}},
        {"extendedDetailsVisible", {"editor/extendedDetails", false}},
        {"tachieVisible", {"editor/tachieVisible", true}},
        {"ffmpegPath", {"media/ffmpegPath", QString()}},
        {"audioOutputDeviceId", {"media/audioOutputDeviceId", QString()}},
        {"defaultVoicebankId", {"voicebank/defaultId", QString()}},
        {"defaultTone", {"synthesis/defaultBaseTone", QString()}},
        {"defaultAliasPolicy", {"synthesis/defaultAliasPolicy", QStringLiteral("auto")}},
        {"defaultRenderer", {"synthesis/defaultRenderer", QString()}},
        {"defaultResampler", {"synthesis/defaultResampler", QString()}},
        {"defaultWavtool", {"synthesis/defaultWavtool", QString()}},
        {"defaultFlagEntries", {"synthesis/defaultFlagEntries", QStringLiteral("[]")}},
        {"exportTextEncoding", {"export/textEncoding", QStringLiteral("utf-8")}},
        {"exportDirectory", {"export/directory", QString()}},
        {"exportOverwrite", {"export/overwrite", false}},
        {"exportTextWithWav", {"export/writeTextWithWav", false}},
        {"exportLabWithWav", {"export/writeLabWithWav", false}},
        {"synthesizeShortcut", {"shortcuts/synthesize", QStringLiteral("Ctrl+Enter")}},
        {"saveProjectShortcut", {"shortcuts/saveProject", QStringLiteral("Ctrl+S")}},
        {"reloadVoicebanksShortcut", {"shortcuts/reloadVoicebanks", QStringLiteral("Ctrl+O")}},
        {"addUtteranceShortcut", {"shortcuts/addUtterance", QStringLiteral("Ctrl+D")}},
        {"removeUtteranceShortcut", {"shortcuts/removeUtterance", QStringLiteral("Delete")}},
        {"undoShortcut", {"shortcuts/undo", QStringLiteral("Ctrl+Z")}},
        {"redoShortcut", {"shortcuts/redo", QStringLiteral("Ctrl+Y")}},
        {"exportShortcut", {"shortcuts/export", QStringLiteral("Ctrl+E")}},
        {"exportAllShortcut", {"shortcuts/exportAll", QStringLiteral("Ctrl+Shift+E")}},
    };
    return entries;
}

const Preference &preference(const QString &field) {
    const auto &entries = preferences();
    const auto it = entries.constFind(field);
    if (it == entries.cend())
        qFatal("Unknown preference: %s", qPrintable(field));
    return it.value();
}
}

Backend::Backend(QObject *parent)
    : QObject(parent),
      m_darkMode(preference("darkMode").load().toBool()),
      m_onboardingCompleted(portableSettingValue("appearance/onboardingCompleted", false).toBool()),
      m_language(preference("language").load().toString()),
      m_translator(new QTranslator(this)),
      m_closeLogOnSuccess(preference("closeLogOnSuccess").load().toBool()),
      m_updateCheckEnabled(preference("updateCheckEnabled").load().toBool()),
      m_preReleaseUpdateCheckEnabled(preference("preReleaseUpdateCheckEnabled").load().toBool()),
      m_previewCacheFileCount(preference("previewCacheFileCount").load().toInt()),
      m_autoPreviewEnabled(preference("autoPreviewEnabled").load().toBool()),
      m_extendedDetailsVisible(preference("extendedDetailsVisible").load().toBool()),
      m_tachieVisible(preference("tachieVisible").load().toBool()),
      m_tachieWidth(qBound(0, portableSettingValue("editor/tachieWidth", 0).toInt(), 720)),
      m_parameterWidth(qMax(0, portableSettingValue("editor/parameterWidth", 268).toInt())),
      m_ffmpegPath(normalizeFfmpegPath(
          preference("ffmpegPath").load().toString())),
      m_audioOutputDeviceId(preference("audioOutputDeviceId").load().toString().trimmed()),
      m_defaultModelId(portableSettingValue("synthesis/defaultModelId", QString()).toString().trimmed()),
      m_defaultVoicebankId(preference("defaultVoicebankId").load().toString().trimmed()),
      m_defaultTone(preference("defaultTone").load().toString().trimmed()),
      m_defaultAliasPolicy(normalizeAliasPolicySetting(
          preference("defaultAliasPolicy").load().toString())),
      m_defaultRenderer(preference("defaultRenderer").load().toString().trimmed()),
      m_defaultResampler(preference("defaultResampler").load().toString().trimmed()),
      m_defaultWavtool(preference("defaultWavtool").load().toString().trimmed()),
      m_defaultFlagEntries(normalizeFlagEntriesJson(
          preference("defaultFlagEntries").load().toString())),
      m_exportTextWithWav(preference("exportTextWithWav").load().toBool()),
      m_exportLabWithWav(preference("exportLabWithWav").load().toBool()),
      m_exportTextEncoding(preference("exportTextEncoding").load().toString().trimmed().toLower()),
      m_exportDirectory(preference("exportDirectory").load().toString().trimmed()),
      m_exportOverwrite(preference("exportOverwrite").load().toBool()),
      m_synthesizeShortcut(preference("synthesizeShortcut").load().toString()),
      m_saveProjectShortcut(preference("saveProjectShortcut").load().toString()),
      m_reloadVoicebanksShortcut(preference("reloadVoicebanksShortcut").load().toString()),
      m_addUtteranceShortcut(preference("addUtteranceShortcut").load().toString()),
      m_removeUtteranceShortcut(preference("removeUtteranceShortcut").load().toString()),
      m_undoShortcut(preference("undoShortcut").load().toString()),
      m_redoShortcut(preference("redoShortcut").load().toString()),
      m_exportShortcut(preference("exportShortcut").load().toString()),
      m_exportAllShortcut(preference("exportAllShortcut").load().toString()),
      m_recentProjects(portableSettingValue("projects/recent", QStringList()).toStringList()),
      m_updateNetwork(new QNetworkAccessManager(this)) {
    if (platformIsWeb() || platformIsAndroid()) {
        m_updateCheckEnabled = false;
        m_preReleaseUpdateCheckEnabled = false;
    }
    m_filePickTimer = new QTimer(this);
    m_filePickTimer->setInterval(150);
    connect(m_filePickTimer, &QTimer::timeout, this, &Backend::pollFilePick);
    platformSetHostCallbacks(HostCallbacks{
        [this] { refreshMetadataFromWasm(); },
        [this] { handlePickedProject(); },
        [this] { handlePickedVoicebankArchives(); },
        [this] { handleWasmCallCompleted(); },
    });
    m_wasmAsync = platformUsesAsyncMode();
    platformStartAutosave(this);
    // C++側のtr()はQMLのJSONとは別に.qmを使う。起動時にも現在の言語を当てる。
    applyLanguage();
    // 旧設定のC4は指定なしの既定値だったので引き継がない。
    const QString legacyTone = portableSettingValue("synthesis/defaultTone", QString()).toString().trimmed();
    if (m_defaultTone.isEmpty() && legacyTone.compare(QStringLiteral("C4"), Qt::CaseInsensitive) != 0)
        m_defaultTone = legacyTone;
    m_previewCacheFileCount = qBound(1, m_previewCacheFileCount, 256);
    if (m_exportTextEncoding != QStringLiteral("shift_jis"))
        m_exportTextEncoding = QStringLiteral("utf-8");
    QStringList knownProjects = m_recentProjects;
    if (platformIsAndroid()) {
        const QDir documents(platformDocumentsDirectory());
        for (const QString &name : documents.entryList({QStringLiteral("*.utautts")}, QDir::Files, QDir::Time))
            knownProjects.append(documents.absoluteFilePath(name));
    }
    QStringList existingProjects;
    for (const QString &path : knownProjects) {
        const QString absolutePath = QFileInfo(path).absoluteFilePath();
        if (QFileInfo(absolutePath).isFile() && !existingProjects.contains(absolutePath))
            existingProjects.append(absolutePath);
        if (existingProjects.size() >= maxRecentProjects())
            break;
    }
    if (m_recentProjects != existingProjects) {
        m_recentProjects = existingProjects;
        saveSettings({{QStringLiteral("projects/recent"), m_recentProjects}});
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
        saveSettings({
                {"synthesis/settings", QJsonDocument(QJsonObject::fromVariantMap(m_synthesisSettings)).toJson(QJsonDocument::Compact)},
                {"synthesis/rendererSettings", QVariant()},
                {"synthesis/defaultRendererId", QVariant()},
        });
    }
    runStartupMigrations();
    if (platformHasFfmpegBackend()) {
        if (m_ffmpegPath.isEmpty()) {
            m_ffmpegPath = detectFfmpegPath();
            if (!m_ffmpegPath.isEmpty()) {
                saveSettings({{preference("ffmpegPath").key, m_ffmpegPath}});
            }
        }
        configureFfmpegPath(m_ffmpegPath);
    }
}
void Backend::runStartupMigrations() {
    const int currentMigrationSchema = QStringLiteral(UTAUTTS_MIGRATION_SCHEMA).toInt();
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    const int previousSchema = settings.value(QStringLiteral("migration/schema"), 0).toInt();
    const QString pendingFrom = settings.value(QStringLiteral("migration/pending_from")).toString().trimmed();
    const QString pendingTo = settings.value(QStringLiteral("migration/pending_to")).toString().trimmed();
    const QString currentVersion = QCoreApplication::applicationVersion();

    // v1.2.2以前には移行履歴がないため、未実施の初期化を全て適用する。
    if (previousSchema < 1) {
        settings.setValue(QStringLiteral("migration/legacy_install"), true);
        settings.setValue(QStringLiteral("migration/schema"), currentMigrationSchema);
    }
    if (!settings.contains(preference("preReleaseUpdateCheckEnabled").key)) {
        settings.setValue(preference("preReleaseUpdateCheckEnabled").key, false);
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

    for (const QString &root : environmentRoots)
        platformPrependSearchPath(root);
}
void Backend::saveSettings(const QList<std::pair<QString, QVariant>> &values) {
    auto settings = createPortableSettings();
    for (const auto &[key, value] : values) {
        if (value.isValid())
            settings->setValue(key, value);
        else
            settings->remove(key);
    }
    settings->sync();
    if (settings->status() == QSettings::NoError) {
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
    saveSettings({{preference("darkMode").key, value}});
    emit themeChanged();
}

void Backend::setLanguage(const QString &value) {
    const QString normalized = sanitizeLanguageCode(value);
    if (m_language == normalized) {
        return;
    }
    m_language = normalized;
    saveSettings({{preference("language").key, normalized}});
    applyLanguage();
    emit languageChanged();
}

void Backend::setOnboardingCompleted(bool value) {
    if (m_onboardingCompleted == value) {
        return;
    }
    m_onboardingCompleted = value;
    saveSettings({{"appearance/onboardingCompleted", value}});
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
    saveSettings({{QStringLiteral("appearance/suppressedUpdateVersion"), version}});
}

void Backend::setCloseLogOnSuccess(bool value) {
    if (m_closeLogOnSuccess == value) {
        return;
    }
    m_closeLogOnSuccess = value;
    saveSettings({{preference("closeLogOnSuccess").key, value}});
    emit logSettingsChanged();
}

void Backend::setUpdateCheckEnabled(bool value) {
    if (platformIsWeb() || platformIsAndroid())
        value = false;
    if (m_updateCheckEnabled == value) {
        return;
    }
    m_updateCheckEnabled = value;
    saveSettings({{preference("updateCheckEnabled").key, value}});
    emit updateSettingsChanged();
}

void Backend::setPreReleaseUpdateCheckEnabled(bool value) {
    if (platformIsWeb() || platformIsAndroid())
        value = false;
    if (m_preReleaseUpdateCheckEnabled == value)
        return;
    m_preReleaseUpdateCheckEnabled = value;
    saveSettings({{preference("preReleaseUpdateCheckEnabled").key, value}});
    emit updateSettingsChanged();
}

void Backend::setAutoPreviewEnabled(bool value) {
    if (m_autoPreviewEnabled == value)
        return;
    m_autoPreviewEnabled = value;
    saveSettings({{preference("autoPreviewEnabled").key, value}});
    emit editorSettingsChanged();
}

void Backend::setExtendedDetailsVisible(bool value) {
    if (m_extendedDetailsVisible == value)
        return;
    m_extendedDetailsVisible = value;
    saveSettings({{preference("extendedDetailsVisible").key, value}});
    emit editorSettingsChanged();
}

void Backend::setTachieVisible(bool value) {
    if (m_tachieVisible == value)
        return;
    m_tachieVisible = value;
    saveSettings({{preference("tachieVisible").key, value}});
    emit editorSettingsChanged();
}

void Backend::setTachieWidth(int value) {
    const int normalized = qBound(0, value, 720);
    if (m_tachieWidth == normalized)
        return;
    m_tachieWidth = normalized;
    saveSettings({{QStringLiteral("editor/tachieWidth"), normalized}});
    emit editorSettingsChanged();
}

void Backend::setParameterWidth(int value) {
    const int normalized = qMax(0, value);
    if (m_parameterWidth == normalized)
        return;
    m_parameterWidth = normalized;
    saveSettings({{QStringLiteral("editor/parameterWidth"), normalized}});
    emit editorSettingsChanged();
}

void Backend::setFfmpegPath(const QString &value) {
    const QString normalized = normalizeFfmpegPath(value);
    if (m_ffmpegPath == normalized)
        return;
    m_ffmpegPath = normalized;
    saveSettings({{preference("ffmpegPath").key, m_ffmpegPath.isEmpty() ? QVariant() : QVariant(m_ffmpegPath)}});
    configureFfmpegPath(m_ffmpegPath);
    emit ffmpegSettingsChanged();
}

void Backend::setAudioOutputDeviceId(const QString &value) {
    const QString normalized = value.trimmed();
    if (m_audioOutputDeviceId == normalized)
        return;
    m_audioOutputDeviceId = normalized;
    saveSettings({{preference("audioOutputDeviceId").key, m_audioOutputDeviceId.isEmpty() ? QVariant() : QVariant(m_audioOutputDeviceId)}});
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
    saveSettings({{preference("defaultVoicebankId").key, m_defaultVoicebankId}});
    emit voicebankSettingsChanged();
}

void Backend::setPreviewCacheFileCount(int value) {
    const int bounded = qBound(1, value, 256);
    if (m_previewCacheFileCount == bounded)
        return;
    m_previewCacheFileCount = bounded;
    saveSettings({{preference("previewCacheFileCount").key, bounded}});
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
    saveSettings({
            {preference("exportTextWithWav").key, m_exportTextWithWav},
            {preference("exportLabWithWav").key, m_exportLabWithWav},
            {preference("exportTextEncoding").key, m_exportTextEncoding},
    });
    emit exportSettingsChanged();
}

QVariant Backend::defaultSettingValue(const QString &field) const {
    if (field == QLatin1String("exportDirectory"))
        return defaultExportDirectory();
    return preferences().value(field).fallback;
}

QString Backend::defaultExportDirectory() const {
    return platformDefaultExportDirectory();
}

// 初期値と同じ場所は保存しない（ドキュメントの場所が変わっても追従する）。
void Backend::setExportDirectory(const QString &path) {
    const QString trimmed = path.trimmed();
    QString normalized = trimmed.isEmpty() ? QString() : QDir::toNativeSeparators(QDir::cleanPath(trimmed));
    if (platformPathsEqual(QDir::cleanPath(normalized), QDir::cleanPath(defaultExportDirectory())))
        normalized.clear();
    if (m_exportDirectory == normalized)
        return;
    m_exportDirectory = normalized;
    saveSettings({{preference("exportDirectory").key, m_exportDirectory.isEmpty() ? QVariant() : QVariant(m_exportDirectory)}});
    emit exportSettingsChanged();
}

void Backend::setExportOverwrite(bool overwrite) {
    if (m_exportOverwrite == overwrite)
        return;
    m_exportOverwrite = overwrite;
    saveSettings({{preference("exportOverwrite").key, m_exportOverwrite}});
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
    saveSettings({
            {"synthesis/defaultMoraDuration", QVariant()},
            {"synthesis/defaultPauseDuration", QVariant()},
            {"synthesis/defaultLeadingPreutterance", QVariant()},
            {"synthesis/defaultIntonationStrength", QVariant()},
            {"synthesis/defaultApplyPitch", QVariant()},
            {"synthesis/defaultModelId", m_defaultModelId},
            {"synthesis/defaultTone", QVariant()},
            {preference("defaultTone").key, m_defaultTone},
            {preference("defaultAliasPolicy").key, m_defaultAliasPolicy},
    });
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
    saveSettings({
            {preference("defaultRenderer").key, m_defaultRenderer},
            {preference("defaultResampler").key, m_defaultResampler},
            {preference("defaultWavtool").key, m_defaultWavtool},
            {preference("defaultFlagEntries").key, m_defaultFlagEntries},
            {"synthesis/defaultFlags", QVariant()},
    });
    emit synthesisDefaultsChanged();
}
int Backend::defaultMoraDuration() const { return qRound(numberSetting("mora_duration_ms", 120)); }
int Backend::defaultPauseDuration() const { return qRound(numberSetting("pause_duration_ms", 180)); }
int Backend::defaultLeadingPreutterance() const { return qRound(numberSetting("leading_preutterance_ms", 0)); }
double Backend::defaultIntonationStrength() const { return numberSetting("intonation_strength", 4); }

double Backend::numberSetting(const QString &settingId, double fallback) const {
    for (const QVariant &value : m_settingDefinitions) {
        const QVariantMap setting = value.toMap();
        if (setting.value(QStringLiteral("id")).toString() != settingId)
            continue;
        return qBound(setting.value(QStringLiteral("min")).toDouble(),
                      m_synthesisSettings.value(settingId, setting.value(QStringLiteral("default"))).toDouble(),
                      setting.value(QStringLiteral("max")).toDouble());
    }
    return m_synthesisSettings.value(settingId, fallback).toDouble();
}

QVariant Backend::synthesisSetting(const QString &settingId, const QVariant &fallback) const {
    return m_synthesisSettings.value(settingId.trimmed(), fallback);
}

void Backend::setSynthesisSetting(const QString &settingId, const QVariant &value) {
    const QString cleanedSettingId = settingId.trimmed();
    if (cleanedSettingId.isEmpty() || m_synthesisSettings.value(cleanedSettingId) == value)
        return;
    m_synthesisSettings.insert(cleanedSettingId, value);
    saveSettings({{"synthesis/settings", QJsonDocument(QJsonObject::fromVariantMap(m_synthesisSettings))
                          .toJson(QJsonDocument::Compact)}});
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
    const std::tuple<const char *, QString &, const QString &> shortcuts[] = {
        {"synthesizeShortcut", m_synthesizeShortcut, synthesize},
        {"saveProjectShortcut", m_saveProjectShortcut, saveProject},
        {"reloadVoicebanksShortcut", m_reloadVoicebanksShortcut, reloadVoicebanks},
        {"addUtteranceShortcut", m_addUtteranceShortcut, addUtterance},
        {"removeUtteranceShortcut", m_removeUtteranceShortcut, removeUtterance},
        {"undoShortcut", m_undoShortcut, undo},
        {"redoShortcut", m_redoShortcut, redo},
        {"exportShortcut", m_exportShortcut, exportAudio},
        {"exportAllShortcut", m_exportAllShortcut, exportAllAudio},
    };
    QList<std::pair<QString, QVariant>> changed;
    for (const auto &[field, current, value] : shortcuts) {
        if (current == value.trimmed())
            continue;
        current = value.trimmed();
        changed.append({preference(field).key, current});
    }
    if (changed.isEmpty())
        return;
    saveSettings(changed);
    emit shortcutSettingsChanged();
}
void Backend::rememberRecentProject(const QUrl &source) {
    // ブラウザからは保存したファイルを開き直せないため、最近使った一覧には残さない。
    if (platformIsWeb())
        return;
    if (!source.isLocalFile())
        return;
    const QString path = QFileInfo(source.toLocalFile()).absoluteFilePath();
    if (path.isEmpty())
        return;

    QStringList updated{path};
    for (const QString &existing : m_recentProjects) {
        const QString absolutePath = QFileInfo(existing).absoluteFilePath();
        if (!QFileInfo(absolutePath).isFile() || absolutePath == path || updated.size() >= maxRecentProjects())
            continue;
        updated.append(absolutePath);
    }
    if (m_recentProjects == updated)
        return;
    m_recentProjects = updated;
    saveSettings({{QStringLiteral("projects/recent"), m_recentProjects}});
    emit recentProjectsChanged();
}

void Backend::clearRecentProjects() {
    if (m_recentProjects.isEmpty())
        return;
    m_recentProjects.clear();
    saveSettings({{QStringLiteral("projects/recent"), QVariant()}});
    emit recentProjectsChanged();
}
