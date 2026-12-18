#include "backend.h"
#include "backend_internal.h"
#include "platform/engine.h"
#include "platform/host.h"
#include "platform/platform.h"
#include "startuptrace.h"

#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDebug>
#include <QJsonDocument>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QSet>
#include <QTimer>
#include <QUuid>

#ifndef UTAUTTS_WASM
#include <QFutureWatcher>
#include <QPromise>
#include <QtConcurrent>
#endif

#include <stdexcept>
#include <utility>

QVariantMap Backend::parseFlags(const QString &raw, const QString &renderer,
                                const QString &resampler) {
    const QVariantMap req{
        {QStringLiteral("raw"), raw},
        {QStringLiteral("renderer"), renderer},
        {QStringLiteral("resampler"), resampler},
    };
    if (m_wasmAsync) {
        return QVariantMap{{QStringLiteral("_async"), true}};
    }
    if (m_handle == 0)
        return QVariantMap{{QStringLiteral("entries"), QVariantList{}}, {QStringLiteral("canonical"), QString()}};
    return call("parseFlags", req);
}

void Backend::parseFlagsAsync(const QString &requestId, const QString &raw,
                              const QString &renderer, const QString &resampler) {
    const QVariantMap req{
        {QStringLiteral("raw"), raw},
        {QStringLiteral("renderer"), renderer},
        {QStringLiteral("resampler"), resampler},
    };
    callAsync("parseFlags", req, [this, requestId](const QVariantMap &result) {
        emit flagsParsed(requestId, result);
    });
}
void Backend::initialize() {
    if (m_handle) {
        destroyNative(m_handle);
        m_handle = 0;
        emit connectedChanged();
    }
    try {
        const QVariantMap result = initializeNative(platformNativeConfig(), nullptr);
        if (result.contains(QStringLiteral("_error"))) {
            setEngineError(result);
            return;
        }
        m_handle = static_cast<uintptr_t>(
            result.value(QStringLiteral("_handle")).toULongLong());
        emit connectedChanged();
        applyMetadata(
            QVariantMap{{QStringLiteral("voicebanks"), result.value(QStringLiteral("voicebanks"))}},
            QVariantMap{{QStringLiteral("models"), result.value(QStringLiteral("models"))}},
            QVariantMap{
                {QStringLiteral("settings"), result.value(QStringLiteral("settings"))},
                {QStringLiteral("problems"), result.value(QStringLiteral("problems"))},
                {QStringLiteral("reference_providers"), result.value(QStringLiteral("reference_providers"))},
                {QStringLiteral("renderers"), result.value(QStringLiteral("renderers"))},
            });
        if (!m_startupMigrationError.isEmpty())
            setError(m_startupMigrationError);
        else
            setError({});
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
    }
}
void Backend::initializeAsync() {
    if (m_handle || m_busy || m_activeCallCount != 0) {
        return;
    }
    setBusy(true);
    setError({});
    emit metadataReloadStarted();
    emit metadataReloadStageChanged(QStringLiteral("voicebanks"));
    if (platformIsWeb()) {
        if (m_wasmAsync) {
            m_handle = 1;
            emit connectedChanged();
            callAsync("voicebanks", {}, [this](const QVariantMap &voices) {
                callAsync("models", {}, [this, voices](const QVariantMap &models) {
                    callAsync("settings", {}, [this, voices, models](const QVariantMap &settings) {
                        callAsync("referenceProviders", {}, [this, voices, models, settings](const QVariantMap &providers) {
                            callAsync("renderers", {}, [this, voices, models, settings, providers](const QVariantMap &renderers) {
                                setBusy(false);
                                if (voices.contains("_error") || models.contains("_error") || settings.contains("_error")) {
                                    setEngineError(voices.contains("_error") ? voices
                                            : models.contains("_error") ? models : settings);
                                } else {
                                    QVariantMap merged = settings;
                                    merged.insert(QStringLiteral("reference_providers"),
                                                  providers.value(QStringLiteral("reference_providers")));
                                    merged.insert(QStringLiteral("renderers"), renderers);
                                    applyMetadata(voices, models, merged);
                                    setError({});
                                }
                            });
                        });
                    });
                });
            });
            return;
        }
        initialize();
        setBusy(false);
        return;
    }
#ifndef UTAUTTS_WASM
    const QByteArray encoded = platformNativeConfig();
    auto *watcher = new QFutureWatcher<QVariantMap>(this);
    const QStringList stages{
        QStringLiteral("voicebanks"), QStringLiteral("models"),
        QStringLiteral("settings"),
    };
    connect(watcher, &QFutureWatcher<QVariantMap>::progressValueChanged, this,
            [this, stages](int value) {
                if (value >= 0 && value < stages.size()) {
                    emit metadataReloadStageChanged(stages.at(value));
                }
            });
    connect(watcher, &QFutureWatcher<QVariantMap>::finished, this, [this, watcher]() {
        const QVariantMap result = watcher->result();
        if (result.contains(QStringLiteral("_error"))) {
            setEngineError(result);
        } else {
            m_handle = static_cast<uintptr_t>(
                result.value(QStringLiteral("_handle")).toULongLong());
            emit connectedChanged();
            applyMetadata(
                QVariantMap{{QStringLiteral("voicebanks"), result.value(QStringLiteral("voicebanks"))}},
                QVariantMap{{QStringLiteral("models"), result.value(QStringLiteral("models"))}},
                QVariantMap{
                    {QStringLiteral("settings"), result.value(QStringLiteral("settings"))},
                    {QStringLiteral("problems"), result.value(QStringLiteral("problems"))},
                    {QStringLiteral("reference_providers"), result.value(QStringLiteral("reference_providers"))},
                    {QStringLiteral("renderers"), result.value(QStringLiteral("renderers"))},
                });
            if (!m_startupMigrationError.isEmpty()) {
                setError(m_startupMigrationError);
            } else {
                setError({});
            }
            startReferenceIndexTracking();
        }
        setBusy(false);
        startupTrace("backend metadata applied");
        watcher->deleteLater();
        m_initializationFuture = {};
        if (--m_activeCallCount == 0) {
            m_activeCalls.clearFutures();
        }
    });
    QPromise<QVariantMap> promise;
    promise.start();
    promise.setProgressRange(0, stages.size() - 1);
    m_initializationFuture = promise.future();
    m_initializationTask = QtConcurrent::run([encoded, promise = std::move(promise)]() mutable {
        QVariantMap result;
        try {
            result = initializeNative(encoded, [&promise](int value) {
                promise.setProgressValue(value);
            });
        } catch (const std::exception &exception) {
            result = {{"_error", QString::fromUtf8(exception.what())}};
        }
        promise.addResult(result);
        promise.finish();
    });
    ++m_activeCallCount;
    m_activeCalls.addFuture(m_initializationFuture);
    watcher->setFuture(m_initializationFuture);
#endif
}
QVariantMap Backend::call(const QByteArray &method, const QVariantMap &request) {
    return callNative(m_handle, method, request);
}

