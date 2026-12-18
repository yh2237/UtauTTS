.pragma library
.import "EditorCanvas.js" as EditorCanvas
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

function paintCurve(ctx, root, viewport, canvasX, width, height) {
    EditorCanvas.begin(ctx, width, height);
    if (!root.timingEditor)
        return;
    ctx.translate(-canvasX, 0);
    const viewLeft = viewport.contentX - 60;
    const viewRight = viewport.contentX + viewport.width + 60;
    const frameScale = root.timelineDuration / root.zoomedWidth() / root.frameStepMs();
    const frameOffset = root.leadingMargin / root.frameStepMs();
    const firstFrame = Math.max(0, Math.floor(
            (viewLeft - root.sidePadding) * frameScale - frameOffset) - 1);
    const lastFrame = Math.min(root.frameDisplayCount - 1, Math.ceil(
            (viewRight - root.sidePadding) * frameScale - frameOffset) + 1);
    const frameY = frame => root.centsToY(root.frameTimeMs(frame), root.frameTotalAt(frame));
    // 縮小して1 pxに何フレームも入るときは、1 pxに1点ほどに間引く。スクロールしても同じフレームを選ぶよう、間隔の倍数のフレームを使う。
    const pixelsPerFrame = 1 / Math.max(1e-9, frameScale);
    const stride = Math.max(1, Math.floor(1 / pixelsPerFrame));
    ctx.beginPath();
    let previousSpan = -1;
    for (let fj = Math.floor(firstFrame / stride) * stride; fj <= lastFrame; fj += stride) {
        const span = root.pronunciationSpanAt(fj);
        if (span < 0) {
            previousSpan = -1;
            continue;
        }
        const fx = root.timeToX(root.frameTimeMs(fj) + root.leadingMargin);
        const fy = frameY(fj);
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
    // 描いた所の点は、重ならない間隔に間引く。
    const dotStride = Math.max(1, Math.ceil(3 / pixelsPerFrame));
    ctx.fillStyle = root.labelColor;
    ctx.beginPath();
    for (let fk = Math.floor(firstFrame / dotStride) * dotStride; fk <= lastFrame; fk += dotStride) {
        if (Math.abs(root.frameManualAt(fk)) <= 0.5 || !root.frameHasPronunciation(fk))
            continue;
        const fx = root.timeToX(root.frameTimeMs(fk) + root.leadingMargin);
        const fy = frameY(fk);
        ctx.moveTo(fx + 2.5, fy);
        ctx.arc(fx, fy, 2.5, 0, Math.PI * 2);
    }
    ctx.fill();
}

function paintLanes(ctx, root, viewport, canvasX, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    ctx.translate(-canvasX, 0);
    const viewLeft = viewport.contentX - 60;
    const viewRight = viewport.contentX + viewport.width + 60;
    const inView = x => x >= viewLeft && x <= viewRight;
    const left = viewport.contentX;
    ctx.fillStyle = theme.view;
    ctx.fillRect(left, root.lanesTop, width, height - root.lanesTop);

    ctx.save();
    ctx.beginPath();
    ctx.rect(left, root.lanesTop, width, root.lanesViewHeight);
    ctx.clip();
    const grooveFill = theme.viewAlternate;
    const barNeutralFill = theme.barNeutral;
    for (let li = 0; li < root.exprLanes.length; ++li) {
        const laneKey = root.exprLanes[li].key;
        const range = root.paramRange(laneKey);
        const laneTop = root.exprLaneY(li);
        const laneH = root.exprLaneH;
        const trackH = 8;
        const trackY = Math.round(laneTop + (laneH - trackH) / 2);
        const defNorm = Math.max(0, Math.min(1,
                (Number(range.def) - range.min) / Math.max(1e-9, range.max - range.min)));
        const isFlagLane = root.isFlagLaneKey(laneKey);
        const isPitchLane = laneKey === "pitch_factor";
        const isPanLane = laneKey === "pan";
        const flagDesc = isFlagLane
                ? FlagUtils.descriptorByKey(root.flagKeyFromLane(laneKey), root.flagDescriptors)
                : null;
        for (let ei = 0; ei < root.units.length; ++ei) {
            const eunit = root.units[ei];
            if (!root.exprLaneShowsUnit(laneKey, eunit))
                continue;
            const cx = Math.round(root.timeToX(root.unitNoteStart(eunit) + root.leadingMargin));
            const span = Math.max(4, Math.round(root.exprSpanPx(ei)));
            if (!inView(cx) && !inView(cx + span))
                continue;
            const raw = root.unitNumber(ei, laneKey, range.def);
            const norm = Math.max(0, Math.min(1,
                    (Number(raw) - range.min) / Math.max(1e-9, range.max - range.min)));
            const bl = Math.max(2, Math.min(span, Math.round(norm * span)));
            const inSelection = (root.selectedUnitIndices || []).indexOf(ei) >= 0;
            const eHot = ei === root.selectedUnitIndex || inSelection
                    || (root.hoveredExpr.u === ei && root.hoveredExpr.l === li);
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
    ctx.restore();

    ctx.save();
    ctx.beginPath();
    ctx.rect(left, root.lanesTop, width, root.lanesViewHeight);
    ctx.clip();
    ctx.fillStyle = root.accentLineColor;
    for (let mi = 1; mi <= root.morae.length; ++mi) {
        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary;
        const bx = root.timeToX(root.boundaryTime(mi));
        if (hot && inView(bx))
            EditorCanvas.fillBoundaryLine(ctx, bx, root.lanesTop, root.lanesViewHeight);
    }
    ctx.restore();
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
