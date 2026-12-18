.pragma library
.import "../MoraPositions.js" as MoraPositions

function minimumDurationAt(model, index) {
    return model.minimumMoraDuration;
}

function maximumDurationAt(model, index) {
    const morae = model.morae || [];
    return index >= 0 && index < morae.length && morae[index].pause
            ? model.maximumPauseDuration : model.maximumMoraDuration;
}

function computeBaseDuration(model, index) {
    const morae = model.morae || [];
    const mora = index < morae.length ? morae[index] : null;
    if (!mora)
        return Math.max(1, model.defaultMoraDuration);
    const values = model.moraDurations || [];
    const value = index < values.length ? Number(values[index]) : 0;
    if (Number.isFinite(value) && value > 0)
        return Math.max(minimumDurationAt(model, index),
                        Math.min(maximumDurationAt(model, index), value));
    const fallback = mora.pause ? model.defaultPauseDuration : model.defaultMoraDuration;
    return Math.max(minimumDurationAt(model, index), fallback);
}

function timingState(model) {
    const morae = model.morae || [];
    const count = morae.length;
    const sourcePositions = model.moraPositions || [];
    const base = new Array(count);
    const prefix = new Array(count + 1);
    prefix[0] = 0;
    for (let index = 0; index < count; ++index) {
        base[index] = computeBaseDuration(model, index);
        prefix[index + 1] = prefix[index] + base[index];
    }
    const positions = new Array(count);
    let complete = count > 0 && sourcePositions.length >= count;
    for (let index = 0; index < count; ++index) {
        const raw = index < sourcePositions.length ? sourcePositions[index] : undefined;
        const value = Number(raw);
        const finite = raw !== null && raw !== undefined && Number.isFinite(value);
        if (!finite)
            complete = false;
        positions[index] = index === 0 ? 0 : finite ? Math.max(0, value) : prefix[index];
    }
    return {base: base, prefix: prefix, positions: positions, complete: complete};
}

function baseDurationAt(model, timing, index) {
    return index >= 0 && index < timing.base.length ? timing.base[index]
                                                   : computeBaseDuration(model, index);
}

function durationBefore(model, timing, index) {
    const prefix = timing.prefix;
    if (index <= 0)
        return 0;
    if (index < prefix.length)
        return prefix[index];
    let total = prefix[prefix.length - 1];
    for (let position = prefix.length - 1; position < index; ++position)
        total += baseDurationAt(model, timing, position);
    return total;
}

function positionAt(model, timing, index) {
    if (index >= 0 && index < timing.positions.length)
        return timing.positions[index];
    const positions = model.moraPositions || [];
    if (index >= 0 && index < positions.length) {
        const value = Number(positions[index]);
        if (Number.isFinite(value))
            return Math.max(0, value);
    }
    return durationBefore(model, timing, index);
}

function endTime(model, timing) {
    const count = (model.morae || []).length;
    if (!count)
        return 0;
    return positionAt(model, timing, count - 1) + baseDurationAt(model, timing, count - 1);
}

function durationFromPositions(model, timing, index) {
    const count = (model.morae || []).length;
    if (index < 0 || index >= count)
        return 0;
    const start = positionAt(model, timing, index);
    const end = index + 1 < count ? positionAt(model, timing, index + 1) : endTime(model, timing);
    return Math.max(minimumDurationAt(model, index),
                    Math.min(maximumDurationAt(model, index), end - start));
}

function durationAt(model, timing, index) {
    if (timing.complete)
        return durationFromPositions(model, timing, index);
    return baseDurationAt(model, timing, index);
}

function totalDuration(model, timing) {
    const count = (model.morae || []).length;
    if (timing.complete && count)
        return endTime(model, timing);
    return timing.prefix[count];
}

function durationIsEditable(model, index) {
    return index >= 0 && index < (model.morae || []).length;
}

function pointIsEditable(model, index) {
    const morae = model.morae || [];
    if (index < 0 || index >= (model.points || []).length || index >= morae.length)
        return false;
    return !morae[index].pause;
}

function normalizedPositions(positions) {
    return MoraPositions.normalizedMoraPositions(positions);
}

function currentPositionValues(model, timing) {
    const positions = (model.moraPositions || []).slice();
    const count = (model.morae || []).length;
    for (let position = 0; position < count; ++position)
        positions[position] = positionAt(model, timing, position);
    return positions;
}