void Backend::runNativeAsync(std::function<QVariantMap()> work,
                             std::function<void(const QVariantMap &)> completed) {
    if (m_shuttingDown) {
        return;
    }
    if (platformIsWeb()) {
        // 同期処理でUIを塞ぐ前に、ログ窓などを描画させる。
        QTimer::singleShot(30, this, [this, work = std::move(work), completed = std::move(completed)]() mutable {
            if (m_shuttingDown) {
                return;
            }
            QVariantMap result;
            try {
                result = work();
            } catch (const std::exception &exception) {
                result = {{"_error", QString::fromUtf8(exception.what())}};
            }
            try {
                completed(result);
            } catch (...) {
                // コールバックの例外で wasm を abort させない。
            }
        });
        return;
    }
#ifndef UTAUTTS_WASM
    auto *watcher = new QFutureWatcher<QVariantMap>(this);
    connect(watcher, &QFutureWatcher<QVariantMap>::finished, this,
            [this, watcher, completed = std::move(completed)]() mutable {
                if (!m_shuttingDown) {
                    completed(watcher->result());
                }
                watcher->deleteLater();
                if (--m_activeCallCount == 0)
                    m_activeCalls.clearFutures();
            });
    const auto future = QtConcurrent::run([work = std::move(work)]() mutable {
        try {
            return work();
        } catch (const std::exception &exception) {
            return QVariantMap{{"_error", QString::fromUtf8(exception.what())}};
        }
    });
    ++m_activeCallCount;
    m_activeCalls.addFuture(future);
    watcher->setFuture(future);
#endif
}

