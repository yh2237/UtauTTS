#pragma once

#include <QByteArray>
#include <QString>

bool androidPlatformUsed();
bool androidPlatformInitialize();
QString androidResourceRoot();
QString androidNativeLibraryDir();

bool androidEnsureRuntime(QString *error);

bool androidSaveFile(const QString &localPath, const QString &displayName, const QString &mime,
                     QString *location, QString *error, bool showDialog = true);
bool androidSaveBytes(const QByteArray &data, const QString &displayName, const QString &mime,
                      QString *location, QString *error, bool showDialog = true);

bool androidPickFile(const QString &kind, const QString &mime, QString *error);
QString androidTakePickResult();