function durationValuesFromPositions(model, timing) {
    const values = [];
    const count = (model.morae || []).length;
    for (let index = 0; index < count; ++index)
        values.push(Math.round(durationFromPositions(model, timing, index)));
    return values;
}

function durationValuesFor(model, timing, positions) {
    const count = (model.morae || []).length;
    const values = [];
    for (let index = 0; index < count; ++index) {
        const end = index + 1 < count ? positions[index + 1]
                                      : positions[index] + baseDurationAt(model, timing, index);
        values.push(Math.round(Math.max(minimumDurationAt(model, index),
                                        Math.min(maximumDurationAt(model, index),
                                                 end - positions[index]))));
    }
    return values;
}

// index のモーラの頭を cursor（ms）へ動かしたときの {positions, durations}。今の値は書き換えない。
function timingWithPositionAt(model, timing, index, cursor, moveFollowing) {
    const count = (model.morae || []).length;
    const positions = currentPositionValues(model, timing);
    if (index <= 0 || !durationIsEditable(model, index)) {
        const unchanged = normalizedPositions(positions);
        return {positions: unchanged, durations: durationValuesFor(model, timing, unchanged)};
    }
    const previousMinimum = index > 0 ? minimumDurationAt(model, index - 1) : 0;
    const previousMaximum = index > 0 ? maximumDurationAt(model, index - 1)
                                      : Number.POSITIVE_INFINITY;
    const currentMinimum = minimumDurationAt(model, index);
    const currentMaximum = maximumDurationAt(model, index);
    if (moveFollowing) {
        const lower = index > 0
                      ? positions[index - 1] + previousMinimum - positions[index]
                      : -positions[index];
        const upper = index > 0
                      ? positions[index - 1] + previousMaximum - positions[index]
                      : Number.POSITIVE_INFINITY;
        const delta = cursor - positions[index];
        const clamped = Math.max(Math.max(-positions[index], lower),
                                 Math.min(upper, delta));
        for (let position = index; position < count; ++position)
            positions[position] += clamped;
    } else {
        const following = index + 1 < count ? positions[index + 1] : endTime(model, timing);
        const lower = Math.max(index > 0 ? positions[index - 1] + previousMinimum : 0,
                               following - currentMaximum);
        const upper = Math.min(index > 0 ? positions[index - 1] + previousMaximum
                                         : Number.POSITIVE_INFINITY,
                               following - currentMinimum);
        positions[index] = Math.max(lower, Math.min(upper, cursor));
    }
    // 文頭休止の設定はないため、先頭モーラは0に保つ。
    const normalized = normalizedPositions(positions);
    return {positions: normalized, durations: durationValuesFor(model, timing, normalized)};
}

// index のモーラの長さを value（ms）にしたときの {positions, durations}。今の値は書き換えない。
function timingWithDurationAt(model, timing, index, value) {
    const count = (model.morae || []).length;
    const positions = currentPositionValues(model, timing);
    if (!Number.isFinite(Number(value)) || !durationIsEditable(model, index)) {
        const unchanged = normalizedPositions(positions);
        return {positions: unchanged, durations: durationValuesFor(model, timing, unchanged)};
    }
    const target = Math.max(minimumDurationAt(model, index),
                            Math.min(maximumDurationAt(model, index), Number(value)));
    const delta = target - durationFromPositions(model, timing, index);
    for (let position = index + 1; position < count; ++position)
        positions[position] += delta;
    const normalized = normalizedPositions(positions);
    let durations;
    if (index === count - 1) {
        durations = (model.moraDurations || []).slice();
        durations[index] = Math.round(target);
    } else {
        durations = durationValuesFor(model, timing, normalized);
    }
    return {positions: normalized, durations: durations};
}

function durationsForPositions(model, timing, positions, fallbackDurations) {
    const values = [];
    const count = (model.morae || []).length;
    for (let index = 0; index < count; ++index) {
        let duration = index + 1 < count
                ? Number(positions[index + 1]) - Number(positions[index])
                : Number(fallbackDurations[index]);
        if (!Number.isFinite(duration) || duration <= 0)
            duration = durationAt(model, timing, index);
        values.push(Math.round(Math.max(minimumDurationAt(model, index),
                                        Math.min(maximumDurationAt(model, index), duration))));
    }
    return values;
}
