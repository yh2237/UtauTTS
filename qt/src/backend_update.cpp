#include "backend.h"
#include "backend_internal.h"
#include "platform/engine.h"
#include "platform/host.h"
#include "platform/platform.h"

#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDateTime>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QRegularExpression>
#include <QSettings>
#include <QTextStream>
#include <QUuid>

namespace {

QString updateStagePath(const QDir &root) {
    return root.absolutePath() + QStringLiteral(".stage");
}

bool writePendingUpdateLock(const QDir &root, const QString &version, QString *token, QString *error) {
    const QString lockToken = QUuid::createUuid().toString(QUuid::WithoutBraces);
    const QJsonObject state{
        {QStringLiteral("version"), version},
        {QStringLiteral("started_at"), QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs)},
        {QStringLiteral("updater_pid"), 0},
        {QStringLiteral("token"), lockToken},
    };
    const QByteArray data = QJsonDocument(state).toJson(QJsonDocument::Compact) + '\n';
    QStringList failures;
    const QStringList paths = updateLockPaths(root.absolutePath());
    for (const QString &path : paths) {
        if (QFileInfo::exists(path)) {
            failures.append(QStringLiteral("更新がすでに実行中です: ") + path);
            if (error)
                *error = failures.join(QStringLiteral("; "));
            return false;
        }
    }
    for (const QString &path : paths) {
        QFile file(path);
        if (!file.open(QIODevice::WriteOnly | QIODevice::NewOnly)) {
            if (QFileInfo::exists(path)) {
                failures.append(QStringLiteral("更新がすでに実行中です: ") + path);
                break;
            }
            failures.append(file.errorString());
            continue;
        }
        const bool writeSucceeded = file.write(data) == data.size() && file.flush();
        const QString fileError = file.errorString();
        file.close();
        if (writeSucceeded) {
            if (token)
                *token = lockToken;
            return true;
        }
        failures.append(fileError);
        QFile::remove(path);
    }
    if (error)
        *error = failures.join(QStringLiteral("; "));
    return false;
}

void removePendingUpdateLock(const QDir &root, const QString &token) {
    if (token.isEmpty())
        return;
    for (const QString &path : updateLockPaths(root.absolutePath())) {
        QFile file(path);
        if (!file.open(QIODevice::ReadOnly | QIODevice::Text))
            continue;
        const QJsonDocument document = QJsonDocument::fromJson(file.readAll());
        file.close();
        if (!document.isObject())
            continue;
        const QJsonObject state = document.object();
        if (state.value(QStringLiteral("token")).toString() == token
            && state.value(QStringLiteral("updater_pid")).toInteger() == 0) {
            QFile::remove(path);
        }
    }
}

} // namespace

