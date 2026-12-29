// 編集履歴のスナップショットとundo/redo。QMLのidに依存せず、ctxで受け取る。
// ctx = {window: ApplicationWindow相当, utterances: ListModel, mergeTimer: Timer}

const PROSODY_FIELDS = ["voicebankId", "modelId", "aliasPolicy", "phonemizer", "tone", "color", "moraDuration",
                        "pauseDuration", "intonation"];
const RENDER_FIELDS = ["renderer", "resampler", "wavtool", "flagEntriesJson"];
const SETTING_FIELDS = PROSODY_FIELDS.concat(RENDER_FIELDS, ["leadingPreutterance", "imagePath"]);
const TEXT_FIELDS = ["content", "reading", "moraeJson"];
const EDIT_FIELDS = ["pointsJson", "pitchFramesJson", "moraDurationsJson", "moraPositionsJson",
                     "phonemeOverridesJson", "manualPitchEdited", "manualMoraDurationEdited", "applyPitch"];
const AUTO_FIELDS = ["autoPointsJson", "autoPitchFramesJson", "autoFrameMs",
                     "autoMoraDurationsJson", "autoMoraPositionsJson"];
const PROJECT_FIELDS = ["content", "language"].concat(PROSODY_FIELDS, RENDER_FIELDS, ["leadingPreutterance"], EDIT_FIELDS);
const HISTORY_FIELDS = ["utteranceId", "language", "trainingAccepted", "labEntryId"]
        .concat(TEXT_FIELDS, SETTING_FIELDS, EDIT_FIELDS, AUTO_FIELDS);

function affectsProsody(field) {
    return field === "applyPitch" || PROSODY_FIELDS.includes(field);
}

// 削除した発話を戻せるよう、編集対象だけでなく発話の全項目を控える。
function historyUtterance(item) {
    const saved = {};
    for (const key of HISTORY_FIELDS)
        saved[key] = item[key];
    return saved;
}

function savedUtteranceItem(saved) {
    return {
        utteranceId: String(saved.utteranceId || ""),
        content: String(saved.content || ""),
        language: String(saved.language || ""),
        phonemizer: String(saved.phonemizer || "auto"),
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

// restoreUtteranceListは、模型の発話を控えた並びに合わせる。消えた発話は戻し、増えた発話は消す。
function restoreUtteranceList(ctx, savedItems) {
    const utterances = ctx.utterances;
    const savedIds = [];
    for (let index = 0; index < savedItems.length; ++index)
        savedIds.push(String(savedItems[index].utteranceId || ""));
    for (let index = utterances.count - 1; index >= 0; --index) {
        if (savedIds.indexOf(String(utterances.get(index).utteranceId)) < 0)
            utterances.remove(index);
    }
    for (let index = 0; index < savedItems.length; ++index) {
        const current = ctx.window.utteranceIndex(savedIds[index]);
        if (current === index)
            continue;
        if (current >= 0)
            utterances.move(current, index, 1);
        else
            utterances.insert(index, savedUtteranceItem(savedItems[index]));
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
        const item = savedUtteranceItem(ctx.utterances.get(index));
        if (!item.manualPitchEdited)
            item.pointsJson = item.pitchFramesJson = "[]";
        if (!item.manualMoraDurationEdited)
            item.moraDurationsJson = item.moraPositionsJson = "[]";
        items.push(PROJECT_FIELDS.map(key => item[key]));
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
    restoreUtteranceList(ctx, savedItems);
    let textRestored = false;
    for (let savedIndex = 0; savedIndex < savedItems.length; ++savedIndex) {
        const saved = savedItems[savedIndex];
        const index = host.utteranceIndex(String(saved.utteranceId || ""));
        if (index < 0)
            continue;
        const item = savedUtteranceItem(ctx.utterances.get(index));
        const restored = savedUtteranceItem(saved);
        const changed = key => item[key] !== restored[key];
        const speechChanged = changed("language");
        const textChanged = TEXT_FIELDS.some(changed);
        const settings = SETTING_FIELDS.filter(key => saved[key] !== undefined && changed(key));
        const prosodyChanged = speechChanged || textChanged || changed("applyPitch")
                || settings.some(affectsProsody);
        if (!speechChanged && !textChanged && !settings.length && !EDIT_FIELDS.some(changed))
            continue;
        if (textChanged)
            textRestored = true;
        const fields = TEXT_FIELDS.concat(EDIT_FIELDS, settings);
        if (speechChanged)
            fields.push("language");
        if (prosodyChanged)
            fields.push(...AUTO_FIELDS);
        for (const key of fields) {
            if (changed(key))
                ctx.utterances.setProperty(index, key, restored[key]);
        }
        if (settings.some(key => RENDER_FIELDS.includes(key)))
            host.flagRevision += 1;
        if (speechChanged && host.synthesisViewUtteranceId === item.utteranceId)
            host.clearSynthesisView();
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

function moveHistory(ctx, source, target) {
    const host = ctx.window;
    endHistoryGesture(ctx);
    const stack = host[source];
    const current = historySnapshot(ctx);
    if (!restoreHistorySnapshot(ctx, stack[stack.length - 1]))
        return;
    host[source] = stack.slice(0, -1);
    host[target] = limitedHistory(host[target], current);
}

function undo(ctx) {
    if (ctx.window.canUndo)
        moveHistory(ctx, "undoStack", "redoStack");
}

function redo(ctx) {
    if (ctx.window.canRedo)
        moveHistory(ctx, "redoStack", "undoStack");
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {historyUtterance, historySnapshot, editableFingerprint, limitedHistory,
                       beginHistoryChange, endHistoryGesture, resetHistory, clearEditHistory,
                       restoreHistorySnapshot, undo, redo};
