// 文章カードの状態更新とプレビュー処理。QMLのidに依存せず、ctxで受け取る。
// ctx = {window: ApplicationWindow相当, utterances: ListModel, player: MediaPlayer,
//        overrides: UnitOverrides, qt: Qt, platform: Platform, saveDialog}
// unitIndexは拡張編集に表示中の原音（window.editorUnits()）の番号。

function updateUnitOverride(ctx, unitIndex, key, value) {
    if (!ctx.utterances.count || unitIndex < 0 || !String(key || "").length)
        return;
    const host = ctx.window;
    const item = host.current();
    const normalizedKey = String(key);
    if (value === undefined || value === null || (typeof value === "number" && !Number.isFinite(value)))
        return;
    const values = ctx.overrides.update(host.decodeSequence(item.phonemeOverridesJson),
                                        host.editorUnits(), unitIndex, normalizedKey, value);
    commitUnitOverrides(ctx, item, values, unitIndex + ":" + normalizedKey);
}

function clearUnitOverride(ctx, unitIndex) {
    if (!ctx.utterances.count || unitIndex < 0)
        return;
    const host = ctx.window;
    const item = host.current();
    const values = ctx.overrides.remove(host.decodeSequence(item.phonemeOverridesJson), host.editorUnits(), unitIndex);
    commitUnitOverrides(ctx, item, values, unitIndex + ":clear");
}

// unitsはunitIndicesが指す原音の並び。音量の欄は、拡張編集を開く前でも合成後の並びを使う。
function updateAllUnitOverrides(ctx, units, unitIndices, key, value) {
    if (!ctx.utterances.count || !unitIndices.length || typeof value !== "number" || !Number.isFinite(value))
        return;
    const item = ctx.window.current();
    const values = ctx.overrides.updateMany(ctx.window.decodeSequence(item.phonemeOverridesJson),
                                            units, unitIndices, key, value);
    commitUnitOverrides(ctx, item, values, "all:" + key);
}

function clearAllUnitOverrides(ctx, key) {
    if (!ctx.utterances.count)
        return;
    const item = ctx.window.current();
    const values = ctx.overrides.removeKey(ctx.window.decodeSequence(item.phonemeOverridesJson), key);
    commitUnitOverrides(ctx, item, values, "all:" + key + ":clear");
}

function commitUnitOverrides(ctx, item, values, historyKey) {
    const host = ctx.window;
    const encoded = JSON.stringify(values);
    if (item.phonemeOverridesJson === encoded)
        return;
    host.beginHistoryChange("unit:" + item.utteranceId + ":" + historyKey, true);
    ctx.utterances.setProperty(host.selectedIndex, "phonemeOverridesJson", encoded);
    host.markUtteranceDirty(host.selectedIndex);
    host.scheduleAutoPreview();
}

function requestProsodyPreview(ctx, index) {
    const host = ctx.window;
    if (host.batchExportActive || index < 0 || index >= ctx.utterances.count)
        return;
    const item = ctx.utterances.get(index);
    if (!item.content.trim())
        return;
    if (host.appBackend.busy) {
        // 合成中の予測要求は破棄されるため、完了後に再試行する。
        host.pendingProsodyPreviewIndex = index;
        host.pendingProsodyPreviewRefresh = true;
        return;
    }
    if (host.pendingProsodyInFlight && host.pendingProsodyUtteranceId === item.utteranceId
            && host.pendingProsodyRevision === item.revision)
        return;
    const requestId = item.utteranceId + ":" + item.revision + ":" + Date.now();
    host.pendingProsodyRequestId = requestId;
    host.pendingProsodyUtteranceId = item.utteranceId;
    host.pendingProsodyRevision = item.revision;
    host.pendingProsodyInFlight = true;
    host.pendingProsodyPreviewIndex = -1;
    host.pendingProsodyPreviewRefresh = false;
    host.appBackend.predictProsody(host.buildProsodyRequest(item, requestId));
}

function handleProsodyChanged(ctx) {
    const host = ctx.window;
    if (host.appBackend.prosodyRequestId !== host.pendingProsodyRequestId)
        return;
    host.pendingProsodyInFlight = false;
    const index = host.utteranceIndex(host.pendingProsodyUtteranceId);
    if (index < 0 || ctx.utterances.get(index).revision !== host.pendingProsodyRevision) {
        // 予測中に編集された。選択中なら今の内容で予測し直す。
        if (index >= 0 && index === host.selectedIndex) {
            host.pendingProsodyPreviewIndex = index;
            host.pendingProsodyPreviewRefresh = true;
        }
        ctx.qt.callLater(host.flushProsodyPreviewRequest);
        return;
    }
    let result;
    try {
        result = JSON.parse(host.appBackend.prosodyJson);
    } catch (error) {
        return;
    }
    // 解析を省いた要求では、予測結果から読みを補う。
    if (!ctx.utterances.get(index).reading && result.reading) {
        host.applyPronunciation(index, result.reading, host.copySequence(result.morae));
    }
    const automaticPoints = host.copySequence(result.pitch_points);
    const automaticDurations = host.copySequence(result.mora_durations_ms);
    const automaticPositions = host.copySequence(result.mora_positions_ms);
    host.applyAutomaticProsody(index, automaticPoints, automaticDurations, automaticPositions);
    host.applyAutomaticFramePitch(index, host.copySequence(result.frame_pitch_cents),
            Number(result.frame_ms) || 10);
    host.prepareVoice(ctx.utterances.get(index));
    host.scheduleExtendedEditorWaveform();
}

