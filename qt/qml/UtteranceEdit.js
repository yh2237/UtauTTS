.pragma library
.import "QmlCore.js" as QmlCore
.import "UtteranceData.js" as UtteranceData
.import "MoraPositions.js" as MoraPositions
.import "FlagUtils.js" as FlagUtils
.import "UnitOverrides.js" as UnitOverrides
.import "HistoryCore.js" as HistoryCore

// 発話の編集と選択。ctxはwindow・utterances・editorContent・qt・listContain・textAnalysisTimerを持つ。

function current(ctx) {
    return ctx.window.current();
}

function utteranceIndex(ctx, id) {
    return ctx.window.utteranceIndex(id);
}

function utteranceFlagEntries(item) {
    return item ? FlagUtils.decodeEntries(item.flagEntriesJson) : [];
}

function editorUnits(ctx) {
    return ctx.editorContent.phonemeEditor.units || [];
}

function updateUtteranceFlags(ctx, entries, utteranceId) {
    const host = ctx.window;
    const index = utteranceId ? host.utteranceIndex(utteranceId) : host.selectedIndex;
    if (index < 0 || index >= ctx.utterances.count)
        return;
    const encoded = FlagUtils.encodeEntries(FlagUtils.normalizeEntries(entries));
    const item = ctx.utterances.get(index);
    if (String(item.flagEntriesJson || "[]") === encoded)
        return;
    host.beginHistoryChange("flags:" + item.utteranceId, true);
    ctx.utterances.setProperty(index, "flagEntriesJson", encoded);
    host.flagRevision += 1;
    markUtteranceDirty(ctx, index, true);
    if (index === host.selectedIndex)
        host.scheduleAutoPreview();
}

function updateUnitFlags(ctx, targets, before, after) {
    const host = ctx.window;
    if (!ctx.utterances.count || host.selectedIndex < 0 || host.selectedIndex >= ctx.utterances.count)
        return;
    const indices = (typeof targets === "number" ? [targets] : FlagUtils.toArray(targets))
            .map(Number).filter(i => Number.isInteger(i) && i >= 0);
    if (!indices.length)
        return;
    const item = ctx.utterances.get(host.selectedIndex);
    const units = editorUnits(ctx);
    const descriptors = host.activeFlagDescriptors(item.renderer, item.resampler);
    const initial = UnitOverrides.normalize(host.decodeSequence(item.phonemeOverridesJson));
    const beforeEncoded = JSON.stringify(initial);
    const byUnit = UnitOverrides.findByUnit(initial, units);
    const changes = [];
    for (const index of indices) {
        const currentOverride = index < byUnit.length ? byUnit[index] : UnitOverrides.find(initial, units, index);
        const next = FlagUtils.applyChanges(currentOverride ? currentOverride.flag_entries : [], before, after, descriptors);
        changes.push(next.length
                ? { index: index, key: "flag_entries", value: next }
                : { index: index, key: "flag_entries", remove: true });
    }
    const overrides = UnitOverrides.updateFields(initial, units, changes);
    const encoded = JSON.stringify(overrides);
    if (encoded === beforeEncoded)
        return;
    host.beginHistoryChange("unit-flags:" + item.utteranceId, true);
    ctx.utterances.setProperty(host.selectedIndex, "phonemeOverridesJson", encoded);
    host.flagRevision += 1;
    markUtteranceDirty(ctx, host.selectedIndex, true);
    host.scheduleAutoPreview();
}

function updateSpeechLanguage(ctx, language, phonemizer, method) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    const item = current(ctx);
    const targetLanguage = QmlCore.normalizeLanguage(language);
    if (QmlCore.normalizeLanguage(item.language) === targetLanguage)
        return;
    const nextMethod = method || host.normalizeMethod(item.method, targetLanguage);
    if (!host.languageOptions(nextMethod).some(option => option.id === targetLanguage && option.available))
        return;
    host.beginHistoryChange("speech:" + item.utteranceId, true);
    utterances.setProperty(host.selectedIndex, "language", targetLanguage);
    utterances.setProperty(host.selectedIndex, "phonemizer", phonemizer);
    utterances.setProperty(host.selectedIndex, "method", nextMethod);
    utterances.setProperty(host.selectedIndex, "modelId", host.defaultModelIdForLanguage(targetLanguage));
    utterances.setProperty(host.selectedIndex, "reading", "");
    utterances.setProperty(host.selectedIndex, "moraeJson", "[]");
    utterances.setProperty(host.selectedIndex, "phonemeOverridesJson", "[]");
    // 言語が変わるとモーラが別物になるので、モーラごとの手動の編集は引き継がない。
    utterances.setProperty(host.selectedIndex, "pointsJson", "[]");
    utterances.setProperty(host.selectedIndex, "pitchFramesJson", "[]");
    utterances.setProperty(host.selectedIndex, "moraDurationsJson", "[]");
    utterances.setProperty(host.selectedIndex, "moraPositionsJson", "[]");
    utterances.setProperty(host.selectedIndex, "manualPitchEdited", false);
    utterances.setProperty(host.selectedIndex, "manualMoraDurationEdited", false);
    host.clearSynthesisView();
    clearAutomaticProsody(ctx, host.selectedIndex);
    markUtteranceDirty(ctx, host.selectedIndex);
    syncEditors(ctx, current(ctx));
    ctx.qt.callLater(function() { syncSpeechCombos(ctx); });
    host.analyzeUtterance(host.selectedIndex);
}

