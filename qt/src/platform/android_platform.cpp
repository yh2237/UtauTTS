#include "platform/android_platform.h"

#include <QCoreApplication>
#include <QDebug>
#include <QDir>
#include <QFile>
#include <QJniEnvironment>
#include <QJniObject>
#include <QJsonDocument>
#include <QJsonObject>
#include <QStandardPaths>
#include <QUuid>
#include <QtCore/qcoreapplication_platform.h>
#include <QtCore/qnativeinterface.h>

namespace {
constexpr const char *bridgeClass = "contact/yh/utautts/AndroidBridge";

QJniObject androidContext() {
    return QJniObject(QNativeInterface::QAndroidApplication::context());
}

QString bridgeCallOneString(const char *method) {
    QJniObject context = androidContext();
    if (!context.isValid()) {
        return QStringLiteral("Android context is unavailable");
    }
    return QJniObject::callStaticMethod<QString>(bridgeClass, method,
                                                 "(Landroid/content/Context;)Ljava/lang/String;",
                                                 context.object<jobject>());
}
} // namespace

bool androidPlatformInitialize() {
    static bool initialized = false;
    if (initialized) {
        return true;
    }
    const QString filesDir = bridgeCallOneString("getFilesDir");
    const QString nativeLibraryDir = bridgeCallOneString("getNativeLibraryDir");
    if (filesDir.isEmpty() || filesDir.startsWith(QStringLiteral("AndroidBridge"))
        || nativeLibraryDir.isEmpty() || nativeLibraryDir.startsWith(QStringLiteral("AndroidBridge"))) {
        qWarning().noquote() << "Android platform initialization failed:" << filesDir << nativeLibraryDir;
        return false;
    }
    QDir().mkpath(filesDir);
    qputenv("UTAUTTS_RUNTIME_DIR", nativeLibraryDir.toUtf8());
    initialized = true;
    return true;
}

QString androidResourceRoot() {
    const QString path = bridgeCallOneString("getFilesDir");
    if (!path.isEmpty() && !path.startsWith(QStringLiteral("AndroidBridge"))) {
        QDir().mkpath(path);
        return path;
    }
    const QString fallback = QStandardPaths::writableLocation(QStandardPaths::AppDataLocation);
    QDir().mkpath(fallback);
    return fallback;
}

QString androidNativeLibraryDir() {
    const QString path = bridgeCallOneString("getNativeLibraryDir");
    if (!path.isEmpty() && !path.startsWith(QStringLiteral("AndroidBridge"))) {
        return path;
    }
    return {};
}

bool androidEnsureRuntime(QString *error) {
#ifndef UTAUTTS_ANDROID_RUNTIME_ID
#define UTAUTTS_ANDROID_RUNTIME_ID "dev"
#endif
    QJniObject context = androidContext();
    if (!context.isValid()) {
        if (error) {
            *error = QStringLiteral("Android context is unavailable");
        }
        return false;
    }
    const QString destDir = androidResourceRoot();
    if (destDir.isEmpty()) {
        if (error) {
            *error = QStringLiteral("Android app storage is unavailable");
        }
        return false;
    }
    QJniObject assetName = QJniObject::fromString(QStringLiteral("utautts-runtime.zip"));
    QJniObject dest = QJniObject::fromString(destDir);
    QJniObject runtimeId = QJniObject::fromString(QStringLiteral(UTAUTTS_ANDROID_RUNTIME_ID));
    const QString result = QJniObject::callStaticMethod<QString>(
            bridgeClass, "ensureRuntime",
            "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;",
            context.object<jobject>(), assetName.object<jstring>(), dest.object<jstring>(),
            runtimeId.object<jstring>());
    if (!result.isEmpty()) {
        if (error) {
            *error = result;
        }
        return false;
    }
    return true;
}

bool androidSaveFile(const QString &localPath, const QString &displayName, const QString &mime,
                     QString *location, QString *error, bool showDialog) {
    QJniObject context = androidContext();
    if (!context.isValid()) {
        if (error) {
            *error = QStringLiteral("Android context is unavailable");
        }
        return false;
    }
    QJniObject path = QJniObject::fromString(localPath);
    QJniObject name = QJniObject::fromString(displayName);
    QJniObject type = QJniObject::fromString(mime);
    const QString result = QJniObject::callStaticMethod<QString>(
            bridgeClass, "saveFile",
            "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Z)Ljava/lang/String;",
            context.object<jobject>(), path.object<jstring>(), name.object<jstring>(), type.object<jstring>(),
            static_cast<jboolean>(showDialog));
    const QJsonDocument document = QJsonDocument::fromJson(result.toUtf8());
    if (!document.isObject()) {
        if (error) {
            *error = QStringLiteral("Android save returned an invalid response");
        }
        return false;
    }
    const QJsonObject object = document.object();
    if (!object.value(QStringLiteral("ok")).toBool()) {
        if (error) {
            *error = object.value(QStringLiteral("error")).toString(QStringLiteral("save failed"));
        }
        return false;
    }
    if (location) {
        *location = object.value(QStringLiteral("location")).toString();
    }
    if (error) {
        error->clear();
    }
    return true;
}

bool androidSaveBytes(const QByteArray &data, const QString &displayName, const QString &mime,
                      QString *location, QString *error, bool showDialog) {
    const QString tempPath = QDir(QDir::tempPath()).filePath(
            QStringLiteral("utautts-export-%1").arg(QUuid::createUuid().toString(QUuid::WithoutBraces)));
    QFile file(tempPath);
    if (!file.open(QIODevice::WriteOnly) || file.write(data) != data.size()) {
        if (error) {
            *error = QStringLiteral("cannot write temporary export file");
        }
        return false;
    }
    file.close();
    const bool ok = androidSaveFile(tempPath, displayName, mime, location, error, showDialog);
    QFile::remove(tempPath);
    return ok;
}

bool androidPickFile(const QString &kind, const QString &mime, QString *error) {
    QJniObject context = androidContext();
    if (!context.isValid()) {
        if (error) {
            *error = QStringLiteral("Android context is unavailable");
        }
        return false;
    }
    QJniObject kindObject = QJniObject::fromString(kind);
    QJniObject mimeObject = QJniObject::fromString(mime);
    const QString result = QJniObject::callStaticMethod<QString>(
            bridgeClass, "startPick",
            "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;",
            context.object<jobject>(), kindObject.object<jstring>(), mimeObject.object<jstring>());
    if (!result.isEmpty()) {
        if (error) {
            *error = result;
        }
        return false;
    }
    return true;
}

QString androidTakePickResult() {
    return QJniObject::callStaticMethod<QString>(bridgeClass, "takePickResult", "()Ljava/lang/String;");
}
