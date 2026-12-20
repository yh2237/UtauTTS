.pragma library
.import "EditorCommon.js" as EditorCommon

function buildPitchBaseMidi(base) {
    const values = base && base.hz ? base.hz : [];
    const step = base ? Number(base.frame_ms) : 0;
    if (!values.length || !(step > 0))
        return null;
    const midi = new Array(values.length);
    for (let i = 0; i < values.length; ++i) {
        const hz = Number(values[i]);
        midi[i] = hz > 0 ? 69 + 12 * Math.log(hz / 440) / Math.LN2 : NaN;
    }
    return {startMs: Number(base.start_ms || 0), step: step, midi: midi};
}

function baseMidiFromCache(cache, fallback, timeMs) {
    if (!cache)
        return fallback;
    const values = cache.midi;
    const position = Math.max(0, Math.min(values.length - 1, (timeMs - cache.startMs) / cache.step));
    const left = Math.floor(position);
    const right = Math.min(values.length - 1, left + 1);
    const a = values[left];
    const b = values[right];
    if (a === a && b === b)
        return a + (b - a) * (position - left);
    return a === a ? a : (b === b ? b : fallback);
}

function baseMidiAt(root, timeMs) {
    if (root.pitchBaseMidi !== undefined)
        return baseMidiFromCache(root.pitchBaseMidi, root.fallbackBaseMidi, timeMs);
    const base = root.pitchBase;
    const values = base && base.hz ? base.hz : [];
    const step = base ? Number(base.frame_ms) : 0;
    if (!values.length || !(step > 0))
        return root.fallbackBaseMidi;
    const position = Math.max(0, Math.min(values.length - 1,
            (timeMs - Number(base.start_ms || 0)) / step));
    const left = Math.floor(position);
    const right = Math.min(values.length - 1, left + 1);
    const a = Number(values[left]);
    const b = Number(values[right]);
    const hz = a > 0 && b > 0 ? Math.exp(Math.log(a) + (Math.log(b) - Math.log(a)) * (position - left))
                              : (a > 0 ? a : b);
    return hz > 0 ? 69 + 12 * Math.log(hz / 440) / Math.LN2 : root.fallbackBaseMidi;
}

function midiToY(root, midi) {
    return midiToContentY(root, midi) - root.rollScrollY;
}

// 縦のスクロールを含めない y。
function midiToContentY(root, midi) {
    return (root.highestMidi + 0.5 - midi) * root.rowHeight;
}

function yToMidi(root, y) {
    return root.highestMidi + 0.5 - (y + root.rollScrollY) / root.rowHeight;
}

function centsToY(root, timeMs, cents) {
    return midiToY(root, baseMidiAt(root, timeMs) + cents / 100);
}

function yToCents(root, timeMs, y) {
    return (yToMidi(root, y) - baseMidiAt(root, timeMs)) * 100;
}

function snapMidi(root, midi, enabled) {
    if (!enabled || !root.snapEnabled)
        return midi;
    const nearest = Math.round(midi);
    return Math.abs(midi - nearest) <= root.pitchSnapRadius ? nearest : midi;
}

function toneName(root, midi) {
    const nearest = Math.round(midi);
    const name = root.toneNames[((nearest % 12) + 12) % 12] + (Math.floor(nearest / 12) - 1);
    const cents = Math.round((midi - nearest) * 100);
    return cents === 0 ? name : name + " " + (cents > 0 ? "+" : "") + cents + "c";
}

function noteCenterTime(root, position) {
    return root.moraStartAt(position, 0) + root.moraDurationAt(position, 1) / 2;
}

function noteMidi(root, position) {
    if (!root.timingEditor)
        return root.fallbackBaseMidi;
    const time = noteCenterTime(root, position);
    return baseMidiAt(root, time)
            + (root.timingEditor.pitchAt(position) + unitPitchCentsAtTime(root, time)) / 100;
}

function noteY(root, position) {
    return midiToY(root, noteMidi(root, position));
}

function noteGeometry(root) {
    if (!root.visible)
        return [];
    const list = root.units || [];
    const result = new Array(list.length);
    for (let index = 0; index < list.length; ++index) {
        const unit = list[index] || {};
        const start = root.unitNoteStart(unit) + root.leadingMargin;
        const left = Math.round(root.timeToX(start));
        const right = Math.round(root.timeToX(start + Math.max(1, root.unitDuration(unit))));
        const height = String(unit.role) === "mora" ? root.rowHeight - 2 : root.rowHeight / 2;
        const center = midiToContentY(root, noteMidi(root, Number(unit.position)));
        result[index] = {x: left, y: Math.round(center - height / 2),
                         width: Math.max(2, right - left - 1), height: height};
    }
    return result;
}

