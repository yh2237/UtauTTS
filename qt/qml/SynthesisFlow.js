.pragma library

// 合成プレビュー・再生キュー・一括書き出し・参照索引の待機処理。
// ctxはwindow・utterances・editorContent・player・dialogs・qt・platform・timers・dragTargetLoader・playingStateを持つ。

function hasCurrentAudio(ctx) {
    const host = ctx.window;
    if (!ctx.utterances.count || !host.audioUtteranceId || !ctx.player.source.toString().length)
        return false;
    const item = host.current();
    return item.utteranceId === host.audioUtteranceId && item.revision === host.audioRevision;
}

function hasCachedAudio(ctx) {
    const host = ctx.window;
    if (!host.audioUtteranceId || !ctx.player.source.toString().length)
        return false;
    const index = host.utteranceIndex(host.audioUtteranceId);
    return index >= 0 && ctx.utterances.get(index).revision === host.audioRevision;
}

function stopPlaybackQueue(ctx) {
    const host = ctx.window;
    host.playbackQueueActive = false;
    host.playbackQueue = [];
    host.playbackQueueIndex = -1;
    host.pendingUtteranceId = "";
    host.pendingRevision = -1;
}

function replayCachedAudio(ctx) {
    const host = ctx.window;
    if (!hasCachedAudio(ctx))
        return;
    stopPlaybackQueue(ctx);
    host.playbackRequested = false;
    host.playbackError = "";
    ctx.player.stop();
    if (ctx.player.duration > 0)
        ctx.player.position = 0;
    ctx.player.play();
}

function clearPlayback(ctx, stopQueue) {
    const host = ctx.window;
    if (stopQueue !== false)
        stopPlaybackQueue(ctx);
    host.playbackRequested = false;
    host.playbackError = "";
    ctx.player.stop();
    ctx.player.source = "";
    host.audioUtteranceId = "";
    host.audioRevision = -1;
}

function startPlaybackQueue(ctx, startIndex) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive || host.playbackQueueActive)
        return;
    const first = Math.max(0, Number(startIndex) || 0);
    const queue = [];
    for (let index = first; index < ctx.utterances.count; ++index) {
        if (ctx.utterances.get(index).reading.length)
            queue.push(index);
    }
    if (!queue.length)
        return;

    stopPlaybackQueue(ctx);
    clearPlayback(ctx, false);
    host.playbackQueue = queue;
    host.playbackQueueIndex = 0;
    host.playbackQueueActive = true;
    host.appBackend.clearLogs();
    host.showLogWindow();
    playNextPlaybackItem(ctx);
}

function playNextPlaybackItem(ctx) {
    const host = ctx.window;
    if (!host.playbackQueueActive)
        return;
    if (host.playbackQueueIndex >= host.playbackQueue.length) {
        finishPlaybackQueue(ctx);
        return;
    }

    const index = Number(host.playbackQueue[host.playbackQueueIndex]);
    if (index < 0 || index >= ctx.utterances.count || !ctx.utterances.get(index).reading.length) {
        host.playbackQueueIndex += 1;
        ctx.qt.callLater(function() { playNextPlaybackItem(ctx); });
        return;
    }

    host.selectUtterance(index, true);
    clearPlayback(ctx, false);
    const item = ctx.utterances.get(index);
    host.pendingUtteranceId = item.utteranceId;
    host.pendingRevision = item.revision;
    host.appBackend.synthesize(host.buildSynthesisRequest(item));
}

function finishPlaybackQueue(ctx) {
    const closeLog = ctx.window.appBackend.closeLogOnSuccess;
    stopPlaybackQueue(ctx);
    if (closeLog)
        ctx.window.closeLogWindow();
}

function synthesizeCurrent(ctx) {
    const host = ctx.window;
    const item = host.current();
    if (!item || !item.reading)
        return;
    ctx.timers.autoPreview.stop();
    host.autoPreviewPending = false;
    if (host.appBackend.busy) {
        // 生成中のプレビューを使い、二重合成を避ける。
        if (host.pendingUtteranceId === item.utteranceId
                && host.pendingRevision === item.revision)
            host.autoplayPreview = true;
        return;
    }
    clearPlayback(ctx);
    host.autoplayPreview = true;
    host.pendingUtteranceId = item.utteranceId;
    host.pendingRevision = item.revision;
    host.appBackend.clearLogs();
    host.showLogWindow();
    host.appBackend.synthesize(host.buildSynthesisRequest(item));
}

