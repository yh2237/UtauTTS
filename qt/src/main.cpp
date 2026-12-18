#include "backend.h"
#include "platform/android_platform.h"
#include "platform/media.h"
#include "platform/platform.h"
#include "selftest.h"
#include "startuptrace.h"
#include <QDir>
#include <QDirIterator>
#include <QDebug>
#include <QEventLoop>
#include <QLibrary>
#include <QTimer>
#include <QDateTime>
#include <QFile>
#include <QFileInfo>
#include <QFont>
#include <QFontDatabase>
#include <QGuiApplication>
#include <QMetaObject>
#include <QIcon>
#include <QJsonDocument>
#include <QJsonObject>
#include <QQmlApplicationEngine>
#include <QQmlDebuggingEnabler>
#include <QQmlError>
#include <QApplication>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QtQml/qqmlextensionplugin.h>
#include <QTextStream>
#include <QUrl>
#include <QVariantList>
#include <QStandardPaths>
#include <QTemporaryDir>
#include <memory>
#include <utility>

Q_IMPORT_QML_PLUGIN(UtauTTSStylePlugin)

#ifdef UTAUTTS_WASM
#include <emscripten.h>

EM_JS(void, installWasmWindowTitleFont, (const char *data, int size), {
    const font = new FontFace("LINE Seed JP", HEAPU8.slice(data, data + size));
    document.fonts.add(font);
    font.load().catch(error => console.warn("window title font could not be loaded", error));
});

