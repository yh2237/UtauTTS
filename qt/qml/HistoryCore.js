// 編集履歴のスナップショットとundo/redo。QMLのidに依存せず、ctxで受け取る。
// ctx = {window: ApplicationWindow相当, utterances: ListModel, mergeTimer: Timer}

// 削除した発話を戻せるよう、編集対象だけでなく発話の全項目を控える。
function historyUtterance(item) {
    return {
        utteranceId: item.utteranceId,
        content: item.content,
        language: item.language,
        phonemizer: item.phonemizer,
        method: item.method,
        reading: item.reading,
        moraeJson: item.moraeJson,
        pointsJson: item.pointsJson,
        pitchFramesJson: item.pitchFramesJson,
        moraDurationsJson: item.moraDurationsJson,
        moraPositionsJson: item.moraPositionsJson,
        autoPointsJson: item.autoPointsJson,
        autoPitchFramesJson: item.autoPitchFramesJson,
        autoFrameMs: item.autoFrameMs,
        autoMoraDurationsJson: item.autoMoraDurationsJson,
        autoMoraPositionsJson: item.autoMoraPositionsJson,
        phonemeOverridesJson: item.phonemeOverridesJson,
        manualPitchEdited: item.manualPitchEdited,
        manualMoraDurationEdited: item.manualMoraDurationEdited,
        trainingAccepted: item.trainingAccepted,
        labEntryId: item.labEntryId,
        voicebankId: item.voicebankId,
        imagePath: item.imagePath,
        modelId: item.modelId,
        aliasPolicy: item.aliasPolicy,
        renderer: item.renderer,
        resampler: item.resampler,
        wavtool: item.wavtool,
        flagEntriesJson: item.flagEntriesJson,
        tone: item.tone,
        color: item.color,
        moraDuration: item.moraDuration,
        pauseDuration: item.pauseDuration,
        leadingPreutterance: item.leadingPreutterance,
        intonation: item.intonation,
        applyPitch: item.applyPitch
    };
}

function savedUtteranceItem(saved) {
    return {
        utteranceId: String(saved.utteranceId || ""),
        content: String(saved.content || ""),
        language: String(saved.language || ""),
        phonemizer: String(saved.phonemizer || "auto"),
        method: String(saved.method || ""),
        reading: String(saved.reading || ""),
        moraeJson: String(saved.moraeJson || "[]"),
        pointsJson: String(saved.pointsJson || "[]"),
        pitchFramesJson: String(saved.pitchFramesJson || "[]"),
        moraDurationsJson: String(saved.moraDurationsJson || "[]"),
        moraPositionsJson: String(saved.moraPositionsJson || "[]"),
        autoPointsJson: String(saved.autoPointsJson || "[]"),
        autoPitchFramesJson: String(saved.autoPitchFramesJson || "[]"),
        autoFrameMs: Number(saved.autoFrameMs) || 10,
        autoMoraDurationsJson: String(saved.autoMoraDurationsJson || "[]"),
        autoMoraPositionsJson: String(saved.autoMoraPositionsJson || "[]"),
        phonemeOverridesJson: String(saved.phonemeOverridesJson || "[]"),
        manualPitchEdited: !!saved.manualPitchEdited,
        manualMoraDurationEdited: !!saved.manualMoraDurationEdited,
        trainingAccepted: !!saved.trainingAccepted,
        labEntryId: String(saved.labEntryId || ""),
        voicebankId: String(saved.voicebankId || ""),
        imagePath: String(saved.imagePath || ""),
        modelId: String(saved.modelId || ""),
        aliasPolicy: String(saved.aliasPolicy || ""),
        renderer: String(saved.renderer || ""),
        resampler: String(saved.resampler || ""),
        wavtool: String(saved.wavtool || ""),
        flagEntriesJson: String(saved.flagEntriesJson || "[]"),
        tone: String(saved.tone || ""),
        color: String(saved.color || ""),
        moraDuration: Number(saved.moraDuration) || 0,
        pauseDuration: Number(saved.pauseDuration) || 0,
        leadingPreutterance: Number(saved.leadingPreutterance) || 0,
        intonation: Number(saved.intonation) || 0,
        applyPitch: saved.applyPitch === undefined ? true : !!saved.applyPitch,
        revision: 0
    };
}