function updateVoicebank(ctx, voicebankId) {
    const host = ctx.window;
    if (!ctx.utterances.count)
        return;
    const item = current(ctx);
    host.groupHistoryChange("voicebank:" + item.utteranceId, function() {
        updateUtteranceField(ctx, "voicebankId", voicebankId);
        const voice = host.voicebankById(voicebankId);
        ctx.utterances.setProperty(host.selectedIndex, "imagePath", voice ? voice.image_path || "" : "");
        const suggested = voice && voice.suggested_language
                ? QmlCore.normalizeLanguage(voice.suggested_language) : "";
        if (suggested && suggested !== QmlCore.normalizeLanguage(item.language)
                && !String(item.content || "").trim().length)
            updateSpeechLanguage(ctx, suggested, "auto");
        if (!host.voicebankHasColor(voicebankId, item.color || "")) {
            const options = host.voicebankTypeOptions(voicebankId);
            updateUtteranceField(ctx, "color", options.length ? options[0].color : "");
        }
    });
}

function updateSpeechMethod(ctx, method) {
    const host = ctx.window;
    if (!ctx.utterances.count)
        return;
    const item = current(ctx);
    const language = QmlCore.normalizeLanguage(item.language);
    const available = host.languageOptions(method).filter(option => option.available);
    if (!available.length || host.normalizeMethod(item.method, language) === method)
        return;
    if (!available.some(option => option.id === language)) {
        const voice = host.voicebankById(item.voicebankId) || host.defaultVoicebank();
        const suggested = voice && voice.suggested_language
                ? QmlCore.normalizeLanguage(voice.suggested_language) : "";
        const preferred = available.find(option => option.id === suggested) || available[0];
        updateSpeechLanguage(ctx, preferred.id, "auto", method);
        return;
    }
    host.groupHistoryChange("speech:" + item.utteranceId, function() {
        updateUtteranceField(ctx, "method", method);
    });
    host.clearSynthesisView();
    ctx.qt.callLater(function() { syncSpeechCombos(ctx); });
}

function syncSpeechCombos(ctx) {
    const host = ctx.window;
    const editorContent = ctx.editorContent;
    const item = current(ctx);
    if (!item) {
        selectCombo(editorContent.voiceCombo, "");
        selectCombo(editorContent.colorCombo, "");
        selectCombo(editorContent.speechLanguageCombo, "");
        selectCombo(editorContent.methodCombo, "");
        selectCombo(editorContent.phonemizerCombo, "");
        selectCombo(editorContent.aliasPolicyCombo, "");
        selectCombo(editorContent.modelCombo, "");
        selectCombo(editorContent.rendererCombo, "");
        return;
    }
    const language = item.language;
    selectCombo(editorContent.speechLanguageCombo, language);
    selectCombo(editorContent.methodCombo, host.normalizeMethod(item.method, language));
    selectCombo(editorContent.phonemizerCombo, item.phonemizer || host.defaultPhonemizer(language));
    selectCombo(editorContent.modelCombo, item.modelId);
    editorContent.syncRendererControls();
}

function updateUtteranceField(ctx, name, value) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    const editorContent = ctx.editorContent;
    if (!utterances.count)
        return;
    const item = current(ctx);
    if (item[name] === value)
        return;
    host.beginHistoryChange("field:" + item.utteranceId + ":" + name, true);
    const timing = name === "moraDuration" || name === "pauseDuration"
            ? scaledManualTiming(ctx, item, name, Number(item[name]), Number(value)) : null;
    if (timing) {
        setFollowingFrames(ctx, framesFollowingNotes(ctx, item, host.decodeSequence(item.pointsJson),
                                                     timing.durations, timing.positions));
        utterances.setProperty(host.selectedIndex, "moraDurationsJson", JSON.stringify(timing.durations));
        utterances.setProperty(host.selectedIndex, "moraPositionsJson", JSON.stringify(timing.positions));
    }
    const previousPhonemizer = name === "voicebankId"
            ? host.resolvedPhonemizer(item.language, item.phonemizer, item.voicebankId) : "";
    utterances.setProperty(host.selectedIndex, name, value);
    if (["voicebankId", "method", "modelId", "aliasPolicy", "phonemizer", "tone", "color", "moraDuration",
         "pauseDuration", "intonation", "applyPitch"].indexOf(name) >= 0)
        clearAutomaticProsody(ctx, host.selectedIndex);
    if (name === "moraDuration")
        editorContent.pitchEditor.defaultMoraDuration = value;
    else if (name === "pauseDuration")
        editorContent.pitchEditor.defaultPauseDuration = value;
    markUtteranceDirty(ctx, host.selectedIndex);
    if (["method", "aliasPolicy", "phonemizer"].indexOf(name) >= 0)
        utterances.setProperty(host.selectedIndex, "phonemeOverridesJson", "[]");
    if (name === "phonemizer" || name === "voicebankId") {
        const resetMoraEdits = name === "phonemizer"
                || previousPhonemizer !== host.resolvedPhonemizer(item.language, item.phonemizer, value);
        utterances.setProperty(host.selectedIndex, "reading", "");
        utterances.setProperty(host.selectedIndex, "moraeJson", "[]");
        if (resetMoraEdits) {
            utterances.setProperty(host.selectedIndex, "pointsJson", "[]");
            utterances.setProperty(host.selectedIndex, "pitchFramesJson", "[]");
            utterances.setProperty(host.selectedIndex, "moraDurationsJson", "[]");
            utterances.setProperty(host.selectedIndex, "moraPositionsJson", "[]");
            utterances.setProperty(host.selectedIndex, "manualPitchEdited", false);
            utterances.setProperty(host.selectedIndex, "manualMoraDurationEdited", false);
        }
        host.analyzeUtterance(host.selectedIndex);
    }
    if (["renderer", "resampler", "wavtool"].indexOf(name) >= 0)
        host.flagRevision += 1;
    if (["voicebankId", "method", "aliasPolicy", "modelId", "tone", "color", "moraDuration",
         "pauseDuration", "intonation", "applyPitch"].indexOf(name) >= 0) {
        host.requestMissingProsodyPreview(host.selectedIndex);
    }
    host.scheduleAutoPreview();
}

