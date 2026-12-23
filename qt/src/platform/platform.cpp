#include "platform/platform.h"

#include "platform/android_platform.h"

#include <QCoreApplication>
#include <QFile>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QStandardPaths>
#include <QtQml>
#include <QUrlQuery>

#ifdef UTAUTTS_WASM
#include <emscripten/val.h>
#endif
#ifdef Q_OS_WIN
#include <windows.h>
#else
#include <cerrno>
#include <signal.h>
#include <sys/types.h>
#endif

bool platformIsWeb() {
#ifdef UTAUTTS_WASM
    return true;
#else
    return false;
#endif
}

bool platformIsAndroid() {
#ifdef Q_OS_ANDROID
    return true;
#else
    return false;
#endif
}

bool platformHasFfmpegBackend() {
#if defined(Q_OS_LINUX) || defined(Q_OS_ANDROID)
    return false;
#else
    return !platformIsWeb() && !platformIsAndroid();
#endif
}

bool platformPathsEqual(const QString &a, const QString &b) {
#ifdef Q_OS_WIN
    return a.compare(b, Qt::CaseInsensitive) == 0;
#else
    return a == b;
#endif
}

void platformConfigureStartupEnvironment() {
#if !defined(Q_OS_WIN) && !defined(Q_OS_MACOS) && !defined(Q_OS_ANDROID)
    // Linuxデスクトップ統合がQQuickStyle::setStyleを上書きしないよう、起動前に無効化する。
    qputenv("XDG_CURRENT_DESKTOP", "X-Generic");
    qputenv("XDG_SESSION_DESKTOP", "X-Generic");
    qputenv("DESKTOP_SESSION", "default");
    qputenv("KDE_FULL_SESSION", "");
#endif
#if defined(Q_OS_LINUX) && !defined(UTAUTTS_WASM) && !defined(Q_OS_ANDROID)
    const QByteArray imModule = qgetenv("QT_IM_MODULE");
    if (!qEnvironmentVariableIsSet("QT_IM_MODULES") && !imModule.isEmpty() && imModule != "none")
        qputenv("QT_IM_MODULES", imModule + ";wayland;ibus");
#endif
}

void platformPrependSearchPath(const QString &path) {
    const QString separator(QDir::listSeparator());
    const auto prepend = [&separator, &path](const char *name) {
        const QString current = QString::fromLocal8Bit(qgetenv(name));
        QStringList entries = current.split(separator, Qt::SkipEmptyParts);
        entries.removeAll(path);
        entries.prepend(path);
        qputenv(name, entries.join(separator).toLocal8Bit());
    };
    prepend("PATH");
#if defined(Q_OS_MACOS)
    prepend("DYLD_LIBRARY_PATH");
#elif defined(Q_OS_UNIX)
    prepend("LD_LIBRARY_PATH");
#endif
}

namespace {

bool hasResourceLayout(const QDir &root) {
    return root.exists("models") || root.exists("voice");
}

} // namespace