function cancelSynthesis(ctx) {
    const host = ctx.window;
    if (!host.appBackend.busy || host.batchExportActive || !host.pendingUtteranceId.length)
        return;
    ctx.timers.autoPreview.stop();
    host.autoPreviewPending = false;
    host.autoplayPreview = false;
    host.appBackend.cancelSynthesis();
}

function scheduleAutoPreview(ctx) {
    const host = ctx.window;
    if (!host.appBackend.autoPreviewEnabled || host.batchExportActive
            || host.saveRequestPending || host.playbackQueueActive || !ctx.utterances.count)
        return;
    const item = host.current();
    if (!item || !item.reading)
        return;
    host.autoPreviewPending = true;
    ctx.timers.autoPreview.restart();
}

function scheduleExtendedEditorWaveform(ctx) {
    if (!ctx.editorContent.extendedPitchEditorVisible || ctx.window.hasCurrentSynthesisView())
        return;
    scheduleAutoPreview(ctx);
}

function scheduleTimingProsodyPreview(ctx, index) {
    const host = ctx.window;
    if (host.batchExportActive || index < 0 || index >= ctx.utterances.count)
        return;
    ctx.timers.timingProsody.utteranceId = ctx.utterances.get(index).utteranceId;
    ctx.timers.timingProsody.restart();
}

function refreshPreview(ctx) {
    const host = ctx.window;
    if (!host.appBackend.autoPreviewEnabled || host.batchExportActive
            || host.saveRequestPending || host.playbackQueueActive || !ctx.utterances.count) {
        host.autoPreviewPending = false;
        return;
    }
    if (host.appBackend.busy)
        return;
    host.autoPreviewPending = false;
    const item = host.current();
    if (!item || !item.reading || host.hasCurrentAudio())
        return;
    host.autoplayPreview = false;
    host.pendingUtteranceId = item.utteranceId;
    host.pendingRevision = item.revision;
    host.appBackend.synthesize(host.buildSynthesisRequest(item));
}

function seekPreview(ctx, positionMs) {
    const host = ctx.window;
    if (!host.hasCurrentAudio())
        return;
    if (ctx.player.playbackState === ctx.playingState)
        ctx.player.pause();
    const duration = ctx.player.duration;
    const clamped = Math.max(0, Math.min(duration > 0 ? duration : positionMs, positionMs));
    ctx.player.position = clamped;
}

function requestMissingProsodyPreview(ctx, index) {
    if (index < 0 || index >= ctx.utterances.count)
        return;
    ctx.window.pendingProsodyPreviewIndex = index;
    ctx.timers.prosodyPreview.restart();
}

function flushProsodyPreviewRequest(ctx) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    const index = host.pendingProsodyPreviewIndex;
    if (host.batchExportActive || index < 0 || index >= utterances.count)
        return;
    const item = utterances.get(index);
    if (!item.content.trim() || (!host.pendingProsodyPreviewRefresh && host.automaticProsodyReady(item)))
        return;
    if (host.pendingProsodyInFlight && host.pendingProsodyUtteranceId === item.utteranceId
            && host.pendingProsodyRevision === item.revision)
        return;
    const utteranceId = item.utteranceId;
    const revision = item.revision;
    ctx.qt.callLater(function() {
        const currentIndex = host.utteranceIndex(utteranceId);
        if (currentIndex !== host.selectedIndex || currentIndex < 0)
            return;
        const selected = utterances.get(currentIndex);
        if (selected.revision !== revision
                || (!host.pendingProsodyPreviewRefresh && host.automaticProsodyReady(selected)))
            return;
        if (host.pendingProsodyInFlight && host.pendingProsodyUtteranceId === utteranceId
                && host.pendingProsodyRevision === revision)
            return;
        host.requestProsodyPreview(currentIndex);
    });
}

function showReferenceIndexDialog(ctx) {
    const host = ctx.window;
    if (host.metadataReloadActive)
        return;
    host.metadataReloadStage = "referenceIndex";
    if (host.referenceIndexDialogShown)
        return;
    host.referenceIndexDialogShown = true;
    ctx.dialogs.metadataReloadDialog.open();
}

function cancelActiveReferenceIndexes(ctx) {
    const host = ctx.window;
    const jobs = host.appBackend.referenceIndexJobs || [];
    for (const job of jobs) {
        if (job.state === "queued" || job.state === "building")
            host.appBackend.cancelReferenceIndex(String(job.id));
    }
}