// ノートを動かすと全モーラの長さを手動で持つ。モーラ長と休止の長さを変えたら、その比で手動の長さも伸縮する。
// 参照照合のモーラ長は話速なので、休止も伸縮する。
function scaledManualTiming(ctx, item, name, previous, value) {
    const host = ctx.window;
    if (!host.hasManualMoraDurations(item) || !(value >= 0))
        return null;
    const morae = host.decodeSequence(item.moraeJson);
    const durations = host.decodeSequence(item.moraDurationsJson);
    if (!morae.length || durations.length !== morae.length)
        return null;
    const editor = ctx.editorContent.pitchEditor;
    const speed = host.normalizeMethod(item.method, item.language) === host.referenceMethod;
    const scaled = durations.map((duration, index) => {
        const pause = !!morae[index].pause;
        if (!(Number(duration) > 0) || (name === "moraDuration" ? pause && !speed : !pause))
            return duration;
        const next = previous > 0 ? Number(duration) * value / previous : value;
        return Math.max(editor.minimumDurationAt(index), Math.min(editor.maximumDurationAt(index), next));
    });
    const starts = editor.currentPositionValues();
    const positions = [0];
    for (let index = 1; index < morae.length; ++index) {
        const gap = starts[index] - starts[index - 1];
        const before = Number(durations[index - 1]);
        positions.push(positions[index - 1] + (before > 0 ? gap * scaled[index - 1] / before : gap));
    }
    return {durations: scaled, positions: positions};
}

function updateUtteranceText(ctx, index, text) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return;
    const item = utterances.get(index);
    if (item.content === text)
        return;
    // 連続した入力を1回の取り消しにまとめる。
    host.beginHistoryChange("text:" + item.utteranceId, true);
    // 書き換える前の文章の合成は使わないので、待たずに止めて解析と次のプレビューを先に進める。
    if (host.pendingUtteranceId === item.utteranceId && !host.playbackQueueActive
            && !host.saveRequestPending)
        host.cancelSynthesis();
    if (index === host.selectedIndex)
        host.clearSynthesisView();
    utterances.setProperty(index, "content", text);
    utterances.setProperty(index, "reading", "");
    utterances.setProperty(index, "moraeJson", "[]");
    utterances.setProperty(index, "pointsJson", "[]");
    utterances.setProperty(index, "pitchFramesJson", "[]");
    utterances.setProperty(index, "moraDurationsJson", "[]");
    utterances.setProperty(index, "moraPositionsJson", "[]");
    utterances.setProperty(index, "autoPointsJson", "[]");
    utterances.setProperty(index, "autoMoraDurationsJson", "[]");
    utterances.setProperty(index, "autoMoraPositionsJson", "[]");
    utterances.setProperty(index, "autoPitchFramesJson", "[]");
    utterances.setProperty(index, "phonemeOverridesJson", "[]");
    utterances.setProperty(index, "manualPitchEdited", false);
    utterances.setProperty(index, "manualMoraDurationEdited", false);
    markUtteranceDirty(ctx, index);
    selectUtterance(ctx, index);
    host.appBackend.clearError();
    ctx.textAnalysisTimer.utteranceId = utterances.get(index).utteranceId;
    ctx.textAnalysisTimer.restart();
    host.requestMissingProsodyPreview(index);
}

// ノートの音程や時間を変えた後の、描いた線のフレーム。変わらなければ null。
function framesFollowingNotes(ctx, item, points, durations, positions) {
    const host = ctx.window;
    const editor = ctx.editorContent.phonemeEditor;
    const frames = editor.trimmedFrames(host.decodeSequence(item.pitchFramesJson));
    const next = editor.trimmedFrames(editor.framesFollowingNotes(frames, {
        points: host.decodeSequence(item.pointsJson),
        positions: host.displayedMoraPositions(item),
        durations: host.displayedMoraDurations(item)
    }, {points: points, positions: positions, durations: durations}));
    return JSON.stringify(next) === JSON.stringify(frames) ? null : next;
}

function setFollowingFrames(ctx, frames) {
    if (!frames)
        return;
    const host = ctx.window;
    ctx.utterances.setProperty(host.selectedIndex, "pitchFramesJson", JSON.stringify(frames));
    ctx.editorContent.phonemeEditor.manualFrames = frames;
}

function updatePitchPoints(ctx, points) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    const pointsJson = JSON.stringify(points);
    if (current(ctx).pointsJson === pointsJson && current(ctx).manualPitchEdited)
        return;
    const frames = framesFollowingNotes(ctx, current(ctx), points,
            host.displayedMoraDurations(current(ctx)), host.displayedMoraPositions(current(ctx)));
    host.beginHistoryChange("pitch:" + current(ctx).utteranceId, false);
    setFollowingFrames(ctx, frames);
    utterances.setProperty(host.selectedIndex, "pointsJson", pointsJson);
    utterances.setProperty(host.selectedIndex, "manualPitchEdited", true);
    if (!current(ctx).applyPitch) {
        utterances.setProperty(host.selectedIndex, "applyPitch", true);
    }
    markUtteranceDirty(ctx, host.selectedIndex);
    host.scheduleAutoPreview();
}