function pronunciationSpans(root) {
    const spans = [];
    for (const unit of root.units || []) {
        if (!unit || unit.silent)
            continue;
        const noteStart = root.unitNoteStart(unit) + root.leadingMargin;
        const renderStart = Number(unit.render_start_ms);
        const start = Number.isFinite(renderStart) ? renderStart : noteStart;
        const end = noteStart + Math.max(1, root.unitDuration(unit));
        if (end >= start)
            spans.push({start: start, end: end});
    }
    spans.sort((a, b) => a.start - b.start);
    const merged = [];
    for (const span of spans) {
        const last = merged.length ? merged[merged.length - 1] : null;
        if (last && span.start <= last.end)
            last.end = Math.max(last.end, span.end);
        else
            merged.push(span);
    }
    return merged;
}

function frameStepMs(root) {
    const step = Number(root.frameMs);
    return step > 0 ? step : 10;
}

function frameCapacity(root) {
    return Math.max(2, Math.ceil(root.contentDuration / frameStepMs(root)) + 1);
}

function trimmedFrames(values) {
    const result = values.slice();
    while (result.length > 0 && Number(result[result.length - 1]) === 0)
        result.pop();
    return result;
}

// fromMs 間隔のフレームを、同じ時刻の toMs 間隔のフレームに並べ直す。描いていない所（0）と描いた所の境目をぼかさないよう、近いフレームの値をそのまま使う。
function framesAtStep(root, values, fromMs, toMs) {
    const frames = values || [];
    if (!(fromMs > 0) || !(toMs > 0) || fromMs === toMs || !frames.length)
        return trimmedFrames(Array.from(frames, value => Number(value) || 0));
    const count = Math.floor((frames.length - 1) * fromMs / toMs) + 1;
    const result = new Array(count);
    for (let index = 0; index < count; ++index) {
        const source = Math.min(frames.length - 1, Math.round(index * toMs / fromMs));
        result[index] = Number(frames[source]) || 0;
    }
    return trimmedFrames(result);
}

// 合成と同じく、自動の曲線の終わりより後ろは最後の値を保つ。
function frameAutoAt(root, index) {
    const frames = root.autoFrames;
    const value = frames.length ? Number(frames[Math.max(0, Math.min(index, frames.length - 1))]) : 0;
    return Number.isFinite(value) ? value : 0;
}

function frameManualAt(root, index) {
    const value = index < root.manualFrames.length ? Number(root.manualFrames[index]) : 0;
    return Number.isFinite(value) ? value : 0;
}

function noteSpanFor(root, layout, unit) {
    const position = Number(unit.position);
    let start = position === 0 ? 0 : Number(layout.positions[position]);
    if (!Number.isFinite(start))
        start = Number(unit.note_start_ms) || 0;
    let duration = Number(layout.durations[position]);
    if (!Number.isFinite(duration) || duration <= 0)
        duration = Number(unit.duration_ms);
    start = Math.max(0, start);
    return {start: start, end: start + Math.max(1, Number.isFinite(duration) ? duration : 1)};
}

function pitchAnchorsFor(root, layout) {
    const anchors = [];
    for (const unit of root.units || []) {
        if (!unit || String(unit.role) !== "mora")
            continue;
        const span = noteSpanFor(root, layout, unit);
        const cents = Number(layout.points[Number(unit.position)]) || 0;
        if (Number.isFinite(cents))
            anchors.push({center: (span.start + span.end) / 2, cents: cents});
    }
    anchors.sort((a, b) => a.center - b.center);
    return anchors;
}

function centsBetweenAnchors(anchors, time) {
    let low = 0;
    let high = anchors.length;
    while (low < high) {
        const middle = (low + high) >> 1;
        if (anchors[middle].center <= time)
            low = middle + 1;
        else
            high = middle;
    }
    if (low === 0)
        return anchors.length ? anchors[0].cents : 0;
    if (low === anchors.length)
        return anchors[low - 1].cents;
    const from = anchors[low - 1];
    const to = anchors[low];
    return from.cents + (to.cents - from.cents) * (time - from.center) / Math.max(1e-6, to.center - from.center);
}

