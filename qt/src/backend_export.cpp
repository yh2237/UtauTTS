#include "backend.h"
#include "backend_internal.h"
#include "platform/engine.h"
#include "platform/host.h"
#include "platform/platform.h"

#include <QBuffer>
#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDateTime>
#include <QDir>
#include <QDrag>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocale>
#include <QMimeData>
#include <QRegularExpression>
#include <QSaveFile>
#include <QSettings>
#include <QSysInfo>
#include <QUrl>
#include <QVariantList>
#include <QVariantMap>

#include <private/qzipwriter_p.h>

#include <stdexcept>

constexpr int projectFormatVersion = 10;

static bool writeJSONFile(const QString &path, const QVariantMap &value, QString *error) {
    const QJsonDocument document = QJsonDocument::fromVariant(value);
    if (!document.isObject()) {
        if (error)
            *error = QStringLiteral("invalid JSON object");
        return false;
    }
    QDir().mkpath(QFileInfo(path).absolutePath());
    const QByteArray data = document.toJson(QJsonDocument::Indented);
    QSaveFile target(path);
    if (!target.open(QIODevice::WriteOnly) || target.write(data) != data.size() || !target.commit()) {
        if (error)
            *error = target.errorString();
        target.cancelWriting();
        return false;
    }
    return true;
}
QString Backend::localFileUrl(const QString &path) const {
    if (path.isEmpty()) {
        return QString();
    }
    return platformFileUrl(path);
}