function hasManualPitchFrames(host, item) {
    return host.decodeSequence(item ? item.pitchFramesJson : "")
            .some(value => Math.abs(Number(value)) > .1);
}

function updatePitchFrames(ctx, frames) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    const framesJson = JSON.stringify(frames);
    if (current(ctx).pitchFramesJson === framesJson && current(ctx).manualPitchEdited)
        return;
    host.beginHistoryChange("pitchframes:" + current(ctx).utteranceId, false);
    utterances.setProperty(host.selectedIndex, "pitchFramesJson", framesJson);
    utterances.setProperty(host.selectedIndex, "manualPitchEdited", true);
    if (!current(ctx).applyPitch) {
        utterances.setProperty(host.selectedIndex, "applyPitch", true);
    }
    markUtteranceDirty(ctx, host.selectedIndex);
    host.scheduleAutoPreview();
}

function applyAutomaticFramePitch(ctx, index, automaticFrames, frameMs) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return;
    const item = utterances.get(index);
    const step = Number(frameMs) > 0 ? Number(frameMs) : 10;
    const previousStep = Number(item.autoFrameMs) > 0 ? Number(item.autoFrameMs) : 10;
    // 描いた線は自動の曲線と同じ間隔で持つ。方式によって間隔が違う（参照照合は 5 ms）ので、変わったら同じ時刻に並べ直す。
    let manualFrames = null;
    if (step !== previousStep) {
        const frames = host.decodeSequence(item.pitchFramesJson);
        if (frames.some(value => Number(value) !== 0)) {
            manualFrames = ctx.editorContent.phonemeEditor.framesAtStep(frames, previousStep, step);
            utterances.setProperty(index, "pitchFramesJson", JSON.stringify(manualFrames));
        }
    }
    utterances.setProperty(index, "autoPitchFramesJson", JSON.stringify(automaticFrames));
    utterances.setProperty(index, "autoFrameMs", step);
    if (index === host.selectedIndex && ctx.editorContent.phonemeEditor) {
        const editor = ctx.editorContent.phonemeEditor;
        editor.frameMs = step;
        if (manualFrames)
            editor.manualFrames = manualFrames;
        editor.autoFrames = automaticFrames.slice();
    }
}

function updateMoraTiming(ctx, durations, positions) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    const item = current(ctx);
    const durationsJson = JSON.stringify(durations);
    const positionsJson = JSON.stringify(host.normalizedMoraPositions(positions));
    if (item.moraDurationsJson === durationsJson
            && item.moraPositionsJson === positionsJson
            && item.manualMoraDurationEdited)
        return;
    const frames = framesFollowingNotes(ctx, item, host.decodeSequence(item.pointsJson),
            durations, host.normalizedMoraPositions(positions));
    host.beginHistoryChange("timing:" + item.utteranceId, true);
    setFollowingFrames(ctx, frames);
    utterances.setProperty(host.selectedIndex, "moraDurationsJson", durationsJson);
    utterances.setProperty(host.selectedIndex, "moraPositionsJson", positionsJson);
    utterances.setProperty(host.selectedIndex, "manualMoraDurationEdited", true);
    markUtteranceDirty(ctx, host.selectedIndex);
    host.scheduleTimingProsodyPreview(host.selectedIndex);
    host.scheduleAutoPreview();
}

function updateTimingAndPitch(ctx, durations, positions, points) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    const item = current(ctx);
    const durationsJson = JSON.stringify(durations);
    const positionsJson = JSON.stringify(host.normalizedMoraPositions(positions));
    const pointsJson = JSON.stringify(points);
    const timingChanged = item.moraDurationsJson !== durationsJson
            || item.moraPositionsJson !== positionsJson;
    const pitchChanged = item.pointsJson !== pointsJson;
    if (!timingChanged && !pitchChanged)
        return;
    const frames = framesFollowingNotes(ctx, item, points, durations,
            host.normalizedMoraPositions(positions));
    host.beginHistoryChange("note:" + item.utteranceId, false);
    setFollowingFrames(ctx, frames);
    if (timingChanged) {
        utterances.setProperty(host.selectedIndex, "moraDurationsJson", durationsJson);
        utterances.setProperty(host.selectedIndex, "moraPositionsJson", positionsJson);
        utterances.setProperty(host.selectedIndex, "manualMoraDurationEdited", true);
    }
    if (pitchChanged) {
        utterances.setProperty(host.selectedIndex, "pointsJson", pointsJson);
        utterances.setProperty(host.selectedIndex, "manualPitchEdited", true);
        if (!item.applyPitch)
            utterances.setProperty(host.selectedIndex, "applyPitch", true);
    }
    markUtteranceDirty(ctx, host.selectedIndex);
    if (timingChanged)
        host.scheduleTimingProsodyPreview(host.selectedIndex);
    host.scheduleAutoPreview();
}

function updateMoraStart(ctx, position, startMs) {
    const host = ctx.window;
    const editor = ctx.editorContent.pitchEditor;
    if (!ctx.utterances.count || position < 0 || position >= editor.morae.length)
        return;
    if (position === 0)
        return;
    if (!Number.isFinite(Number(startMs)))
        return;
    editor.setPositionAtMS(position, Number(startMs), false);
}

