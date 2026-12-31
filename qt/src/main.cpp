#include "../style/fusionstyle.h"
#include "backend.h"
#include "platform/host.h"
#include "platform/media.h"
#include "platform/platform.h"
#include "selftest.h"
#include "startuptrace.h"
#include <QDir>
#include <QDirIterator>
#include <QDebug>
#include <QEventLoop>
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
#ifdef UTAUTTS_WASM
#include <emscripten/val.h>
#endif

Q_IMPORT_QML_PLUGIN(UtauTTSStylePlugin)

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
#ifdef UTAUTTS_WASM
    const auto source = emscripten::val::global("document").call<emscripten::val>(
        "getElementById", std::string("source"));
    const auto url = source.isNull() ? QStringLiteral("https://github.com/yh2237/UtauTTS")
                                     : QString::fromStdString(source["href"].as<std::string>());
    documents.append(QVariantMap{{"name", "UtauTTS Web (GPLv3)"},
                                 {"sourceUrl", url},
                                 {"text", readTextResource(":/legal/THIRD_PARTY_NOTICES-WEB.txt")
                                              + QStringLiteral("\n\nUtauTTS source code\n") + url}});
#endif
    documents.append(QVariantMap{{"name", "UtauTTS (MIT)"},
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
#ifdef Q_OS_ANDROID
    const QString androidAddendum =
        readTextResource(":/legal/THIRD_PARTY_NOTICES-ANDROID.txt");
    if (!androidAddendum.isEmpty()) {
        documents.append(QVariantMap{{"name", "Android addendum"},
                                     {"text", androidAddendum}});
    }
#endif
#if defined(Q_OS_ANDROID) || defined(UTAUTTS_WASM)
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
#endif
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
    return documents;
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

}

int main(int argc, char *argv[]) {
    startupTrace("main");
    if (qEnvironmentVariableIsSet("UTAUTTS_QML_PROFILE"))
        QQmlDebuggingEnabler::enableDebugging(true);
    platformConfigureStartupEnvironment();
    QQuickStyle::setStyle(QStringLiteral("UtauTTSStyle"));
    registerMediaTypes();
    registerPlatformSingleton();
    QApplication app(argc, argv);
    platformInitialize();
    FusionStyle::setTouch(Platform::instance()->isTouch());
    PlatformTimerResolution timerResolution;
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
            platformInstallWindowTitleFont(bytes);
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
        qputenv("UTAUTTS_SELF_TEST_DIRECTORY", selfTestSettings->path().toLocal8Bit());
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
    platformSyncWindowChrome(backend.darkMode());
    QObject::connect(&backend, &Backend::themeChanged, &app, [&backend] {
        platformSyncWindowChrome(backend.darkMode());
    });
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
        const QString error = runInterfaceSelfTest(engine.rootObjects().constFirst());
        if (error.isEmpty())
            return 0;
        qCritical().noquote() << "Intonation Lab smoke test:" << error;
        return 1;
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
    QTimer::singleShot(0, &backend, &Backend::reportFailedUpdate);
    return app.exec();
}