QStringList updateLockPaths(const QString &target) {
    const QString absolute = QFileInfo(target).absoluteFilePath();
    const QString normalized = platformPathKey(target);
    const QByteArray hash = QCryptographicHash::hash(normalized.toUtf8(), QCryptographicHash::Sha256).toHex();
    const QString fallback = QDir(QDir::tempPath()).filePath(
        QStringLiteral("utautts-update-lock-%1.json").arg(QString::fromLatin1(hash)));
    return {absolute + QStringLiteral(".update-lock.json"), fallback};
}
bool Backend::startUpdateDownload(const QString &downloadUrl, const QString &version) {
    if (platformIsWeb() || platformIsAndroid()) {
        const QString message = tr("この版ではアプリ内の更新は使えません。");
        setError(message);
        return false;
    }
    if (downloadUrl.isEmpty()) {
        const QString message = tr("ダウンロードURLを取得できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    if (m_updatePrepare) {
        QObject *process = m_updatePrepare;
        m_updatePrepare = nullptr;
        process->disconnect();
        stopChildProcess(process);
        process->deleteLater();
    }
    return startDeltaUpdate(downloadUrl, version) || startFullUpdateDownload(downloadUrl, version);
}

bool Backend::startDeltaUpdate(const QString &downloadUrl, const QString &version) {
    const QDir root = platformResourceRoot();
    const QString updater = root.filePath(QStringLiteral("tools/utautts-updater") + platformExecutableSuffix());
    if (!QFileInfo::exists(updater))
        return false;
    const QString stage = updateStagePath(root);
    m_updateCancelled = false;
    m_updatePrepare = startChildProcess(this, updater, {
            QStringLiteral("-prepare"),
            QStringLiteral("-target"), QDir::toNativeSeparators(root.absolutePath()),
            QStringLiteral("-url"), downloadUrl,
            QStringLiteral("-version"), version,
        }, QDir::tempPath(),
        [this](const QByteArray &line) {
            const QList<QByteArray> parts = line.split(' ');
            if (parts.size() == 3 && parts.at(0) == "progress")
                emit updateDownloadProgress(parts.at(1).toLongLong(), parts.at(2).toLongLong());
        },
        [this, downloadUrl, version, stage](bool success) {
            const bool cancelled = m_updateCancelled;
            m_updatePrepare = nullptr;
            m_updateCancelled = false;
            if (success && !cancelled) {
                emit updateDownloadFinished(true, stage);
                return;
            }
            QDir(stage).removeRecursively();
            if (cancelled)
                return;
            appendLog(tr("差分の更新を準備できなかったため、全体をダウンロードします。"));
            if (!startFullUpdateDownload(downloadUrl, version))
                emit updateDownloadFinished(false, QString());
        });
    return m_updatePrepare != nullptr;
}

bool Backend::startFullUpdateDownload(const QString &downloadUrl, const QString &version) {
    QString safeVersion = version.trimmed();
    safeVersion.replace(QRegularExpression(QStringLiteral("[^A-Za-z0-9._-]")), QStringLiteral("_"));
    const QString fileName = safeVersion.isEmpty()
        ? QStringLiteral("utautts-update.zip")
        : QStringLiteral("utautts-update-%1.zip").arg(safeVersion);
    const QString zipPath = QDir(QDir::tempPath()).filePath(fileName);

    if (m_updateReply) {
        QNetworkReply *oldReply = m_updateReply;
        m_updateReply = nullptr;
        oldReply->abort();
        oldReply->deleteLater();
    }
    delete m_updateFile;
    m_updateFile = nullptr;
    m_updateCancelled = false;
    m_updateWriteError.clear();
    QFile::remove(zipPath);
    m_updateFile = new QFile(zipPath, this);
    if (!m_updateFile->open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        delete m_updateFile;
        m_updateFile = nullptr;
        const QString message = tr("ダウンロード先の一時ファイルを開けませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }

    QNetworkRequest request{QUrl(downloadUrl)};
    request.setTransferTimeout(10 * 60 * 1000);
    QNetworkReply *reply = m_updateNetwork->get(request);
    m_updateReply = reply;
    connect(reply, &QNetworkReply::readyRead, this, [this, reply] {
        if (m_updateReply == reply && m_updateFile) {
            const QByteArray data = reply->readAll();
            if (!data.isEmpty() && m_updateFile->write(data) != data.size()) {
                m_updateWriteError = m_updateFile->errorString();
                if (m_updateWriteError.isEmpty())
                    m_updateWriteError = tr("更新ファイルを一時ディレクトリへ書き込めませんでした。");
                reply->abort();
            }
        }
    });
    connect(reply, &QNetworkReply::downloadProgress, this, [this, reply](qint64 received, qint64 total) {
        if (m_updateReply == reply) {
            emit updateDownloadProgress(received, total);
        }
    });
    connect(reply, &QNetworkReply::finished, this, [this, reply] {
        if (m_updateReply != reply || !m_updateFile) {
            return;
        }
        const QNetworkReply::NetworkError networkError = reply->error();
        const bool cancelled = m_updateCancelled && networkError == QNetworkReply::OperationCanceledError;
        const QString errorText = reply->errorString();
        const QString path = m_updateFile->fileName();
        if (!m_updateFile->flush() && m_updateWriteError.isEmpty())
            m_updateWriteError = m_updateFile->errorString();
        const QString writeError = m_updateWriteError;
        delete m_updateFile;
        m_updateFile = nullptr;
        m_updateReply = nullptr;
        m_updateCancelled = false;
        m_updateWriteError.clear();
        reply->deleteLater();
        if (cancelled) {
            QFile::remove(path);
            return;
        }
        if (networkError == QNetworkReply::NoError && writeError.isEmpty()) {
            emit updateDownloadFinished(true, path);
            return;
        }
        QFile::remove(path);
        const QString detail = !writeError.isEmpty()
            ? writeError
            : networkError == QNetworkReply::OperationCanceledError
            ? tr("タイムアウトしました。通信環境を確認して、再度お試しください。")
            : errorText;
        setError(tr("更新ファイルのダウンロードに失敗しました: %1").arg(detail));
        showUpdateError(tr("更新に失敗しました"), tr("更新ファイルのダウンロードに失敗しました。\n%1\n\nリリースページから手動で更新するか、時間をおいて再度お試しください。").arg(detail));
        emit updateDownloadFinished(false, QString());
    });
    return true;
}

bool Backend::installUpdate(const QString &downloadedPath, const QString &version) {
    if (platformIsWeb() || platformIsAndroid()) {
        setError(tr("この版ではアプリ内の更新は使えません。"));
        return false;
    }
    const QDir root = platformResourceRoot();
    const QString updaterName = QStringLiteral("utautts-updater") + platformExecutableSuffix();
    const QString updaterPath = root.filePath(QStringLiteral("tools/") + updaterName);
    if (!QFileInfo::exists(updaterPath)) {
        const QString message = tr("アップデータが同梱されていません。リリースページから手動で更新してください。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    const bool staged = QFileInfo(downloadedPath).isDir();
    if (staged ? QDir::cleanPath(downloadedPath) != QDir::cleanPath(updateStagePath(root))
               : downloadedPath.isEmpty() || !QFileInfo::exists(downloadedPath)) {
        const QString message = tr("ダウンロードした更新ファイルが見つかりません。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    const QString tempUpdater = QDir(QDir::tempPath()).filePath(
        QStringLiteral("utautts-updater-%1%2").arg(QCoreApplication::applicationPid())
        .arg(platformExecutableSuffix()));
    QFile::remove(tempUpdater);
    if (!QFile::copy(updaterPath, tempUpdater)) {
        const QString message = tr("アップデータを一時ディレクトリに配置できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    if (!platformSetExecutable(tempUpdater)) {
        QFile::remove(tempUpdater);
        const QString message = tr("アップデーターへ実行権限を設定できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    QStringList arguments{QStringLiteral("-target"), QDir::toNativeSeparators(root.absolutePath())};
    if (staged)
        arguments << QStringLiteral("-staged");
    else
        arguments << QStringLiteral("-zip") << QDir::toNativeSeparators(downloadedPath) << QStringLiteral("-delete-zip");
    arguments << QStringLiteral("-pid") << QString::number(QCoreApplication::applicationPid())
              << QStringLiteral("-version") << version;
    QString lockToken;
    QString lockError;
    if (!writePendingUpdateLock(root, version, &lockToken, &lockError)) {
        QFile::remove(tempUpdater);
        const QString message = tr("更新中ロックを作成できませんでした: %1").arg(lockError);
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    auto migrationSettingsPtr = createPortableSettings();
    QSettings &migrationSettings = *migrationSettingsPtr;
    migrationSettings.setValue(QStringLiteral("migration/pending_from"),
                               QCoreApplication::applicationVersion());
    migrationSettings.setValue(QStringLiteral("migration/pending_to"), version.trimmed());
    migrationSettings.setValue(QStringLiteral("migration/pending_started_at"),
                               QDateTime::currentDateTimeUtc().toString(Qt::ISODateWithMs));
    migrationSettings.sync();
    if (migrationSettings.status() != QSettings::NoError) {
        removePendingUpdateLock(root, lockToken);
        QFile::remove(tempUpdater);
        const QString message = tr("更新後の移行情報を保存できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    arguments.append(QStringLiteral("-lock-token"));
    arguments.append(lockToken);
    qint64 updaterPid = 0;
    if (!startDetachedProcess(tempUpdater, arguments, QDir::tempPath(), &updaterPid)) {
        removePendingUpdateLock(root, lockToken);
        QFile::remove(tempUpdater);
        auto failedMigrationSettingsPtr = createPortableSettings();
        QSettings &failedMigrationSettings = *failedMigrationSettingsPtr;
        failedMigrationSettings.remove(QStringLiteral("migration/pending_from"));
        failedMigrationSettings.remove(QStringLiteral("migration/pending_to"));
        failedMigrationSettings.remove(QStringLiteral("migration/pending_started_at"));
        failedMigrationSettings.sync();
        const QString message = tr("アップデータを起動できませんでした。");
        setError(message);
        showUpdateError(tr("更新に失敗しました"), message);
        return false;
    }
    setError({});
    return true;
}

void Backend::cancelUpdateDownload() {
    m_updateCancelled = true;
    if (m_updateReply) {
        m_updateReply->abort();
    }
    if (m_updatePrepare) {
        stopChildProcess(m_updatePrepare);
    }
}

void Backend::showUpdateError(const QString &title, const QString &text) {
    platformShowMessageBox(title, text, true);
}

void Backend::reportFailedUpdate() {
    const QString detail = qEnvironmentVariable("UTAUTTS_UPDATE_ERROR");
    if (detail.isEmpty())
        return;
    qunsetenv("UTAUTTS_UPDATE_ERROR");
    showUpdateError(tr("更新に失敗しました"),
                    tr("更新を適用できなかったため、元の版を起動しました。\n%1\n\nリリースページから手動で更新するか、時間をおいて再度お試しください。").arg(detail));
}

constexpr qint64 maxUpdateLockAgeMS = 30 * 60 * 1000;

namespace {

bool updateLockActive(const QFileInfo &info) {
    QFile file(info.absoluteFilePath());
    if (!file.open(QIODevice::ReadOnly | QIODevice::Text))
        return info.lastModified().msecsTo(QDateTime::currentDateTimeUtc()) < 60 * 1000;
    const QJsonDocument document = QJsonDocument::fromJson(file.readAll());
    const QJsonObject state = document.isObject() ? document.object() : QJsonObject{};
    QDateTime startedAt = QDateTime::fromString(
        state.value(QStringLiteral("started_at")).toString(), Qt::ISODateWithMs);
    if (!startedAt.isValid())
        startedAt = info.lastModified();
    if (!startedAt.isValid())
        return false;
    const qint64 ageMS = startedAt.toUTC().msecsTo(QDateTime::currentDateTimeUtc());
    const qint64 pid = state.value(QStringLiteral("updater_pid")).toInteger();
    if (ageMS >= maxUpdateLockAgeMS)
        return false;
    if (pid > 0 && platformUpdaterProcessAlive(pid))
        return true;
    return ageMS >= -5000 && ageMS < 60 * 1000;
}

} // namespace

bool updateInProgress() {
    if (platformIsWeb() || platformIsAndroid())
        return false;
    if (qEnvironmentVariable("UTAUTTS_UPDATE_RELAUNCH") == QLatin1String("1"))
        return false;
    const QDir root = platformInstallationRoot();
    const QStringList lockPaths = updateLockPaths(root.absolutePath());
    bool active = false;
    QStringList stalePaths;
    QStringList activePaths;
    for (const QString &path : lockPaths) {
        if (QFileInfo::exists(path)) {
            const QFileInfo info(path);
            if (updateLockActive(info)) {
                active = true;
                activePaths.append(path);
            } else {
                stalePaths.append(path);
            }
        }
    }
    for (const QString &path : stalePaths)
        QFile::remove(path);
    if (!active)
        return false;
    const QString message = QStringLiteral(
            "更新中のロックが残っているため起動しませんでした: %1\n"
            "更新が中断された場合は、このファイルを削除してから起動してください。")
            .arg(activePaths.join(QStringLiteral(", ")));
    qCritical().noquote() << message;
    QFile log(QDir(QCoreApplication::applicationDirPath())
                  .filePath(QStringLiteral("startup-error.log")));
    if (log.open(QIODevice::WriteOnly | QIODevice::Text))
        QTextStream(&log) << message << '\n';
    platformShowMessageBox(QStringLiteral("UtauTTS 更新中"), QStringLiteral(
        "UtauTTSを更新しています。完了すると自動的に再起動します。\n\n"
        "更新が中断された場合は、インストール先のutautts.exeから起動して復旧してください。"), false);
    return true;
}
