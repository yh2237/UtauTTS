#include "backend.h"
#include "backend_internal.h"

#include <QDateTime>
#include <QRegularExpression>

void Backend::appendLog(const QString &message) {
    if (message.trimmed().isEmpty()) {
        return;
    }
    const QString timestamp = QDateTime::currentDateTime().toString("HH:mm:ss");
    m_logLines.append(QStringLiteral("[%1] %2").arg(timestamp, message));
    constexpr int maxLogLines = 500;
    while (m_logLines.size() > maxLogLines) {
        m_logLines.removeFirst();
    }
    emit logsChanged();
}

void Backend::clearLogs() {
    if (!m_busy)
        setLogOperation({}, {});
    if (m_logLines.isEmpty()) {
        return;
    }
    m_logLines.clear();
    emit logsChanged();
}
// Goエンジンは英語のメッセージだけを返す。UIは日本語なので、既知のメッセージを
// パターンで分類して訳す。分類できないものは原文のまま出し、ログに残す。
QString Backend::translateEngineError(const QString &message) {
    if (message.isEmpty())
        return message;
    // Go側の "unavailable: " は分類用の接頭辞で、利用者には意味がない。
    static const QString unavailablePrefix = QStringLiteral("unavailable: ");
    const QString detail = message.startsWith(unavailablePrefix)
            ? message.mid(unavailablePrefix.size()) : message;
    // Go側は "load voicebank: ..." のように包むことがあるため、末尾で照合する。
    const auto endsWith = [&detail](const char *leaf) {
        return detail.endsWith(QLatin1String(leaf));
    };
    // 前置きの後ろに詳細が続くメッセージから、詳細だけを取り出す。
    const auto after = [&detail](const char *prefix) {
        const int index = detail.indexOf(QLatin1String(prefix));
        return index < 0 ? QString() : detail.mid(index + int(qstrlen(prefix)));
    };

    // 入力の不足。利用者が直せる。
    if (endsWith("text is required"))
        return tr("テキストを入力してください");
    if (endsWith("text or reading is required"))
        return tr("テキストまたは読みを入力してください");
    if (endsWith("empty text"))
        return tr("テキストが入力されていません");
    if (endsWith("output_path is required"))
        return tr("出力先が指定されていません");
    if (endsWith("zip_path is required"))
        return tr("音源のZIPが選択されていません");
    if (endsWith("language is required: ja, en, zh, es, or pt"))
        return tr("言語が指定されていません");
    if (endsWith("voicebank_id is required"))
        return tr("音源が選択されていません");
    if (detail.contains(QStringLiteral("method is required:")))
        return tr("合成方法が指定されていません");
    static const QRegularExpression unknownMethod(
            QStringLiteral("unknown method \"(.+?)\":"));
    if (const auto match = unknownMethod.match(detail); match.hasMatch())
        return tr("合成方法「%1」は使えません").arg(match.captured(1));

    // 音源とモデル。
    if (endsWith("voicebank not found"))
        return tr("音源が見つかりません");
    if (endsWith("voicebank resolver is not configured")
            || endsWith("voicebank library is not configured"))
        return tr("音源フォルダが設定されていません");
    if (endsWith("model catalog is not initialized"))
        return tr("モデルの一覧を読み込めていません");
    if (endsWith("voicebank contains no oto.ini"))
        return tr("音源に oto.ini がありません");
    static const QRegularExpression prosodyModelRetired(
            QStringLiteral("prosody model \"(.+?)\" was retired; use \"(.+?)\"$"));
    if (const auto match = prosodyModelRetired.match(detail); match.hasMatch())
        return tr("抑揚モデル「%1」は廃止されました。「%2」を使ってください")
                .arg(match.captured(1), match.captured(2));
    static const QRegularExpression roleModelMissing(
            QStringLiteral("(prosody|acoustic|timing) model \"(.+?)\" for (.+?) not found$"));
    if (const auto match = roleModelMissing.match(detail); match.hasMatch()) {
        const QString kind = match.captured(1);
        const QString label = kind == QStringLiteral("acoustic") ? tr("音響モデル")
                : kind == QStringLiteral("timing") ? tr("時間伸縮モデル") : tr("抑揚モデル");
        return tr("%1「%2」（%3）が見つかりません").arg(label).arg(match.captured(2)).arg(match.captured(3));
    }
    static const QRegularExpression prosodyModelNotFound(
            QStringLiteral("prosody model \"(.+?)\" not found$"));
    if (const auto match = prosodyModelNotFound.match(detail); match.hasMatch())
        return tr("抑揚モデル「%1」が見つかりません").arg(match.captured(1));
    if (const QString reason = after("load prosody model: "); !reason.isEmpty())
        return tr("抑揚モデルを読み込めません: %1").arg(reason);
    if (const QString reason = after("load timing warp model: "); !reason.isEmpty())
        return tr("時間伸縮モデルを読み込めません: %1").arg(reason);
    if (const QString reason = after("load acoustic model: "); !reason.isEmpty())
        return tr("音響モデルを読み込めません: %1").arg(reason);
    if (const QString file = after("load model \""); !file.isEmpty()) {
        const int end = file.indexOf(QStringLiteral("\""));
        if (end > 0)
            return tr("モデルファイル「%1」を読み込めません").arg(file.left(end));
    }
    static const QRegularExpression referenceModelsMissing(
            QStringLiteral("reference synthesis models are not installed in models/(.+)$"));
    if (const auto match = referenceModelsMissing.match(detail); match.hasMatch())
        return tr("参照合成のモデルが models/%1 にありません").arg(match.captured(1));
    static const QRegularExpression referenceTTSMissing(
            QStringLiteral("reference TTS \"(.+?)\" is not installed$"));
    if (const auto match = referenceTTSMissing.match(detail); match.hasMatch())
        return tr("参照TTS「%1」がインストールされていません").arg(match.captured(1));
    static const QRegularExpression referenceUnavailable(
            QStringLiteral("reference synthesis is not available for \"(.+?)\"$"));
    if (const auto match = referenceUnavailable.match(detail); match.hasMatch())
        return tr("%1 では参照合成を使えません").arg(match.captured(1));

    // 音源ZIPの取り込み。
    if (const QString archive = after("open voicebank archive: "); !archive.isEmpty())
        return tr("音源のZIPを開けませんでした: %1").arg(archive);
    if (endsWith("voicebank archive is empty"))
        return tr("音源のZIPが空です");
    if (endsWith("could not determine voicebank folder name"))
        return tr("音源のフォルダ名を決められませんでした");

    // 合成。
    if (endsWith("synthesis result contains no audio"))
        return tr("音声が生成されませんでした");
    if (detail.contains(QStringLiteral("synthesis canceled: ")))
        return tr("合成を中止しました");

    // 索引。
    if (endsWith("reference indexes are building"))
        return tr("参照索引を作成中です");

    // 分類できないものは原文のまま出し、訳せなかったことをログに残す。
    if (!m_loggedEngineErrors.contains(message)) {
        m_loggedEngineErrors.insert(message);
        appendLog(tr("未翻訳のエラー: %1").arg(message));
    }
    return message;
}

// Goエンジンのエラーを訳して設定する。訳せなかったものは原文のまま返す。
QString Backend::setEngineError(const QVariantMap &result) {
    const QString message =
            translateEngineError(result.value(QStringLiteral("_error")).toString());
    setError(message);
    return message;
}
