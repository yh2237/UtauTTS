.pragma library
.import "EditorCanvas.js" as EditorCanvas
.import "PhonemeData.js" as PhonemeData
.import "../FlagUtils.js" as FlagUtils

function paintKeyboard(ctx, root, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    ctx.fillStyle = theme.view;
    ctx.fillRect(0, 0, width, height);
    const first = Math.max(root.lowestMidi, Math.floor(root.yToMidi(height)) - 1);
    const last = Math.min(root.highestMidi, Math.ceil(root.yToMidi(0)) + 1);
    ctx.font = root.labelFontSize + "px sans-serif";
    ctx.textAlign = "right";
    ctx.textBaseline = "middle";
    for (let midi = first; midi <= last; ++midi) {
        const top = Math.round(root.midiToY(midi) - root.rowHeight / 2);
        const h = root.rowHeight;
        const black = EditorCanvas.isBlackKey(root.toneNames, midi);
        // 下のパラメーターの後ろでは、音名を書かずに塗りだけを見せる。
        const labeled = top + h / 2 < root.rollHeight;
        if (black) {
            ctx.fillStyle = root.accentColor;
            ctx.fillRect(0, top, width, h);
            ctx.fillStyle = theme.accentText;
        } else {
            ctx.fillStyle = theme.whiteKeyText;
        }
        if (labeled)
            ctx.fillText(root.toneName(midi), width - 5, top + h / 2 + 0.5);
    }
    ctx.fillStyle = theme.view;
    ctx.fillRect(0, root.lanesTop, width, height - root.lanesTop);
    ctx.save();
    ctx.beginPath();
    ctx.rect(0, root.lanesTop, width, root.lanesViewHeight);
    ctx.clip();
    ctx.font = root.labelFontSize + "px sans-serif";
    ctx.textAlign = "right";
    ctx.textBaseline = "middle";
    for (let lane = 0; lane < root.exprLanes.length; ++lane) {
        const ly = root.exprLaneY(lane);
        const laneHot = root.hoveredExpr.l === lane;
        if (laneHot) {
            ctx.fillStyle = root.accentColor;
            ctx.fillRect(0, ly, width, root.exprLaneH);
        }
        ctx.fillStyle = laneHot ? theme.accentText : root.accentLineColor;
        ctx.fillText(String(root.exprLanes[lane].code), width - 6, ly + root.exprLaneH / 2);
    }
    ctx.restore();
}

