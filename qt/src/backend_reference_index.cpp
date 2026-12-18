#include "backend.h"
#include "backend_internal.h"
#include "platform/platform.h"

#include <QTimer>
#include <QVariantList>

void Backend::refreshReferenceIndexes() {
    callAsync("listReferenceIndexes", {}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            setEngineError(result);
            return;
        }
        m_referenceIndexes = result.value("indexes").toList();
        emit referenceIndexesChanged();
    });
}

void Backend::deleteReferenceIndex(const QString &name) {
    if (m_busy) {
        return;
    }
    setError({});
    callAsync("deleteReferenceIndex", {{"name", name}}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            setEngineError(result);
        } else if (!result.value("deleted").toBool()) {
            setError(tr("参照索引を削除できませんでした"));
        } else {
            refreshReferenceIndexes();
        }
    });
}

void Backend::buildReferenceIndex(const QString &voicebankId, const QString &color) {
    if (m_busy) {
        return;
    }
    if (platformIsWeb()) {
        // Web版は索引を作れない。押しても何も起きないより、理由を出す。
        setError(tr("Web版では参照索引を作成できません"));
        return;
    }
    setError({});
    const bool wasBuilding = m_referenceIndexBuilding;
    m_referenceIndexBuildPending = true;
    if (!m_referenceIndexBuilding) {
        m_referenceIndexBuilding = true;
        m_referenceIndexProgress = 0.0;
    }
    setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("running"));
    if (!wasBuilding)
        emit referenceIndexChanged();
    callAsync("buildReferenceIndex", {{"voicebank_id", voicebankId}, {"color", color}},
              [this, wasBuilding](const QVariantMap &result) {
        if (result.contains("_error")) {
            m_referenceIndexBuildPending = false;
            if (!wasBuilding) {
                m_referenceIndexBuilding = false;
                emit referenceIndexChanged();
            }
            const QString error = setEngineError(result);
            appendLog(tr("参照索引を作成できませんでした: %1").arg(error));
            setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
        } else if (!result.value("started").toBool()) {
            m_referenceIndexBuildPending = false;
            if (!wasBuilding) {
                m_referenceIndexBuilding = false;
                emit referenceIndexChanged();
            }
            const QString error = tr("参照索引の作成を開始できませんでした");
            setError(error);
            appendLog(error);
            setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
        } else {
            startReferenceIndexTracking();
        }
    });
}

void Backend::cancelReferenceIndex(const QString &jobId) {
    if (platformIsWeb())
        return;
    callAsync("cancelReferenceIndex", {{"id", jobId}}, [this](const QVariantMap &result) {
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            appendLog(tr("参照索引の作成を中止できませんでした: %1").arg(error));
        } else if (!result.value("canceled").toBool()) {
            const QString error = tr("参照索引の作成を中止できませんでした");
            setError(error);
            appendLog(error);
        }
        startReferenceIndexTracking();
        refreshReferenceIndexes();
    });
}

void Backend::setLogOperation(const QString &kind, const QString &state) {
    if (m_logOperationKind == kind && m_logOperationState == state)
        return;
    m_logOperationKind = kind;
    m_logOperationState = state;
    emit logOperationChanged();
}

void Backend::startReferenceIndexTracking() {
    if (platformIsWeb())
        return;
    if (!m_referenceIndexTimer) {
        m_referenceIndexTimer = new QTimer(this);
        m_referenceIndexTimer->setInterval(250);
        connect(m_referenceIndexTimer, &QTimer::timeout, this, &Backend::checkReferenceIndexes);
    }
    if (!m_referenceIndexTimer->isActive())
        m_referenceIndexTimer->start();
    checkReferenceIndexes();
}

void Backend::checkReferenceIndexes() {
    if (platformIsWeb() || m_shuttingDown || m_referenceIndexPollInFlight)
        return;
    m_referenceIndexPollInFlight = true;
    callAsync("referenceIndexes", {}, [this](const QVariantMap &result) {
        m_referenceIndexPollInFlight = false;
        if (m_shuttingDown)
            return;
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            if (m_referenceIndexBuildPending && !m_busy) {
                setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("failed"));
                appendLog(tr("参照索引を作成できませんでした: %1").arg(error));
            }
            m_referenceIndexBuildPending = false;
            if (m_referenceIndexBuilding) {
                m_referenceIndexBuilding = false;
                m_referenceIndexProgress = 0.0;
                emit referenceIndexChanged();
            }
            if (m_referenceIndexTimer && !m_busy)
                m_referenceIndexTimer->stop();
            return;
        }
        applyReferenceIndexSnapshot(result);
        if (m_busy || m_referenceIndexBuilding || m_referenceIndexBuildPending) {
            if (m_referenceIndexTimer && !m_referenceIndexTimer->isActive())
                m_referenceIndexTimer->start();
        } else if (m_referenceIndexTimer) {
            m_referenceIndexTimer->stop();
        }
    });
}

