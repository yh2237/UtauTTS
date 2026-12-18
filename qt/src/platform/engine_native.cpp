#include "platform/engine.h"

#include "utautts_abi.h"
#include "startuptrace.h"
#include "platform/android_platform.h"

#include <QJsonDocument>
#include <QProcess>
#include <QJsonObject>
#include <QJsonParseError>
#include <QJsonValue>
#include <QString>
#include <memory>
#include <stdexcept>

QVariantMap callNative(uintptr_t handle, const QByteArray &method,
                       const QVariantMap &request) {
    if (!handle) {
        throw std::runtime_error("native backend is not initialized");
    }
    QByteArray methodCopy = method;
    QByteArray requestJSON = QJsonDocument::fromVariant(request).toJson(QJsonDocument::Compact);
    std::unique_ptr<char, decltype(&UtauTTSFree)> response(
        UtauTTSCall(handle, methodCopy.data(), requestJSON.data()), &UtauTTSFree);
    if (!response) {
        throw std::runtime_error("native backend returned no response");
    }
    QJsonParseError parseError;
    const QJsonDocument document = QJsonDocument::fromJson(response.get(), &parseError);
    if (parseError.error != QJsonParseError::NoError || !document.isObject()) {
        throw std::runtime_error("native backend returned invalid JSON");
    }
    const QJsonObject object = document.object();
    if (!object.value("ok").toBool()) {
        throw std::runtime_error(object.value("error").toString().toStdString());
    }
    const QJsonValue result = object.value("result");
    if (!result.isObject()) {
        throw std::runtime_error("native backend returned no result");
    }
    return result.toObject().toVariantMap();
}

QVariantMap initializeNative(const QByteArray &encoded,
                             const std::function<void(int)> &progress) {
#ifdef Q_OS_ANDROID
    QString runtimeError;
    startupTrace("android runtime begin");
    if (!androidEnsureRuntime(&runtimeError)) {
        return {{"_error", runtimeError.isEmpty()
                                      ? QStringLiteral("could not extract Android runtime data")
                                      : runtimeError}};
    }
    startupTrace("android runtime ready");
#endif
    QByteArray config = encoded;
    startupTrace("native create begin");
    const uintptr_t handle = UtauTTSCreate(config.data());
    startupTrace("native create end");
    if (!handle) {
        std::unique_ptr<char, decltype(&UtauTTSFree)> detail(
            UtauTTSLastError(), &UtauTTSFree);
        const QString message = detail ? QString::fromUtf8(detail.get()) : QString();
        return {{"_error", message.isEmpty()
                              ? QStringLiteral("could not initialize the native backend")
                              : message}};
    }
    try {
        if (progress) {
            progress(0);
        }
        const QVariantMap voices = callNative(handle, "voicebanks");
        startupTrace("native voicebanks");
        if (progress) {
            progress(1);
        }
        const QVariantMap models = callNative(handle, "models");
        startupTrace("native models");
        if (progress) {
            progress(2);
        }
        const QVariantMap settings = callNative(handle, "settings");
        const QVariantMap providers = callNative(handle, "referenceProviders");
        const QVariantMap renderers = callNative(handle, "renderers");
        startupTrace("native settings and providers");
        return {
            {"_handle", QVariant::fromValue<qulonglong>(static_cast<qulonglong>(handle))},
            {"voicebanks", voices.value("voicebanks")},
            {"models", models.value("models")},
            {"settings", settings.value("settings")},
            {"problems", settings.value("problems")},
            {"reference_providers", providers.value("reference_providers")},
            {"renderers", renderers},
        };
    } catch (const std::exception &exception) {
        UtauTTSDestroy(handle);
        return {{"_error", QString::fromUtf8(exception.what())}};
    }
}

void destroyNative(uintptr_t handle) {
    if (handle) {
        UtauTTSDestroy(handle);
    }
}

QString lastNativeError() {
    std::unique_ptr<char, decltype(&UtauTTSFree)> detail(UtauTTSLastError(), &UtauTTSFree);
    return detail ? QString::fromUtf8(detail.get()) : QString();
}
bool startDetachedProcess(const QString &program, const QStringList &arguments,
                          const QString &workingDirectory, qint64 *pid) {
    return QProcess::startDetached(program, arguments, workingDirectory, pid);
}