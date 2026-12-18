#pragma once

#include <QByteArray>
#include <QString>
#include <QVariantList>
#include <functional>

class QObject;

struct HostCallbacks {
    std::function<void()> refreshMetadata;
    std::function<void()> projectPicked;
    std::function<void()> voicebankArchivesPicked;
    std::function<void()> callCompleted;
};

enum class FilePickStart {
    Unsupported,
    Polling,
    Callback,
};

class PlatformTimerResolution {
public:
    PlatformTimerResolution();
    ~PlatformTimerResolution();
    PlatformTimerResolution(const PlatformTimerResolution &) = delete;
    PlatformTimerResolution &operator=(const PlatformTimerResolution &) = delete;
};

bool platformInitialize();
bool platformEnsureRuntime(QString *error);
bool platformShowMessageBox(const QString &title, const QString &text, bool warning);
void platformSyncWindowChrome(bool dark);
void platformInstallWindowTitleFont(const QByteArray &data);

bool platformFileExists(const QString &path);
void platformRemoveFile(const QString &path);
QByteArray platformReadFile(const QString &path);
QString platformFileUrl(const QString &path);
void platformDownloadBytes(const QString &fileName, const QByteArray &data);
void platformClearAutosave();
void platformSetHostCallbacks(HostCallbacks callbacks);
void platformStartAutosave(QObject *parent);
bool platformUsesAsyncMode();
bool platformHasAsyncCall();
void platformStartAsyncCall(const QByteArray &method, const QByteArray &requestJSON, qulonglong id);
bool platformTakePendingCall(qulonglong *id, QString *json);

bool platformPickVoiceDirectory();
FilePickStart platformStartFilePick(const QString &kind, QString *error);
QString platformTakeFilePickResult();
bool platformTakePickedVoicebankArchives(QVariantList *archives);
QByteArray platformReadPickedProject();
bool platformSaveFile(const QString &localPath, const QString &displayName, const QString &mime,
                      QString *location, QString *error, bool showDialog = true);
bool platformSaveBytes(const QByteArray &data, const QString &displayName, const QString &mime,
                       QString *location, QString *error, bool showDialog = true);