function restoreUtteranceList(ctx, savedItems) {
    const utterances = ctx.utterances;
    const savedIds = [];
    const savedIdSet = Object.create(null);
    for (let index = 0; index < savedItems.length; ++index) {
        const id = String(savedItems[index].utteranceId || "");
        savedIds.push(id);
        savedIdSet[id] = true;
    }
    for (let index = utterances.count - 1; index >= 0; --index) {
        if (!savedIdSet[String(utterances.get(index).utteranceId)])
            utterances.remove(index);
    }
    const positionById = Object.create(null);
    for (let index = 0; index < utterances.count; ++index)
        positionById[String(utterances.get(index).utteranceId)] = index;
    for (let index = 0; index < savedItems.length; ++index) {
        const id = savedIds[index];
        const current = positionById[id] !== undefined ? positionById[id] : -1;
        if (current === index)
            continue;
        if (current >= 0) {
            utterances.move(current, index, 1);
            const from = Math.min(current, index);
            const to = Math.max(current, index);
            for (let i = from; i <= to; ++i)
                positionById[String(utterances.get(i).utteranceId)] = i;
        } else {
            utterances.insert(index, savedUtteranceItem(savedItems[index]));
            for (let i = index; i < utterances.count; ++i)
                positionById[String(utterances.get(i).utteranceId)] = i;
        }
    }
}

function historySnapshot(ctx) {
    const items = [];
    for (let index = 0; index < ctx.utterances.count; ++index)
        items.push(historyUtterance(ctx.utterances.get(index)));
    return JSON.stringify(items);
}

function editableFingerprint(ctx) {
    const items = [];
    for (let index = 0; index < ctx.utterances.count; ++index) {
        const item = ctx.utterances.get(index);
        items.push({
            content: item.content,
            language: item.language,
            phonemizer: item.phonemizer,
            method: item.method,
            voicebankId: item.voicebankId,
            modelId: item.modelId,
            aliasPolicy: item.aliasPolicy,
            renderer: item.renderer,
            resampler: item.resampler,
            wavtool: item.wavtool,
            flagEntriesJson: item.flagEntriesJson || "[]",
            tone: item.tone,
            color: item.color,
            moraDuration: item.moraDuration,
            pauseDuration: item.pauseDuration,
            leadingPreutterance: item.leadingPreutterance,
            intonation: item.intonation,
            applyPitch: item.applyPitch,
            pointsJson: item.manualPitchEdited ? item.pointsJson : "[]",
            pitchFramesJson: item.manualPitchEdited ? item.pitchFramesJson : "[]",
            moraDurationsJson: item.manualMoraDurationEdited ? item.moraDurationsJson : "[]",
            moraPositionsJson: item.manualMoraDurationEdited ? item.moraPositionsJson : "[]",
            phonemeOverridesJson: item.phonemeOverridesJson || "[]",
            manualPitchEdited: item.manualPitchEdited,
            manualMoraDurationEdited: item.manualMoraDurationEdited
        });
    }
    return JSON.stringify(items);
}

function limitedHistory(stack, snapshot) {
    const result = stack.slice();
    result.push(snapshot);
    if (result.length > 100)
        result.shift();
    return result;
}

function beginHistoryChange(ctx, key, merge) {
    const host = ctx.window;
    if (host.historyRestoring || host.historyGroupStarted)
        return;
    if (host.historyGroupKey.length) {
        host.historyGroupStarted = true;
        key = host.historyGroupKey;
        merge = false;
    }
    const normalizedKey = String(key || "");
    if (merge && normalizedKey.length && host.historyMergeKey === normalizedKey) {
        ctx.mergeTimer.restart();
        return;
    }
    host.undoStack = limitedHistory(host.undoStack, historySnapshot(ctx));
    host.redoStack = [];
    host.historyMergeKey = merge ? normalizedKey : "";
    if (merge)
        ctx.mergeTimer.restart();
    else
        ctx.mergeTimer.stop();
}

function endHistoryGesture(ctx) {
    ctx.window.historyMergeKey = "";
    ctx.mergeTimer.stop();
}