function saveCurrentAudio(ctx, withSidecars, toExportDirectory) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.appBackend.busy || host.batchExportActive || !host.current().reading.length)
        return;
    const item = host.current();
    clearPlayback(ctx);
    host.saveWithSidecars = withSidecars === true;
    host.saveToExportDirectory = toExportDirectory === true;
    host.saveRequestPending = true;
    host.pendingUtteranceId = item.utteranceId;
    host.pendingRevision = item.revision;
    host.appBackend.clearLogs();
    host.showLogWindow();
    host.appBackend.synthesize(host.buildSynthesisRequest(item));
}

function exportAllAudio(ctx) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.appBackend.busy || host.batchExportActive)
        return;
    const directory = host.appBackend.exportDirectory;
    // 書き出し先を作れないときは、合成を始める前に知らせる。
    if (!host.appBackend.exportFile(directory, "utautts.wav").toString().length) {
        host.showStatusNotice(host.translator.tr("main.exportDirectoryUnavailable", directory));
        return;
    }
    startBatchExport(ctx, host.appBackend.localFileUrl(directory), true, "export");
}

// WAVの保存は、できたときだけファイル名を知らせる。失敗の理由はエラーの通知とログに出る。
function saveAudioTo(ctx, destination, withSidecars) {
    const host = ctx.window;
    if (!destination || !destination.toString().length)
        return false;
    if (!host.appBackend.savePreview(destination, withSidecars === true))
        return false;
    const name = host.projectFileName(host.displayPath(destination));
    if (ctx.platform.isWeb) {
        host.webSavePending = true;
        host.webSaveName = name;
        return true;
    }
    host.showStatusNotice(host.translator.tr("main.saveWavDone", name));
    return true;
}

function handleSavePreviewFinished(ctx, success, fileName, error) {
    const host = ctx.window;
    if (!host.webSavePending)
        return;
    host.webSavePending = false;
    const name = String(fileName || "").length ? host.projectFileName(fileName)
                                                : host.webSaveName;
    host.webSaveName = "";
    if (success) {
        host.showStatusNotice(host.translator.tr("main.saveWavDone", name));
        return;
    }
    const detail = String(error || "").length ? String(error) : host.appBackend.error;
    host.showStatusNotice(detail.length ? detail : host.translator.tr("main.batchExport.failed"));
}

function openSaveAllDialog(ctx, withSidecars) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.appBackend.busy || host.batchExportActive)
        return;
    host.saveAllWithSidecars = withSidecars === true;
    if (ctx.platform.hasNativeFileDialog) {
        ctx.dialogs.saveAllDialog.open();
    } else {
        startBatchExport(ctx, host.appBackend.defaultSaveFile("utautts.wav"), host.saveAllWithSidecars);
    }
}

function openDragExportDialog(ctx, selectedOnly) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.appBackend.busy || host.batchExportActive)
        return;
    if (selectedOnly && !host.current().reading.length)
        return;
    host.dragExportSelectedOnly = selectedOnly;
    ctx.dialogs.frameRateDialog.open();
}

function buildExportQueue(ctx, selectedOnly) {
    const host = ctx.window;
    const queue = [];
    if (selectedOnly) {
        if (ctx.utterances.count && host.current().reading.length)
            queue.push(host.selectedIndex);
        return queue;
    }
    for (let index = 0; index < ctx.utterances.count; ++index) {
        if (ctx.utterances.get(index).reading.length)
            queue.push(index);
    }
    return queue;
}

function beginBatchExport(ctx, directory, mode, queue, withSidecars) {
    const host = ctx.window;
    if (!directory || !directory.toString().length || !queue.length || host.appBackend.busy)
        return;
    // Web版は1件ずつダウンロードせず、ZIPにまとめて最後に1回だけ保存する。
    // デスクトップではbeginBatchArchiveがfalseを返すので、フォルダへ保存する。
    host.batchArchiveActive = mode === "save"
            && host.appBackend.beginBatchArchive("utautts-wav.zip");
    host.batchExportDirectory = directory;
    host.batchExportMode = mode;
    host.batchExportWithSidecars = withSidecars === true;
    host.batchExportQueue = queue;
    host.batchExportNameCounts = ({});
    host.batchExportOriginalIndex = host.selectedIndex;
    host.batchExportIndex = 0;
    host.batchExportCompleted = 0;
    host.batchExportCancelRequested = false;
    host.batchArchiveWaiting = false;
    host.dragExportFiles = [];
    host.batchExportActive = true;
    host.batchAnalysisUtteranceId = "";
    clearPlayback(ctx);
    host.pendingUtteranceId = "";
    host.pendingRevision = -1;
    host.pendingProsodyRequestId = "";
    host.pendingProsodyInFlight = false;
    host.pendingProsodyUtteranceId = "";
    host.pendingProsodyRevision = -1;
    host.appBackend.clearLogs();
    host.showLogWindow();
    ctx.dialogs.batchExportProgressDialog.open();
    ctx.qt.callLater(function() { synthesizeBatchItem(ctx); });
}

