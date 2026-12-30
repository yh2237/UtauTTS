.pragma library
.import "FlagUtils.js" as FlagUtils
.import "UnitOverrides.js" as UnitOverrides

function commonRequest(item, ctx) {
    const host = ctx.host;
    const manualDurations = host.hasManualMoraDurations(item)
            ? host.decodeSequence(item.moraDurationsJson) : [];
    return {
        text: item.content,
        reading: item.reading || "",
        language: item.language,
        phonemizer: item.phonemizer,
        dictionary: host.appBackend.dictionaryEntries,
        voicebank_id: item.voicebankId || ctx.voicebankFallback,
        model_id: item.modelId,
        mora_duration_ms: item.moraDuration,
        pause_duration_ms: item.pauseDuration,
        mora_durations_ms: manualDurations,
        intonation_strength: item.intonation,
        apply_pitch: item.applyPitch
    };
}

function voice(item, ctx) {
    const host = ctx.host;
    const request = voiceRequest(item, ctx);
    host.addSynthesisSettings(request);
    return request;
}

function voiceRequest(item, ctx) {
    const host = ctx.host;
    return {
        language: item.language,
        phonemizer: item.phonemizer,
        voicebank_id: item.voicebankId || ctx.voicebankFallback,
        renderer: host.effectiveRenderer(item.renderer),
        alias_policy: host.normalizeAliasPolicy(item.aliasPolicy),
        tone: item.tone,
        color: item.color || ""
    };
}

function synthesis(item, ctx) {
    const host = ctx.host;
    const points = host.decodeSequence(item.pointsJson);
    const morae = host.decodeSequence(item.moraeJson);
    const manualPitch = host.hasManualPitch(item);
    const request = Object.assign(commonRequest(item, ctx), voiceRequest(item, ctx), {
        resampler: String(item.resampler || ""),
        wavtool: String(item.wavtool || ""),
        flags: FlagUtils.formatEntries(FlagUtils.decodeEntries(item.flagEntriesJson)),
        leading_preutterance_ms: item.leadingPreutterance,
        unit_overrides: UnitOverrides.forRequest(host.decodeSequence(item.phonemeOverridesJson), FlagUtils.formatEntries)
    });
    host.addSynthesisSettings(request);
    const frameOffsets = host.decodeSequence(item.pitchFramesJson);
    const hasFrameOffsets = frameOffsets.some(value => Math.abs(Number(value)) > .1);
    const hasPoints = points.some(value => Math.abs(Number(value)) > .1);
    if (item.applyPitch && item.reading && manualPitch && (hasFrameOffsets || hasPoints)) {
        const pitch = {version: 1, reading: item.reading, mode: hasFrameOffsets ? "frames" : "offset"};
        if (hasPoints) {
            pitch.points = [];
            for (let index = 0; index < points.length; ++index) {
                const mora = index < morae.length ? morae[index] : null;
                if (mora && mora.pause)
                    continue;
                pitch.points.push({
                    position: index,
                    mora: mora ? mora.mora || "" : "",
                    cents: Math.max(-4800, Math.min(4800, Number(points[index]) || 0))
                });
            }
        }
        if (hasFrameOffsets) {
            const frameMs = Number(item.autoFrameMs);
            pitch.frame_ms = Number.isFinite(frameMs) && frameMs > 0 ? frameMs : 10;
            pitch.frames = frameOffsets.map(value => Math.max(-4800, Math.min(4800, Number(value) || 0)));
        }
        request.manual_pitch = pitch;
    }
    if (host.intonationLab)
        request.model_path = host.intonationLabBaseModelPath();
    return request;
}

function prosody(item, requestId, ctx) {
    const host = ctx.host;
    const request = commonRequest(item, ctx);
    request.request_id = requestId;
    request.voicebank_id = request.voicebank_id || "";
    request.model_path = host.intonationLab ? host.intonationLabBaseModelPath() : "";
    host.addSynthesisSettings(request);
    return request;
}

function settingContext(host) {
    const context = {};
    const settings = host.appBackend.settingDefinitions;
    for (let index = 0; index < settings.length; ++index) {
        const setting = settings[index];
        context[String(setting.id)] = host.appBackend.synthesisSetting(setting.id, setting.default);
    }
    return context;
}

// addSettingsは、要求にまだ入っていない設定だけを足す。
function addSettings(request, host) {
    const settings = settingContext(host);
    const keys = Object.keys(settings);
    for (let index = 0; index < keys.length; ++index) {
        if (Object.prototype.hasOwnProperty.call(request, keys[index]))
            delete settings[keys[index]];
    }
    if (Object.keys(settings).length)
        request.settings = settings;
    return request;
}