function updateMoraDuration(ctx, position, durationMs) {
    const editor = ctx.editorContent.pitchEditor;
    if (!ctx.utterances.count || position < 0 || position >= editor.morae.length)
        return;
    if (!Number.isFinite(Number(durationMs)))
        return;
    editor.setDurationAtMS(position, Number(durationMs));
}

function selectCombo(combo, value) {
    for (let i = 0; i < combo.count; ++i) {
        if (combo.valueAt(i) === value) {
            combo.currentIndex = i;
            return true;
        }
    }
    combo.currentIndex = -1;
    return false;
}

function selectUtterance(ctx, index, preservePlaybackQueue) {
    const host = ctx.window;
    const editorContent = ctx.editorContent;
    if (index < 0 || index >= ctx.utterances.count)
        return;
    const changed = index !== host.selectedIndex;
    if (changed) {
        if (preservePlaybackQueue === true)
            host.clearPlayback(false);
        else
            host.clearPlayback();
        host.clearSynthesisView();
    }
    host.selectedIndex = index;
    const item = current(ctx);
    editorContent.toneSlider.value = editorContent.toneInput.toneToValue(item.tone);
    editorContent.moraSlider.value = item.moraDuration;
    editorContent.pauseSlider.value = item.pauseDuration;
    editorContent.leadingPreutteranceSlider.value = item.leadingPreutterance;
    editorContent.intonationSlider.value = item.intonation;
    syncEditors(ctx, item);
    selectCombo(editorContent.voiceCombo, item.voicebankId);
    syncSpeechCombos(ctx);
    ctx.qt.callLater(function() {
        if (host.selectedIndex !== index || !ctx.utterances.count)
            return;
        const selected = current(ctx);
        selectCombo(editorContent.colorCombo,
                host.typeIdForColor(selected.voicebankId, selected.color || ""));
    });
    selectCombo(editorContent.aliasPolicyCombo, host.normalizeAliasPolicy(item.aliasPolicy));
    host.requestMissingProsodyPreview(index);
}

function hasManualPitch(ctx, item) {
    const host = ctx.window;
    if (item && item.manualPitchEdited)
        return true;
    if (QmlCore.decodeSequence(item ? item.pointsJson : "")
            .some(value => Math.abs(Number(value)) > .1))
        return true;
    return hasManualPitchFrames(host, item);
}

function hasManualMoraDurations(item) {
    return UtteranceData.hasManualMoraDurations(item);
}

function automaticSequence(item, name) {
    return UtteranceData.sequence(item, name);
}

function automaticProsodyReady(host, item) {
    const moraCount = host.decodeSequence(item ? item.moraeJson : "[]").length;
    return moraCount > 0
            && automaticSequence(item, "autoPointsJson").length === moraCount
            && automaticSequence(item, "autoMoraDurationsJson").length === moraCount
            && automaticSequence(item, "autoMoraPositionsJson").length === moraCount;
}

function syncEditors(ctx, item) {
    const host = ctx.window;
    const editorContent = ctx.editorContent;
    if (!item)
        return clearEditors(ctx);
    const morae = host.decodeSequence(item.moraeJson);
    const points = host.decodeSequence(item.pointsJson);
    while (points.length < morae.length)
        points.push(0);
    editorContent.pitchEditor.points = points;
    editorContent.pitchEditor.autoPoints = automaticSequence(item, "autoPointsJson");
    editorContent.pitchEditor.morae = morae;
    editorContent.pitchEditor.defaultMoraDuration = item.moraDuration;
    editorContent.pitchEditor.defaultPauseDuration = item.pauseDuration;
    editorContent.pitchEditor.moraDurations = host.displayedMoraDurations(item);
    editorContent.pitchEditor.moraPositions = host.displayedMoraPositions(item);
    editorContent.phonemeEditor.manualFrames = host.decodeSequence(item.pitchFramesJson);
    editorContent.phonemeEditor.autoFrames = automaticSequence(item, "autoPitchFramesJson");
    editorContent.phonemeEditor.frameMs = Number(item.autoFrameMs) > 0 ? Number(item.autoFrameMs) : 10;
}

function clearEditors(ctx) {
    const editorContent = ctx.editorContent;
    editorContent.pitchEditor.points = [];
    editorContent.pitchEditor.autoPoints = [];
    editorContent.pitchEditor.morae = [];
    editorContent.pitchEditor.moraDurations = [];
    editorContent.pitchEditor.moraPositions = [];
    editorContent.phonemeEditor.manualFrames = [];
    editorContent.phonemeEditor.autoFrames = [];
}

function displayedMoraDurations(item) {
    return UtteranceData.displayedMoraDurations(item);
}

function displayedMoraPositions(item) {
    return UtteranceData.displayedMoraPositions(item);
}

function normalizedMoraPositions(positions) {
    return MoraPositions.normalizedMoraPositions(positions);
}

function moraStartsFromCenters(centers, durations) {
    return MoraPositions.moraStartsFromCenters(centers, durations);
}

function sameValue(left, right) {
    if (left === right)
        return true;
    if (left === null || right === null || typeof left !== typeof right)
        return false;
    if (Array.isArray(left) || Array.isArray(right)) {
        if (!Array.isArray(left) || !Array.isArray(right) || left.length !== right.length)
            return false;
        for (let index = 0; index < left.length; ++index)
            if (!sameValue(left[index], right[index]))
                return false;
        return true;
    }
    if (typeof left !== "object")
        return false;
    const leftKeys = Object.keys(left);
    const rightKeys = Object.keys(right);
    if (leftKeys.length !== rightKeys.length)
        return false;
    for (const key of leftKeys) {
        if (!Object.prototype.hasOwnProperty.call(right, key)
                || !sameValue(left[key], right[key]))
            return false;
    }
    return true;
}