QString Backend::localFilePath(const QUrl &url) const {
    if (!url.isLocalFile()) {
        return QString();
    }
    const QString path = url.toLocalFile();
    if (path.isEmpty()) {
        return QString();
    }
    return QDir::toNativeSeparators(QDir::cleanPath(path));
}
bool Backend::savePreviewAndroid(const QUrl &destination, bool withSidecars) {
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
    if (m_previewPath.isEmpty()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QString name = destination.fileName();
    if (name.isEmpty()) {
        name = QStringLiteral("utautts.wav");
    }
    QString location;
    QString saveError;
    if (!platformSaveFile(m_previewPath, name, QStringLiteral("audio/wav"),
                          &location, &saveError, true)) {
        setError(saveError.isEmpty() ? tr("WAVを保存できませんでした") : saveError);
        return false;
    }
    if (writeText || writeLab) {
        const bool temporarySidecars = !(destination.isLocalFile() && !destination.toLocalFile().isEmpty());
        QString sidecarPath = temporarySidecars
                ? QDir(platformDocumentsDirectory()).filePath(name)
                : destination.toLocalFile();
        QDir().mkpath(QFileInfo(sidecarPath).absolutePath());
        try {
            call("writeSidecars", QVariantMap{
                {"wav_path", sidecarPath},
                {"text", m_previewText},
                {"lab", m_previewLab},
                {"encoding", m_exportTextEncoding},
                {"write_text", writeText},
                {"write_lab", writeLab},
            });
        } catch (const std::exception &exception) {
            setError(tr("付随するTXT／LABファイルを保存できませんでした: %1")
                         .arg(QString::fromUtf8(exception.what())));
            return false;
        }
        const QFileInfo sidecarInfo(sidecarPath);
        const QString sidecarBase = sidecarInfo.dir().filePath(sidecarInfo.completeBaseName());
        const int nameDot = name.lastIndexOf('.');
        const QString nameBase = nameDot > 0 ? name.left(nameDot) : name;
        if (writeText && QFileInfo::exists(sidecarBase + QStringLiteral(".txt"))) {
            QString ignoredLocation, ignoredError;
            const QString path = sidecarBase + QStringLiteral(".txt");
            const bool saved = platformSaveFile(path, nameBase + QStringLiteral(".txt"),
                                                QStringLiteral("text/plain"), &ignoredLocation,
                                                &ignoredError, false);
            if (temporarySidecars)
                QFile::remove(path);
            if (!saved) {
                setError(ignoredError);
                return false;
            }
        }
        if (writeLab && QFileInfo::exists(sidecarBase + QStringLiteral(".lab"))) {
            QString ignoredLocation, ignoredError;
            const QString path = sidecarBase + QStringLiteral(".lab");
            const bool saved = platformSaveFile(path, nameBase + QStringLiteral(".lab"),
                                                QStringLiteral("text/plain"), &ignoredLocation,
                                                &ignoredError, false);
            if (temporarySidecars)
                QFile::remove(path);
            if (!saved) {
                setError(ignoredError);
                return false;
            }
        }
    }
    setError({});
    return true;
}

bool Backend::savePreview(const QUrl &destination, bool withSidecars) {
    if (platformIsAndroid()) {
        return savePreviewAndroid(destination, withSidecars);
    }
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
    if (platformIsWeb()) {
        if (m_previewPath.isEmpty()) {
            setError(tr("保存できるプレビュー音声がありません"));
            return false;
        }
        QString name = destination.fileName();
        if (name.isEmpty())
            name = QStringLiteral("utautts.wav");
        {
            const QByteArray data = platformReadFile(m_previewPath);
            if (data.isEmpty()) {
                setError(tr("プレビューWAVを読み込めませんでした"));
                return false;
            }
            platformDownloadBytes(name, data);
        }
        if (writeText || writeLab) {
            const QString sidecarBase = m_previewPath.left(m_previewPath.lastIndexOf('.'));
            const QString downloadBase = name.left(name.lastIndexOf('.'));
            callAsync("writeSidecars", QVariantMap{
                {"wav_path", m_previewPath},
                {"text", m_previewText},
                {"lab", m_previewLab},
                {"encoding", m_exportTextEncoding},
                {"write_text", writeText},
                {"write_lab", writeLab},
            }, [writeText, writeLab, sidecarBase, downloadBase](const QVariantMap &result) {
                if (result.contains("_error"))
                    return;
                if (writeText) {
                    const QByteArray text = platformReadFile(sidecarBase + QStringLiteral(".txt"));
                    if (!text.isEmpty())
                        platformDownloadBytes(downloadBase + QStringLiteral(".txt"), text);
                }
                if (writeLab) {
                    const QByteArray lab = platformReadFile(sidecarBase + QStringLiteral(".lab"));
                    if (!lab.isEmpty())
                        platformDownloadBytes(downloadBase + QStringLiteral(".lab"), lab);
                }
            });
        }
        setError({});
        return true;
    }
    if (m_previewPath.isEmpty() || !destination.isLocalFile()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QFile source(m_previewPath);
    QSaveFile target(destination.toLocalFile());
    if (!source.open(QIODevice::ReadOnly) || !target.open(QIODevice::WriteOnly)) {
        setError(tr("WAVの保存先を開けませんでした"));
        return false;
    }
    constexpr qint64 chunkSize = 1024 * 1024;
    while (!source.atEnd()) {
        const QByteArray chunk = source.read(chunkSize);
        if (chunk.isEmpty() && source.error() != QFileDevice::NoError) {
            target.cancelWriting();
            setError(tr("プレビューWAVを読み込めませんでした"));
            return false;
        }
        if (target.write(chunk) != chunk.size()) {
            target.cancelWriting();
            setError(tr("WAVを保存できませんでした"));
            return false;
        }
    }
    if (!target.commit()) {
        setError(tr("WAVを保存できませんでした"));
        return false;
    }
    if (writeText || writeLab) {
        try {
            call("writeSidecars", QVariantMap{
                {"wav_path", destination.toLocalFile()},
                {"text", m_previewText},
                {"lab", m_previewLab},
                {"encoding", m_exportTextEncoding},
                {"write_text", writeText},
                {"write_lab", writeLab},
            });
        } catch (const std::exception &exception) {
            setError(tr("付随するTXT／LABファイルを保存できませんでした: %1")
                         .arg(QString::fromUtf8(exception.what())));
            return false;
        }
    }
    setError({});
    return true;
}
bool Backend::beginBatchArchive(const QString &fileName) {
    if (!platformIsAndroid() && !platformIsWeb())
        return false;
    cancelBatchArchive();
    m_batchArchiveName = fileName.trimmed();
    if (m_batchArchiveName.isEmpty())
        m_batchArchiveName = QStringLiteral("utautts-wav.zip");
    m_batchArchiveBuffer = std::make_unique<QBuffer>();
    if (!m_batchArchiveBuffer->open(QIODevice::WriteOnly)) {
        cancelBatchArchive();
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    m_batchArchiveWriter = std::make_unique<QZipWriter>(m_batchArchiveBuffer.get());
    m_batchArchiveWriter->setCompressionPolicy(QZipWriter::AutoCompress);
    setError({});
    return true;
}

bool Backend::addPreviewToBatchArchive(const QString &fileName, bool withSidecars) {
    if (!platformIsAndroid() && !platformIsWeb())
        return false;
    if (!m_batchArchiveWriter) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    if (m_previewPath.isEmpty()) {
        setError(tr("保存できるプレビュー音声がありません"));
        return false;
    }
    QString name = fileName.trimmed();
    if (name.isEmpty())
        name = QStringLiteral("utautts.wav");
    const QByteArray data = platformReadFile(m_previewPath);
    if (data.isEmpty()) {
        setError(tr("プレビューWAVを読み込めませんでした"));
        return false;
    }
    m_batchArchiveWriter->addFile(name, data);
    if (m_batchArchiveWriter->status() != QZipWriter::NoError) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    const bool writeText = withSidecars || m_exportTextWithWav;
    const bool writeLab = withSidecars || m_exportLabWithWav;
    if (!writeText && !writeLab)
        return true;
    // 付随ファイルはGo側で文字コードを変換して書くため、書き終わりを待ってから読む。
    const QString sidecarBase = m_previewPath.left(m_previewPath.lastIndexOf('.'));
    const QString downloadBase = name.left(name.lastIndexOf('.'));
    const quint64 generation = m_batchArchiveGeneration;
    ++m_batchArchivePending;
    callAsync("writeSidecars", QVariantMap{
        {"wav_path", m_previewPath},
        {"text", m_previewText},
        {"lab", m_previewLab},
        {"encoding", m_exportTextEncoding},
        {"write_text", writeText},
        {"write_lab", writeLab},
    }, [this, generation, writeText, writeLab, sidecarBase, downloadBase](const QVariantMap &result) {
        if (generation != m_batchArchiveGeneration)
            return;
        if (!result.contains("_error") && m_batchArchiveWriter) {
            if (writeText) {
                const QByteArray text = platformReadFile(sidecarBase + QStringLiteral(".txt"));
                if (!text.isEmpty())
                    m_batchArchiveWriter->addFile(downloadBase + QStringLiteral(".txt"), text);
            }
            if (writeLab) {
                const QByteArray lab = platformReadFile(sidecarBase + QStringLiteral(".lab"));
                if (!lab.isEmpty())
                    m_batchArchiveWriter->addFile(downloadBase + QStringLiteral(".lab"), lab);
            }
        }
        --m_batchArchivePending;
        if (m_batchArchiveFinishRequested && m_batchArchivePending == 0)
            finishBatchArchive();
    });
    return true;
}

bool Backend::finishBatchArchive() {
    if (!platformIsAndroid() && !platformIsWeb())
        return false;
    if (!m_batchArchiveWriter)
        return false;
    // 付随ファイルの書き込みが残っていれば、終わってから保存する。
    if (m_batchArchivePending > 0) {
        m_batchArchiveFinishRequested = true;
        return true;
    }
    m_batchArchiveWriter->close();
    const bool written = m_batchArchiveWriter->status() == QZipWriter::NoError;
    m_batchArchiveWriter.reset();
    const QByteArray data = m_batchArchiveBuffer ? m_batchArchiveBuffer->data() : QByteArray();
    m_batchArchiveBuffer.reset();
    if (!written || data.isEmpty()) {
        setError(tr("書き出し用のZIPを作成できませんでした"));
        return false;
    }
    if (platformIsAndroid()) {
        QString location;
        QString saveError;
        if (!platformSaveBytes(data, m_batchArchiveName, QStringLiteral("application/zip"),
                               &location, &saveError, true)) {
            setError(saveError.isEmpty() ? tr("書き出し用のZIPを作成できませんでした") : saveError);
            return false;
        }
        setError({});
        return true;
    }
    platformDownloadBytes(m_batchArchiveName, data);
    setError({});
    return true;
}

void Backend::cancelBatchArchive() {
    ++m_batchArchiveGeneration;
    m_batchArchivePending = 0;
    m_batchArchiveFinishRequested = false;
    m_batchArchiveWriter.reset();
    m_batchArchiveBuffer.reset();
    m_batchArchiveName.clear();
}
bool Backend::startFileDrag(const QVariantList &files) {
    QList<QUrl> urls;
    urls.reserve(files.size());
    for (const QVariant &value : files) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        if (!url.isLocalFile() || url.toLocalFile().isEmpty() || !QFileInfo::exists(url.toLocalFile())) {
            setError(tr("ドラッグするWAVファイルが見つかりません"));
            return false;
        }
        urls.append(QUrl::fromLocalFile(QFileInfo(url.toLocalFile()).absoluteFilePath()));
    }
    if (urls.isEmpty()) {
        setError(tr("ドラッグするWAVファイルがありません"));
        return false;
    }

    auto *mimeData = new QMimeData;
    mimeData->setUrls(urls);
    auto *drag = new QDrag(this);
    drag->setMimeData(mimeData);
    drag->exec(Qt::CopyAction);
    drag->deleteLater();
    setError({});
    return true;
}

QUrl Backend::writeDragExo(const QUrl &directory, const QVariantList &files, int frameRate) {
    if (!directory.isLocalFile() || files.isEmpty()) {
        setError(tr("ドラッグ用のexoファイルを作成できません"));
        return {};
    }
    QStringList paths;
    paths.reserve(files.size());
    for (const QVariant &value : files) {
        const QUrl url = value.canConvert<QUrl>() ? value.toUrl() : QUrl(value.toString());
        if (!url.isLocalFile() || url.toLocalFile().isEmpty() || !QFileInfo::exists(url.toLocalFile())) {
            setError(tr("ドラッグするWAVファイルが見つかりません"));
            return {};
        }
        paths.append(QFileInfo(url.toLocalFile()).absoluteFilePath());
    }
    const int boundedFrameRate = qBound(1, frameRate, 240);
    const QString exoPath = QDir(directory.toLocalFile()).filePath(QStringLiteral("utautts.exo"));
    const QVariantMap request{{"output_path", QDir::toNativeSeparators(exoPath)}, {"files", paths}, {"frame_rate", boundedFrameRate}};
    try {
        call("writeExo", request);
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
        return {};
    }
    setError({});
    return QUrl::fromLocalFile(exoPath);
}
QUrl Backend::defaultSaveFile(const QString &fileName) const {
    const QFileInfo fileInfo(fileName);
    if (fileName.isEmpty() || fileInfo.fileName() != fileName) {
        return {};
    }
    const QString directoryPath = platformDocumentsDirectory();
    if (platformIsAndroid())
        QDir().mkpath(directoryPath);
    return QUrl::fromLocalFile(QDir(directoryPath).filePath(fileName));
}

QUrl Backend::fileInDirectory(const QUrl &directory, const QString &fileName) const {
    const QFileInfo fileInfo(fileName);
    if (!directory.isLocalFile() || fileName.isEmpty() || fileInfo.fileName() != fileName) {
        return {};
    }
    return QUrl::fromLocalFile(QDir(directory.toLocalFile()).filePath(fileName));
}

// skipは、同じ一括書き出しで先に使った同名の数。上書きするときも、その数だけ番号を進める。
QUrl Backend::exportFile(const QString &directory, const QString &fileName, int skip) const {
    const QFileInfo fileInfo(fileName);
    const QDir dir(directory);
    if (directory.trimmed().isEmpty() || fileName.isEmpty() || fileInfo.fileName() != fileName
            || (!dir.exists() && !QDir().mkpath(directory)))
        return {};
    const QString base = fileInfo.completeBaseName();
    for (int number = qMax(1, skip + 1); number < 10000; ++number) {
        const QString name = number == 1 ? base : QStringLiteral("%1 (%2)").arg(base).arg(number);
        bool used = false;
        for (const QString &suffix : {QStringLiteral(".wav"), QStringLiteral(".lab"), QStringLiteral(".txt")})
            used = used || (!m_exportOverwrite && QFileInfo::exists(dir.filePath(name + suffix)));
        if (!used)
            return QUrl::fromLocalFile(dir.filePath(name + QStringLiteral(".wav")));
    }
    return {};
}
bool Backend::saveProject(const QUrl &destination, const QVariantMap &project) {
    if (platformIsWeb()) {
        const QJsonDocument document = QJsonDocument::fromVariant(project);
        if (!document.isObject()) {
            setError(tr("プロジェクトのデータが無効です"));
            return false;
        }
        QString name = destination.fileName();
        if (name.isEmpty())
            name = QStringLiteral("untitled.utautts");
        platformDownloadBytes(name, document.toJson(QJsonDocument::Indented));
        // 保存できたので、再読み込み時の復元提案は出さない。
        platformClearAutosave();
        setError({});
        return true;
    }
    if (!destination.isLocalFile()) {
        setError(tr("プロジェクトの保存先が無効です"));
        return false;
    }
    const QJsonDocument document = QJsonDocument::fromVariant(project);
    if (!document.isObject()) {
        setError(tr("プロジェクトのデータが無効です"));
        return false;
    }
    const QByteArray data = document.toJson(QJsonDocument::Indented);
    QSaveFile target(destination.toLocalFile());
    if (!target.open(QIODevice::WriteOnly) || target.write(data) != data.size() || !target.commit()) {
        target.cancelWriting();
        setError(tr("プロジェクトを保存できませんでした"));
        return false;
    }
    setError({});
    return true;
}

void Backend::exportUstx(const QUrl &destination, const QVariantMap &project, const QVariantList &requests) {
    if (!destination.isLocalFile()) {
        emit ustxExportFinished(false, tr("USTXの保存先が無効です"));
        return;
    }
    if (m_busy) {
        return;
    }
    setBusy(true);
    setError({});
    const QString outputPath = QDir::toNativeSeparators(destination.toLocalFile());
    const QVariantMap request{{"output_path", outputPath}, {"project", project}, {"requests", requests}};
    callAsync("exportUstx", request, [this, outputPath](const QVariantMap &result) {
        setBusy(false);
        if (result.contains("_error")) {
            const QString error = setEngineError(result);
            emit ustxExportFinished(false, error);
        } else {
            if (platformIsWeb()) {
                const QByteArray data = platformReadFile(outputPath);
                if (!data.isEmpty())
                    platformDownloadBytes(QFileInfo(outputPath).fileName(), data);
            }
            emit ustxExportFinished(true, outputPath);
        }
    });
}

bool Backend::validateProject(const QByteArray &data, QVariantMap *project) {
    QJsonParseError parseError;
    const QJsonDocument document = QJsonDocument::fromJson(data, &parseError);
    if (parseError.error != QJsonParseError::NoError || !document.isObject()) {
        setError(tr("プロジェクトファイルの形式が正しくありません"));
        return false;
    }
    const QVariantMap parsed = document.toVariant().toMap();
    if (parsed.value("format").toString() != "utautts-project"
            || parsed.value("format_version").toInt() < 1 || !parsed.contains("utterances")) {
        setError(tr("対応していないプロジェクト形式です"));
        return false;
    }
    // 新しい版で増えた項目を落として保存し直さないよう、読めない版は開かない。
    if (parsed.value("format_version").toInt() > projectFormatVersion) {
        setError(tr("このファイルは新しい版のUtauTTSで作成されています"));
        return false;
    }
    *project = parsed;
    setError({});
    return true;
}

QVariantMap Backend::loadProject(const QUrl &source) {
    if (!source.isLocalFile()) {
        setError(tr("プロジェクトファイルが無効です"));
        return {{"_error", error()}};
    }
    QFile file(source.toLocalFile());
    if (!file.open(QIODevice::ReadOnly)) {
        setError(tr("プロジェクトファイルを開けませんでした"));
        return {{"_error", error()}};
    }
    QVariantMap project;
    if (!validateProject(file.readAll(), &project))
        return {{"_error", error()}};
    return project;
}

void Backend::beginOpenProject() {
    startFilePick(QStringLiteral("project"));
}

void Backend::handlePickedProject() {
    if (!platformIsWeb())
        return;
    const QByteArray data = platformReadPickedProject();
    QVariantMap project;
    if (!validateProject(data, &project)) {
        // 理由はvalidateProjectが設定済み。ログにも残して、開けなかったことを分かるようにする。
        appendLog(error());
        return;
    }
    emit projectPicked(project);
}
bool Backend::exportDiagnosticReport(const QUrl &destination, const QVariantMap &context) {
    if (!destination.isLocalFile()) {
        setError(tr("診断情報の保存先が無効です"));
        return false;
    }

    QVariantList voicebanks;
    for (const QVariant &value : m_voicebanks) {
        const QVariantMap source = value.toMap();
        voicebanks.append(QVariantMap{
            {"id", source.value("id")},
            {"name", source.value("name")},
            {"alias_counts", source.value("alias_counts")},
            {"vcv_contexts", source.value("vcv_contexts")},
            {"vc_contexts", source.value("vc_contexts")},
            {"has_vc", source.value("has_vc")},
            {"has_initial_vcv", source.value("has_initial_vcv")},
            {"has_n_context_vcv", source.value("has_n_context_vcv")},
        });
    }

    QVariantList models;
    for (const QVariant &value : m_models) {
        const QVariantMap source = value.toMap();
        models.append(QVariantMap{
            {"id", source.value("id")},
            {"display_name", source.value("display_name")},
            {"description", source.value("description")},
            {"language", source.value("language")},
            {"version", source.value("version")},
            {"format", source.value("format")},
            {"license", source.value("license")},
        });
    }

    const QString homePath = QDir::toNativeSeparators(QDir::homePath());
    const QString applicationPath = QDir::toNativeSeparators(platformResourceRoot().absolutePath());
    QStringList logs;
    // 見出しは翻訳されるため、伏せ字の対象は翻訳後の文言から作る。
    QString synthesisHeading = tr("音声合成を開始しました: %1");
    synthesisHeading.remove(QStringLiteral("%1"));
    const QRegularExpression synthesisText(
        QStringLiteral("^(\\[[^\\]]+\\]\\s+%1\\s*).*$")
            .arg(QRegularExpression::escape(synthesisHeading.trimmed())));
    for (QString line : m_logLines) {
        line.replace(synthesisText, QStringLiteral("\\1<redacted>"));
        if (!homePath.isEmpty())
            line.replace(homePath, QStringLiteral("<home>"), Qt::CaseInsensitive);
        if (!applicationPath.isEmpty())
            line.replace(applicationPath, QStringLiteral("<application>"), Qt::CaseInsensitive);
        logs.append(line);
    }

    const QStringList contextKeys{
        QStringLiteral("voicebank_id"), QStringLiteral("model_id"),
        QStringLiteral("alias_policy"), QStringLiteral("tone"), QStringLiteral("color"),
        QStringLiteral("mora_duration_ms"), QStringLiteral("pause_duration_ms"),
        QStringLiteral("intonation_strength"), QStringLiteral("apply_pitch"),
    };
    QVariantMap selection;
    for (const QString &key : contextKeys) {
        if (context.contains(key))
            selection.insert(key, context.value(key));
    }

    const QVariantMap report{
        {"format", QStringLiteral("utautts-diagnostic-report")},
        {"format_version", 1},
        {"exported_at", QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs)},
        {"application", QVariantMap{
            {"name", QCoreApplication::applicationName()},
            {"version", QCoreApplication::applicationVersion()},
        }},
        {"environment", QVariantMap{
            {"qt_version", QString::fromLatin1(qVersion())},
            {"os", QSysInfo::prettyProductName()},
            {"kernel_type", QSysInfo::kernelType()},
            {"kernel_version", QSysInfo::kernelVersion()},
            {"cpu_architecture", QSysInfo::currentCpuArchitecture()},
            {"build_abi", QSysInfo::buildAbi()},
            {"locale", QLocale::system().name()},
        }},
        {"settings", QVariantMap{
            {"language", m_language},
            {"resolved_language", resolvedLanguage()},
            {"dark_mode", m_darkMode},
            {"default_voicebank_id", m_defaultVoicebankId},
            {"default_model_id", m_defaultModelId},
            {"synthesis_settings", m_synthesisSettings},
            {"default_tone", m_defaultTone},
            {"default_alias_policy", m_defaultAliasPolicy},
            {"export_text_with_wav", m_exportTextWithWav},
            {"export_lab_with_wav", m_exportLabWithWav},
            {"export_text_encoding", m_exportTextEncoding},
            {"close_log_on_success", m_closeLogOnSuccess},
            {"update_check_enabled", m_updateCheckEnabled},
            {"pre_release_update_check_enabled", m_preReleaseUpdateCheckEnabled},
            {"ffmpeg_path", m_ffmpegPath},
        }},
        {"current_selection", selection},
        {"catalog", QVariantMap{
            {"voicebanks", voicebanks},
            {"models", models},
        }},
        {"logs", logs},
        {"privacy", QVariantMap{
            {"includes_input_text", false},
            {"includes_audio", false},
            {"includes_absolute_voicebank_paths", false},
        }},
    };

    if (platformIsWeb()) {
        QString diagnosticName = destination.fileName();
        if (diagnosticName.isEmpty())
            diagnosticName = QStringLiteral("utautts-diagnostics.json");
        platformDownloadBytes(diagnosticName,
                              QJsonDocument::fromVariant(report).toJson(QJsonDocument::Indented));
    } else {
        QString writeError;
        if (!writeJSONFile(destination.toLocalFile(), report, &writeError)) {
            setError(tr("診断情報を書き出せませんでした: %1").arg(writeError));
            return false;
        }
    }
    setError({});
    return true;
}