void Backend::callAsync(const QByteArray &method, const QVariantMap &request,
                        std::function<void(const QVariantMap &)> completed) {
    if (m_wasmAsync) {
        if (!platformHasAsyncCall()) {
            if (completed) {
                completed(QVariantMap{{QStringLiteral("_error"),
                                       tr("エンジンを非同期で呼び出せません")}});
            }
            return;
        }
        const qulonglong id = ++m_wasmCallSerial;
        m_wasmCallbacks.insert(id, std::move(completed));
        const QByteArray requestJSON =
            QJsonDocument::fromVariant(request).toJson(QJsonDocument::Compact);
        platformStartAsyncCall(method, requestJSON, id);
        return;
    }
    runNativeAsync([this, method, request]() { return call(method, request); },
                   std::move(completed));
}

void Backend::handleWasmCallCompleted() {
    qulonglong id = 0;
    QString json;
    if (!platformTakePendingCall(&id, &json)) {
        return;
    }
    auto callback = m_wasmCallbacks.take(id);
    if (!callback) {
        return;
    }
    QVariantMap result;
    const QJsonDocument document = QJsonDocument::fromJson(json.toUtf8());
    if (!document.isObject()) {
        result = {{QStringLiteral("_error"), tr("エンジンの応答を読み取れませんでした")}};
    } else {
        const QJsonObject object = document.object();
        if (!object.value(QStringLiteral("ok")).toBool()) {
            result = {{QStringLiteral("_error"), object.value(QStringLiteral("error")).toString()}};
        } else {
            result = object.value(QStringLiteral("result")).toObject().toVariantMap();
        }
    }
    callback(result);
}
void Backend::applyMetadata(const QVariantMap &voices, const QVariantMap &models,
                            const QVariantMap &settings) {
    m_voicebanks = voices.value("voicebanks").toList();
    m_models = models.value("models").toList();
    m_retiredModels = models.value("retired_models").toMap();
    m_settingDefinitions = settings.value("settings").toList();
    for (const QVariant &problem : settings.value("problems").toList())
        appendLog(problem.toString());
    m_referenceProviders = settings.value("reference_providers").toList();
    applyRendererCatalog(settings.value(QStringLiteral("renderers")).toMap());
    const auto containsId = [](const QVariantList &items, const QString &id) {
        return std::any_of(items.cbegin(), items.cend(), [&id](const QVariant &item) {
            return item.toMap().value(QStringLiteral("id")).toString() == id;
        });
    };
    if (m_defaultModelId != QStringLiteral("none") && !containsId(m_models, m_defaultModelId))
        m_defaultModelId = m_models.isEmpty()
                ? QStringLiteral("none") : m_models.constFirst().toMap().value(QStringLiteral("id")).toString();
    if (platformIsAndroid()) {
        QStringList modelIds;
        for (const QVariant &value : m_models)
            modelIds.append(value.toMap().value(QStringLiteral("id")).toString());
        QStringList rendererIds;
        for (const QVariant &value : m_renderers)
            rendererIds.append(value.toMap().value(QStringLiteral("id"), value.toString()).toString());
        qInfo().noquote() << "UtauTTS metadata loaded"
                          << "voicebanks=" + QString::number(m_voicebanks.size())
                          << "models=" + modelIds.join(QLatin1Char(','))
                          << "default_model_id=" + m_defaultModelId
                          << "renderers=" + rendererIds.join(QLatin1Char(','));
    }
    emit synthesisDefaultsChanged();
    emit metadataChanged();
}