function applyPronunciation(ctx, index, reading, morae) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return false;
    const old = utterances.get(index);
    const nextReading = String(reading || "");
    const nextMorae = Array.isArray(morae) ? morae.slice() : [];
    const oldMorae = host.decodeSequence(old.moraeJson);
    if (String(old.reading || "") === nextReading && sameValue(oldMorae, nextMorae))
        return false;
    if (index === host.selectedIndex)
        host.clearSynthesisView();
    const hadReading = String(old.reading || "").length > 0 || oldMorae.length > 0;
    if (!hadReading) {
        // 読みが未解析のときは、保存されていた手動編集をモーラ数に合わせて残す。
        const oldPoints = host.decodeSequence(old.pointsJson);
        const oldDurations = host.decodeSequence(old.moraDurationsJson);
        const oldPositions = host.decodeSequence(old.moraPositionsJson);
        const values = [];
        const durations = [];
        const positions = oldPositions.length === nextMorae.length ? oldPositions.slice() : [];
        for (let i = 0; i < nextMorae.length; ++i)
            values.push(i < oldPoints.length ? oldPoints[i] : 0);
        for (let i = 0; i < nextMorae.length; ++i)
            durations.push(i < oldDurations.length ? oldDurations[i] : 0);
        utterances.setProperty(index, "reading", nextReading);
        utterances.setProperty(index, "moraeJson", JSON.stringify(nextMorae));
        utterances.setProperty(index, "pointsJson", JSON.stringify(values));
        utterances.setProperty(index, "moraDurationsJson", JSON.stringify(durations));
        utterances.setProperty(index, "moraPositionsJson", JSON.stringify(positions));
    } else {
        // 読みが変わった発話は、別のモーラに対応する編集を引き継がない。
        // 基本編集はモーラ数ぶんの基準点（0）を持たないと曲線と点を描けないため初期化する。
        const values = [];
        const durations = [];
        for (let i = 0; i < nextMorae.length; ++i) {
            values.push(0);
            durations.push(0);
        }
        utterances.setProperty(index, "reading", nextReading);
        utterances.setProperty(index, "moraeJson", JSON.stringify(nextMorae));
        utterances.setProperty(index, "pointsJson", JSON.stringify(values));
        utterances.setProperty(index, "pitchFramesJson", "[]");
        utterances.setProperty(index, "moraDurationsJson", JSON.stringify(durations));
        utterances.setProperty(index, "moraPositionsJson", "[]");
        utterances.setProperty(index, "phonemeOverridesJson", "[]");
        utterances.setProperty(index, "manualPitchEdited", false);
        utterances.setProperty(index, "manualMoraDurationEdited", false);
    }
    clearAutomaticArrays(ctx, index);
    if (index === host.selectedIndex)
        syncEditors(ctx, utterances.get(index));
    return true;
}

function clearAutomaticArrays(ctx, index) {
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return;
    utterances.setProperty(index, "autoPointsJson", "[]");
    utterances.setProperty(index, "autoMoraDurationsJson", "[]");
    utterances.setProperty(index, "autoMoraPositionsJson", "[]");
    utterances.setProperty(index, "autoPitchFramesJson", "[]");
    // 線にだけ前の自動の曲線を残すと、自動の音程と長さを消したノートとずれる。
    if (index === ctx.window.selectedIndex && ctx.editorContent.phonemeEditor)
        ctx.editorContent.phonemeEditor.autoFrames = [];
}

function applyAutomaticProsody(ctx, index, automaticPoints, automaticDurations, automaticPositions) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return;
    const automaticStarts = moraStartsFromCenters(automaticPositions, automaticDurations);
    utterances.setProperty(index, "autoPointsJson", JSON.stringify(automaticPoints));
    utterances.setProperty(index, "autoMoraDurationsJson", JSON.stringify(automaticDurations));
    utterances.setProperty(index, "autoMoraPositionsJson", JSON.stringify(automaticStarts));
    if (index === host.selectedIndex) {
        const item = utterances.get(index);
        ctx.editorContent.pitchEditor.autoPoints = automaticPoints.slice();
        ctx.editorContent.pitchEditor.moraDurations = hasManualMoraDurations(item)
                ? host.decodeSequence(item.moraDurationsJson) : automaticDurations.slice();
        ctx.editorContent.pitchEditor.moraPositions = host.displayedMoraPositions(item);
    }
}

function clearAutomaticProsody(ctx, index) {
    const host = ctx.window;
    clearAutomaticArrays(ctx, index);
    if (index === host.selectedIndex) {
        const item = ctx.utterances.get(index);
        ctx.editorContent.pitchEditor.autoPoints = [];
        ctx.editorContent.pitchEditor.moraDurations = hasManualMoraDurations(item)
                ? host.decodeSequence(item.moraDurationsJson) : [];
        ctx.editorContent.pitchEditor.moraPositions = host.displayedMoraPositions(item);
    }
}

function resetMoraDuration(ctx) {
    const parsed = Number(ctx.window.appBackend.defaultMoraDuration);
    const value = Number.isFinite(parsed) ? parsed : 120;
    ctx.editorContent.moraSlider.value = value;
    updateUtteranceField(ctx, "moraDuration", value);
}