function currentPitchLayout(root) {
    const dragging = !!root.gesture;
    const layout = root.gestureLayout;
    return {
        points: root.timingEditor ? root.timingEditor.points : [],
        positions: dragging && layout.positions.length ? layout.positions : root.moraPositions,
        durations: dragging && layout.durations.length ? layout.durations : root.moraDurations
    };
}

// 描いた線（0でないフレーム）は、ノートを動かしても描いた高さに残す。音程を変えたノートの区間の線だけ、その差を足す。
function framesFollowingNotes(root, frames, before, after, cachedAnchorsBefore) {
    const values = (frames || []).map(value => Number(value) || 0);
    let hasNonZero = false;
    for (let i = 0; i < values.length; ++i) {
        if (values[i] !== 0) {
            hasNonZero = true;
            break;
        }
    }
    if (!hasNonZero)
        return values;
    const anchorsBefore = cachedAnchorsBefore || pitchAnchorsFor(root, before);
    const anchorsAfter = pitchAnchorsFor(root, after);
    const moved = [];
    for (const unit of root.units || []) {
        if (!unit || String(unit.role) !== "mora")
            continue;
        const position = Number(unit.position);
        const cents = (Number(after.points[position]) || 0) - (Number(before.points[position]) || 0);
        if (cents !== 0) {
            const span = noteSpanFor(root, after, unit);
            moved.push({start: span.start, end: span.end, cents: cents});
        }
    }
    moved.sort((a, b) => a.start - b.start);
    const step = frameStepMs(root);
    const movedLen = moved.length;
    const beforeLen = anchorsBefore.length;
    const afterLen = anchorsAfter.length;
    let movedIdx = 0;
    let beforeIdx = 0;
    let afterIdx = 0;

    function anchorCents(anchors, len, idxRef, time) {
        if (len === 0)
            return {cents: 0, idx: 0};
        let idx = idxRef;
        while (idx < len && anchors[idx].center <= time)
            ++idx;
        if (idx === 0)
            return {cents: anchors[0].cents, idx: idx};
        if (idx >= len)
            return {cents: anchors[len - 1].cents, idx: idx};
        const from = anchors[idx - 1];
        const to = anchors[idx];
        return {
            cents: from.cents + (to.cents - from.cents) * (time - from.center) / Math.max(1e-6, to.center - from.center),
            idx: idx
        };
    }

    for (let index = 0; index < values.length; ++index) {
        if (values[index] === 0)
            continue;
        const time = index * step;
        while (movedIdx < movedLen && moved[movedIdx].end <= time)
            ++movedIdx;
        const deltaCents = (movedIdx < movedLen && moved[movedIdx].start <= time) ? moved[movedIdx].cents : 0;
        const bRes = anchorCents(anchorsBefore, beforeLen, beforeIdx, time);
        beforeIdx = bRes.idx;
        const aRes = anchorCents(anchorsAfter, afterLen, afterIdx, time);
        afterIdx = aRes.idx;
        values[index] = Math.round((values[index] + deltaCents - aRes.cents + bRes.cents) * 10) / 10;
    }
    return values;
}

function unitPitchSpans(root) {
    const spans = [];
    let sorted = true;
    for (let index = 0; index < root.units.length; ++index) {
        const unit = root.units[index];
        if (!unit || String(unit.role) !== "mora")
            continue;
        const start = root.unitNoteStart(unit);
        const end = start + Math.max(1, root.unitDuration(unit));
        const factor = root.unitNumber(index, "pitch_factor", 1);
        if (spans.length && spans[spans.length - 1].end > start)
            sorted = false;
        spans.push({start: start, end: end, cents: factor > 0 ? 1200 * Math.log(factor) / Math.LN2 : 0});
    }
    return {list: spans, sorted: sorted};
}

function moraPitchCentsAtFrame(root, frame) {
    return centsBetweenAnchors(root.moraPitchAnchors, frameTimeMs(root, frame));
}

function unitPitchCentsAtTime(root, time) {
    const spans = root.unitPitchSpans.list;
    if (root.unitPitchSpans.sorted) {
        let low = 0;
        let high = spans.length;
        while (low < high) {
            const middle = (low + high) >> 1;
            if (spans[middle].start <= time)
                low = middle + 1;
            else
                high = middle;
        }
        const index = low - 1;
        return index >= 0 && time < spans[index].end ? spans[index].cents : 0;
    }
    for (const span of spans) {
        if (time >= span.start && time < span.end)
            return span.cents;
    }
    return 0;
}