void Backend::refreshMetadata() {
    QVariantMap settings = call("settings");
    settings.insert(QStringLiteral("reference_providers"),
                    call("referenceProviders").value(QStringLiteral("reference_providers")));
    settings.insert(QStringLiteral("renderers"), call("renderers"));
    applyMetadata(call("voicebanks"), call("models"), settings);
}

void Backend::refreshMetadataFromWasm() {
    if (m_wasmAsync) {
        callAsync("voicebanks", {}, [this](const QVariantMap &voices) {
            callAsync("models", {}, [this, voices](const QVariantMap &models) {
                callAsync("settings", {}, [this, voices, models](const QVariantMap &settings) {
                    callAsync("referenceProviders", {}, [this, voices, models, settings](const QVariantMap &providers) {
                        callAsync("renderers", {}, [this, voices, models, settings, providers](const QVariantMap &renderers) {
                            QVariantMap merged = settings;
                            merged.insert(QStringLiteral("reference_providers"),
                                          providers.value(QStringLiteral("reference_providers")));
                            merged.insert(QStringLiteral("renderers"), renderers);
                            applyMetadata(voices, models, merged);
                        });
                    });
                });
            });
        });
        return;
    }
    try {
        refreshMetadata();
    } catch (const std::exception &exception) {
        setError(translateEngineError(QString::fromUtf8(exception.what())));
    }
}
void Backend::applyRendererCatalog(const QVariantMap &catalog) {
    if (catalog.isEmpty())
        return;
    m_renderers = catalog.value(QStringLiteral("renderer_info")).toList();
    m_resamplers = catalog.value(QStringLiteral("resamplers")).toList();
    m_wavtools = catalog.value(QStringLiteral("wavtools")).toList();
}
void Backend::analyze(const QString &text, const QString &requestId) {
    analyzeSpeech(text, requestId, QStringLiteral("ja"), QStringLiteral("ja-kana"), {});
}

void Backend::analyzeSpeech(const QString &text, const QString &requestId,
                            const QString &language, const QString &phonemizer,
                            const QString &voicebankId) {
    if (m_busy) {
        return;
    }
    const quint64 generation = ++m_nextAnalysisGeneration;
    m_analysisGenerations.insert(requestId, generation);
    const QVariantList dictionary = m_dictionaryEntries;
    const QVariantMap analyzeRequest{{"text", text}, {"language", language},
                                     {"phonemizer", phonemizer}, {"voicebank_id", voicebankId},
                                     {"dictionary", dictionary}};
    callAsync("analyze", analyzeRequest, [this, generation, requestId, text](const QVariantMap &value) {
                if (m_analysisGenerations.value(requestId) == generation) {
                    m_analysisGenerations.remove(requestId);
                    if (value.contains("_error")) {
                        setEngineError(value);
                    } else {
                        m_analysisRequestId = requestId;
                        m_analysisSourceText = text;
                        m_analysisJson = QString::fromUtf8(
                            QJsonDocument::fromVariant(value).toJson(QJsonDocument::Compact));
                        emit analysisChanged();
                        setError({});
                    }
                }
            });
}

void Backend::predictProsody(const QVariantMap &request) {
    if (m_busy) {
        return;
    }
    static bool wasmIndexFallbackLogged = false;
    QString requestId = request.value("request_id").toString();
    if (requestId.isEmpty()) {
        requestId = QUuid::createUuid().toString(QUuid::WithoutBraces);
    }
    const quint64 generation = ++m_nextProsodyGeneration;
    QVariantMap callRequest = request;
    callRequest.insert("request_id", requestId);
    callAsync("predictProsody", callRequest, [this, generation, requestId, callRequest](const QVariantMap &value) {
                if (generation == m_nextProsodyGeneration) {
                    if (value.contains("_error")) {
                        setEngineError(value);
                    } else {
                        // Web版は索引を作れない。進捗のモーダルを開かず、索引を使わない方式で予測し直す。
                        if (platformIsWeb() && value.value("reference_index_building").toBool()) {
                            if (callRequest.value("method").toString() != QStringLiteral("waveform-synthesis")) {
                                if (!wasmIndexFallbackLogged) {
                                    wasmIndexFallbackLogged = true;
                                    appendLog(tr("Web版では参照索引を作成できないため、波形合成で抑揚を予測します。"));
                                }
                                QVariantMap fallback = callRequest;
                                fallback.insert("method", QStringLiteral("waveform-synthesis"));
                                predictProsody(fallback);
                            }
                            return;
                        }
                        if (value.value("reference_index_building").toBool()) {
                            m_referenceIndexBuildPending = true;
                            startReferenceIndexTracking();
                        }
                        m_prosodyRequestId = requestId;
                        m_prosodyJson = QString::fromUtf8(
                            QJsonDocument::fromVariant(value).toJson(QJsonDocument::Compact));
                        emit prosodyChanged();
                        setError({});
                    }
                }
            });
}