function startBatchExport(ctx, directory, withSidecars, mode) {
    const queue = [];
    for (let index = 0; index < ctx.utterances.count; ++index) {
        const item = ctx.utterances.get(index);
        if (item.reading.length || item.content.trim().length)
            queue.push(index);
    }
    beginBatchExport(ctx, directory, mode || "save", queue, withSidecars);
}

function startDragExport(ctx, directory) {
    const host = ctx.window;
    if (!directory || !directory.toString().length)
        return;
    const queue = buildExportQueue(ctx, host.dragExportSelectedOnly);
    if (!queue.length)
        return;
    host.batchExportDirectory = directory;
    host.dragExportReady = false;
    beginBatchExport(ctx, host.batchExportDirectory, "drag", queue);
}

function synthesizeBatchItem(ctx) {
    const host = ctx.window;
    if (!host.batchExportActive)
        return;
    if (host.batchExportCancelRequested) {
        finishBatchExport(ctx, false);
        return;
    }
    if (host.batchAnalysisUtteranceId.length)
        return;
    if (host.appBackend.busy) {
        ctx.qt.callLater(function() { synthesizeBatchItem(ctx); });
        return;
    }
    while (host.batchExportIndex < host.batchExportQueue.length) {
        const index = host.batchExportQueue[host.batchExportIndex];
        const item = ctx.utterances.get(index);
        if (!item.reading.length) {
            host.batchAnalysisUtteranceId = item.utteranceId;
            host.analyzeUtterance(index);
            return;
        }
        host.batchExportIndex += 1;
        host.selectUtterance(index);
        const requestItem = ctx.utterances.get(index);
        host.pendingUtteranceId = requestItem.utteranceId;
        host.pendingRevision = requestItem.revision;
        host.appBackend.synthesize(host.buildSynthesisRequest(requestItem));
        return;
    }
    finishBatchExport(ctx, true);
}

// 書き出しの途中で止める。合成中の1件は終わってから止める。
function cancelBatchExport(ctx) {
    const host = ctx.window;
    if (!host.batchExportActive)
        return;
    host.batchExportCancelRequested = true;
    if (!host.appBackend.busy)
        finishBatchExport(ctx, false);
}

function finishBatchExport(ctx, success, archiveError) {
    const host = ctx.window;
    if (!host.batchExportActive)
        return;
    const cancelled = host.batchExportCancelRequested;
    const wasDragExport = host.batchExportMode === "drag";
    // Web版の一括書き出しは、ここでZIPを1回だけ保存する。
    if (host.batchArchiveActive) {
        host.batchArchiveActive = false;
        if (!success) {
            host.appBackend.cancelBatchArchive();
        } else if (ctx.platform.isWeb) {
            host.batchArchiveWaiting = true;
            if (!host.appBackend.finishBatchArchive()) {
                host.batchArchiveWaiting = false;
                success = false;
            } else {
                return;
            }
        } else if (!host.appBackend.finishBatchArchive()) {
            success = false;
        }
    }
    host.batchArchiveWaiting = false;
    const dragExportSucceeded = success && wasDragExport;
    const files = host.dragExportFiles.slice();
    host.batchExportActive = false;
    ctx.dialogs.batchExportProgressDialog.close();
    host.batchExportCancelRequested = false;
    host.batchAnalysisUtteranceId = "";
    host.batchExportMode = "";
    host.batchExportQueue = [];
    host.pendingUtteranceId = "";
    host.pendingRevision = -1;
    const extraError = String(archiveError || "");
    const failureDetail = success || cancelled ? ""
            : extraError.length ? extraError
            : host.appBackend.error.length ? host.appBackend.error : host.playbackError;
    host.showStatusNotice(host.translator.tr(success ? "main.batchExport.done"
                                                 : cancelled ? "main.batchExport.cancelled"
                                                              : "main.batchExport.failed")
                            + (failureDetail.length ? "\n" + failureDetail : ""));
    if (ctx.utterances.count)
        host.selectUtterance(Math.min(host.batchExportOriginalIndex, ctx.utterances.count - 1));
    if (success && (host.appBackend.closeLogOnSuccess || wasDragExport))
        host.closeLogWindow();
    if (dragExportSucceeded && files.length) {
        host.dragExportFiles = dragFilesWithExo(ctx, files);
        host.dragExportReady = true;
        if (ctx.dragTargetLoader.item)
            host.showAuxiliaryWindow(ctx.dragTargetLoader.item);
    } else if (!success && wasDragExport) {
        host.dragExportReady = false;
    }
}