EM_JS(void, syncWasmWindowChrome, (int dark), {
    const css = [
        '.qt-screen { --border-width: 1px; }',
        '.qt-window.frameless {',
        '  border-radius: 8px;',
        '  overflow: hidden;',
        '  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.14), 0 12px 32px rgba(0, 0, 0, 0.22), 0 2px 8px rgba(0, 0, 0, 0.12);',
        '}',
        '.qt-window.frameless .qt-window-contents { border-radius: 8px; }',
        '.qt-window.frameless.inactive {',
        '  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.10), 0 6px 18px rgba(0, 0, 0, 0.14), 0 1px 4px rgba(0, 0, 0, 0.08);',
        '}',
        '.qt-screen.utautts-dark .qt-window.frameless {',
        '  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.14), 0 14px 36px rgba(0, 0, 0, 0.56), 0 2px 10px rgba(0, 0, 0, 0.34);',
        '}',
        '.qt-screen.utautts-dark .qt-window.frameless.inactive {',
        '  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.10), 0 8px 20px rgba(0, 0, 0, 0.38), 0 1px 6px rgba(0, 0, 0, 0.24);',
        '}',
        '.qt-window.has-border:not(.maximized) {',
        '  background-color: #f3f3f3;',
        '  border-color: rgba(0, 0, 0, 0.16);',
        '  border-radius: 8px;',
        '  overflow: hidden;',
        '}',
        '.qt-window.has-border.has-shadow {',
        '  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.22), 0 2px 8px rgba(0, 0, 0, 0.12);',
        '}',
        '.qt-window.has-border > .title-bar {',
        '  height: 36px;',
        '  padding: 0 0 0 12px;',
        '  background-color: #f3f3f3;',
        '  border-bottom: 1px solid #d4d4d4;',
        '}',
        '.qt-window .title-bar .window-name {',
        '  font-family: "LINE Seed JP", system-ui, sans-serif;',
        '  font-size: 13px;',
        '  color: #1a1a1a;',
        '}',
        '.qt-window.has-border > .title-bar .image-button { width: 42px; height: 36px; }',
        '.qt-window.has-border > .title-bar .action-button:hover { background-color: rgba(0, 0, 0, 0.06); }',
        '.qt-window.has-border > .title-bar .action-button:hover img { filter: none; }',
        '.qt-window.has-border > .title-bar .action-button:last-child:hover { background-color: #c42b1c; }',
        '.qt-window.has-border > .title-bar .action-button:last-child:hover img { filter: brightness(0) invert(1); }',
        '.qt-screen.utautts-dark .qt-window.has-border:not(.maximized) {',
        '  background-color: #202020;',
        '  border-color: rgba(255, 255, 255, 0.14);',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border.has-shadow {',
        '  box-shadow: 0 14px 36px rgba(0, 0, 0, 0.56), 0 2px 10px rgba(0, 0, 0, 0.34);',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar {',
        '  background-color: #202020;',
        '  border-bottom-color: #353535;',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .window-name { color: #ffffff; }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .image-button img { filter: brightness(0) invert(1); }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .action-button:hover { background-color: rgba(255, 255, 255, 0.08); }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .action-button:last-child:hover { background-color: #c42b1c; }'
    ].join('\n');
    for (const container of document.querySelectorAll("#qt-shadow-container")) {
        const root = container.shadowRoot;
        if (!root) continue;
        let style = root.querySelector("#utautts-window-chrome");
        if (!style) {
            style = document.createElement("style");
            style.id = "utautts-window-chrome";
            root.appendChild(style);
        }
        if (style.textContent !== css) style.textContent = css;
        for (const screen of root.querySelectorAll(".qt-screen")) {
            screen.classList.toggle("utautts-dark", !!dark);
        }
    }
});
#endif

#ifdef Q_OS_WIN
#include <windows.h>
#else
#include <cerrno>
#include <signal.h>
#include <sys/types.h>
#endif

namespace {
QString readTextResource(const QString &path) {
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly | QIODevice::Text)) {
        return {};
    }
    return QString::fromUtf8(file.readAll()).trimmed();
}

QVariantList legalDocuments() {
    QVariantList documents;
    documents.append(QVariantMap{{"name", "UtauTTS"},
                                 {"text", readTextResource(":/legal/LICENSE")}});
    const QString licenseScope = readTextResource(":/legal/LICENSE-SCOPE.md");
    if (!licenseScope.isEmpty()) {
        documents.append(QVariantMap{{"name", "License scope summary"},
                                     {"text", licenseScope}});
    }

    const QString notices = readTextResource(":/legal/THIRD_PARTY_NOTICES.txt");
    const QStringList lines = notices.split('\n');
    QString sectionName;
    int contentStart = 0;
    for (int index = 1; index < lines.size(); ++index) {
        const QString underline = lines.at(index).trimmed();
        if (underline.size() < 3 || underline.count('=') != underline.size()) {
            continue;
        }
        const int headingIndex = index - 1;
        if (sectionName.isEmpty()) {
            sectionName = lines.at(headingIndex).trimmed();
            contentStart = index + 1;
            continue;
        }
        const QString text = lines.mid(contentStart, headingIndex - contentStart).join('\n').trimmed();
        if (!text.isEmpty()) {
            documents.append(QVariantMap{{"name", sectionName}, {"text", text}});
        }
        sectionName = lines.at(headingIndex).trimmed();
        contentStart = index + 1;
    }
    if (!sectionName.isEmpty()) {
        const QString finalSection = lines.mid(contentStart).join('\n').trimmed();
        if (!finalSection.isEmpty()) {
            documents.append(QVariantMap{{"name", sectionName}, {"text", finalSection}});
        }
    }
#ifdef Q_OS_WIN
    const QString windowsGuiAddendum =
        readTextResource(":/legal/THIRD_PARTY_NOTICES-WINDOWS-GUI.txt");
    if (!windowsGuiAddendum.isEmpty()) {
        documents.append(QVariantMap{{"name", "Windows GUI third-party addendum"},
                                     {"text", windowsGuiAddendum}});
    }
#endif
#ifdef Q_OS_MACOS
    const QString macOSGuiAddendum =
        readTextResource(":/legal/THIRD_PARTY_NOTICES-MACOS-GUI.txt");
    if (!macOSGuiAddendum.isEmpty()) {
        documents.append(QVariantMap{{"name", "macOS GUI third-party addendum"},
                                     {"text", macOSGuiAddendum}});
    }
#endif
#if defined(Q_OS_LINUX) && !defined(UTAUTTS_WASM) && !defined(Q_OS_ANDROID)
    const QString linuxGuiAddendum =
        readTextResource(":/legal/THIRD_PARTY_NOTICES-LINUX-GUI.txt");
    if (!linuxGuiAddendum.isEmpty()) {
        documents.append(QVariantMap{{"name", "Linux GUI third-party addendum"},
                                     {"text", linuxGuiAddendum}});
    }
#endif
#if defined(UTAUTTS_WASM) || defined(Q_OS_ANDROID)
    const QString wasmAddendum =
        readTextResource(":/legal/THIRD_PARTY_NOTICES-ANDROID.txt");
    if (!wasmAddendum.isEmpty()) {
        documents.append(QVariantMap{{"name", "Android addendum"},
                                     {"text", wasmAddendum}});
    }
#ifdef Q_OS_ANDROID
    const QString modelReadme = readTextResource(":/legal/models/README.md");
    if (!modelReadme.isEmpty()) {
        documents.append(QVariantMap{{"name", "Models"}, {"text", modelReadme}});
    }
    const QString voiceReadme = readTextResource(":/legal/voice/README.md");
    if (!voiceReadme.isEmpty()) {
        documents.append(QVariantMap{{"name", "Voicebank"}, {"text", voiceReadme}});
    }
    const QString voicebankTerms = readTextResource(":/legal/voicebank.md");
    if (!voicebankTerms.isEmpty()) {
        documents.append(QVariantMap{{"name", "Voicebank terms"}, {"text", voicebankTerms}});
    }
    QStringList noticeFiles;
    QDirIterator iterator(QStringLiteral(":/legal/licenses"), QDir::Files, QDirIterator::Subdirectories);
    while (iterator.hasNext()) {
        const QString path = iterator.next();
        noticeFiles.append(path.mid(QStringLiteral(":/legal/licenses/").size()));
    }
    noticeFiles.sort();
    for (const QString &noticeName : noticeFiles) {
        const QString text = readTextResource(QStringLiteral(":/legal/licenses/") + noticeName);
        if (!text.isEmpty()) {
            documents.append(QVariantMap{{"name", QStringLiteral("licenses/") + noticeName},
                                         {"text", text}});
        }
    }
#else
    const QDir licenseDir(QStringLiteral(":/legal/licenses"));
    const QStringList noticeFiles = licenseDir.entryList(QDir::Files, QDir::Name);
    for (const QString &noticeName : noticeFiles) {
        const QString text = readTextResource(QStringLiteral(":/legal/licenses/") + noticeName);
        if (!text.isEmpty()) {
            documents.append(QVariantMap{{"name", QStringLiteral("licenses/") + noticeName},
                                         {"text", text}});
        }
    }
#endif
#endif
    return documents;
}

bool updateProcessAlive(qint64 pid) {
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

// さすがに30分は超えん
constexpr qint64 maxUpdateLockAgeMS = 30 * 60 * 1000;

bool updateLockActive(const QFileInfo &info) {
    QFile file(info.absoluteFilePath());
    if (!file.open(QIODevice::ReadOnly | QIODevice::Text))
        return info.lastModified().msecsTo(QDateTime::currentDateTimeUtc()) < 60 * 1000;
    const QJsonDocument document = QJsonDocument::fromJson(file.readAll());
    const QJsonObject state = document.isObject() ? document.object() : QJsonObject{};
    QDateTime startedAt = QDateTime::fromString(
        state.value(QStringLiteral("started_at")).toString(), Qt::ISODateWithMs);
    if (!startedAt.isValid())
        startedAt = info.lastModified();
    if (!startedAt.isValid())
        return false;
    const qint64 ageMS = startedAt.toUTC().msecsTo(QDateTime::currentDateTimeUtc());
    const qint64 pid = state.value(QStringLiteral("updater_pid")).toInteger();
    if (pid > 0 && updateProcessAlive(pid))
        return true;
    if (ageMS >= maxUpdateLockAgeMS)
        return false;
    return ageMS >= -5000 && ageMS < 60 * 1000;
}

void reportStartupFailure(const QStringList &errors, bool showWindow) {
    QStringList lines{
        QStringLiteral("UtauTTSを起動できませんでした。"),
        QStringLiteral("Qt: %1（ビルド時 %2）").arg(QString::fromLatin1(qVersion()),
                                                  QString::fromLatin1(QT_VERSION_STR)),
        QStringLiteral("原因:"),
    };
    lines.append(errors.isEmpty() ? QStringList{QStringLiteral("不明")} : errors);
    const QString message = lines.join(QLatin1Char('\n'));
    qCritical().noquote() << message;
    QFile log(QDir(QCoreApplication::applicationDirPath())
                  .filePath(QStringLiteral("startup-error.log")));
    if (log.open(QIODevice::WriteOnly | QIODevice::Text)) {
        QTextStream(&log) << message << '\n';
    }
    if (!showWindow)
        return;
    QString escaped = message.left(4000);
    escaped.replace(QLatin1Char('\\'), QStringLiteral("\\\\"));
    escaped.replace(QLatin1Char('"'), QStringLiteral("\\\""));
    escaped.replace(QLatin1Char('\n'), QStringLiteral("\\n"));
    const QByteArray qml = QStringLiteral(
            "import QtQuick\n"
            "Window { width: 760; height: 380; visible: true; color: \"#1b1b1b\"\n"
            "  Text { anchors.fill: parent; anchors.margins: 16; wrapMode: Text.WrapAnywhere\n"
            "    color: \"#f2f2f2\"; font.pixelSize: 13; text: \"%1\" } }\n")
            .arg(escaped).toUtf8();
    QQmlApplicationEngine fallback;
    fallback.loadData(qml, QUrl(QStringLiteral("qrc:/startup-error.qml")));
}

bool updateInProgress() {
#ifdef Q_OS_ANDROID
    return false;
#endif
    if (qEnvironmentVariable("UTAUTTS_UPDATE_RELAUNCH") == QLatin1String("1"))
        return false;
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
    const QStringList lockPaths = updateLockPaths(root.absolutePath());
    bool active = false;
    QStringList stalePaths;
    QStringList activePaths;
    for (const QString &path : lockPaths) {
        if (QFileInfo::exists(path)) {
            const QFileInfo info(path);
            if (updateLockActive(info)) {
                active = true;
                activePaths.append(path);
            } else {
                stalePaths.append(path);
            }
        }
    }
    for (const QString &path : stalePaths)
        QFile::remove(path);
    if (!active)
        return false;
    const QString message = QStringLiteral(
            "更新中のロックが残っているため起動しませんでした: %1\n"
            "更新が中断された場合は、このファイルを削除してから起動してください。")
            .arg(activePaths.join(QStringLiteral(", ")));
    qCritical().noquote() << message;
    QFile log(QDir(QCoreApplication::applicationDirPath())
                  .filePath(QStringLiteral("startup-error.log")));
    if (log.open(QIODevice::WriteOnly | QIODevice::Text))
        QTextStream(&log) << message << '\n';
#ifdef Q_OS_WIN
    const QString title = QStringLiteral("UtauTTS 更新中");
    const QString text = QStringLiteral(
        "UtauTTSを更新しています。完了すると自動的に再起動します。\n\n"
        "更新が中断された場合は、インストール先のutautts.exeから起動して復旧してください。");
    MessageBoxW(nullptr, reinterpret_cast<LPCWSTR>(text.utf16()),
                reinterpret_cast<LPCWSTR>(title.utf16()), MB_OK | MB_ICONINFORMATION);
#endif
    return true;
}

#ifndef UTAUTTS_WASM
#ifdef Q_OS_WIN
struct WindowsTimerResolution {
    using TimePeriodFn = unsigned int(__stdcall *)(unsigned int);
    TimePeriodFn endPeriod = nullptr;
    bool active = false;
    WindowsTimerResolution() {
        if (auto *beginPeriod = reinterpret_cast<TimePeriodFn>(
                    QLibrary::resolve(QStringLiteral("winmm"), "timeBeginPeriod"))) {
            endPeriod = reinterpret_cast<TimePeriodFn>(
                    QLibrary::resolve(QStringLiteral("winmm"), "timeEndPeriod"));
            active = (beginPeriod(1) == 0);
        }
    }
    ~WindowsTimerResolution() {
        if (active && endPeriod)
            endPeriod(1);
    }
};
#endif
#endif
}

int main(int argc, char *argv[]) {
    startupTrace("main");
    if (qEnvironmentVariableIsSet("UTAUTTS_QML_PROFILE"))
        QQmlDebuggingEnabler::enableDebugging(true);
#if !defined(Q_OS_WIN) && !defined(Q_OS_MACOS) && !defined(Q_OS_ANDROID)
    // Linuxデスクトップ統合（特にKDE Plasmaのplatform theme）が
    // QQuickStyle::setStyleを上書きしてBreeze等に切り替えるため、
    // 起動前にデスクトップ統合を無効化しWindows版と同一のUIを維持する。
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
    QQuickStyle::setStyle(QStringLiteral("UtauTTSStyle"));
    registerMediaTypes();
    registerPlatformSingleton();
    QApplication app(argc, argv);
#ifdef Q_OS_ANDROID
    androidPlatformInitialize();
#endif
#ifndef UTAUTTS_WASM
#ifdef Q_OS_WIN
    WindowsTimerResolution timerResolution;
#endif
#endif
    app.setApplicationName(UTAUTTS_APP_NAME);
    app.setApplicationDisplayName(UTAUTTS_APP_NAME);
    app.setApplicationVersion(UTAUTTS_VERSION);
    app.setOrganizationName(UTAUTTS_APP_ORGANIZATION);
    startupTrace("application created");

    const QFont systemFont = app.font();
    const QStringList jaFontFamilies = QFontDatabase::applicationFontFamilies(
            QFontDatabase::addApplicationFont(QStringLiteral(":/fonts/LINESeedJP-Regular.ttf")));
    QFontDatabase::addApplicationFont(QStringLiteral(":/fonts/LINESeedJP-Bold.ttf"));
    const QString jaFontFamily = jaFontFamilies.isEmpty() ? QString() : jaFontFamilies.first();

#ifdef UTAUTTS_WASM
    // Web版のQtは端末のフォントを使えない。LINE Seed JPに無い文字は同梱のNotoで出す。
    const auto addFallbackFont = [](const QString &file, std::initializer_list<QChar::Script> scripts) {
        const QStringList families = QFontDatabase::applicationFontFamilies(
                QFontDatabase::addApplicationFont(file));
        for (const QString &family : families) {
            for (const QChar::Script script : scripts)
                QFontDatabase::addApplicationFallbackFontFamily(script, family);
        }
        return families.isEmpty() ? QString() : families.first();
    };
    // ピンインの声調つきの母音もLINE Seed JPに無いので、ラテン文字にも当てる。
    const QString zhFontFamily = addFallbackFont(
            QStringLiteral(":/fonts/NotoSansSC-Regular.otf"), {QChar::Script_Han, QChar::Script_Latin});
    const QString koFontFamily = addFallbackFont(
            QStringLiteral(":/fonts/NotoSansKR-Regular.otf"), {QChar::Script_Hangul});
    if (!jaFontFamily.isEmpty()) {
        QFile titleFont(QStringLiteral(":/fonts/LINESeedJP-Regular.ttf"));
        if (titleFont.open(QIODevice::ReadOnly)) {
            const QByteArray bytes = titleFont.readAll();
            installWasmWindowTitleFont(bytes.constData(), static_cast<int>(bytes.size()));
        }
    }
#endif

    const bool intonationLabSmokeTest = app.arguments().contains(
            QStringLiteral("--intonation-lab-smoke-test"));
    const bool selfTest = app.arguments().contains(QStringLiteral("--self-test"))
            || intonationLabSmokeTest;
    const bool intonationLab = app.arguments().contains(QStringLiteral("--intonation-lab"))
            || intonationLabSmokeTest;
    if (intonationLab) {
        app.setApplicationDisplayName(QStringLiteral("UtauTTS Intonation Lab"));
    }
    std::unique_ptr<QTemporaryDir> selfTestSettings;
    if (selfTest) {
        QStandardPaths::setTestModeEnabled(true);
        selfTestSettings = std::make_unique<QTemporaryDir>();
        if (!selfTestSettings->isValid())
            return 2;
        qputenv("UTAUTTS_SELF_TEST_DIRECTORY", selfTestSettings->path().toUtf8());
    }

    if (updateInProgress())
        return 2;

    const bool startupCheck = app.arguments().contains(QStringLiteral("--startup-check"));

    QIcon appIcon;
    appIcon.addFile(QStringLiteral(":/icons/icon16.png"));
    appIcon.addFile(QStringLiteral(":/icons/icon32.png"));
    appIcon.addFile(QStringLiteral(":/icons/icon64.png"));
    appIcon.addFile(QStringLiteral(":/icons/icon128.png"));
    appIcon.addFile(QStringLiteral(":/icons/icon256.png"));
    appIcon.addFile(QStringLiteral(":/icons/icon512.png"));
    app.setWindowIcon(appIcon);

    startupTrace("fonts and icons");
    Backend backend;
    startupTrace("backend constructed");

    const auto applyUiFont = [&app, systemFont, jaFontFamily
#ifdef UTAUTTS_WASM
                              , zhFontFamily, koFontFamily
#endif
    ](const QString &language) {
        QFont uiFont = systemFont;
#ifdef UTAUTTS_WASM
        if (language == QStringLiteral("ja") && !jaFontFamily.isEmpty())
            uiFont.setFamily(jaFontFamily);
        else if (language == QStringLiteral("ko") && !koFontFamily.isEmpty())
            uiFont.setFamily(koFontFamily);
        else if (!zhFontFamily.isEmpty())
            uiFont.setFamily(zhFontFamily);
        else if (!jaFontFamily.isEmpty())
            uiFont.setFamily(jaFontFamily);
        uiFont.setPixelSize(12);
#else
        if (language == QStringLiteral("ja") && !jaFontFamily.isEmpty())
            uiFont.setFamily(jaFontFamily);
#endif
        app.setFont(uiFont);
        for (QWindow *window : QGuiApplication::allWindows()) {
            if (window && window->metaObject()->indexOfProperty("font") >= 0)
                window->setProperty("font", uiFont);
        }
    };
    applyUiFont(backend.resolvedLanguage());
    QObject::connect(&backend, &Backend::languageChanged, &app, [&backend, applyUiFont] {
        applyUiFont(backend.resolvedLanguage());
    });
#ifdef UTAUTTS_WASM
    syncWasmWindowChrome(backend.darkMode() ? 1 : 0);
    QObject::connect(&backend, &Backend::themeChanged, &app, [&backend] {
        syncWasmWindowChrome(backend.darkMode() ? 1 : 0);
    });
#endif
    QQmlApplicationEngine engine;
    QStringList startupErrors;
    QObject::connect(&engine, &QQmlApplicationEngine::objectCreationFailed, &app,
                     [&startupErrors](const QUrl &url) {
                         startupErrors.append(QStringLiteral("作成に失敗: %1").arg(url.toString()));
                     });
    QObject::connect(&engine, &QQmlApplicationEngine::warnings, &app,
                     [&startupErrors](const QList<QQmlError> &warnings) {
                         for (const QQmlError &warning : warnings)
                             startupErrors.append(warning.toString());
                     });
    QVariantMap initialProperties{
        {"injectedBackend", QVariant::fromValue(static_cast<QObject *>(&backend))},
        {"injectedLegalDocuments", legalDocuments()},
        {"injectedAppName", QStringLiteral(UTAUTTS_APP_NAME)},
        {"injectedRepositoryUrl", QUrl(QStringLiteral(UTAUTTS_APP_REPOSITORY))},
        {"injectedSelfTest", selfTest},
        {"injectedIntonationLab", intonationLab},
        {"injectedIntonationLabExamples", readTextResource(":/training/japanese-v1.json")},
    };
    engine.setInitialProperties(initialProperties);
    // レイアウト切替で編集状態を失わないよう、QMLは一度だけ読み込む。
    engine.loadFromModule("UtauTTS", "Main");
    startupTrace("qml loaded");
    if (auto *window = qobject_cast<QQuickWindow *>(engine.rootObjects().value(0))) {
        QObject::connect(window, &QQuickWindow::sceneGraphInitialized, window,
                         [] { startupTrace("scene graph initialized"); }, Qt::DirectConnection);
        auto reported = std::make_shared<bool>(false);
        QObject::connect(window, &QQuickWindow::frameSwapped, window, [reported] {
            if (!std::exchange(*reported, true))
                startupTrace("first frame");
        });
    }
    if (engine.rootObjects().isEmpty()) {
        reportStartupFailure(startupErrors, !startupCheck);
        if (!startupCheck) {
            QTimer::singleShot(60 * 1000, &app, &QCoreApplication::quit);
            app.exec();
        }
        return 3;
    }
    if (startupCheck) {
        QTextStream(stdout) << "UtauTTS startup check passed (Qt "
                            << QString::fromLatin1(qVersion()) << ")\n";
        return 0;
    }

    if (intonationLabSmokeTest) {
        QEventLoop loop;
        QTimer::singleShot(100, &loop, &QEventLoop::quit);
        loop.exec();
        QVariant interfaceResult;
        const bool passed = QMetaObject::invokeMethod(engine.rootObjects().constFirst(),
                                                       "runInterfaceSelfTest",
                                                       Q_RETURN_ARG(QVariant, interfaceResult))
                && interfaceResult.toString().isEmpty();
        if (!passed) {
            qCritical().noquote() << "Intonation Lab smoke test:" << interfaceResult.toString();
            return 1;
        }
        return 0;
    }

    if (selfTest) {
        backend.initialize();
        if (intonationLab) {
            QEventLoop loop;
            QTimer::singleShot(50, &loop, &QEventLoop::quit);
            loop.exec();
        }
        return runSelfTest(backend, engine.rootObjects().constFirst());
    }
    backend.initializeAsync();
    return app.exec();
}