function resetIntonation(ctx) {
    ctx.editorContent.intonationSlider.value = ctx.window.defaultIntonationStrength;
    updateUtteranceField(ctx, "intonation", ctx.window.defaultIntonationStrength);
}

function resetPauseDuration(ctx) {
    const parsed = Number(ctx.window.appBackend.defaultPauseDuration);
    const value = Number.isFinite(parsed) ? parsed : 180;
    ctx.editorContent.pauseSlider.value = value;
    updateUtteranceField(ctx, "pauseDuration", value);
}

function resetTone(ctx) {
    ctx.editorContent.toneSlider.value = ctx.editorContent.toneInput.automaticValue;
    updateUtteranceField(ctx, "tone", "");
}

function resetLeadingPreutterance(ctx) {
    const parsed = Number(ctx.window.appBackend.defaultLeadingPreutterance);
    const value = Number.isFinite(parsed) ? parsed : 0;
    ctx.editorContent.leadingPreutteranceSlider.value = value;
    updateUtteranceField(ctx, "leadingPreutterance", value);
}

function availableMethodForLanguage(host, language) {
    const target = QmlCore.normalizeLanguage(language);
    for (const method of [host.waveformMethod, host.referenceMethod]) {
        if (host.languageOptions(method).some(option => option.id === target && option.available))
            return method;
    }
    return "";
}

function addUtterance(ctx, markDirty) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    const voice = host.defaultVoicebank();
    const suggestedLanguage = voice && voice.suggested_language
            ? QmlCore.normalizeLanguage(voice.suggested_language) : "";
    let language = suggestedLanguage || QmlCore.normalizeLanguage(host.defaultLanguage);
    let method = "";
    const availableMethod = availableMethodForLanguage(host, language);
    if (availableMethod) {
        method = host.normalizeMethod(host.defaultMethod(language, voice ? voice.id : ""), language);
        if (!host.languageOptions(method).some(option => option.id === language && option.available))
            method = availableMethod;
    } else {
        const fallbackLanguage = QmlCore.normalizeLanguage(host.defaultLanguage);
        const fallbackMethod = availableMethodForLanguage(host, fallbackLanguage);
        if (fallbackMethod) {
            language = fallbackLanguage;
            method = fallbackMethod;
        } else {
            method = host.normalizeMethod(host.defaultMethod(language, voice ? voice.id : ""), language);
        }
    }
    const phonemizer = "auto";
    const defaultFlagEntries = FlagUtils.decodeEntries(host.appBackend.defaultFlagEntries);
    const id = host.nextUtteranceId;
    host.nextUtteranceId = id + 1;
    utterances.append({
        utteranceId: "utterance-" + id,
        content: "",
        language: language,
        phonemizer: phonemizer,
        method: method,
        reading: "",
        moraeJson: "[]",
        pointsJson: "[]",
        pitchFramesJson: "[]",
        moraDurationsJson: "[]",
        moraPositionsJson: "[]",
        autoPointsJson: "[]",
        autoPitchFramesJson: "[]",
        autoFrameMs: 10,
        autoMoraDurationsJson: "[]",
        autoMoraPositionsJson: "[]",
        phonemeOverridesJson: "[]",
        manualPitchEdited: false,
        manualMoraDurationEdited: false,
        trainingAccepted: false,
        labEntryId: "",
        voicebankId: voice ? voice.id : "",
        imagePath: voice ? voice.image_path || "" : "",
        modelId: host.metadataInitialized ? host.defaultModelIdForLanguage(language) : "",
        aliasPolicy: host.appBackend.defaultAliasPolicy,
        renderer: String(host.appBackend.defaultRenderer || ""),
        resampler: String(host.appBackend.defaultResampler || ""),
        wavtool: String(host.appBackend.defaultWavtool || ""),
        flagEntriesJson: FlagUtils.encodeEntries(defaultFlagEntries),
        tone: host.appBackend.defaultTone,
        color: "",
        moraDuration: host.appBackend.defaultMoraDuration,
        pauseDuration: host.appBackend.defaultPauseDuration,
        leadingPreutterance: host.appBackend.defaultLeadingPreutterance,
        intonation: host.defaultIntonationStrength,
        applyPitch: true,
        revision: 0
    });
    if (markDirty !== false)
        host.projectDirty = true;
    const newIndex = utterances.count - 1;
    selectUtterance(ctx, newIndex);
    ctx.editorContent.utteranceList.positionViewAtEnd();
    if (markDirty === false)
        return;
    ctx.qt.callLater(function() {
        const newCard = ctx.editorContent.utteranceList.itemAtIndex(newIndex);
        if (!newCard || !newCard.textEditor)
            return;
        newCard.textEditor.forceActiveFocus();
        newCard.textEditor.selectAll();
    });
}

// 焦点のある発話のテキスト欄を返す。
function focusedUtteranceText(ctx) {
    let item = ctx.window.activeFocusItem;
    while (item) {
        if (String(item.objectName || "").indexOf("utteranceText") === 0)
            return item;
        item = item.parent;
    }
    return null;
}

function removeUtterance(ctx) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    // テキスト欄のDeleteは文字削除に譲る。発話は消さない。
    const editor = focusedUtteranceText(ctx);
    if (editor && String(editor.text || "").length)
        return;
    host.beginHistoryChange("remove:" + current(ctx).utteranceId, false);
    host.clearPlayback();
    utterances.remove(host.selectedIndex);
    host.projectDirty = true;
    if (!utterances.count) {
        host.selectedIndex = 0;
        clearEditors(ctx);
        syncSpeechCombos(ctx);
        host.endHistoryGesture();
        return;
    }
    host.selectedIndex = Math.min(host.selectedIndex, utterances.count - 1);
    selectUtterance(ctx, host.selectedIndex);
    host.endHistoryGesture();
}