function paintWaveform(ctx, root, viewport, canvasX, canvasY, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    ctx.translate(-canvasX, -canvasY);
    const viewLeft = viewport.contentX - 60;
    const viewRight = viewport.contentX + viewport.width + 60;
    const inView = x => x >= viewLeft && x <= viewRight;
    const left = viewport.contentX;
    const first = Math.max(root.lowestMidi, Math.floor(root.yToMidi(height)));
    const last = Math.min(root.highestMidi, Math.ceil(root.yToMidi(0)));
    ctx.save();
    ctx.beginPath();
    ctx.rect(left, 0, width, height);
    ctx.clip();
    for (let midi = first; midi <= last; ++midi) {
        const top = Math.round(root.midiToY(midi) - root.rowHeight / 2);
        if (EditorCanvas.isBlackKey(root.toneNames, midi)) {
            ctx.fillStyle = theme.blackKeyRow;
            ctx.fillRect(left, top, width, root.rowHeight);
        }
    }
    ctx.fillStyle = theme.border;
    EditorCanvas.drawTimeGrid(ctx, root, left, width, 0, root.rollHeight);

    const waveTop = Math.round(root.rollHeight - root.waveformHeight);
    const waveCenter = waveTop + root.waveformHeight / 2;
    const minimums = root.waveformMin || [];
    const maximums = root.waveformMax || [];
    const count = Math.min(minimums.length, maximums.length);
    if (count > 1 && root.waveformDuration > 0) {
        const scale = root.waveformHeight / 2 - 4;
        ctx.strokeStyle = theme.waveform;
        ctx.lineWidth = 1;
        ctx.beginPath();
        const frac0 = Math.max(0, root.xToTime(viewLeft) / root.waveformDuration);
        const frac1 = Math.min(1, root.xToTime(viewRight) / root.waveformDuration);
        const idx0 = Math.max(0, Math.floor(frac0 * (count - 1)));
        const idx1 = Math.min(count - 1, Math.ceil(frac1 * (count - 1)));
        const step = Math.max(1, Math.floor((idx1 - idx0) / Math.max(1, width)));
        for (let index = idx0; index <= idx1; index += step) {
            let minV = Number(minimums[index]);
            let maxV = Number(maximums[index]);
            const end = Math.min(idx1, index + step - 1);
            for (let k = index + 1; k <= end; ++k) {
                const lo = Number(minimums[k]);
                const hi = Number(maximums[k]);
                if (lo < minV)
                    minV = lo;
                if (hi > maxV)
                    maxV = hi;
            }
            const midIdx = index + (end - index) * 0.5;
            const x = root.timeToX(midIdx / (count - 1) * root.waveformDuration);
            ctx.moveTo(x, waveCenter - minV * scale);
            ctx.lineTo(x, waveCenter - maxV * scale);
        }
        ctx.stroke();
    }
    ctx.restore();

    for (let mi = 1; mi <= root.morae.length; ++mi) {
        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary;
        if (!hot)
            continue;
        const bx = root.timeToX(root.boundaryTime(mi));
        if (!inView(bx))
            continue;
        ctx.fillStyle = root.accentLineColor;
        EditorCanvas.fillBoundaryLine(ctx, bx, 0, root.rollHeight);
    }
}

function fillRoundedRect(ctx, x, y, w, h, r) {
    const rad = Math.min(r, w / 2, h / 2);
    if (rad <= 0.5) {
        ctx.fillRect(x, y, w, h);
        return;
    }
    ctx.beginPath();
    ctx.moveTo(x + rad, y);
    ctx.lineTo(x + w - rad, y);
    ctx.arcTo(x + w, y, x + w, y + rad, rad);
    ctx.lineTo(x + w, y + h - rad);
    ctx.arcTo(x + w, y + h, x + w - rad, y + h, rad);
    ctx.lineTo(x + rad, y + h);
    ctx.arcTo(x, y + h, x, y + h - rad, rad);
    ctx.lineTo(x, y + rad);
    ctx.arcTo(x, y, x + rad, y, rad);
    ctx.closePath();
    ctx.fill();
}