void Backend::synthesize(const QVariantMap &input) {
    if (m_busy)
        return;
    if (!m_previewDirectory.isValid()) {
        setError(tr("プレビュー用の一時ディレクトリを作成できませんでした"));
        return;
    }
    QVariantMap request = input;
    request.remove(QStringLiteral("output_path"));
    const QByteArray cacheKey = previewCacheKey(request);
    const QString requestedModelId = request.value(QStringLiteral("model_id")).toString();
    if (restorePreviewCache(cacheKey)) {
        setLogOperation(QStringLiteral("synthesis"), QStringLiteral("completed"));
        return;
    }
    const QString previewText = request.value("text").toString().isEmpty()
            ? request.value("kana").toString() : request.value("text").toString();
    const QString outputPath = m_previewDirectory.filePath(
        "utautts-" + QUuid::createUuid().toString(QUuid::WithoutBraces) + ".wav");
    request.insert("output_path", outputPath);
    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("running"));
    appendLog(tr("音声合成を開始しました: %1").arg(request.value("text").toString()));
    // 方式が要求に入っていれば、合成を始める前に出す。空なら言語で決まるので完了時に出す。
    const QString requestedMethod = request.value("method").toString();
    const auto methodName = [](const QString &method) {
        if (method == QStringLiteral("waveform-synthesis")) return tr("波形合成");
        if (method == QStringLiteral("reference-matching")) return tr("参照照合");
        return method;
    };
    if (!requestedMethod.isEmpty())
        appendLog(tr("方式: %1").arg(methodName(requestedMethod)));
    m_synthesisCancelRequested = false;
    setBusy(true);
    setError({});
    startReferenceIndexTracking();
    callAsync("synthesize", request, [this, outputPath, previewText, cacheKey, requestedMethod, requestedModelId](const QVariantMap &result) {
                const bool canceled = std::exchange(m_synthesisCancelRequested, false);
                setBusy(false);
                if (result.contains("_error") && canceled) {
                    platformRemoveFile(outputPath);
                    appendLog(tr("音声合成を中止しました"));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("canceled"));
                    emit synthesisCanceled();
                } else if (result.contains("_error")) {
                    platformRemoveFile(outputPath);
                    const QString error = setEngineError(result);
                    appendLog(tr("音声合成に失敗しました: %1").arg(error));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("failed"));
                } else {
                    m_previewPath = outputPath;
                    m_previewText = previewText;
                    m_previewLab = result.value("lab").toString();
                    m_previewUrl = QUrl::fromLocalFile(outputPath);
                    m_synthesisJson = QString::fromUtf8(
                        QJsonDocument::fromVariant(result).toJson(QJsonDocument::Compact));
                    storePreviewCache(cacheKey, PreviewCacheEntry{
                        outputPath, previewText, m_previewLab, m_synthesisJson});
                    emit synthesisChanged();
                    for (const QVariant &line : result.value("logs").toList()) {
                        const QString text = line.toString();
                        if (!text.isEmpty())
                            appendLog(text);
                    }
                    const QString method = result.value("method").toString();
                    if (requestedMethod.isEmpty() && !method.isEmpty())
                        appendLog(tr("方式: %1").arg(method == QStringLiteral("waveform-synthesis") ? tr("波形合成")
                                : method == QStringLiteral("reference-matching") ? tr("参照照合") : method));
                    const QString device = result.value("feature_device").toString();
                    if (!device.isEmpty() && device != m_synthesisDevice) {
                        m_synthesisDevice = device;
                        appendLog(tr("使用デバイス: %1").arg(device));
                    }
                    if (platformIsAndroid()) {
                        qInfo().noquote() << "UtauTTS synthesis completed"
                                          << "model_id=" + requestedModelId
                                          << "prosody_model_applied=" + (result.value(QStringLiteral("prosody_model_applied")).toBool() ? QStringLiteral("true") : QStringLiteral("false"))
                                          << "duration_ms=" + QString::number(result.value(QStringLiteral("duration_ms")).toDouble(), 'f', 1)
                                          << "sample_rate=" + QString::number(result.value(QStringLiteral("waveform_sample_rate")).toInt());
                    }
                    appendLog(tr("音声合成が完了しました。"));
                    setLogOperation(QStringLiteral("synthesis"), QStringLiteral("completed"));
                    emit previewReady();
                }
                if (m_referenceIndexBuilding || m_referenceIndexBuildPending)
                    startReferenceIndexTracking();
            });
}