void Backend::applyReferenceIndexSnapshot(const QVariantMap &result) {
    const bool building = result.value("building").toBool();
    const double progress = result.value("progress").toDouble();
    const QVariantList jobs = result.value("jobs").toList();
    const bool changed = building != m_referenceIndexBuilding || progress != m_referenceIndexProgress
            || jobs != m_referenceIndexJobs;
    if (changed) {
        m_referenceIndexBuilding = building;
        m_referenceIndexProgress = progress;
        m_referenceIndexJobs = jobs;
    }
    const QString device = result.value("device").toString();
    if (!device.isEmpty() && device != m_synthesisDevice) {
        m_synthesisDevice = device;
        appendLog(tr("使用デバイス: %1").arg(device));
    }
    bool completed = false, canceled = false, failed = false;
    for (const QVariant &value : jobs) {
        const QVariantMap job = value.toMap();
        const QString id = job.value("id").toString();
        const QString state = job.value("state").toString();
        const QString voicebankId = job.value("voicebank_id", job.value("voicebank")).toString();
        QString name = voicebankId;
        for (const QVariant &voice : m_voicebanks) {
            const QVariantMap bank = voice.toMap();
            if (bank.value("id").toString() == voicebankId) {
                name = bank.value("name", voicebankId).toString();
                break;
            }
        }
        if (name.isEmpty())
            name = voicebankId;
        if (state == QStringLiteral("queued") || state == QStringLiteral("building")) {
            m_referenceIndexTrackedJobs.insert(id);
            m_referenceIndexFinishedJobs.remove(id);
            if (!m_busy && (m_logOperationKind != QStringLiteral("referenceIndex")
                    || m_logOperationState != QStringLiteral("running")))
                setLogOperation(QStringLiteral("referenceIndex"), QStringLiteral("running"));
            const QString stage = job.value("stage").toString();
            const int percent = qBound(0, qRound(job.value("progress").toDouble() * 100), 100);
            const QString marker = stage + QStringLiteral(":") + QString::number(percent);
            if (m_referenceIndexLoggedProgress.value(id) != marker) {
                m_referenceIndexLoggedProgress.insert(id, marker);
                QString stageLabel;
                if (stage == QStringLiteral("scan")) stageLabel = tr("走査");
                else if (stage == QStringLiteral("analyze")) stageLabel = tr("解析");
                else if (stage == QStringLiteral("classify")) stageLabel = tr("分類");
                else if (stage == QStringLiteral("babble")) stageLabel = tr("Babble");
                else if (stage == QStringLiteral("encode")) stageLabel = tr("符号化");
                else if (stage == QStringLiteral("write")) stageLabel = tr("書き込み");
                else stageLabel = stage;
                appendLog(stageLabel.isEmpty()
                          ? tr("[%1] 参照索引を作成中: %2%").arg(name).arg(percent)
                          : tr("[%1] 参照索引を作成中 (%2): %3%").arg(name, stageLabel).arg(percent));
            }
            continue;
        }
        if (!m_referenceIndexTrackedJobs.contains(id) || m_referenceIndexFinishedJobs.contains(id)
                || (state != QStringLiteral("ready") && state != QStringLiteral("canceled")
                    && state != QStringLiteral("failed")))
            continue;
        m_referenceIndexFinishedJobs.insert(id);
        m_referenceIndexLoggedProgress.remove(id);
        const QString error = job.value("error").toString();
        emit referenceIndexJobFinished(id, name, state, error);
        if (state == QStringLiteral("ready")) {
            completed = true;
            appendLog(tr("[%1] 参照索引を作成しました").arg(name));
            refreshReferenceIndexes();
        } else if (state == QStringLiteral("canceled")) {
            canceled = true;
            appendLog(tr("[%1] 参照索引の作成を中止しました").arg(name));
            refreshReferenceIndexes();
        } else {
            failed = true;
            const QString message = tr("[%1] 参照索引を作成できませんでした: %2").arg(name, error);
            appendLog(message);
            setError(message);
        }
    }
    if (!building && m_referenceIndexBuildPending) {
        m_referenceIndexBuildPending = false;
        refreshReferenceIndexes();
    }
    if (!m_busy && m_logOperationKind == QStringLiteral("referenceIndex") && !building
            && (failed || canceled || completed || m_logOperationState == QStringLiteral("running"))) {
        setLogOperation(QStringLiteral("referenceIndex"), failed ? QStringLiteral("failed")
                        : canceled ? QStringLiteral("canceled") : QStringLiteral("completed"));
    }
    if (changed)
        emit referenceIndexChanged();
}