function paintCurve(ctx, root, viewport, canvasX, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    if (!root.timingEditor || width <= 0 || height <= 0)
        return;
    ctx.translate(-canvasX, 0);
    const viewLeft = viewport.contentX - 60;
    const viewRight = viewport.contentX + viewport.width + 60;
    const frameStep = root.frameStepMs();
    const pxPerMs = root.pixelsPerMs * root.zoomFactor;
    const sidePadding = root.sidePadding;
    const leadingMargin = root.leadingMargin;
    const baseMidiCache = root.pitchBaseMidi;
    const fallbackMidi = root.fallbackBaseMidi;
    const highestMidiPlusHalf = root.highestMidi + 0.5;
    const rowHeight = root.rowHeight;
    const rollScrollY = root.rollScrollY;
    const unitSpansObj = root.unitPitchSpans;
    const unitSpans = unitSpansObj ? unitSpansObj.list : [];
    const unitSpansSorted = unitSpansObj ? unitSpansObj.sorted : false;
    const unitSpanLen = unitSpans.length;

    const units = root.units || [];
    const unitCount = units.length;
    const timingEditor = root.timingEditor;
    const selectedUnitIndex = root.selectedUnitIndex;
    const selectedSet = root.selectedUnitSet || {};
    const accentNormal = root.accentColor;
    const accentSelected = theme.accentSelected;
    const accentText = theme.accentText;
    const radius = theme.radius;
    const textMargin = theme.spacingSmall;
    const positions = root.gesture && root.gestureLayout.positions.length
            ? root.gestureLayout.positions : root.moraPositions;
    const durations = root.gesture && root.gestureLayout.durations.length
            ? root.gestureLayout.durations : root.moraDurations;
    const posLen = positions ? positions.length : 0;
    const durLen = durations ? durations.length : 0;
    const labelFont = root.labelFontSize + "px sans-serif";
    const visibleLabels = [];

    for (let i = 0; i < unitCount; ++i) {
        const u = units[i];
        if (!u)
            continue;
        const pos = Number(u.position);
        let noteStart = 0;
        if (pos > 0) {
            const pVal = pos < posLen ? Number(positions[pos]) : NaN;
            noteStart = Number.isFinite(pVal) ? Math.max(0, pVal) : Math.max(0, Number(u.note_start_ms) || 0);
        }
        const dVal = pos >= 0 && pos < durLen ? Number(durations[pos]) : NaN;
        const noteDur = (Number.isFinite(dVal) && dVal > 0) ? dVal : Math.max(1, Number(u.duration_ms) || 1);
        const startX = Math.round(sidePadding + (noteStart + leadingMargin) * pxPerMs);
        const endX = Math.round(sidePadding + (noteStart + leadingMargin + noteDur) * pxPerMs);
        if (endX < viewLeft || startX > viewRight)
            continue;
        const w = Math.max(2, endX - startX - 1);
        const editable = String(u.role) === "mora";
        const h = editable ? rowHeight - 2 : rowHeight / 2;
        const centerTime = noteStart + noteDur / 2;
        const baseMidi = PhonemeData.baseMidiFromCache(baseMidiCache, fallbackMidi, centerTime);
        const unitCents = PhonemeData.unitPitchCentsAtTime(root, centerTime);
        const midi = baseMidi + (timingEditor.pitchAt(pos) + unitCents) / 100;
        const ny = Math.round((highestMidiPlusHalf - midi) * rowHeight - rollScrollY - h / 2);
        if (ny + h < 0 || ny > height)
            continue;
        const selected = i === selectedUnitIndex || selectedSet[i] === true;
        ctx.fillStyle = selected ? accentSelected : accentNormal;
        fillRoundedRect(ctx, startX, ny, w, h, radius);
        if (editable && w >= 28) {
            const alias = String(u.alias || "");
            const text = alias.length ? alias : String(u.mora || "");
            if (text.length)
                visibleLabels.push({x: startX, y: ny, w: w, h: h, text: text});
        }
    }
    if (visibleLabels.length > 0) {
        ctx.font = labelFont;
        ctx.fillStyle = accentText;
        ctx.textAlign = "left";
        ctx.textBaseline = "middle";
        for (let i = 0; i < visibleLabels.length; ++i) {
            const item = visibleLabels[i];
            const maxW = item.w - textMargin * 2;
            if (maxW <= 4)
                continue;
            ctx.save();
            ctx.beginPath();
            ctx.rect(item.x + textMargin, item.y, maxW, item.h);
            ctx.clip();
            ctx.fillText(item.text, item.x + textMargin, item.y + item.h / 2 + 0.5);
            ctx.restore();
        }
    }

    const frameScale = root.timelineDuration / Math.max(1e-9, root.zoomedWidth()) / frameStep;
    const frameOffset = leadingMargin / frameStep;
    const frameDisplayCount = root.frameDisplayCount;
    const firstFrame = Math.max(0, Math.floor(
            (viewLeft - sidePadding) * frameScale - frameOffset) - 1);
    const lastFrame = Math.min(frameDisplayCount - 1, Math.ceil(
            (viewRight - sidePadding) * frameScale - frameOffset) + 1);
    if (firstFrame > lastFrame)
        return;

    const autoFrames = root.autoFrames || [];
    const autoLen = autoFrames.length;
    const manualFrames = root.frameWorkBuffer || root.manualFrames || [];
    const manualLen = manualFrames.length;
    const anchors = root.moraPitchAnchors || [];
    const anchorLen = anchors.length;
    const spans = root.pronunciationSpans || [];
    const spanLen = spans.length;

    let spanIdx = 0;
    let anchorIdx = 0;
    let unitSpanIdx = 0;

    function spanAtMonotonic(timeWithMargin) {
        while (spanIdx < spanLen && spans[spanIdx].end < timeWithMargin)
            ++spanIdx;
        if (spanIdx < spanLen && spans[spanIdx].start <= timeWithMargin)
            return spanIdx;
        return -1;
    }

    function anchorCentsMonotonic(time) {
        if (anchorLen === 0)
            return 0;
        while (anchorIdx < anchorLen && anchors[anchorIdx].center <= time)
            ++anchorIdx;
        if (anchorIdx === 0)
            return anchors[0].cents;
        if (anchorIdx >= anchorLen)
            return anchors[anchorLen - 1].cents;
        const from = anchors[anchorIdx - 1];
        const to = anchors[anchorIdx];
        return from.cents + (to.cents - from.cents) * (time - from.center) / Math.max(1e-6, to.center - from.center);
    }

    function unitCentsMonotonic(time) {
        if (unitSpanLen === 0)
            return 0;
        if (unitSpansSorted) {
            while (unitSpanIdx < unitSpanLen && unitSpans[unitSpanIdx].end <= time)
                ++unitSpanIdx;
            if (unitSpanIdx < unitSpanLen && unitSpans[unitSpanIdx].start <= time)
                return unitSpans[unitSpanIdx].cents;
            return 0;
        }
        for (let i = 0; i < unitSpanLen; ++i) {
            const s = unitSpans[i];
            if (time >= s.start && time < s.end)
                return s.cents;
        }
        return 0;
    }

    function computeY(frame, time) {
        const autoV = autoLen ? (Number(autoFrames[frame < autoLen ? frame : autoLen - 1]) || 0) : 0;
        const manV = frame < manualLen ? (Number(manualFrames[frame]) || 0) : 0;
        const totalCents = autoV + manV + anchorCentsMonotonic(time) + unitCentsMonotonic(time);
        const midi = PhonemeData.baseMidiFromCache(baseMidiCache, fallbackMidi, time) + totalCents / 100;
        return (highestMidiPlusHalf - midi) * rowHeight - rollScrollY;
    }

    // 縮小して1 pxに何フレームも入るときは、1 pxに1点ほどに間引く。スクロールしても同じフレームを選ぶよう、間隔の倍数のフレームを使う。
    const pixelsPerFrame = 1 / Math.max(1e-9, frameScale);
    const stride = Math.max(1, Math.floor(1 / pixelsPerFrame));
    ctx.beginPath();
    let previousSpan = -1;
    for (let fj = Math.floor(firstFrame / stride) * stride; fj <= lastFrame; fj += stride) {
        if (fj < 0)
            continue;
        const time = fj * frameStep;
        const span = spanAtMonotonic(time + leadingMargin);
        if (span < 0) {
            previousSpan = -1;
            continue;
        }
        const fx = sidePadding + (time + leadingMargin) * pxPerMs;
        const fy = computeY(fj, time);
        if (span === previousSpan)
            ctx.lineTo(fx, fy);
        else
            ctx.moveTo(fx, fy);
        previousSpan = span;
    }
    // ノートの塗りと別の色にして、選んだノートの上でも見えるようにする。
    ctx.lineJoin = "round";
    ctx.lineCap = "round";
    ctx.strokeStyle = root.labelColor;
    ctx.lineWidth = 1.5;
    ctx.stroke();

    if (manualLen === 0)
        return;

    // 描いた所の点は、重ならない間隔に間引く。
    spanIdx = 0;
    anchorIdx = 0;
    unitSpanIdx = 0;
    const dotStride = Math.max(1, Math.ceil(3 / pixelsPerFrame));
    ctx.fillStyle = root.labelColor;
    ctx.beginPath();
    let drewDots = false;
    const dotLast = Math.min(lastFrame, manualLen - 1);
    for (let fk = Math.floor(firstFrame / dotStride) * dotStride; fk <= dotLast; fk += dotStride) {
        if (fk < 0)
            continue;
        const manV = Number(manualFrames[fk]) || 0;
        if (Math.abs(manV) <= 0.5)
            continue;
        const time = fk * frameStep;
        if (spanAtMonotonic(time + leadingMargin) < 0)
            continue;
        const fx = sidePadding + (time + leadingMargin) * pxPerMs;
        const fy = computeY(fk, time);
        ctx.moveTo(fx + 2.5, fy);
        ctx.arc(fx, fy, 2.5, 0, Math.PI * 2);
        drewDots = true;
    }
    if (drewDots)
        ctx.fill();
}

