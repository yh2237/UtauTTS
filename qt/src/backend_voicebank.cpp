#include "backend.h"
#include "backend_internal.h"
#include "platform/host.h"
#include "platform/platform.h"

#include <QCoreApplication>
#include <QDesktopServices>
#include <QDir>
#include <QFile>
#include <QJsonDocument>
#include <QJsonObject>
#include <QUrl>
#include <QVariantList>

#include <memory>

void Backend::reloadVoicebanks() {
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    callAsync("reloadVoicebanks", {}, [this](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            setEngineError(result);
        } else {
            clearPreviewCache();
            m_voicebanks = result.value("voicebanks").toList();
            applyRendererCatalog(result.value(QStringLiteral("renderers")).toMap());
            emit metadataChanged();
        }
    });
}

void Backend::reloadRenderers() {
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    callAsync("reloadRenderers", {}, [this](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            setEngineError(result);
            return;
        }
        clearPreviewCache();
        applyRendererCatalog(result);
        emit metadataChanged();
    });
}
bool Backend::openVoiceDirectory() {
    if (platformPickVoiceDirectory()) {
        return true;
    }
    return openResourceDirectory(QStringLiteral("voice"), tr("音源フォルダを作成できませんでした"),
                                 tr("音源フォルダを開けませんでした"));
}

bool Backend::openToolDirectory(const QString &name) {
    if (name != QStringLiteral("resamplers") && name != QStringLiteral("wavtools"))
        return false;
    return openResourceDirectory(name, tr("%1フォルダを作成できませんでした").arg(name),
                                 tr("%1フォルダを開けませんでした").arg(name));
}

bool Backend::openResourceDirectory(const QString &name, const QString &createError, const QString &openError) {
    if (platformIsWeb()) {
        return false;
    }
    const QDir directory(platformResourceRoot().filePath(name));
    if (!directory.exists() && !QDir().mkpath(directory.absolutePath())) {
        setError(createError);
        return false;
    }
    if (!QDesktopServices::openUrl(QUrl::fromLocalFile(directory.absolutePath()))) {
        setError(openError);
        return false;
    }
    setError({});
    return true;
}
void Backend::startFilePick(const QString &kind) {
    if (m_busy) {
        return;
    }
    QString pickError;
    const FilePickStart start = platformStartFilePick(kind, &pickError);
    if (start == FilePickStart::Unsupported) {
        if (pickError.isEmpty()) {
            pickError = platformIsAndroid() ? tr("ファイルを選択できませんでした")
                    : kind == QStringLiteral("voicebank") ? tr("音源のZIPを選択できませんでした")
                    : tr("プロジェクトを開けませんでした");
        }
        setError(pickError);
        return;
    }
    if (start == FilePickStart::Polling) {
        m_filePickKind = kind;
        if (m_filePickTimer) {
            m_filePickTimer->start();
        }
    }
}

void Backend::pollFilePick() {
    const QString raw = platformTakeFilePickResult();
    if (raw.isEmpty() || raw == QStringLiteral("pending")) {
        return;
    }
    if (m_filePickTimer) {
        m_filePickTimer->stop();
    }
    finishFilePick(raw);
}

void Backend::finishFilePick(const QString &raw) {
    QJsonParseError parseError;
    const QJsonDocument document = QJsonDocument::fromJson(raw.toUtf8(), &parseError);
    if (parseError.error != QJsonParseError::NoError || !document.isObject()) {
        setError(tr("ファイルを選択できませんでした"));
        return;
    }
    const QJsonObject object = document.object();
    if (!object.value(QStringLiteral("ok")).toBool()) {
        if (object.value(QStringLiteral("canceled")).toBool()) {
            return;
        }
        setError(object.value(QStringLiteral("error")).toString(tr("ファイルを選択できませんでした")));
        return;
    }
    const QString path = object.value(QStringLiteral("path")).toString();
    const QString kind = m_filePickKind;
    m_filePickKind.clear();
    if (kind == QStringLiteral("voicebank")) {
        installVoicebankArchives(QVariantList{QUrl::fromLocalFile(path)});
        return;
    }
    if (kind == QStringLiteral("project")) {
        QFile file(path);
        QVariantMap project;
        if (!file.open(QIODevice::ReadOnly)) {
            QFile::remove(path);
            setError(tr("プロジェクトファイルを開けませんでした"));
            return;
        }
        const QByteArray data = file.readAll();
        file.close();
        QFile::remove(path);
        if (!validateProject(data, &project)) {
            appendLog(error());
            return;
        }
        emit projectPicked(project);
    }
}
void Backend::beginAddVoicebanks() {
    startFilePick(QStringLiteral("voicebank"));
}

void Backend::handlePickedVoicebankArchives() {
    QVariantList archives;
    if (platformTakePickedVoicebankArchives(&archives)) {
        installVoicebankArchives(archives);
    }
}

void Backend::installVoicebankArchives(const QVariantList &archives) {
    if (m_busy) {
        return;
    }
    QStringList paths;
    for (const QVariant &value : archives) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        const QString path = url.isLocalFile() ? url.toLocalFile() : value.toString();
        if (!path.isEmpty() && !paths.contains(path)) {
            paths.append(path);
        }
    }
    if (paths.isEmpty()) {
        setError(tr("音源のZIPが選択されていません"));
        return;
    }
    setBusy(true);
    setError({});
    setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("running"));
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    appendLog(tr("音源を追加しています..."));
    auto installed = std::make_shared<QVariantMap>();
    auto completed = std::make_shared<std::function<void(const QVariantMap &)>>(
        [this, paths, installed](const QVariantMap &result) {
            setBusy(false);
            if (platformIsWeb()) {
                for (const QString &path : paths)
                    platformRemoveFile(path);
            } else if (platformIsAndroid()) {
                for (const QString &path : paths) {
                    if (QDir::fromNativeSeparators(path).contains(QStringLiteral("/cache/picked/"))) {
                        QFile::remove(path);
                    }
                }
            }
            if (!installed->isEmpty()) {
                clearPreviewCache();
                m_voicebanks = installed->value("voicebanks").toList();
                emit metadataChanged();
                if (platformIsWeb())
                    refreshMetadataFromWasm();
            }
            if (result.contains("_error")) {
                const QString error = setEngineError(result);
                appendLog(tr("音源を追加できませんでした: %1").arg(error));
                setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("failed"));
                return;
            }
            appendLog(tr("音源を追加しました。"));
            setLogOperation(QStringLiteral("voicebankInstall"), QStringLiteral("completed"));
        });
    auto index = std::make_shared<int>(0);
    auto step = std::make_shared<std::function<void(const QVariantMap &)>>();
    std::weak_ptr<std::function<void(const QVariantMap &)>> weakStep = step;
    *step = [this, paths, index, weakStep, installed, completed](const QVariantMap &previous) {
        if (!previous.contains("_error"))
            *installed = previous;
        if (previous.contains("_error") || *index >= paths.size()) {
            (*completed)(previous);
            return;
        }
        const QString path = paths.at((*index)++);
        auto keepAlive = weakStep.lock();
        callAsync("installVoicebank", QVariantMap{{"zip_path", path}},
                  [keepAlive](const QVariantMap &result) {
                      if (keepAlive)
                          (*keepAlive)(result);
                  });
    };
    (*step)(QVariantMap{});
}