function duplicateUtterance(ctx, index) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (index < 0 || index >= utterances.count)
        return;
    const source = utterances.get(index);
    host.beginHistoryChange("duplicate:" + source.utteranceId, false);
    const copy = HistoryCore.savedUtteranceItem(HistoryCore.historyUtterance(source));
    const id = host.nextUtteranceId;
    host.nextUtteranceId = id + 1;
    copy.utteranceId = "utterance-" + id;
    utterances.insert(index + 1, copy);
    host.projectDirty = true;
    host.endHistoryGesture();
    selectUtterance(ctx, index + 1);
    ctx.editorContent.utteranceList.positionViewAtIndex(index + 1, ctx.listContain);
}

function moveUtteranceTo(ctx, from, to) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (from < 0 || from >= utterances.count || to < 0 || to >= utterances.count || from === to)
        return;
    host.beginHistoryChange("move:" + utterances.get(from).utteranceId, false);
    host.clearPlayback();
    utterances.move(from, to, 1);
    host.projectDirty = true;
    host.selectedIndex = to;
    host.endHistoryGesture();
    ctx.editorContent.utteranceList.positionViewAtIndex(to, ctx.listContain);
}

function moveUtterance(ctx, delta) {
    const host = ctx.window;
    moveUtteranceTo(ctx, host.selectedIndex, host.selectedIndex + delta);
}

function hasPlayableTextFrom(ctx, startIndex) {
    const first = Math.max(0, Number(startIndex) || 0);
    for (let index = first; index < ctx.utterances.count; ++index) {
        if (ctx.utterances.get(index).reading.length)
            return true;
    }
    return false;
}

function hasExportableText(ctx) {
    for (let index = 0; index < ctx.utterances.count; ++index) {
        const item = ctx.utterances.get(index);
        if (item.reading.length || item.content.trim().length)
            return true;
    }
    return false;
}

function hasUstxExportableText(ctx) {
    for (let index = 0; index < ctx.utterances.count; ++index) {
        const item = ctx.utterances.get(index);
        if (item.method === ctx.window.waveformMethod && (item.reading.length || item.content.trim().length))
            return true;
    }
    return false;
}

function markUtteranceDirty(ctx, index, markProject) {
    const host = ctx.window;
    if (index < 0 || index >= ctx.utterances.count)
        return;
    const item = ctx.utterances.get(index);
    ctx.utterances.setProperty(index, "revision", item.revision + 1);
    if (markProject !== false)
        host.projectDirty = true;
    if (host.synthesisViewUtteranceId === item.utteranceId
            && host.synthesisViewRevision >= 0)
        host.synthesisViewStale = true;
    if (host.audioUtteranceId === item.utteranceId)
        host.clearPlayback();
}

function assignDefaultVoicebank(ctx, suppressDirty) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    const voice = host.defaultVoicebank();
    if (!utterances.count || !voice)
        return;
    for (let i = 0; i < utterances.count; ++i) {
        const item = utterances.get(i);
        const resolved = host.voicebankById(item.voicebankId);
        if (resolved && resolved.id !== item.voicebankId) {
            utterances.setProperty(i, "voicebankId", resolved.id);
            utterances.setProperty(i, "imagePath", resolved.image_path || "");
            markUtteranceDirty(ctx, i, suppressDirty !== true);
        } else if (!item.voicebankId) {
            utterances.setProperty(i, "voicebankId", voice.id);
            utterances.setProperty(i, "imagePath", voice.image_path || "");
            const method = host.normalizeMethod(item.method, item.language);
            const suggested = voice.suggested_language
                    ? QmlCore.normalizeLanguage(voice.suggested_language) : "";
            if (!String(item.content || "").trim().length && suggested
                    && host.languageOptions(method).some(o => o.available && o.id === suggested)) {
                utterances.setProperty(i, "language", suggested);
                utterances.setProperty(i, "phonemizer", "auto");
                utterances.setProperty(i, "method", method);
                utterances.setProperty(i, "modelId", host.defaultModelIdForLanguage(suggested));
            }
            markUtteranceDirty(ctx, i, suppressDirty !== true);
        }
    }
    selectUtterance(ctx, host.selectedIndex);
}

function assignDefaultSynthesisSettings(ctx, suppressDirty) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return;
    for (let index = 0; index < utterances.count; ++index) {
        const item = utterances.get(index);
        let changed = false;
        const method = host.normalizeMethod(item.method, item.language);
        if (item.method !== method) {
            utterances.setProperty(index, "method", method);
            changed = true;
        }
        const currentModelId = String(item.modelId || "");
        let modelId = currentModelId;
        if (currentModelId === "none") {
            modelId = "none";
        } else if (!currentModelId.length) {
            modelId = host.defaultModelIdForLanguage(item.language);
        } else {
            modelId = host.normalizeModelId(currentModelId, item.language);
        }
        if (item.modelId !== modelId) {
            utterances.setProperty(index, "modelId", modelId);
            changed = true;
        }
        if (!item.aliasPolicy) {
            utterances.setProperty(index, "aliasPolicy", "auto");
            changed = true;
        }
        if (changed)
            markUtteranceDirty(ctx, index, suppressDirty !== true);
    }
    selectUtterance(ctx, host.selectedIndex);
}