function resetHistory(ctx, markDirty) {
    const host = ctx.window;
    host.undoStack = [];
    host.redoStack = [];
    endHistoryGesture(ctx);
    host.savedProjectFingerprint = markDirty ? "__unsaved_project__" : editableFingerprint(ctx);
    host.projectDirty = !!markDirty;
}

function clearEditHistory(ctx) {
    const host = ctx.window;
    host.undoStack = [];
    host.redoStack = [];
    endHistoryGesture(ctx);
}

// 右メニューの値。PROSODY_FIELDSは変えると自動の抑揚を作り直す値で、戻すときは控えた自動の抑揚も戻す。
const SETTING_FIELDS = ["voicebankId", "imagePath", "modelId", "aliasPolicy", "phonemizer", "renderer", "resampler",
                        "wavtool", "flagEntriesJson", "tone", "color", "moraDuration", "pauseDuration",
                        "leadingPreutterance", "intonation"];
const PROSODY_FIELDS = ["voicebankId", "modelId", "aliasPolicy", "phonemizer", "tone", "color", "moraDuration",
                        "pauseDuration", "intonation"];

function restoreHistorySnapshot(ctx, snapshot) {
    const host = ctx.window;
    let savedItems;
    try {
        savedItems = JSON.parse(snapshot);
    } catch (error) {
        return false;
    }
    if (!Array.isArray(savedItems))
        return false;

    host.historyRestoring = true;
    host.clearPlayback();
    host.pendingProsodyRequestId = "";
    host.pendingProsodyInFlight = false;
    host.pendingProsodyUtteranceId = "";
    host.pendingProsodyRevision = -1;
    host.pendingProsodyPreviewRefresh = false;
    if (host.pendingAnalysisById) {
        const invalidated = {};
        for (const id of Object.keys(host.pendingAnalysisById))
            invalidated[id] = { invalidated: true };
        host.pendingAnalysisById = invalidated;
    }
    restoreUtteranceList(ctx, savedItems);
    let textRestored = false;
    for (let savedIndex = 0; savedIndex < savedItems.length; ++savedIndex) {
        const saved = savedItems[savedIndex];
        const savedId = String(saved.utteranceId || "");
        let index = savedIndex < ctx.utterances.count
                && String(ctx.utterances.get(savedIndex).utteranceId) === savedId
                ? savedIndex : host.utteranceIndex(savedId);
        if (index < 0)
            continue;
        const item = ctx.utterances.get(index);
        const savedApplyPitch = saved.applyPitch === undefined ? true : !!saved.applyPitch;
        const speechChanged = item.language !== saved.language || item.method !== saved.method;
        const textChanged = item.content !== saved.content
                || item.reading !== (saved.reading || "")
                || item.moraeJson !== (saved.moraeJson || "[]");
        if (textChanged)
            textRestored = true;
        const settings = SETTING_FIELDS.filter(key => saved[key] !== undefined && item[key] !== saved[key]);
        const prosodyChanged = speechChanged || textChanged || item.applyPitch !== savedApplyPitch
                || settings.some(key => PROSODY_FIELDS.indexOf(key) >= 0);
        if (!speechChanged && !settings.length
                && item.content === saved.content
                && item.reading === saved.reading
                && item.moraeJson === saved.moraeJson
                && item.pointsJson === saved.pointsJson
                && item.pitchFramesJson === saved.pitchFramesJson
                && item.moraDurationsJson === saved.moraDurationsJson
                && item.moraPositionsJson === saved.moraPositionsJson
                && item.phonemeOverridesJson === saved.phonemeOverridesJson
                && item.manualPitchEdited === !!saved.manualPitchEdited
                && item.manualMoraDurationEdited === !!saved.manualMoraDurationEdited
                && item.applyPitch === savedApplyPitch)
            continue;
        ctx.utterances.setProperty(index, "content", String(saved.content || ""));
        ctx.utterances.setProperty(index, "reading", String(saved.reading || ""));
        ctx.utterances.setProperty(index, "moraeJson", String(saved.moraeJson || "[]"));
        ctx.utterances.setProperty(index, "pointsJson", String(saved.pointsJson || "[]"));
        ctx.utterances.setProperty(index, "pitchFramesJson", String(saved.pitchFramesJson || "[]"));
        ctx.utterances.setProperty(index, "moraDurationsJson", String(saved.moraDurationsJson || "[]"));
        ctx.utterances.setProperty(index, "moraPositionsJson", String(saved.moraPositionsJson || "[]"));
        ctx.utterances.setProperty(index, "phonemeOverridesJson",
                                   String(saved.phonemeOverridesJson || "[]"));
        ctx.utterances.setProperty(index, "manualPitchEdited", !!saved.manualPitchEdited);
        ctx.utterances.setProperty(index, "manualMoraDurationEdited", !!saved.manualMoraDurationEdited);
        ctx.utterances.setProperty(index, "applyPitch", savedApplyPitch);
        for (const key of settings)
            ctx.utterances.setProperty(index, key, saved[key]);
        if (settings.some(key => ["renderer", "resampler", "wavtool", "flagEntriesJson"].indexOf(key) >= 0))
            host.flagRevision += 1;
        // 言語と方式を戻すときは、一緒に変わる項目も控えたものに戻す。
        if (speechChanged) {
            ctx.utterances.setProperty(index, "language", String(saved.language));
            ctx.utterances.setProperty(index, "phonemizer", String(saved.phonemizer));
            ctx.utterances.setProperty(index, "method", String(saved.method));
            ctx.utterances.setProperty(index, "modelId", String(saved.modelId));
            if (host.synthesisViewUtteranceId === item.utteranceId)
                host.clearSynthesisView();
        }
        if (prosodyChanged) {
            ctx.utterances.setProperty(index, "autoPointsJson", String(saved.autoPointsJson || "[]"));
            ctx.utterances.setProperty(index, "autoPitchFramesJson", String(saved.autoPitchFramesJson || "[]"));
            ctx.utterances.setProperty(index, "autoFrameMs", Number(saved.autoFrameMs) || 10);
            ctx.utterances.setProperty(index, "autoMoraDurationsJson", String(saved.autoMoraDurationsJson || "[]"));
            ctx.utterances.setProperty(index, "autoMoraPositionsJson", String(saved.autoMoraPositionsJson || "[]"));
        }
        host.markUtteranceDirty(index, false);
    }
    if (ctx.utterances.count) {
        host.selectedIndex = Math.max(0, Math.min(host.selectedIndex, ctx.utterances.count - 1));
        host.selectUtterance(host.selectedIndex);
    } else {
        host.selectedIndex = 0;
        if (typeof host.clearEditors === "function")
            host.clearEditors();
        if (typeof host.syncSpeechCombos === "function")
            host.syncSpeechCombos();
    }
    if ((textRestored || !ctx.utterances.count) && ctx.textAnalysisTimer
            && typeof ctx.textAnalysisTimer.stop === "function")
        ctx.textAnalysisTimer.stop();
    host.historyRestoring = false;
    host.projectDirty = editableFingerprint(ctx) !== host.savedProjectFingerprint;
    return true;
}

function undo(ctx) {
    const host = ctx.window;
    if (!host.canUndo)
        return;
    endHistoryGesture(ctx);
    const previous = host.undoStack[host.undoStack.length - 1];
    const remaining = host.undoStack.slice(0, host.undoStack.length - 1);
    const currentSnapshot = historySnapshot(ctx);
    if (!restoreHistorySnapshot(ctx, previous))
        return;
    host.undoStack = remaining;
    host.redoStack = limitedHistory(host.redoStack, currentSnapshot);
}

function redo(ctx) {
    const host = ctx.window;
    if (!host.canRedo)
        return;
    endHistoryGesture(ctx);
    const next = host.redoStack[host.redoStack.length - 1];
    const remaining = host.redoStack.slice(0, host.redoStack.length - 1);
    const currentSnapshot = historySnapshot(ctx);
    if (!restoreHistorySnapshot(ctx, next))
        return;
    host.redoStack = remaining;
    host.undoStack = limitedHistory(host.undoStack, currentSnapshot);
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {historyUtterance, historySnapshot, editableFingerprint, limitedHistory,
                       beginHistoryChange, endHistoryGesture, resetHistory, clearEditHistory,
                       restoreHistorySnapshot, undo, redo};