void Backend::cancelSynthesis() {
    if (!m_busy)
        return;
    m_synthesisCancelRequested = true;
    callAsync("cancelSynthesis", {}, [](const QVariantMap &) {});
}
QByteArray Backend::previewCacheKey(const QVariantMap &request) const {
    return QCryptographicHash::hash(
        QJsonDocument::fromVariant(request).toJson(QJsonDocument::Compact),
        QCryptographicHash::Sha256);
}

bool Backend::restorePreviewCache(const QByteArray &key) {
    const auto found = m_previewCache.constFind(key);
    if (found == m_previewCache.cend())
        return false;
    const PreviewCacheEntry entry = found.value();
    if (!platformFileExists(entry.path)) {
        m_previewCache.remove(key);
        m_previewCacheOrder.removeAll(key);
        return false;
    }
    m_previewCacheOrder.removeAll(key);
    m_previewCacheOrder.append(key);
    m_previewPath = entry.path;
    m_previewText = entry.text;
    m_previewLab = entry.lab;
    m_previewUrl = QUrl::fromLocalFile(entry.path);
    m_synthesisJson = entry.synthesisJson;
    setError({});
    appendLog(tr("キャッシュ済みの音声を使用しました。"));
    emit synthesisChanged();
    QMetaObject::invokeMethod(this, [this] { emit previewReady(); }, Qt::QueuedConnection);
    return true;
}

void Backend::storePreviewCache(const QByteArray &key, const PreviewCacheEntry &entry) {
    const auto existing = m_previewCache.constFind(key);
    if (existing != m_previewCache.cend() && existing->path != entry.path)
        platformRemoveFile(existing->path);
    m_previewCache.insert(key, entry);
    m_previewCacheOrder.removeAll(key);
    m_previewCacheOrder.append(key);
    trimPreviewCache();
}

void Backend::trimPreviewCache() {
    while (m_previewCacheOrder.size() > m_previewCacheFileCount) {
        const QByteArray oldest = m_previewCacheOrder.takeFirst();
        const PreviewCacheEntry entry = m_previewCache.take(oldest);
        if (!entry.path.isEmpty() && entry.path != m_previewPath)
            platformRemoveFile(entry.path);
    }
}

void Backend::clearPreviewCache() {
    for (auto iterator = m_previewCache.cbegin(); iterator != m_previewCache.cend(); ++iterator) {
        const PreviewCacheEntry &entry = iterator.value();
        if (!entry.path.isEmpty())
            platformRemoveFile(entry.path);
    }
    m_previewCache.clear();
    m_previewCacheOrder.clear();
    m_previewPath.clear();
    m_previewText.clear();
    m_previewLab.clear();
    m_previewUrl = QUrl{};
    m_synthesisJson.clear();
    emit synthesisChanged();
}