function handleBatchArchiveFinished(ctx, success, fileName, error) {
    const host = ctx.window;
    if (!host.batchArchiveWaiting || !host.batchExportActive)
        return;
    host.batchArchiveWaiting = false;
    finishBatchExport(ctx, success, error || "");
}

function dragFilesWithExo(ctx, files) {
    const host = ctx.window;
    const exo = host.appBackend.writeDragExo(host.batchExportDirectory, files, host.dragExportFrameRate);
    return exo && exo.toString().length ? [exo] : files;
}

function clearSynthesisView(ctx) {
    const host = ctx.window;
    host.synthesisUnits = [];
    host.synthesisWaveformMin = [];
    host.synthesisWaveformMax = [];
    host.synthesisPitchBase = null;
    host.synthesisDurationMs = 0;
    host.synthesisLeadingMarginMs = 0;
    host.synthesisViewUtteranceId = "";
    host.synthesisViewRevision = -1;
    host.synthesisViewStale = false;
}

function updateSynthesisViewFromBackend(ctx, utteranceId, revision) {
    const host = ctx.window;
    let result;
    try {
        result = JSON.parse(host.appBackend.synthesisJson || "{}");
    } catch (error) {
        clearSynthesisView(ctx);
        return;
    }
    if (!result || !Array.isArray(result.units)) {
        clearSynthesisView(ctx);
        return;
    }
    host.synthesisUnits = host.copySequence(result.units);
    host.synthesisWaveformMin = host.copySequence(result.waveform_min);
    host.synthesisWaveformMax = host.copySequence(result.waveform_max);
    host.synthesisPitchBase = result.pitch_base && Array.isArray(result.pitch_base.hz)
            ? result.pitch_base : null;
    host.synthesisDurationMs = Number(result.duration_ms) || 0;
    host.synthesisLeadingMarginMs = Number(result.leading_margin_ms) || 0;
    host.synthesisViewUtteranceId = String(utteranceId || "");
    host.synthesisViewRevision = Number(revision);
    host.synthesisViewStale = false;
}

function hasCurrentSynthesisView(ctx) {
    const host = ctx.window;
    if (!ctx.utterances.count || !host.synthesisUnits.length || host.synthesisViewStale)
        return false;
    const item = host.current();
    return !!item
            && host.synthesisViewUtteranceId === item.utteranceId
            && host.synthesisViewRevision === item.revision;
}

function hasCurrentSynthesisLayout(ctx) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.synthesisViewRevision < 0)
        return false;
    const item = host.current();
    return !!item && host.synthesisViewUtteranceId === item.utteranceId;
}

function extendedEditorUnits(ctx, morae, durations, positions,
                             defaultMoraDuration, defaultPauseDuration) {
    const host = ctx.window;
    if (hasCurrentSynthesisView(ctx))
        return host.synthesisUnits;

    const source = host.copySequence(morae);
    const durationValues = host.copySequence(durations);
    const positionValues = host.copySequence(positions);
    const hasPositions = positionValues.length >= source.length
            && source.every((value, index) =>
                                Number.isFinite(Number(positionValues[index])));
    const units = [];
    let fallbackStart = 0;
    for (let index = 0; index < source.length; ++index) {
        const mora = source[index] || {};
        const pause = !!mora.pause;
        const fallbackDuration = Number(pause ? defaultPauseDuration : defaultMoraDuration);
        const defaultDuration = Number.isFinite(fallbackDuration)
                ? Math.max(pause ? 0 : 20, fallbackDuration)
                : (pause ? 180 : 120);
        const start = hasPositions
                ? Math.max(0, Number(positionValues[index]))
                : fallbackStart;
        let duration = defaultDuration;
        if (hasPositions && index + 1 < source.length)
            duration = Math.max(20, Number(positionValues[index + 1]) - start);
        else if (!hasPositions && Number.isFinite(Number(durationValues[index]))
                 && Number(durationValues[index]) > 0)
            duration = Math.max(20, Number(durationValues[index]));
        if (!pause) {
            const text = String(mora.mora || "");
            units.push({
                position: index,
                role: "mora",
                mora: text,
                alias: text,
                note_start_ms: start,
                duration_ms: duration
            });
        }
        fallbackStart = Math.max(fallbackStart, start + duration);
    }
    return units;
}
