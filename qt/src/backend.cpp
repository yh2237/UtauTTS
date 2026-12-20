#include "backend.h"
#include "platform/engine.h"
#include "platform/host.h"

#include <QBuffer>
#include <QCoreApplication>
#include <QFile>
#include <QNetworkReply>
#include <QTimer>

#include <private/qzipwriter_p.h>

#include <memory>
#include <utility>

Backend::~Backend() {
    m_shuttingDown = true;
    if (m_referenceIndexTimer) {
        m_referenceIndexTimer->stop();
    }
    if (m_filePickTimer) {
        m_filePickTimer->stop();
    }
    platformSetHostCallbacks({});
    if (m_updateReply) {
        disconnect(m_updateReply, nullptr, this, nullptr);
        m_updateReply->abort();
    }
    if (m_updatePrepare) {
        m_updatePrepare->disconnect();
        stopChildProcess(m_updatePrepare);
    }
    if (m_handle && m_busy) {
        try { call("cancelSynthesis"); } catch (...) { }
    }
#ifndef UTAUTTS_WASM
    m_activeCalls.waitForFinished();
    if (m_initializationTask.isValid()) {
        m_initializationTask.waitForFinished();
    }
    if (!m_handle && m_initializationFuture.isValid()
            && m_initializationFuture.isFinished()) {
        const QVariantMap result = m_initializationFuture.result();
        const uintptr_t handle = static_cast<uintptr_t>(
            result.value(QStringLiteral("_handle")).toULongLong());
        if (handle) {
            try { callNative(handle, "shutdown", {}); } catch (...) { }
            destroyNative(handle);
        }
    }
#endif
    if (m_handle) {
        try { call("shutdown"); } catch (...) { }
        destroyNative(m_handle);
    }
}
bool Backend::showNativeAboutDialog() {
    const QString title = tr("About UtauTTS");
    const QString text = tr(
        "UtauTTS %1\n\n"
        "Developed by yh\n\n"
        "UTAUボイスバンクの原音接続とフレーム選択に、学習ベースのイントネーション調整を用いたTTS"
        ).arg(QCoreApplication::applicationVersion());
    return platformShowMessageBox(title, text, false);
}
void Backend::setBusy(bool value) {
    if (m_busy == value) {
        return;
    }
    m_busy = value;
    emit busyChanged();
}

void Backend::clearError() {
    setError({});
}

void Backend::setError(const QString &value) {
    if (m_error == value) {
        return;
    }
    m_error = value;
    emit errorChanged();
}