QDir platformResourceRoot() {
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

QByteArray platformNativeConfig() {
    const QDir root = platformResourceRoot();
    QJsonObject config{{"voice_dir", root.filePath("voice")}};
    config.insert("model_directories", QJsonArray{root.filePath("models")});
    const QString runtime = root.filePath("runtime");
#ifdef Q_OS_ANDROID
    const QString openJTalkPath =
            QDir(androidNativeLibraryDir()).filePath("libutautts-openjtalk-engine.so");
    if (QFileInfo(openJTalkPath).isFile()) {
        config.insert("openjtalk_path", openJTalkPath);
    }
    config.insert("openjtalk_dictionary",
                  QDir(runtime).filePath("open_jtalk_dic_utf_8-1.11"));
    const QString worldEnginePath =
            QDir(androidNativeLibraryDir()).filePath("libutautts-world-engine.so");
    if (QFileInfo(worldEnginePath).isFile()) {
        config.insert("world_engine_path", worldEnginePath);
    }
    const QString tempDir = root.filePath(QStringLiteral("tmp"));
    QDir().mkpath(tempDir);
    config.insert("temp_dir", tempDir);
    config.insert("cache_dir", QStandardPaths::writableLocation(QStandardPaths::CacheLocation));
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
#if defined(Q_OS_WIN)
    const QString worldEngineName = QStringLiteral("utautts-world-engine.dll");
#elif defined(Q_OS_MACOS)
    const QString worldEngineName = QStringLiteral("utautts-world-engine.dylib");
#else
    const QString worldEngineName = QStringLiteral("utautts-world-engine.so");
#endif
    const QString worldEnginePath = QDir(runtime).filePath(worldEngineName);
    if (QFileInfo(worldEnginePath).isFile()) {
        config.insert("world_engine_path", worldEnginePath);
    }
#endif
    const QString openJTalkDictionary = QDir(runtime).filePath("open_jtalk_dic_utf_8-1.11");
    if (QFileInfo(openJTalkDictionary).isDir()) {
        config.insert("openjtalk_dictionary", openJTalkDictionary);
    }
    return QJsonDocument(config).toJson(QJsonDocument::Compact);
}

QString platformDocumentsDirectory() {
#ifdef Q_OS_ANDROID
    return platformResourceRoot().filePath(QStringLiteral("documents"));
#else
    QString documents = QStandardPaths::writableLocation(QStandardPaths::DocumentsLocation);
    if (documents.isEmpty())
        documents = QDir::homePath();
    return documents;
#endif
}

QString platformDefaultExportDirectory() {
#ifdef Q_OS_ANDROID
    return QDir::toNativeSeparators(platformResourceRoot().filePath(QStringLiteral("exports")));
#else
    return QDir::toNativeSeparators(QDir(platformDocumentsDirectory()).filePath(QStringLiteral("UtauTTS")));
#endif
}

QString platformPathKey(const QString &path) {
    QString normalized = QDir::cleanPath(QFileInfo(path).absoluteFilePath()).replace('\\', '/');
#ifdef Q_OS_WIN
    normalized = normalized.toLower();
#endif
    return normalized;
}

QString platformExecutableSuffix() {
#ifdef Q_OS_WIN
    return QStringLiteral(".exe");
#else
    return {};
#endif
}

bool platformSetExecutable(const QString &path) {
#ifdef Q_OS_WIN
    Q_UNUSED(path);
    return true;
#else
    return QFile::setPermissions(path, QFileDevice::ReadOwner | QFileDevice::WriteOwner
                                 | QFileDevice::ExeOwner | QFileDevice::ReadGroup | QFileDevice::ExeGroup
                                 | QFileDevice::ReadOther | QFileDevice::ExeOther);
#endif
}

QDir platformInstallationRoot() {
    QDir root(QCoreApplication::applicationDirPath());
    if (root.dirName().compare(QLatin1String("app"), Qt::CaseInsensitive) == 0)
        root.cdUp();
#ifdef Q_OS_MACOS
    if (root.dirName().compare(QLatin1String("MacOS"), Qt::CaseInsensitive) == 0) {
        root.cdUp();
        root.cdUp();
        root.cdUp();
    }
#endif
    return root;
}

bool platformUpdaterProcessAlive(qint64 pid) {
    if (pid <= 0)
        return false;
#ifdef Q_OS_WIN
    HANDLE process = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE,
                                 static_cast<DWORD>(pid));
    if (!process)
        return false;
    DWORD exitCode = 0;
    const bool alive = GetExitCodeProcess(process, &exitCode) && exitCode == STILL_ACTIVE;
    CloseHandle(process);
    return alive;
#elif defined(Q_OS_LINUX)
    // PIDは再利用されるため、番号だけでなく実行ファイル名も確かめる。
    QFile file(QStringLiteral("/proc/%1/cmdline").arg(pid));
    if (!file.open(QIODevice::ReadOnly))
        return false;
    return file.readAll().contains("utautts-updater");
#else
    if (::kill(static_cast<pid_t>(pid), 0) == 0)
        return true;
    return errno == EPERM;
#endif
}

Platform::Platform(QObject *parent)
    : QObject(parent) {
#ifdef Q_OS_ANDROID
    m_mobile = true;
#endif
#ifdef UTAUTTS_WASM
    const auto window = emscripten::val::global("window");
    const QString search = QString::fromStdString(window["location"]["search"].as<std::string>());
    const QString override = QUrlQuery(search.startsWith('?') ? search.mid(1) : search)
            .queryItemValue(QStringLiteral("mobile"));
    if (override == QLatin1String("1"))
        m_mobileOverride = 1;
    else if (override == QLatin1String("0"))
        m_mobileOverride = 0;
    if (!window["innerWidth"].isUndefined())
        updateViewportWidth(window["innerWidth"].as<double>());
#endif
}

