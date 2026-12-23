#include "platform/engine.h"

#include "platform/host.h"
#include "utautts_abi.h"
#include "startuptrace.h"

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

uintptr_t createNative(const QByteArray &config) {
    QString runtimeError;
    startupTrace("platform runtime begin");
    if (!platformEnsureRuntime(&runtimeError)) {
        throw std::runtime_error(runtimeError.isEmpty()
                                         ? "could not extract Android runtime data"
                                         : runtimeError.toStdString());
    }
    startupTrace("platform runtime ready");
    QByteArray configCopy = config;
    startupTrace("native create begin");
    const uintptr_t handle = UtauTTSCreate(configCopy.data());
    startupTrace("native create end");
    if (!handle) {
        const QString message = lastNativeError();
        throw std::runtime_error(message.isEmpty()
                                         ? "could not initialize the native backend"
                                         : message.toStdString());
    }
    return handle;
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

QObject *startChildProcess(QObject *parent, const QString &program, const QStringList &arguments,
                           const QString &workingDirectory,
                           std::function<void(const QByteArray &)> onLine,
                           std::function<void(bool)> onFinished) {
    auto *process = new QProcess(parent);
    process->setProgram(program);
    process->setArguments(arguments);
    process->setWorkingDirectory(workingDirectory);
    process->setStandardErrorFile(QProcess::nullDevice());
    const auto readLines = [process, onLine] {
        while (process->canReadLine())
            onLine(process->readLine().trimmed());
    };
    QObject::connect(process, &QProcess::readyReadStandardOutput, process, readLines);
    QObject::connect(process, &QProcess::finished, process,
                     [process, readLines, onFinished](int exitCode, QProcess::ExitStatus status) {
        readLines();
        process->deleteLater();
        onFinished(status == QProcess::NormalExit && exitCode == 0);
    });
    process->start();
    if (!process->waitForStarted(5000)) {
        delete process;
        return nullptr;
    }
    return process;
}

void stopChildProcess(QObject *process) {
    if (auto *child = qobject_cast<QProcess *>(process))
        child->kill();
}