function paintLanes(ctx, root, viewport, canvasX, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    if (width <= 0 || height <= 0)
        return;
    const lanesTop = root.lanesTop;
    const lanesBottom = lanesTop + root.lanesViewHeight;
    ctx.translate(-canvasX, -lanesTop);
    const viewLeft = viewport.contentX - 60;
    const viewRight = viewport.contentX + viewport.width + 60;
    const inView = x => x >= viewLeft && x <= viewRight;
    const left = viewport.contentX;
    ctx.fillStyle = theme.view;
    ctx.fillRect(left, lanesTop, width, height);

    const grooveFill = theme.viewAlternate;
    const barNeutralFill = theme.barNeutral;
    const selectedSet = root.selectedUnitSet || {};
    const selectedUnitIndex = root.selectedUnitIndex;
    const hoveredExprU = root.hoveredExpr ? root.hoveredExpr.u : -1;
    const hoveredExprL = root.hoveredExpr ? root.hoveredExpr.l : -1;
    const units = root.units || [];
    const unitCount = units.length;
    const laneH = root.exprLaneH;
    const trackH = 8;
    const pxPerMs = root.pixelsPerMs * root.zoomFactor;
    const sidePadding = root.sidePadding;
    const leadingMargin = root.leadingMargin;
    const positions = root.gesture && root.gestureLayout.positions.length
            ? root.gestureLayout.positions : root.moraPositions;
    const durations = root.gesture && root.gestureLayout.durations.length
            ? root.gestureLayout.durations : root.moraDurations;
    const posLen = positions ? positions.length : 0;
    const durLen = durations ? durations.length : 0;

    const visibleUnits = [];
    for (let ei = 0; ei < unitCount; ++ei) {
        const eunit = units[ei];
        if (!eunit || eunit.silent)
            continue;
        const pos = Number(eunit.position);
        let noteStart = 0;
        if (pos > 0) {
            const pVal = pos < posLen ? Number(positions[pos]) : NaN;
            noteStart = Number.isFinite(pVal) ? Math.max(0, pVal) : Math.max(0, Number(eunit.note_start_ms) || 0);
        }
        const dVal = pos >= 0 && pos < durLen ? Number(durations[pos]) : NaN;
        const noteDur = (Number.isFinite(dVal) && dVal > 0) ? dVal : Math.max(1, Number(eunit.duration_ms) || 1);
        const cx = Math.round(sidePadding + (noteStart + leadingMargin) * pxPerMs);
        const endX = Math.round(sidePadding + (noteStart + leadingMargin + noteDur) * pxPerMs);
        const span = Math.max(4, endX - cx - 2);
        if (cx + span < viewLeft || cx > viewRight)
            continue;
        visibleUnits.push({index: ei, unit: eunit, cx: cx, span: span});
    }

    for (let li = 0; li < root.exprLanes.length; ++li) {
        const laneTop = root.exprLaneY(li);
        if (laneTop + laneH < lanesTop || laneTop > lanesBottom)
            continue;
        const laneKey = root.exprLanes[li].key;
        const range = root.paramRange(laneKey);
        const trackY = Math.round(laneTop + (laneH - trackH) / 2);
        const defNorm = Math.max(0, Math.min(1,
                (Number(range.def) - range.min) / Math.max(1e-9, range.max - range.min)));
        const isFlagLane = root.isFlagLaneKey(laneKey);
        const isPitchLane = laneKey === "pitch_factor";
        const isPanLane = laneKey === "pan";
        const flagDesc = isFlagLane
                ? FlagUtils.descriptorByKey(root.flagKeyFromLane(laneKey), root.flagDescriptors)
                : null;
        for (let vi = 0; vi < visibleUnits.length; ++vi) {
            const vu = visibleUnits[vi];
            const ei = vu.index;
            const eunit = vu.unit;
            if (!root.exprLaneShowsUnit(laneKey, eunit))
                continue;
            const cx = vu.cx;
            const span = vu.span;
            const raw = root.unitNumber(ei, laneKey, range.def);
            const norm = Math.max(0, Math.min(1,
                    (Number(raw) - range.min) / Math.max(1e-9, range.max - range.min)));
            const bl = Math.max(2, Math.min(span, Math.round(norm * span)));
            const eHot = ei === selectedUnitIndex || selectedSet[ei] === true
                    || (hoveredExprU === ei && hoveredExprL === li);
            const isPreviewing = root.previewUnit && Number(root.previewUnit.index) === ei
                    && String(root.previewUnit.key) === String(laneKey);
            const flagModified = isFlagLane && flagDesc
                    && (isPreviewing || root.unitFlagIsModified(ei, flagDesc));
            const nonDefault = isFlagLane ? flagModified
                    : Math.abs(Number(raw) - Number(range.def)) > 1e-4;

            ctx.fillStyle = grooveFill;
            ctx.fillRect(cx, trackY, span, trackH);

            if (isPitchLane || isPanLane) {
                const centerX = cx + Math.round(span / 2);
                const reach = Math.max(-1, Math.min(1, isPanLane ? Number(raw) / range.max
                        : root.pitchSemitones(raw) / root.pitchLaneSemitones));
                const endX = centerX + Math.round(reach * span / 2);
                ctx.fillStyle = eHot || nonDefault ? root.accentColor : barNeutralFill;
                if (endX === centerX)
                    ctx.fillRect(centerX - 1, trackY, 2, trackH);
                else
                    ctx.fillRect(Math.min(centerX, endX), trackY, Math.abs(endX - centerX), trackH);
                if (eHot) {
                    ctx.fillStyle = root.accentColor;
                    ctx.fillRect(endX - 2, Math.round(laneTop + (laneH - 14) / 2), 4, 14);
                }
                continue;
            }
            if (isFlagLane && !flagModified) {
                const defX = cx + Math.round(defNorm * span);
                ctx.fillStyle = eHot ? root.accentColor : barNeutralFill;
                ctx.fillRect(defX - 1, trackY, 2, trackH);
            } else {
                const useAccent = eHot || nonDefault;
                ctx.fillStyle = useAccent ? root.accentColor : barNeutralFill;
                ctx.fillRect(cx, trackY, bl, trackH);
            }
            if (eHot) {
                const hx = Math.round(cx + bl - 2);
                const hy = Math.round(laneTop + (laneH - 14) / 2);
                ctx.fillStyle = root.accentColor;
                ctx.fillRect(hx, hy, 4, 14);
            }
        }
    }

    ctx.fillStyle = root.accentLineColor;
    for (let mi = 1; mi <= root.morae.length; ++mi) {
        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary;
        const bx = root.timeToX(root.boundaryTime(mi));
        if (hot && inView(bx))
            EditorCanvas.fillBoundaryLine(ctx, bx, lanesTop, root.lanesViewHeight);
    }
}

function paintRuler(ctx, root, viewport, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    ctx.translate(-viewport.contentX, 0);
    ctx.fillStyle = theme.border;
    EditorCanvas.drawTimeGrid(ctx, root, viewport.contentX, width, 0, height);
}

function paintCursorTip(ctx, root) {
    ctx.reset();
    ctx.fillStyle = root.accentLineColor;
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.lineTo(10, 0);
    ctx.lineTo(5, 8);
    ctx.closePath();
    ctx.fill();
}