bool Platform::isWeb() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("web") || m_testPlatform == QLatin1String("web-mobile");
    return platformIsWeb();
}

bool Platform::isAndroid() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("android");
    return platformIsAndroid();
}

bool Platform::isDesktop() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("desktop");
    return !isWeb() && !isAndroid();
}

bool Platform::isMobile() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("android") || m_testPlatform == QLatin1String("web-mobile");
    return m_mobile;
}

namespace {

// タッチ端末かどうかは画面幅ではなくポインタ種別で決める。
bool hasCoarsePointer() {
#ifdef UTAUTTS_WASM
    const auto window = emscripten::val::global("window");
    if (window["matchMedia"].isUndefined())
        return false;
    const auto query = window.call<emscripten::val>("matchMedia",
                                                    std::string("(pointer: coarse)"));
    if (query.isNull() || query.isUndefined())
        return false;
    const auto matches = query["matches"];
    return !matches.isUndefined() && matches.as<bool>();
#else
    return false;
#endif
}

} // namespace

bool Platform::isTouch() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("android") || m_testPlatform == QLatin1String("web-mobile");
    return isAndroid() || (isWeb() && (m_mobileOverride >= 0 ? m_mobileOverride == 1 : hasCoarsePointer()));
}

void Platform::updateViewportWidth(qreal width) {
#ifdef UTAUTTS_WASM
    // QMLの初期サイズや拡大率に左右されないよう、ブラウザの表示幅を使う。
    const auto viewport = emscripten::val::global("window")["innerWidth"];
    if (!viewport.isUndefined())
        width = viewport.as<double>();
#endif
    // タッチ端末は画面幅に関係なくモバイルにする。幅はタッチ非対応の端末だけで使う。
    const bool mobile = m_mobilePreview || isTouch()
            || (isWeb() && m_mobileOverride < 0 && width > 0 && width < 768);
#ifdef UTAUTTS_WASM
    const auto screen = emscripten::val::global("document")
            .call<emscripten::val>("getElementById", std::string("screen"));
    if (!screen.isNull() && !screen.isUndefined())
        screen.call<void>("setAttribute", std::string("data-layout"),
                          std::string(mobile ? "mobile" : "desktop"));
#endif
    if (mobile == m_mobile)
        return;
    m_mobile = mobile;
    emit layoutChanged();
}

bool Platform::hasNativeFileDialog() const {
    return isDesktop();
}

bool Platform::hasExternalTools() const {
    return isDesktop();
}

bool Platform::hasFfmpegBackend() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform == QLatin1String("desktop");
    return platformHasFfmpegBackend();
}

bool Platform::supportsUpdateCheck() const {
    return isDesktop();
}

bool Platform::supportsReferenceIndexBuild() const {
    return isDesktop();
}

QString Platform::name() const {
    if (!m_testPlatform.isEmpty())
        return m_testPlatform;
    if (isAndroid())
        return QStringLiteral("android");
    if (!isWeb())
        return QStringLiteral("desktop");
    return isMobile() ? QStringLiteral("web-mobile") : QStringLiteral("web");
}

void Platform::setMobilePreview(bool mobile) {
    m_mobilePreview = mobile;
    updateViewportWidth(0);
}

void Platform::setTestPlatform(const QString &edition) {
    const QString normalized = edition.trimmed().toLower();
    const bool valid = normalized.isEmpty()
            || normalized == QLatin1String("desktop")
            || normalized == QLatin1String("web")
            || normalized == QLatin1String("web-mobile")
            || normalized == QLatin1String("android");
    m_testPlatform = valid ? normalized : QString();
    emit layoutChanged();
}

Platform *Platform::instance() {
    static Platform *instance = new Platform();
    return instance;
}

void registerPlatformSingleton() {
    qmlRegisterSingletonInstance("UtauTTS.Platform", 1, 0, "Platform", Platform::instance());
}
