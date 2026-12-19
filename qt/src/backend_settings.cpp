#include "backend.h"
#include "backend_internal.h"
#include "platform/host.h"
#include "platform/platform.h"

#include <QBuffer>
#include <QCoreApplication>
#include <QDateTime>
#include <QDir>
#include <QFileInfo>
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
#include <memory>

namespace {
constexpr int maxRecentProjects = 10;
constexpr int fallbackMoraDurationMS = 120;
constexpr int fallbackPauseDurationMS = 180;
constexpr int fallbackLeadingPreutteranceMS = 0;
constexpr double fallbackIntonationStrength = 4.0;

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
        auto settingsPtr = createPortableSettings();
        QSettings &settings = *settingsPtr;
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
        auto settingsPtr = createPortableSettings();
        QSettings &settings = *settingsPtr;
        settings.setValue("synthesis/settings",
                          QJsonDocument(QJsonObject::fromVariantMap(m_synthesisSettings)).toJson(QJsonDocument::Compact));
        settings.remove("synthesis/rendererSettings");
        settings.remove("synthesis/defaultRendererId");
        settings.sync();
    }
    runStartupMigrations();
    if (platformHasFfmpegBackend()) {
        if (m_ffmpegPath.isEmpty()) {
            m_ffmpegPath = detectFfmpegPath();
            if (!m_ffmpegPath.isEmpty()) {
                auto settingsPtr = createPortableSettings();
                QSettings &settings = *settingsPtr;
                settings.setValue(QStringLiteral("media/ffmpegPath"), m_ffmpegPath);
                settings.sync();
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue(QStringLiteral("appearance/suppressedUpdateVersion"), version);
    settings.sync();
    reportSettingsStatus(settings);
}

void Backend::setCloseLogOnSuccess(bool value) {
    if (m_closeLogOnSuccess == value) {
        return;
    }
    m_closeLogOnSuccess = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue("logging/closeOnSuccess", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit logSettingsChanged();
}

void Backend::setUpdateCheckEnabled(bool value) {
    if (platformIsWeb() || platformIsAndroid())
        value = false;
    if (m_updateCheckEnabled == value) {
        return;
    }
    m_updateCheckEnabled = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue("appearance/updateCheckEnabled", value);
    settings.sync();
    reportSettingsStatus(settings);
    emit updateSettingsChanged();
}

void Backend::setPreReleaseUpdateCheckEnabled(bool value) {
    if (platformIsWeb() || platformIsAndroid())
        value = false;
    if (m_preReleaseUpdateCheckEnabled == value)
        return;
    m_preReleaseUpdateCheckEnabled = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue(QStringLiteral("appearance/preReleaseUpdateCheckEnabled"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit updateSettingsChanged();
}

void Backend::setAutoPreviewEnabled(bool value) {
    if (m_autoPreviewEnabled == value)
        return;
    m_autoPreviewEnabled = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue(QStringLiteral("editor/autoPreview"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setExtendedDetailsVisible(bool value) {
    if (m_extendedDetailsVisible == value)
        return;
    m_extendedDetailsVisible = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue(QStringLiteral("editor/extendedDetails"), value);
    settings.sync();
    reportSettingsStatus(settings);
    emit editorSettingsChanged();
}

void Backend::setTachieVisible(bool value) {
    if (m_tachieVisible == value)
        return;
    m_tachieVisible = value;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue("export/writeTextWithWav", m_exportTextWithWav);
    settings.setValue("export/writeLabWithWav", m_exportLabWithWav);
    settings.setValue("export/textEncoding", m_exportTextEncoding);
    settings.sync();
    reportSettingsStatus(settings);
    emit exportSettingsChanged();
}

QVariant Backend::defaultSettingValue(const QString &field) const {
    if (field == QLatin1String("darkMode"))
        return false;
    if (field == QLatin1String("language"))
        return QStringLiteral("auto");
    if (field == QLatin1String("closeLogOnSuccess"))
        return true;
    if (field == QLatin1String("updateCheckEnabled"))
        return true;
    if (field == QLatin1String("preReleaseUpdateCheckEnabled"))
        return false;
    if (field == QLatin1String("previewCacheFileCount"))
        return 32;
    if (field == QLatin1String("autoPreviewEnabled"))
        return true;
    if (field == QLatin1String("extendedDetailsVisible"))
        return false;
    if (field == QLatin1String("tachieVisible"))
        return true;
    if (field == QLatin1String("ffmpegPath"))
        return QString();
    if (field == QLatin1String("audioOutputDeviceId"))
        return QString();
    if (field == QLatin1String("defaultVoicebankId"))
        return QString();
    if (field == QLatin1String("defaultModelId"))
        return QStringLiteral("frame-intonation-tcn-v12");
    if (field == QLatin1String("defaultTone"))
        return QString();
    if (field == QLatin1String("defaultAliasPolicy"))
        return QStringLiteral("auto");
    if (field == QLatin1String("defaultRenderer"))
        return QString();
    if (field == QLatin1String("defaultResampler"))
        return QString();
    if (field == QLatin1String("defaultWavtool"))
        return QString();
    if (field == QLatin1String("defaultFlagEntries"))
        return QStringLiteral("[]");
    if (field == QLatin1String("exportTextEncoding"))
        return QStringLiteral("utf-8");
    if (field == QLatin1String("exportDirectory"))
        return defaultExportDirectory();
    if (field == QLatin1String("exportOverwrite"))
        return false;
    if (field == QLatin1String("exportTextWithWav"))
        return false;
    if (field == QLatin1String("exportLabWithWav"))
        return false;
    if (field == QLatin1String("synthesizeShortcut"))
        return QStringLiteral("Ctrl+Enter");
    if (field == QLatin1String("saveProjectShortcut"))
        return QStringLiteral("Ctrl+S");
    if (field == QLatin1String("reloadVoicebanksShortcut"))
        return QStringLiteral("Ctrl+O");
    if (field == QLatin1String("addUtteranceShortcut"))
        return QStringLiteral("Ctrl+D");
    if (field == QLatin1String("removeUtteranceShortcut"))
        return QStringLiteral("Delete");
    if (field == QLatin1String("undoShortcut"))
        return QStringLiteral("Ctrl+Z");
    if (field == QLatin1String("redoShortcut"))
        return QStringLiteral("Ctrl+Y");
    if (field == QLatin1String("exportShortcut"))
        return QStringLiteral("Ctrl+E");
    if (field == QLatin1String("exportAllShortcut"))
        return QStringLiteral("Ctrl+Shift+E");
    return {};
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue("synthesis/defaultRenderer", m_defaultRenderer);
    settings.setValue("synthesis/defaultResampler", m_defaultResampler);
    settings.setValue("synthesis/defaultWavtool", m_defaultWavtool);
    settings.setValue("synthesis/defaultFlagEntries", m_defaultFlagEntries);
    settings.remove("synthesis/defaultFlags");
    settings.sync();
    reportSettingsStatus(settings);
    emit synthesisDefaultsChanged();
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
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
        if (!QFileInfo(absolutePath).isFile() || absolutePath == path || updated.size() >= maxRecentProjects)
            continue;
        updated.append(absolutePath);
    }
    if (m_recentProjects == updated)
        return;
    m_recentProjects = updated;
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.setValue(QStringLiteral("projects/recent"), m_recentProjects);
    settings.sync();
    reportSettingsStatus(settings);
    emit recentProjectsChanged();
}

void Backend::clearRecentProjects() {
    if (m_recentProjects.isEmpty())
        return;
    m_recentProjects.clear();
    auto settingsPtr = createPortableSettings();
    QSettings &settings = *settingsPtr;
    settings.remove(QStringLiteral("projects/recent"));
    settings.sync();
    reportSettingsStatus(settings);
    emit recentProjectsChanged();
}
