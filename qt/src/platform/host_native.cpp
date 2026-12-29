#include "platform/host.h"

#include "platform/android_platform.h"

#include <QFile>
#include <QFileInfo>
#include <QLibrary>
#include <QUrl>

#ifdef Q_OS_WIN
#include <windows.h>
#elif !defined(Q_OS_ANDROID)
#include <QMessageBox>
#endif

#ifdef Q_OS_WIN
namespace {
using TimePeriodFn = unsigned int(__stdcall *)(unsigned int);
TimePeriodFn g_endPeriod = nullptr;
bool g_timerActive = false;
} // namespace
#endif

PlatformTimerResolution::PlatformTimerResolution() {
#ifdef Q_OS_WIN
    if (auto *beginPeriod = reinterpret_cast<TimePeriodFn>(
                QLibrary::resolve(QStringLiteral("winmm"), "timeBeginPeriod"))) {
        g_endPeriod = reinterpret_cast<TimePeriodFn>(
                QLibrary::resolve(QStringLiteral("winmm"), "timeEndPeriod"));
        g_timerActive = (beginPeriod(1) == 0);
    }
#endif
}

PlatformTimerResolution::~PlatformTimerResolution() {
#ifdef Q_OS_WIN
    if (g_timerActive && g_endPeriod)
        g_endPeriod(1);
#endif
}

bool platformInitialize() {
#ifdef Q_OS_ANDROID
    return androidPlatformInitialize();
#else
    return true;
#endif
}

bool platformEnsureRuntime(QString *error) {
#ifdef Q_OS_ANDROID
    return androidEnsureRuntime(error);
#else
    Q_UNUSED(error);
    return true;
#endif
}

bool platformShowMessageBox(const QString &title, const QString &text, bool warning) {
#ifdef Q_OS_WIN
    MessageBoxW(GetActiveWindow(),
                reinterpret_cast<LPCWSTR>(text.utf16()),
                reinterpret_cast<LPCWSTR>(title.utf16()),
                MB_OK | (warning ? MB_ICONWARNING : MB_ICONINFORMATION));
    return true;
#elif defined(Q_OS_ANDROID)
    Q_UNUSED(title);
    Q_UNUSED(text);
    Q_UNUSED(warning);
    return false;
#else
    if (warning)
        QMessageBox::warning(nullptr, title, text);
    else
        QMessageBox::information(nullptr, title, text);
    return true;
#endif
}

void platformSyncWindowChrome(bool) {}

void platformInstallWindowTitleFont(const QByteArray &) {}

bool platformFileExists(const QString &path) {
    return QFileInfo::exists(path);
}

void platformRemoveFile(const QString &path) {
    QFile::remove(path);
}

QByteArray platformReadFile(const QString &path) {
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly)) {
        return {};
    }
    return file.readAll();
}

QString platformFileUrl(const QString &path) {
    return QUrl::fromLocalFile(path).toString();
}

void platformDownloadBytes(const QString &, const QByteArray &) {}

void platformClearAutosave() {}

void platformSetHostCallbacks(HostCallbacks) {}

void platformStartAutosave(QObject *) {}

bool platformUsesAsyncMode() {
    return false;
}

bool platformHasAsyncCall() {
    return false;
}

void platformStartAsyncCall(const QByteArray &, const QByteArray &, qulonglong) {}

bool platformTakePendingCall(qulonglong *, QString *) {
    return false;
}

bool platformPickVoiceDirectory() {
    return false;
}

FilePickStart platformStartFilePick(const QString &kind, QString *error) {
#ifdef Q_OS_ANDROID
    if (androidPickFile(kind, QString(), error)) {
        return FilePickStart::Polling;
    }
    return FilePickStart::Unsupported;
#else
    Q_UNUSED(kind);
    Q_UNUSED(error);
    return FilePickStart::Unsupported;
#endif
}

QString platformTakeFilePickResult() {
#ifdef Q_OS_ANDROID
    return androidTakePickResult();
#else
    return {};
#endif
}

bool platformTakePickedVoicebankArchives(QVariantList *) {
    return false;
}

QByteArray platformReadPickedProject() {
    return {};
}

bool platformSaveFile(const QString &localPath, const QString &displayName, const QString &mime,
                      QString *location, QString *error, bool showDialog) {
#ifdef Q_OS_ANDROID
    return androidSaveFile(localPath, displayName, mime, location, error, showDialog);
#else
    Q_UNUSED(localPath);
    Q_UNUSED(displayName);
    Q_UNUSED(mime);
    Q_UNUSED(location);
    Q_UNUSED(showDialog);
    if (error) {
        *error = QStringLiteral("Android platform is unavailable");
    }
    return false;
#endif
}

bool platformSaveBytes(const QByteArray &data, const QString &displayName, const QString &mime,
                       QString *location, QString *error, bool showDialog) {
#ifdef Q_OS_ANDROID
    return androidSaveBytes(data, displayName, mime, location, error, showDialog);
#else
    Q_UNUSED(data);
    Q_UNUSED(displayName);
    Q_UNUSED(mime);
    Q_UNUSED(location);
    Q_UNUSED(showDialog);
    if (error) {
        *error = QStringLiteral("Android platform is unavailable");
    }
    return false;
#endif
}