function unusedBatchName(host, candidate) {
    for (let number = 1; ; ++number) {
        const name = candidate(number);
        const key = name.toString().toLowerCase();
        if (key.length && host.batchExportUsedNames[key])
            continue;
        host.batchExportUsedNames[key] = true;
        return name;
    }
}

function numberedFileName(fileName, number) {
    return number === 1 ? fileName : fileName.replace(/(\.[^.]*)?$/, " (" + number + ")$1");
}

function handlePreviewReady(ctx) {
    const host = ctx.window;
    const audio = host.appBackend.previewUrl;
    const pendingId = host.pendingUtteranceId;
    const pendingRevision = host.pendingRevision;
    const index = host.utteranceIndex(pendingId);
    if (host.batchExportActive) {
        if (index < 0 || ctx.utterances.get(index).revision !== pendingRevision) {
            host.finishBatchExport(false);
            return;
        }
        const fileName = host.batchExportMode === "drag"
                ? host.dragAudioFileName(ctx.utterances.get(index), index)
                : host.audioFileName(ctx.utterances.get(index));
        host.pendingUtteranceId = "";
        host.pendingRevision = -1;
        // Web版は1件ずつダウンロードせず、ZIPにまとめて最後に1回だけ保存する。
        if (host.batchArchiveActive) {
            const entryName = unusedBatchName(host, number => numberedFileName(fileName, number));
            if (!host.appBackend.addPreviewToBatchArchive(entryName, host.batchExportWithSidecars)) {
                host.finishBatchExport(false);
                return;
            }
            ++host.batchExportCompleted;
            ctx.qt.callLater(function() { host.synthesizeBatchItem(); });
            return;
        }
        const destination = unusedBatchName(host, number => host.batchExportMode === "export"
                ? host.appBackend.exportFile(host.appBackend.exportDirectory, fileName, number - 1)
                : host.appBackend.fileInDirectory(host.batchExportDirectory, numberedFileName(fileName, number)));
        if (!destination.toString().length || !host.appBackend.savePreview(destination, host.batchExportWithSidecars)) {
            host.finishBatchExport(false);
            return;
        }
        ++host.batchExportCompleted;
        if (host.batchExportMode === "drag")
            host.dragExportFiles.push(destination);
        ctx.qt.callLater(function() { host.synthesizeBatchItem(); });
        return;
    }
    if (host.saveRequestPending) {
        if (index < 0) {
            host.saveRequestPending = false;
            host.pendingUtteranceId = "";
            host.pendingRevision = -1;
            return;
        }
        // 合成中に編集されたら、編集後の内容で作り直してから保存する。
        if (ctx.utterances.get(index).revision !== pendingRevision) {
            const edited = ctx.utterances.get(index);
            host.pendingRevision = edited.revision;
            ctx.qt.callLater(function() { host.appBackend.synthesize(host.buildSynthesisRequest(edited)); });
            return;
        }
        host.saveRequestPending = false;
        host.pendingUtteranceId = "";
        host.pendingRevision = -1;
        if (host.appBackend.closeLogOnSuccess)
            host.closeLogWindow();
        if (host.saveToExportDirectory) {
            host.saveToExportDirectory = false;
            const exportDestination = host.appBackend.exportFile(host.appBackend.exportDirectory,
                                                                 host.audioFileName(ctx.utterances.get(index)));
            if (exportDestination.toString().length)
                host.saveAudioTo(exportDestination, true);
            else
                host.showStatusNotice(host.translator.tr("main.exportDirectoryUnavailable", host.appBackend.exportDirectory));
            return;
        }
        const audioDestination = host.appBackend.defaultSaveFile(host.audioFileName(ctx.utterances.get(index)));
        if (ctx.platform.hasNativeFileDialog) {
            ctx.saveDialog.currentFile = audioDestination;
            ctx.saveDialog.open();
        } else {
            host.saveAudioTo(audioDestination, host.saveWithSidecars);
        }
        return;
    }
    if (host.playbackQueueActive) {
        if (index < 0 || index !== host.selectedIndex || ctx.utterances.get(index).revision !== host.pendingRevision) {
            host.stopPlaybackQueue();
            return;
        }
        host.audioUtteranceId = host.pendingUtteranceId;
        host.audioRevision = host.pendingRevision;
        host.pendingUtteranceId = "";
        host.pendingRevision = -1;
        host.playbackError = "";
        host.playbackRequested = true;
        ctx.player.stop();
        ctx.player.source = audio;
        ctx.player.play();
        return;
    }
    if (index < 0 || index !== host.selectedIndex || ctx.utterances.get(index).revision !== host.pendingRevision) {
        host.pendingUtteranceId = "";
        host.pendingRevision = -1;
        host.autoplayPreview = false;
        host.scheduleAutoPreview();
        return;
    }
    host.updateSynthesisViewFromBackend(host.pendingUtteranceId, host.pendingRevision);
    host.audioUtteranceId = host.pendingUtteranceId;
    host.audioRevision = host.pendingRevision;
    host.pendingUtteranceId = "";
    host.pendingRevision = -1;
    host.playbackError = "";
    ctx.player.stop();
    ctx.player.source = audio;
    if (host.autoplayPreview !== false) {
        host.playbackRequested = true;
        if (host.appBackend.closeLogOnSuccess)
            host.closeLogWindow();
        ctx.player.play();
    } else {
        host.playbackRequested = false;
        host.autoplayPreview = true;
    }
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {updateUnitOverride, clearUnitOverride, updateAllUnitOverrides, clearAllUnitOverrides, requestProsodyPreview, handleProsodyChanged, handlePreviewReady};