function unitPitchCentsAtFrame(root, frame) {
    return unitPitchCentsAtTime(root, frameTimeMs(root, frame));
}

function frameTotalAt(root, index) {
    return frameAutoAt(root, index) + frameManualAt(root, index)
            + moraPitchCentsAtFrame(root, index) + unitPitchCentsAtFrame(root, index);
}

function frameTimeMs(root, index) {
    return index * frameStepMs(root);
}

function frameAtTime(root, timeMs) {
    const target = Math.round(timeMs / frameStepMs(root));
    return Math.max(0, Math.min(root.frameDisplayCount - 1, target));
}

// フレームが入る発音の区間の番号。発音のない所は -1。
function pronunciationSpanAt(root, index) {
    if (index < 0 || index >= root.frameDisplayCount)
        return -1;
    const time = frameTimeMs(root, index) + root.leadingMargin;
    const spans = root.pronunciationSpans;
    let low = 0;
    let high = spans.length;
    while (low < high) {
        const middle = (low + high) >> 1;
        if (spans[middle].start <= time)
            low = middle + 1;
        else
            high = middle;
    }
    return low > 0 && time <= spans[low - 1].end ? low - 1 : -1;
}

function frameHasPronunciation(root, index) {
    return pronunciationSpanAt(root, index) >= 0;
}

function paddedFrameManual(root) {
    const values = [];
    for (let index = 0; index < root.frameDisplayCount; ++index)
        values.push(frameManualAt(root, index));
    return values;
}

function setFrameRange(root, from, to, cents) {
    const values = paddedFrameManual(root);
    const lo = Math.max(0, Math.min(from, to));
    const hi = Math.min(root.frameDisplayCount - 1, Math.max(from, to));
    for (let index = lo; index <= hi; ++index) {
        if (frameHasPronunciation(root, index))
            values[index] = cents;
    }
    root.manualFrames = values;
}

function paintFrameTo(root, x, y, fromFrame, shift) {
    const target = frameAtTime(root, root.xToTime(x) - root.leadingMargin);
    if (!frameHasPronunciation(root, target)) {
        root.hudText = "";
        return -1;
    }
    // Shift では、ノートと同じく半音の線の上に描く。
    const semitone = shift ? Math.round(root.yToMidi(y)) : NaN;
    const desiredAt = index => Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
            Number.isNaN(semitone) ? yToCents(root, frameTimeMs(root, index), y)
                                   : (semitone - baseMidiAt(root, frameTimeMs(root, index))) * 100));
    const buf = root.frameWorkBuffer;
    const values = buf ? buf : paddedFrameManual(root);
    const count = root.frameDisplayCount;
    while (values.length < count)
        values.push(0);
    const lo = Math.max(0, fromFrame < 0 ? target : Math.min(fromFrame, target));
    const hi = Math.min(count - 1, fromFrame < 0 ? target : Math.max(fromFrame, target));
    for (let index = lo; index <= hi; ++index) {
        if (frameHasPronunciation(root, index))
            values[index] = Math.round((desiredAt(index) - frameAutoAt(root, index)
                    - moraPitchCentsAtFrame(root, index) - unitPitchCentsAtFrame(root, index)) * 10) / 10;
    }
    if (buf)
        root.repaintCurve();
    else
        root.manualFrames = values;
    const targetManual = target < values.length ? (Number(values[target]) || 0) : 0;
    const targetTotal = frameAutoAt(root, target) + targetManual
            + moraPitchCentsAtFrame(root, target) + unitPitchCentsAtFrame(root, target);
    EditorCommon.showHud(root, x, y,
            toneName(root, baseMidiAt(root, frameTimeMs(root, target)) + targetTotal / 100));
    return target;
}

function eraseFrameTo(root, x, fromFrame) {
    const target = frameAtTime(root, root.xToTime(x) - root.leadingMargin);
    const buf = root.frameWorkBuffer;
    const values = buf ? buf : paddedFrameManual(root);
    const count = root.frameDisplayCount;
    while (values.length < count)
        values.push(0);
    const lo = Math.max(0, fromFrame < 0 ? target : Math.min(fromFrame, target));
    const hi = Math.min(count - 1, fromFrame < 0 ? target : Math.max(fromFrame, target));
    for (let index = lo; index <= hi; ++index)
        values[index] = 0;
    if (buf)
        root.repaintCurve();
    else
        root.manualFrames = values;
    return target;
}
