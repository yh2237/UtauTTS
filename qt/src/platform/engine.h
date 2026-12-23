#pragma once

#include <QByteArray>
#include <QString>
#include <QStringList>
#include <QVariantMap>
#include <cstdint>
#include <functional>

class QObject;

// デスクトップはGoのC ABI、wasmはJSを呼ぶ。
QVariantMap callNative(uintptr_t handle, const QByteArray &method,
                       const QVariantMap &request = {});

uintptr_t createNative(const QByteArray &config);

void destroyNative(uintptr_t handle);

QString lastNativeError();

// wasmでは外部プロセスを起動できないためfalseを返す。
bool startDetachedProcess(const QString &program, const QStringList &arguments,
                          const QString &workingDirectory, qint64 *pid);

QObject *startChildProcess(QObject *parent, const QString &program, const QStringList &arguments,
                           const QString &workingDirectory,
                           std::function<void(const QByteArray &)> onLine,
                           std::function<void(bool)> onFinished);
void stopChildProcess(QObject *process);
