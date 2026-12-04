pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0
import "../controls"
import "../EditorValues.js" as EditorValues
import "../FlagUtils.js" as FlagUtils
import "../UnitOverrides.js" as UnitOverrides

Item {
    id: root
    activeFocusOnTab: true

    property var translator: ({})
    property var backend: null
    property string rendererId: ""
    property string resamplerId: ""
    property var flagDescriptors: []
    property var baseFlagEntries: []
    property bool flagsEnabled: true
    // 編集中の発話のID。
    property string targetKey: ""
    property var selectedUnitIndices: []
    property var units: []
    property var waveformMin: []
    property var waveformMax: []
    property real waveformDuration: 0
    property real leadingMargin: 0
    property var morae: []
    property var moraDurations: []
    property var moraPositions: []
    property var autoFrames: []
    property var manualFrames: []
    property real frameMs: 10
    property bool framePaintMode: false
    property var overrides: []
    property color accentColor: Theme.selection
    property color axisColor: Theme.axisLine
    property color labelColor: Theme.viewText
    property color mutedText: Theme.inactiveText
    property color dividerColor: Theme.border
    property bool showTimelineFrame: true
    property bool compact: false
    readonly property int contentMargin: showTimelineFrame ? 0 : Theme.spacing
    property int selectedUnitIndex: -1
    property real zoomFactor: 1
    property int hoveredBoundary: -1
    property bool hoveredEdgeFollowing: false
    property int hoveredUnit: -1
    property int timelineCursor: Qt.PointingHandCursor
    readonly property real noteLaneTop: 20
    readonly property real noteLaneH: 110
    readonly property real exprTop: 156
    property bool snapEnabled: true
    property real currentScrollX: 0
    property alias horizontalOffset: timelineViewport.contentX
    readonly property real contentWidth: timelineViewport.contentWidth
    readonly property real horizontalMaximum: Math.max(0, timelineViewport.contentWidth - timelineViewport.width)
    readonly property real horizontalVisibleRatio: timelineViewport.contentWidth > 0
            ? Math.min(1, timelineViewport.width / timelineViewport.contentWidth) : 1
    readonly property real horizontalPosition: horizontalMaximum > 0
            ? timelineViewport.contentX / horizontalMaximum : 0
    property var timingEditor: null
    readonly property real pitchRange: 800
    readonly property real maximumPitchCents: 800
    readonly property real sidePadding: timingEditor ? timingEditor.sidePadding : 36
    property var gesture: null
    property real gestureDuration: 0
    property var gesturePositions: []
    property var gestureDurations: []
    property var previewUnit: null
    property var valueGesture: null
    property int selectedBoundary: -1
    property real playbackMs: -1
    property bool showDetails: false
    property string hudText: ""
    property real hudX: 0
    property real hudY: 0
    signal seekRequested(real positionMs)
    readonly property var otoKeys: ["offset_ms", "cutoff_ms", "consonant_ms", "preutterance_ms", "overlap_ms"]
    readonly property real contentDuration: Math.max(1000, root.waveformDuration,
            root.leadingMargin + (root.timingEditor ? root.timingEditor.totalDuration() : 0) + 200)
    readonly property real pixelsPerMs: root.timingEditor && root.timingEditor.durationScale > 0
            ? root.timingEditor.durationScale : 0.5
    readonly property var numericalFrameDescriptors: root.flagsEnabled ? FlagUtils.filterDescriptorsByScope(
            root.flagDescriptors, "frame").filter(d => d && String(d.type || "numerical") === "numerical") : []
    readonly property var exprLanes: {
        const lanes = [
            {key: "pitch_factor", code: "PIT"},
            {key: "resampler_volume", code: "VOL"}
        ];
        for (const descriptor of root.numericalFrameDescriptors) {
            const key = String(descriptor.flag || "");
            if (key.length)
                lanes.push({key: "flag:" + key, code: key});
        }
        return lanes;
    }
    readonly property real exprLaneH: 20
    readonly property int fixedExprLaneCount: 2
    readonly property real flagLaneGap: 8
    readonly property real timelineContentHeight: root.exprLaneY(root.exprLanes.length) + 6
    property var hoveredExpr: ({u: -1, l: -1})

    function noteCenterY() {
        return root.noteLaneTop + root.noteLaneH / 2;
    }

    function noteY(position) {
        if (!root.timingEditor)
            return root.noteCenterY();
        return root.noteCenterY() - root.timingEditor.pitchAt(position) * root.noteLaneH / (2 * root.pitchRange);
    }

    readonly property int frameDisplayCount: Math.max(root.autoFrames.length,
            root.manualFrames.length, root.frameCapacity(), 2)

    readonly property var pronunciationSpans: {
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

    function frameStepMs() {
        const step = Number(root.frameMs);
        return step > 0 ? step : 10;
    }

    function framePaintRequested(modifiers) {
        return root.framePaintMode || (modifiers & Qt.ControlModifier) !== 0;
    }

    function frameCapacity() {
        return Math.max(2, Math.ceil(root.contentDuration / root.frameStepMs()) + 1);
    }

    function trimmedFrames(values) {
        const result = values.slice();
        while (result.length > 0 && Number(result[result.length - 1]) === 0)
            result.pop();
        return result;
    }

    function frameAutoAt(index) {
        const value = index < root.autoFrames.length ? Number(root.autoFrames[index]) : 0;
        return Number.isFinite(value) ? value : 0;
    }

    function frameManualAt(index) {
        const value = index < root.manualFrames.length ? Number(root.manualFrames[index]) : 0;
        return Number.isFinite(value) ? value : 0;
    }

    // フレームごとに全モーラを走査しないよう、モーラの中心と音高、区間とピッチ係数を入力が変わったときに一度だけ並べる。
    readonly property var moraPitchAnchors: {
        const anchors = [];
        let sorted = true;
        if (root.timingEditor) {
            for (let index = 0; index < root.units.length; ++index) {
                const unit = root.units[index];
                if (!unit || String(unit.role) !== "mora")
                    continue;
                const start = root.unitNoteStart(unit);
                const center = start + Math.max(1, root.unitDuration(unit)) / 2;
                const cents = Number(root.timingEditor.points[Number(unit.position)]) || 0;
                if (!Number.isFinite(cents))
                    continue;
                if (anchors.length && anchors[anchors.length - 1].center > center)
                    sorted = false;
                anchors.push({center: center, cents: cents});
            }
        }
        return {list: anchors, sorted: sorted};
    }

    readonly property var unitPitchSpans: {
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

    function moraPitchCentsAtFrame(frame) {
        if (!root.timingEditor)
            return 0;
        const time = root.frameTimeMs(frame);
        const anchors = root.moraPitchAnchors.list;
        let previous = -1;
        let next = -1;
        if (root.moraPitchAnchors.sorted) {
            let low = 0;
            let high = anchors.length;
            while (low < high) {
                const middle = (low + high) >> 1;
                if (anchors[middle].center <= time)
                    low = middle + 1;
                else
                    high = middle;
            }
            previous = low - 1;
            next = low < anchors.length ? low : -1;
        } else {
            for (let index = 0; index < anchors.length; ++index) {
                if (anchors[index].center <= time)
                    previous = index;
                else if (next < 0)
                    next = index;
            }
        }
        if (previous < 0)
            return next < 0 ? 0 : anchors[next].cents;
        if (next < 0)
            return anchors[previous].cents;
        const previousTime = anchors[previous].center;
        const span = Math.max(1e-6, anchors[next].center - previousTime);
        return anchors[previous].cents + (anchors[next].cents - anchors[previous].cents) * (time - previousTime) / span;
    }

    function unitPitchCentsAtFrame(frame) {
        const time = root.frameTimeMs(frame);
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

    function frameTotalAt(index) {
        return root.frameAutoAt(index) + root.frameManualAt(index)
                + root.moraPitchCentsAtFrame(index) + root.unitPitchCentsAtFrame(index);
    }

    function frameTimeMs(index) {
        return index * root.frameStepMs();
    }

    function frameY(cents) {
        return root.noteCenterY() - cents * root.noteLaneH / (2 * root.pitchRange);
    }

    function frameAtTime(timeMs) {
        const target = Math.round(timeMs / root.frameStepMs());
        return Math.max(0, Math.min(root.frameDisplayCount - 1, target));
    }

    function frameHasPronunciation(index) {
        if (index < 0 || index >= root.frameDisplayCount)
            return false;
        const time = root.frameTimeMs(index) + root.leadingMargin;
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
        return low > 0 && time <= spans[low - 1].end;
    }

    function paddedFrameManual() {
        const values = [];
        for (let index = 0; index < root.frameDisplayCount; ++index)
            values.push(root.frameManualAt(index));
        return values;
    }

    function setFrameRange(from, to, cents) {
        const values = root.paddedFrameManual();
        const lo = Math.max(0, Math.min(from, to));
        const hi = Math.min(root.frameDisplayCount - 1, Math.max(from, to));
        for (let index = lo; index <= hi; ++index) {
            if (root.frameHasPronunciation(index))
                values[index] = cents;
        }
        root.manualFrames = values;
        waveformCanvas.requestPaint();
    }

    function paintFrameTo(x, y, fromFrame) {
        const target = root.frameAtTime(root.xToTime(x) - root.leadingMargin);
        if (!root.frameHasPronunciation(target)) {
            root.hudText = "";
            return -1;
        }
        const desired = Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                (root.noteCenterY() - y) / root.noteLaneH * 2 * root.pitchRange));
        const values = root.paddedFrameManual();
        const lo = Math.max(0, fromFrame < 0 ? target : Math.min(fromFrame, target));
        const hi = Math.min(root.frameDisplayCount - 1,
                fromFrame < 0 ? target : Math.max(fromFrame, target));
        for (let index = lo; index <= hi; ++index) {
            if (root.frameHasPronunciation(index))
                values[index] = Math.round((desired - root.frameAutoAt(index)
                        - root.moraPitchCentsAtFrame(index) - root.unitPitchCentsAtFrame(index)) * 10) / 10;
        }
        root.manualFrames = values;
        const total = root.frameTotalAt(target);
        root.updateHud(x, y, (total >= 0 ? "+" : "") + Math.round(total) + " cent");
        waveformCanvas.requestPaint();
        return target;
    }

    function exprLaneY(lane) {
        return root.exprTop + 6 + lane * root.exprLaneH
                + (lane >= root.fixedExprLaneCount ? root.flagLaneGap : 0);
    }

    signal unitValueEdited(int unitIndex, string key, var value)
    signal unitFlagsEdited(var unitIndices, var before, var after)
    signal framesEdited(var frames)
    signal moraStartEdited(int position, real startMs)
    signal moraDurationEdited(int position, real durationMs)
    signal noteGestureEdited(var durations, var positions, var points)
    signal resetUnitRequested(int unitIndex)

    readonly property real fitZoom: Math.max(1, timelineViewport.width - root.sidePadding * 2)
            / Math.max(1, root.timelineDuration * root.pixelsPerMs)
    readonly property real minimumZoom: Math.min(1, root.fitZoom)
    readonly property real maximumZoom: 24
    readonly property real timelineDuration: root.gesture ? root.gestureDuration : root.contentDuration
    readonly property var selectedUnit: root.unitAt(root.selectedUnitIndex)
    readonly property real msPerZoomStep: 1.25
    readonly property int dragSnapMs: 10
    readonly property int keyboardStepMs: 10
    readonly property int fineStepMs: 1
    readonly property int keyboardStepCents: 10
    readonly property int fineStepCents: 1

    function unitAt(index) {
        return EditorValues.unitAt(root.units, index);
    }

    function overrideAt(index) {
        return UnitOverrides.find(root.overrides, root.units, index);
    }

    function isFlagLaneKey(key) {
        return String(key || "").indexOf("flag:") === 0;
    }

    function flagKeyFromLane(key) {
        return String(key || "").slice(5);
    }

    function unitFlagEntries(unitIndex) {
        const ov = root.overrideAt(unitIndex);
        return ov ? FlagUtils.decodeEntries(ov.flag_entries) : [];
    }

    function editUnitFlags(unitIndex, after) {
        root.unitFlagsEdited(root.targetUnitIndicesForFlagEdit(unitIndex),
                             root.unitFlagEntries(unitIndex), after);
    }

    function unitFlagValue(unitIndex, descriptor) {
        if (!descriptor)
            return 0;
        return FlagUtils.valueFor(root.unitFlagEntries(unitIndex), descriptor, root.baseFlagEntries);
    }

    function unitFlagIsModified(unitIndex, descriptor) {
        if (!descriptor)
            return false;
        return FlagUtils.isModified(root.unitFlagEntries(unitIndex), descriptor, root.baseFlagEntries);
    }

    // CVVCの遷移ユニット（role==="transition"）は対応するモーラとセットでフラグを適用する。
    function targetUnitIndicesForFlagEdit(primaryIndex) {
        const base = [];
        const sel = root.selectedUnitIndices || [];
        if (sel.length > 0 && sel.indexOf(primaryIndex) >= 0) {
            for (let i = 0; i < sel.length; ++i)
                base.push(sel[i]);
        } else if (primaryIndex >= 0) {
            base.push(primaryIndex);
        }
        const selectedPositions = {};
        const seen = {};
        const result = [];
        for (let i = 0; i < base.length; ++i) {
            const idx = Number(base[i]);
            if (!Number.isInteger(idx) || idx < 0 || idx >= root.units.length || seen[idx])
                continue;
            seen[idx] = true;
            result.push(idx);
            const u = root.units[idx];
            if (u && String(u.role || "") === "mora")
                selectedPositions[Number(u.position)] = true;
        }
        for (let i = 0; i < root.units.length; ++i) {
            if (seen[i])
                continue;
            const u = root.units[i];
            if (!u || u.silent || String(u.role || "") !== "transition")
                continue;
            if (selectedPositions[Number(u.position)] || selectedPositions[Number(u.parent_position)]) {
                seen[i] = true;
                result.push(i);
            }
        }
        return result;
    }

    function selectUnitWithModifiers(unitIndex, modifiers) {
        if (unitIndex < 0 || unitIndex >= root.units.length)
            return;
        const shift = (modifiers & Qt.ShiftModifier) !== 0;
        if (shift && root.selectedUnitIndex >= 0 && root.selectedUnitIndex < root.units.length) {
            const lo = Math.min(root.selectedUnitIndex, unitIndex);
            const hi = Math.max(root.selectedUnitIndex, unitIndex);
            const range = [];
            for (let i = lo; i <= hi; ++i) {
                if (root.units[i] && !root.units[i].silent)
                    range.push(i);
            }
            root.selectedUnitIndices = range;
        } else {
            root.selectedUnitIndices = [unitIndex];
        }
        root.selectedUnitIndex = unitIndex;
        waveformCanvas.requestPaint();
    }

    function unitValue(index, key) {
        if (root.isFlagLaneKey(key)) {
            if (root.previewUnit && Number(root.previewUnit.index) === Number(index)
                    && String(root.previewUnit.key) === String(key))
                return root.previewUnit.value;
            const desc = FlagUtils.descriptorByKey(root.flagKeyFromLane(key), root.flagDescriptors);
            return root.unitFlagValue(index, desc);
        }
        return EditorValues.unitValue(root.units, root.overrideAt(index), root.previewUnit, index, key);
    }

    function paramRange(key) {
        if (root.isFlagLaneKey(key)) {
            const desc = FlagUtils.descriptorByKey(root.flagKeyFromLane(key), root.flagDescriptors);
            if (desc) {
                const defVal = FlagUtils.defaultValueFor(desc, root.baseFlagEntries);
                return {
                    min: desc.min !== undefined ? Number(desc.min) : -100,
                    max: desc.max !== undefined ? Number(desc.max) : 100,
                    def: Number(defVal),
                    isFloat: false
                };
            }
        }
        return EditorValues.paramRange(key);
    }

    function isOtoKey(key) {
        return root.otoKeys.indexOf(String(key)) >= 0;
    }

    function paramLabel(key) {
        if (root.isFlagLaneKey(key)) {
            const fk = root.flagKeyFromLane(key);
            const desc = FlagUtils.descriptorByKey(fk, root.flagDescriptors);
            const builtin = desc && String(desc.source || "") === "builtin";
            const translated = builtin && root.translator && typeof root.translator.tr === "function"
                    ? root.translator.tr("flag." + fk + ".name") : "";
            if (translated.length && translated !== "flag." + fk + ".name")
                return translated + " (" + fk + ")";
            return (desc ? String(desc.name || fk) : fk) + " (" + fk + ")";
        }
        const names = {
            offset_ms: "offset", cutoff_ms: "cutoff", consonant_ms: "consonant",
            preutterance_ms: "preutterance", overlap_ms: "overlap",
            pitch_factor: "pitchFactor", energy_factor: "energyFactor",
            resampler_volume: "volume"
        };
        const suffix = names[String(key)] || String(key);
        return root.translator.tr("main.pitch." + suffix);
    }

    function updateHud(canvasX, canvasY, text) {
        root.hudText = text;
        root.hudX = canvasX;
        root.hudY = canvasY;
    }

    function formatParamValue(key, value) {
        const range = root.paramRange(key);
        if (range.isFloat)
            return (Math.round(Number(value) * 1000) / 1000).toString();
        return Math.round(Number(value)).toString();
    }

    function beginUnitValueDrag(unitIndex, key, x, y) {
        const range = root.paramRange(key);
        root.valueGesture = {
            index: unitIndex, key: String(key), x: x, y: y,
            start: root.unitNumber(unitIndex, key, range.def),
            unitCount: root.units.length
        };
    }

    function previewUnitValueDrag(x, y, modifiers) {
        const vg = root.valueGesture;
        if (!vg)
            return;
        const range = root.paramRange(vg.key);
        const useSnap = (modifiers & Qt.AltModifier) === 0;
        let value;
        if (root.isOtoKey(vg.key)) {
            value = vg.start + (x - vg.x) / root.pixelsPerMs;
            value = root.snapTime(value, useSnap);
        } else {
            const pxPerUnit = root.exprSpanPx(vg.index) / Math.max(1e-9, range.max - range.min);
            value = vg.start + (x - vg.x) / pxPerUnit;
        }
        value = Math.max(range.min, Math.min(range.max, value));
        value = range.isFloat ? Math.round(value * 1000) / 1000 : Math.round(value);
        root.previewUnit = {index: vg.index, key: vg.key, value: value};
        root.updateHud(x, y, root.paramLabel(vg.key) + "  "
                + root.formatParamValue(vg.key, value)
                + (root.isOtoKey(vg.key) ? " ms" : ""));
        waveformCanvas.requestPaint();
        return value;
    }

    function finishUnitValueDrag(commit) {
        const vg = root.valueGesture;
        const pv = root.previewUnit;
        root.valueGesture = null;
        root.previewUnit = null;
        if (commit && vg && pv && Number(pv.index) === Number(vg.index)
                && String(pv.key) === String(vg.key)) {
            if (root.isFlagLaneKey(vg.key)) {
                const desc = FlagUtils.descriptorByKey(root.flagKeyFromLane(vg.key), root.flagDescriptors);
                if (desc)
                    root.editUnitFlags(vg.index, FlagUtils.setNumerical(
                            root.unitFlagEntries(vg.index), desc, pv.value, root.baseFlagEntries));
            } else {
                const range = root.paramRange(vg.key);
                const current = root.unitNumber(vg.index, vg.key, range.def);
                if (Math.abs(current - Number(pv.value)) > 1e-9)
                    root.unitValueEdited(vg.index, vg.key, pv.value);
            }
        }
        root.hudText = "";
        waveformCanvas.requestPaint();
    }

    function syncEdgeModifiers(mods) {
        const shift = (mods & Qt.ShiftModifier) !== 0;
        if (shift !== root.hoveredEdgeFollowing) {
            root.hoveredEdgeFollowing = shift;
            waveformCanvas.requestPaint();
        }
    }

    function setShiftPreview(down) {
        if (!!root.gesture || !!root.valueGesture || root.hoveredBoundary < 0)
            return;
        root.hoveredEdgeFollowing = down;
        waveformCanvas.requestPaint();
    }

    function noteHit(canvasX, canvasY) {
        for (let i = 0; i < root.units.length; ++i) {
            const unit = root.units[i];
            if (!unit || unit.silent || String(unit.role || "") !== "mora")
                continue;
            const startX = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin);
            const endX = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin
                    + Math.max(1, root.unitDuration(unit)));
            if (canvasX < startX || canvasX > endX)
                continue;
            if (Math.abs(canvasY - root.noteY(Number(unit.position))) > 11)
                continue;
            const w = Math.max(1, endX - startX);
            return {
                pos: Number(unit.position),
                unit: i,
                edge: canvasX >= endX - Math.min(8, Math.max(4, w * 0.3))
            };
        }
        return null;
    }

    function boundaryHit(canvasX) {
        let best = -1;
        let bestDistance = 7;
        for (let i = 1; i < root.morae.length; ++i) {
            const distance = Math.abs(root.timeToX(root.boundaryTime(i)) - canvasX);
            if (distance <= bestDistance) {
                bestDistance = distance;
                best = i;
            }
        }
        return best;
    }

    function exprSpanPx(unitIndex) {
        const unit = root.unitAt(unitIndex);
        if (!unit)
            return 2;
        const start = root.unitNoteStart(unit) + root.leadingMargin;
        return Math.max(2, root.timeToX(start + Math.max(1, root.unitDuration(unit)))
                - root.timeToX(start) - 2);
    }

    function exprHit(canvasX, canvasY) {
        for (let l = 0; l < root.exprLanes.length; ++l) {
            const laneTop = root.exprLaneY(l);
            if (canvasY < laneTop || canvasY > laneTop + root.exprLaneH - 2)
                continue;
            for (let u = 0; u < root.units.length; ++u) {
                const unit = root.units[u];
                if (!unit || unit.silent)
                    continue;
                const start = root.unitNoteStart(unit) + root.leadingMargin;
                const x0 = root.timeToX(start);
                const x1 = root.timeToX(start + Math.max(1, root.unitDuration(unit)));
                if (canvasX >= x0 && canvasX <= x1)
                    return {u: u, l: l, key: String(root.exprLanes[l].key)};
            }
        }
        return null;
    }

    function updateTimelineHover(canvasX, canvasY, mods) {
        const prevBoundary = root.hoveredBoundary;
        const prevEdgeFollowing = root.hoveredEdgeFollowing;
        const prevExprU = root.hoveredExpr ? root.hoveredExpr.u : -1;
        const prevExprL = root.hoveredExpr ? root.hoveredExpr.l : -1;
        const lineX = (index) => root.timeToX(root.boundaryTime(index));
        const b = root.boundaryHit(canvasX);
        const n = root.noteHit(canvasX, canvasY);
        root.hoveredUnit = n ? n.unit : -1;
        if (b >= 0 && (!n || Math.abs(canvasX - lineX(b)) <= 4)) {
            root.hoveredBoundary = b;
            root.syncEdgeModifiers(mods);
        } else if (n) {
            root.hoveredBoundary = n.pos;
            root.syncEdgeModifiers(mods);
        } else {
            root.hoveredBoundary = -1;
            root.hoveredEdgeFollowing = false;
        }
        root.hoveredUnit = n ? n.unit : -1;
        if (!n) {
            for (let i = 0; i < root.units.length; ++i) {
                const unit = root.units[i];
                if (!unit || unit.silent)
                    continue;
                const mora = String(unit.role || "") === "mora";
                const sx = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin);
                const ex = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin
                        + Math.max(1, root.unitDuration(unit)));
                const topY = mora ? root.noteY(Number(unit.position)) - 11 : 24;
                const botY = mora ? root.noteY(Number(unit.position)) + 11 : 34;
                if (canvasX >= sx && canvasX <= ex && canvasY >= topY && canvasY <= botY) {
                    root.hoveredUnit = i;
                    break;
                }
            }
        }
        const e = (!n && b < 0) ? root.exprHit(canvasX, canvasY) : null;
        root.hoveredExpr = e ? {u: e.u, l: e.l} : {u: -1, l: -1};
        if (root.framePaintRequested(mods))
            root.timelineCursor = Qt.SizeVerCursor;
        else if (e)
            root.timelineCursor = Qt.SizeHorCursor;
        else if (n)
            root.timelineCursor = n.edge ? Qt.SizeHorCursor
                                         : n.pos === 0 ? Qt.SizeVerCursor : Qt.SizeAllCursor;
        else if (b >= 0)
            root.timelineCursor = Qt.SizeHorCursor;
        else
            root.timelineCursor = Qt.PointingHandCursor;
        if (root.hoveredBoundary !== prevBoundary
                || root.hoveredEdgeFollowing !== prevEdgeFollowing
                || root.hoveredExpr.u !== prevExprU
                || root.hoveredExpr.l !== prevExprL)
            waveformCanvas.requestPaint();
    }

    function unitIndexForPosition(position) {
        for (let i = 0; i < root.units.length; ++i) {
            const unit = root.units[i];
            if (!unit || unit.silent)
                continue;
            if (Number(unit.position) === Number(position))
                return i;
        }
        return -1;
    }

    function boundaryTime(position) {
        return root.moraStartAt(position, 0) + root.leadingMargin;
    }

    function unitNumber(index, key, fallback) {
        const value = Number(root.unitValue(index, key));
        return Number.isFinite(value) ? value : fallback;
    }

    function moraStartAt(position, fallback) {
        if (position === 0)
            return 0;
        const positions = root.gesture && root.gesture.mode === "note"
                && root.gesturePositions.length ? root.gesturePositions : root.moraPositions;
        if (position >= 0 && position < positions.length) {
            const value = Number(positions[position]);
            if (Number.isFinite(value))
                return Math.max(0, value);
        }
        return Number.isFinite(Number(fallback)) ? Math.max(0, Number(fallback)) : 0;
    }

    function moraDurationAt(position, fallback) {
        const durations = root.gesture && root.gesture.mode === "note"
                && root.gestureDurations.length ? root.gestureDurations : root.moraDurations;
        if (position >= 0 && position < durations.length) {
            const value = Number(durations[position]);
            if (Number.isFinite(value) && value > 0)
                return value;
        }
        return Number.isFinite(Number(fallback)) ? Math.max(1, Number(fallback)) : 1;
    }

    function unitNoteStart(unit) {
        return root.moraStartAt(Number(unit.position), unit.note_start_ms);
    }

    function unitDuration(unit) {
        return root.moraDurationAt(Number(unit.position), unit.duration_ms);
    }

    function zoomedWidth() {
        return root.timelineDuration * root.pixelsPerMs * root.zoomFactor;
    }

    function timeToX(value) {
        return root.sidePadding + Number(value) / root.timelineDuration * root.zoomedWidth();
    }

    function xToTime(value) {
        return Math.max(0, Math.min(root.timelineDuration,
                                    (Number(value) - root.sidePadding) / Math.max(1, root.zoomedWidth()) * root.timelineDuration));
    }

    function snapTime(value, enabled) {
        if (enabled === false || !root.snapEnabled)
            return value;
        return Math.round(value / root.dragSnapMs) * root.dragSnapMs;
    }

    function zoomAt(factor, anchorX) {
        timelineScrollAnimation.stop();
        const next = Math.max(root.minimumZoom,
                              Math.min(root.maximumZoom, root.zoomFactor * factor));
        if (next === root.zoomFactor)
            return;
        const anchorTime = root.xToScrollTime(anchorX);
        root.zoomFactor = next;
        timelineViewport.contentX = Math.max(0,
                Math.min(timelineViewport.contentWidth - timelineViewport.width,
                         root.timeToX(anchorTime) - anchorX));
    }

    function xToScrollTime(anchorX) {
        return root.xToTime(root.currentScrollX + anchorX);
    }

    function stopScrollAnimation() {
        timelineScrollAnimation.stop();
    }

    function beginDrag(position, mode, x, y, following) {
        if (!root.timingEditor)
            return;
        if (mode === "start" && position === 0)
            return;
        const positions = [];
        const durations = [];
        for (let index = 0; index < root.timingEditor.morae.length; ++index) {
            positions.push(Number(root.timingEditor.positionAt(index)));
            durations.push(Number(root.timingEditor.durationAt(index)));
        }
        root.gestureDuration = root.contentDuration;
        root.gesturePositions = positions.slice();
        root.gestureDurations = durations.slice();
        root.gesture = {
            position: position, mode: mode, x: x, y: y, following: following,
            positions: positions,
            durations: durations,
            points: root.timingEditor.points.slice(),
            start: root.timingEditor.positionAt(position),
            duration: root.timingEditor.durationAt(position),
            pitch: root.timingEditor.pitchAt(position),
            moraCount: root.timingEditor.morae.length
        };
    }

    function gestureModelMatches() {
        const g = root.gesture;
        if (!g || !root.timingEditor)
            return false;
        return root.timingEditor.morae.length === g.moraCount;
    }

    function restoreDrag() {
        const g = root.gesture;
        if (!g || !root.timingEditor)
            return;
        root.timingEditor.moraPositions = g.positions.slice();
        root.timingEditor.moraDurations = g.durations.slice();
        root.timingEditor.points = g.points.slice();
    }

    function durationsForPositions(positions, fallbackDurations) {
        const values = [];
        const count = root.timingEditor ? root.timingEditor.morae.length : 0;
        for (let index = 0; index < count; ++index) {
            let duration = index + 1 < count
                    ? Number(positions[index + 1]) - Number(positions[index])
                    : Number(fallbackDurations[index]);
            if (!Number.isFinite(duration) || duration <= 0)
                duration = root.timingEditor.durationAt(index);
            values.push(Math.round(Math.max(root.timingEditor.minimumDurationAt(index),
                    Math.min(root.timingEditor.maximumDurationAt(index), duration))));
        }
        return values;
    }

    function previewDrag(x, y, modifiers) {
        const g = root.gesture;
        if (!g)
            return;
        if (g.mode === "note") {
            root.timingEditor.points = g.points.slice();
            root.gesturePositions = g.positions.slice();
            root.gestureDurations = g.durations.slice();
        } else {
            root.restoreDrag();
        }
        const snap = (modifiers & Qt.AltModifier) === 0;
        const pointerTime = root.xToTime(x) - root.leadingMargin;
        if (g.mode === "start") {
            root.timingEditor.setPositionAtMS(g.position,
                    root.snapTime(pointerTime, snap), g.following, true);
        } else if (g.mode === "duration") {
            root.timingEditor.setDurationAtMS(g.position,
                    root.snapTime(pointerTime - g.start, snap), true);
        } else if (g.mode === "note") {
            if (g.lock !== "pitch") {
                const count = root.timingEditor.morae.length;
                const base = g.positions.slice();
                let delta = root.xToTime(x) - root.xToTime(g.x);
                if (!Number.isFinite(delta))
                    return;
                if (snap)
                    delta = Math.round(delta / root.dragSnapMs) * root.dragSnapMs;
                const prevMin = g.position > 0
                        ? root.timingEditor.minimumDurationAt(g.position - 1) : 0;
                let lower = -base[g.position];
                if (g.position > 0)
                    lower = Math.max(lower, base[g.position - 1] + prevMin - base[g.position]);
                let upper = Number.POSITIVE_INFINITY;
                if (g.position + 1 < count) {
                    const nextMin = root.timingEditor.minimumDurationAt(g.position + 1);
                    const nextNext = g.position + 2 < count
                            ? base[g.position + 2] - nextMin : Number.POSITIVE_INFINITY;
                    upper = Math.min(upper, nextNext - base[g.position + 1]);
                }
                const clamped = Math.max(lower, Math.min(upper, delta));
                const moved = base.slice();
                moved[g.position] += clamped;
                if (g.position + 1 < count)
                    moved[g.position + 1] += clamped;
                root.gesturePositions = moved;
                root.gestureDurations = root.durationsForPositions(moved, g.durations);
            }
            if (g.lock !== "timing") {
                const rate = (modifiers & Qt.ShiftModifier) !== 0 ? 0.15 : 0.5;
                const values = g.points.slice();
                const automatic = Number(root.timingEditor.autoPoints[g.position]) || 0;
                values[g.position] = Math.round(Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                        g.pitch - (y - g.y) / root.noteLaneH * 2 * root.pitchRange * rate)) - automatic);
                root.timingEditor.points = values;
            }
        }
        const editor = root.timingEditor;
        if (g.mode === "note") {
            const cents = Math.round(editor.pitchAt(g.position));
            const centsText = (cents >= 0 ? "+" : "") + cents + " cent";
            if (g.lock === "pitch")
                root.updateHud(x, y, centsText);
            else if (g.lock === "timing")
                root.updateHud(x, y, Math.round(root.gesturePositions[g.position]) + " ms / "
                        + Math.round(root.gestureDurations[g.position]) + " ms"
                        + (g.following ? "  (Shift)" : ""));
            else
                root.updateHud(x, y, Math.round(root.gesturePositions[g.position]) + " ms / "
                        + Math.round(root.gestureDurations[g.position]) + " ms / " + centsText
                        + (g.following ? "  (Shift)" : ""));
        } else if (g.mode === "start") {
            root.updateHud(x, y, root.translator.tr("main.pitch.position") + "  "
                    + Math.round(editor.positionAt(g.position)) + " ms"
                    + (g.following ? "  (Shift)" : ""));
        } else if (g.mode === "duration") {
            root.updateHud(x, y, root.translator.tr("main.pitch.duration") + "  "
                    + Math.round(editor.durationAt(g.position)) + " ms");
        }
        waveformCanvas.requestPaint();
    }

    function beginNoteDrag(position, x, y, following, lock) {
        if (!root.timingEditor)
            return;
        root.beginDrag(position, "note", x, y, following);
        if (root.gesture)
            root.gesture.lock = lock === "pitch" || lock === "timing" ? lock : "both";
    }

    function finishNoteDrag(cancel) {
        const g = root.gesture;
        if (!g || g.mode !== "note")
            return;
        const editor = root.timingEditor;
        if (cancel) {
            root.restoreDrag();
        } else {
            const positions = root.gesturePositions.slice();
            const durations = root.gestureDurations.slice();
            editor.moraPositions = positions.slice();
            editor.moraDurations = durations.slice();
            root.noteGestureEdited(durations, positions, editor.points.slice());
        }
        root.gesture = null;
        root.gesturePositions = [];
        root.gestureDurations = [];
        root.hudText = "";
        waveformCanvas.requestPaint();
    }

    function finishDrag(cancel) {
        const g = root.gesture;
        if (!g)
            return;
        const editor = root.timingEditor;
        if (cancel) {
            root.restoreDrag();
        } else if (JSON.stringify(g.positions) !== JSON.stringify(editor.moraPositions)
                || JSON.stringify(g.durations) !== JSON.stringify(editor.moraDurations)) {
            editor.timingEdited(editor.moraDurations.slice(), editor.moraPositions.slice());
        }
        root.gesture = null;
        root.gesturePositions = [];
        root.gestureDurations = [];
        root.hudText = "";
        waveformCanvas.requestPaint();
    }

    function commitNumber(unitIndex, key, text, fallback) {
        const value = Number(text);
        root.unitValueEdited(unitIndex, key, Number.isFinite(value) ? value : fallback);
    }

    function displayName(unit) {
        if (!unit)
            return "";
        const alias = String(unit.alias || "");
        const mora = String(unit.mora || "");
        return alias.length ? alias : mora;
    }

    function refreshSelectedFields() {
        const unit = root.selectedUnit;
        const enabled = root.selectedUnitIndex >= 0 && !!unit;
        positionSpin.value = enabled
                ? Math.round(root.moraStartAt(Number(unit.position), unit.note_start_ms)) : 0;
        durationSpin.value = enabled
                ? Math.round(root.moraDurationAt(Number(unit.position), unit.duration_ms)) : 1;
        offsetSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "offset_ms", 0)) : 0;
        cutoffSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "cutoff_ms", 0)) : 0;
        consonantSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "consonant_ms", 0)) : 0;
        preutteranceSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "preutterance_ms", 0)) : 0;
        overlapSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "overlap_ms", 0)) : 0;
        pitchFactorField.text = enabled ? root.unitNumber(root.selectedUnitIndex, "pitch_factor", 1).toFixed(3) : "";
        energyFactorField.text = enabled ? root.unitNumber(root.selectedUnitIndex, "energy_factor", 1).toFixed(3) : "";
        volumeSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "resampler_volume", 100)) : 100;
    }

    function scheduleSelectedFieldRefresh() {
        Qt.callLater(function() { root.refreshSelectedFields(); });
    }

    function ensureUnitSelection() {
        if (!root.units.length) {
            root.selectedUnitIndex = -1;
            return;
        }
        if (root.selectedUnitIndex >= 0 && root.selectedUnitIndex < root.units.length)
            return;
        root.selectedUnitIndex = 0;
        for (let index = 0; index < root.units.length; ++index) {
            if (!root.units[index].silent) {
                root.selectedUnitIndex = index;
                break;
            }
        }
    }

    function editableUnitIndices() {
        const values = [];
        for (let index = 0; index < root.units.length; ++index) {
            const unit = root.units[index];
            if (!unit || unit.silent || String(unit.role || "") !== "mora")
                continue;
            values.push(index);
        }
        return values;
    }

    function stepUnitSelection(direction) {
        const indices = root.editableUnitIndices();
        if (!indices.length)
            return false;
        let position = indices.indexOf(root.selectedUnitIndex);
        if (position < 0)
            position = direction > 0 ? -1 : indices.length;
        const next = position + direction;
        if (next < 0 || next >= indices.length)
            return false;
        root.selectedUnitIndex = indices[next];
        root.selectedBoundary = Number(root.units[indices[next]].position);
        return true;
    }

    function selectedNoteHasManualPitch() {
        const unit = root.selectedUnit;
        if (!unit || !root.timingEditor)
            return false;
        const position = Number(unit.position);
        if (!root.timingEditor.pointIsEditable(position))
            return false;
        const value = Number(root.timingEditor.points[position]);
        return Number.isFinite(value) && value !== 0;
    }

    function nudgeSelectedNotePitch(deltaCents) {
        const unit = root.selectedUnit;
        if (!unit || !root.timingEditor)
            return;
        const position = Number(unit.position);
        if (!root.timingEditor.pointIsEditable(position))
            return;
        const values = root.timingEditor.points.slice();
        const automatic = Number(root.timingEditor.autoPoints[position]) || 0;
        const current = Number(values[position]) || 0;
        const total = Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                automatic + current + deltaCents));
        values[position] = Math.round(total - automatic);
        root.timingEditor.points = values;
        root.timingEditor.pointsEdited(values.slice());
    }

    function nudgeSelectedNoteStart(deltaMs) {
        const unit = root.selectedUnit;
        if (!unit || !root.timingEditor)
            return;
        const position = Number(unit.position);
        if (position <= 0)
            return;
        const start = root.moraStartAt(position, unit.note_start_ms);
        root.moraStartEdited(position, Math.max(0, start + deltaMs));
    }

    function resetSelectedNotePitch() {
        const unit = root.selectedUnit;
        if (!unit || !root.timingEditor)
            return;
        const position = Number(unit.position);
        if (!root.timingEditor.pointIsEditable(position))
            return;
        root.timingEditor.resetPitchAt(position);
    }

    readonly property bool keyboardActive: {
        if (!root.activeFocus)
            return false;
        let item = Window.activeFocusItem;
        while (item) {
            if (item instanceof TextInput || item instanceof TextEdit)
                return false;
            item = item.parent;
        }
        return true;
    }

    function scrollTimelineVertically(delta) {
        const step = delta / 120 * root.exprLaneH * 2;
        const maximumY = Math.max(0, timelineViewport.contentHeight - timelineViewport.height);
        timelineVerticalScrollAnimation.stop();
        timelineVerticalScrollAnimation.from = timelineViewport.contentY;
        timelineVerticalScrollAnimation.to = Math.max(0, Math.min(maximumY, timelineViewport.contentY - step));
        timelineVerticalScrollAnimation.restart();
    }

    ScrollBar {
        id: timelineVerticalScrollBar
        objectName: "phonemeVerticalScrollBar"
        orientation: Qt.Vertical
        x: root.width - width
        y: 0
        z: 1
        height: waveformFrame.y + waveformFrame.height
        stepSize: root.exprLaneH / Math.max(1, timelineViewport.contentHeight)
        policy: timelineViewport.contentHeight > timelineViewport.height
                ? ScrollBar.AlwaysOn : ScrollBar.AlwaysOff

        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => root.scrollTimelineVertically(
                    event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x)
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Rectangle {
            id: waveformFrame
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: 150
            Layout.leftMargin: root.contentMargin
            Layout.rightMargin: timelineVerticalScrollBar.visible ? timelineVerticalScrollBar.width : root.contentMargin
            Layout.topMargin: root.contentMargin
            Layout.bottomMargin: extendedPitchScrollBar.visible ? 0 : root.contentMargin
            color: "transparent"
            border.width: root.showTimelineFrame ? 1 : 0
            border.color: root.dividerColor
            clip: true

            Flickable {
                id: timelineViewport
                anchors.fill: parent
                anchors.margins: 1
                clip: true
                contentWidth: Math.max(width, root.sidePadding * 2 + root.zoomedWidth())
                contentHeight: Math.max(height, root.timelineContentHeight)
                boundsBehavior: Flickable.StopAtBounds
                interactive: false
                ScrollBar.vertical: timelineVerticalScrollBar
                onContentXChanged: {
                    root.currentScrollX = contentX;
                    waveformCanvas.requestPaint();
                }
                onContentYChanged: waveformCanvas.requestPaint()
                onContentHeightChanged: {
                    if (contentY > contentHeight - height)
                        contentY = Math.max(0, contentHeight - height);
                }
                onContentWidthChanged: {
                    if (contentX > root.horizontalMaximum)
                        contentX = root.horizontalMaximum;
                }
                onWidthChanged: {
                    if (contentX > root.horizontalMaximum)
                        contentX = root.horizontalMaximum;
                }

            Canvas {
                id: waveformCanvas
                x: timelineViewport.contentX
                y: timelineViewport.contentY
                width: timelineViewport.width
                height: timelineViewport.height

                onPaint: {
                    const ctx = getContext("2d");
                    ctx.reset();
                    ctx.clearRect(0, 0, width, height);
                    ctx.translate(-x, -y);
                    const center = 55;
                    const viewLeft = timelineViewport.contentX - 60;
                    const viewRight = timelineViewport.contentX + timelineViewport.width + 60;
                    const inView = x => x >= viewLeft && x <= viewRight;
                    const frameScale = root.timelineDuration / root.zoomedWidth() / root.frameStepMs();
                    const frameOffset = root.leadingMargin / root.frameStepMs();
                    const firstFrame = Math.max(0, Math.floor(
                            (viewLeft - root.sidePadding) * frameScale - frameOffset) - 1);
                    const lastFrame = Math.min(root.frameDisplayCount - 1, Math.ceil(
                            (viewRight - root.sidePadding) * frameScale - frameOffset) + 1);
                    for (let li = 0; li < root.exprLanes.length; ++li) {
                        const laneKey = root.exprLanes[li].key;
                        const code = String(root.exprLanes[li].code);
                        const range = root.paramRange(laneKey);
                        const laneTop = root.exprLaneY(li);
                        const laneH = root.exprLaneH - 2;
                        const barY = laneTop + (laneH - 10) / 2;
                        const isFlagLane = root.isFlagLaneKey(laneKey);
                        const flagDesc = isFlagLane
                                ? FlagUtils.descriptorByKey(root.flagKeyFromLane(laneKey), root.flagDescriptors) : null;
                        for (let ei = 0; ei < root.units.length; ++ei) {
                            const eunit = root.units[ei];
                            if (!eunit || eunit.silent)
                                continue;
                            const cx = root.timeToX(root.unitNoteStart(eunit) + root.leadingMargin);
                            const span = root.exprSpanPx(ei);
                            if (!inView(cx) && !inView(cx + span))
                                continue;
                            const raw = root.unitNumber(ei, laneKey, range.def);
                            const norm = Math.max(0, Math.min(1,
                                    (Number(raw) - range.min) / Math.max(1e-9, range.max - range.min)));
                            const bl = Math.max(2, Math.min(span, norm * span));
                            const inSelection = (root.selectedUnitIndices || []).indexOf(ei) >= 0;
                            const eHot = ei === root.selectedUnitIndex || inSelection
                                    || (root.hoveredExpr.u === ei && root.hoveredExpr.l === li);
                            const isPreviewing = root.previewUnit && Number(root.previewUnit.index) === ei
                                    && String(root.previewUnit.key) === String(laneKey);
                            const flagModified = isFlagLane && flagDesc
                                    && (isPreviewing || root.unitFlagIsModified(ei, flagDesc));
                            if (isFlagLane && !flagModified) {
                                ctx.fillStyle = Qt.rgba(root.mutedText.r, root.mutedText.g,
                                                        root.mutedText.b, eHot ? 0.55 : 0.3);
                                ctx.fillRect(cx, barY + 4, bl, 2);
                            } else {
                                ctx.fillStyle = Qt.rgba(root.accentColor.r, root.accentColor.g,
                                                        root.accentColor.b, eHot ? 0.65 : 0.35);
                                ctx.fillRect(cx, barY, bl, 10);
                            }
                            if (eHot) {
                                ctx.fillStyle = root.accentColor;
                                ctx.fillRect(cx + bl - 2, laneTop + (laneH - 14) / 2, 4, 14);
                            }
                        }
                        ctx.fillStyle = root.labelColor;
                        ctx.font = Theme.fontXSmall + "px sans-serif";
                        ctx.fillText(code, timelineViewport.contentX + 4, laneTop + 12);
                    }
                    ctx.font = Theme.fontXSmall + "px sans-serif";
                    if (root.timingEditor) {
                        ctx.strokeStyle = root.accentColor;
                        ctx.lineWidth = 2;
                        ctx.beginPath();
                        let frameStarted = false;
                        for (let fj = firstFrame; fj <= lastFrame; ++fj) {
                            if (!root.frameHasPronunciation(fj)) {
                                frameStarted = false;
                                continue;
                            }
                            const fx = root.timeToX(root.frameTimeMs(fj) + root.leadingMargin);
                            if (!inView(fx)) {
                                frameStarted = false;
                                continue;
                            }
                            const fy = root.frameY(root.frameTotalAt(fj));
                            if (frameStarted) ctx.lineTo(fx, fy);
                            else ctx.moveTo(fx, fy);
                            frameStarted = true;
                        }
                        ctx.stroke();
                        ctx.fillStyle = root.accentColor;
                        for (let fk = firstFrame; fk <= lastFrame; ++fk) {
                            if (!root.frameHasPronunciation(fk)
                                    || Math.abs(root.frameManualAt(fk)) <= 0.5)
                                continue;
                            const fx = root.timeToX(root.frameTimeMs(fk) + root.leadingMargin);
                            if (!inView(fx))
                                continue;
                            ctx.beginPath();
                            ctx.arc(fx, root.frameY(root.frameTotalAt(fk)), 2.5, 0, Math.PI * 2);
                            ctx.fill();
                        }
                    }
                    const minimums = root.waveformMin || [];
                    const maximums = root.waveformMax || [];
                    const count = Math.min(minimums.length, maximums.length);
                    if (count > 1 && root.waveformDuration > 0) {
                        ctx.strokeStyle = root.accentColor;
                        ctx.globalAlpha = 0.22;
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
                                if (lo < minV) minV = lo;
                                if (hi > maxV) maxV = hi;
                            }
                            const midIdx = index + (end - index) * 0.5;
                            const x = root.timeToX(midIdx / (count - 1) * root.waveformDuration);
                            const low = center - minV * 27;
                            const high = center - maxV * 27;
                            ctx.moveTo(x, low);
                            ctx.lineTo(x, high);
                        }
                        ctx.stroke();
                        ctx.globalAlpha = 1;
                    }

                    for (let mi = 1; mi < root.morae.length; ++mi) {
                        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary
                                || (root.hoveredEdgeFollowing && root.hoveredBoundary >= 0
                                    && mi > root.hoveredBoundary);
                        const bx = root.timeToX(root.boundaryTime(mi));
                        if (!inView(bx))
                            continue;
                        ctx.strokeStyle = hot ? root.accentColor : root.axisColor;
                        ctx.globalAlpha = hot ? 0.9 : 0.45;
                        ctx.lineWidth = hot ? 2 : 1;
                        ctx.beginPath();
                        ctx.moveTo(bx, 0);
                        ctx.lineTo(bx, timelineViewport.contentHeight);
                        ctx.stroke();
                    }
                    ctx.lineWidth = 1;
                    ctx.globalAlpha = 1;
                    for (let ui = 0; ui < root.units.length; ++ui) {
                        if (!root.overrideAt(ui))
                            continue;
                        const u = root.units[ui];
                        if (!u || u.silent)
                            continue;
                        const ux = root.timeToX(root.unitNoteStart(u) + root.leadingMargin);
                        const uw = Math.max(2, root.timeToX(
                                root.unitNoteStart(u) + root.leadingMargin
                                + Math.max(1, root.unitDuration(u))) - ux - 1);
                        if (!inView(ux + uw) && !inView(ux))
                            continue;
                        ctx.fillStyle = root.accentColor;
                        ctx.beginPath();
                        ctx.arc(ux + uw - 7, root.noteY(Number(u.position)), 2.5, 0, Math.PI * 2);
                        ctx.fill();
                    }
                }

                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
            }

            MouseArea {
                id: timelineMouse
                x: 0
                y: 0
                width: timelineViewport.contentWidth
                height: timelineViewport.contentHeight
                acceptedButtons: Qt.LeftButton | Qt.RightButton
                property real pressCX: 0
                property real pressCY: 0
                property string pendingKind: ""
                property int pendingPos: -1
                property bool pendingEdge: false
                property int pendingEU: -1
                property int pendingEL: -1
                property string activeKind: ""
                property bool pressMoved: false
                property bool doublePending: false
                property real lastPX: -1
                property real lastPY: -1
                property real pendingSeekX: 0
                property int dragCursor: 0
                property real panStartContentX: 0
                property real panStartFingerX: 0
                property real panStartContentY: 0
                property real panStartFingerY: 0
                property var frameBackup: []
                property int frameLast: -1
                cursorShape: dragCursor !== 0 ? dragCursor : root.timelineCursor
                hoverEnabled: true
                onPressed: mouse => {
                    root.forceActiveFocus();
                    doublePending = seekTimer.running;
                    seekTimer.stop();
                    if (!!root.gesture || !!root.valueGesture)
                        return;
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    if (mouse.button === Qt.RightButton) {
                        const n = root.noteHit(p.x, p.y);
                        if (n) {
                            root.selectedUnitIndex = n.unit;
                            root.selectedBoundary = n.pos;
                            if (root.overrideAt(n.unit))
                                root.resetUnitRequested(n.unit);
                        }
                        return;
                    }
                    pressCX = p.x;
                    pressCY = p.y;
                    lastPX = p.x;
                    lastPY = p.y;
                    pressMoved = false;
                    pendingKind = "";
                    frameLast = -1;
                    if (root.framePaintRequested(mouse.modifiers)) {
                        const target = root.frameAtTime(root.xToTime(p.x) - root.leadingMargin);
                        if (!root.frameHasPronunciation(target))
                            return;
                        pendingKind = "frame";
                        pressMoved = true;
                        frameBackup = root.manualFrames.slice();
                        dragCursor = Qt.SizeVerCursor;
                        return;
                    }
                    root.updateTimelineHover(p.x, p.y, mouse.modifiers);
                    const b = root.boundaryHit(p.x);
                    const n = root.noteHit(p.x, p.y);
                    if (b >= 0 && (!n || Math.abs(p.x - root.timeToX(root.boundaryTime(b))) <= 4)) {
                        root.selectedBoundary = b;
                        const ui = root.unitIndexForPosition(b);
                        if (ui >= 0)
                            root.selectedUnitIndex = ui;
                        pendingKind = "boundary";
                        pendingPos = b;
                    } else if (n) {
                        root.selectUnitWithModifiers(n.unit, mouse.modifiers);
                        root.selectedBoundary = n.pos;
                        pendingKind = "note";
                        pendingPos = n.pos;
                        const w = Math.max(1, root.timeToX(root.unitNoteStart(root.units[n.unit])
                                + root.leadingMargin + Math.max(1, root.unitDuration(root.units[n.unit])))
                                - root.timeToX(root.unitNoteStart(root.units[n.unit]) + root.leadingMargin));
                        pendingEdge = p.x >= root.timeToX(root.unitNoteStart(root.units[n.unit])
                                + root.leadingMargin) + w - Math.min(8, Math.max(4, w * 0.3));
                    } else {
                        const e = root.exprHit(p.x, p.y);
                        if (e) {
                            root.selectUnitWithModifiers(e.u, mouse.modifiers);
                            pendingKind = "expr";
                            pendingEU = e.u;
                            pendingEL = e.l;
                        } else {
                            pendingKind = "background";
                        }
                    }
                    if (pendingKind === "background") {
                        const finger = mapToItem(timelineViewport, mouse.x, mouse.y);
                        panStartContentX = timelineViewport.contentX;
                        panStartFingerX = finger.x;
                        panStartContentY = timelineViewport.contentY;
                        panStartFingerY = finger.y;
                    }
                }
                onPositionChanged: mouse => {
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    lastPX = p.x;
                    lastPY = p.y;
                    if (!pressed) {
                        root.updateTimelineHover(p.x, p.y, mouse.modifiers);
                        return;
                    }
                    if (activeKind === "expr") {
                        if (!root.valueGesture)
                            return;
                        const v = root.previewUnitValueDrag(p.x, p.y, mouse.modifiers);
                        const vg = root.valueGesture;
                        if (vg && v !== undefined)
                            ToolTip.show(root.paramLabel(vg.key) + "  "
                                    + root.formatParamValue(vg.key, v));
                        return;
                    }
                    if (activeKind === "timing" || activeKind === "note") {
                        root.previewDrag(p.x, p.y, mouse.modifiers);
                        return;
                    }
                    if (activeKind === "frame" || pendingKind === "frame") {
                        activeKind = "frame";
                        dragCursor = Qt.SizeVerCursor;
                        frameLast = root.paintFrameTo(p.x, p.y, frameLast);
                        return;
                    }
                    if (!!root.gesture || !!root.valueGesture)
                        return;
                    if (Math.max(Math.abs(p.x - pressCX), Math.abs(p.y - pressCY)) < 3)
                        return;
                    pressMoved = true;
                    if (pendingKind === "expr") {
                        root.beginUnitValueDrag(pendingEU,
                                String(root.exprLanes[pendingEL].key), p.x, p.y);
                        activeKind = "expr";
                        dragCursor = Qt.SizeHorCursor;
                    } else if (pendingKind === "boundary") {
                        root.beginDrag(pendingPos, "start", p.x, p.y,
                                (mouse.modifiers & Qt.ShiftModifier) !== 0);
                        activeKind = "timing";
                        dragCursor = Qt.SizeHorCursor;
                    } else if (pendingKind === "note") {
                        const dx = Math.abs(p.x - pressCX);
                        const dy = Math.abs(p.y - pressCY);
                        const horizontal = dx >= dy;
                        if (pendingEdge && horizontal) {
                            root.beginDrag(pendingPos, "duration", p.x, p.y, false);
                            activeKind = "timing";
                            dragCursor = Qt.SizeHorCursor;
                        } else {
                            const firstNote = pendingPos === 0;
                            root.beginNoteDrag(pendingPos, p.x, p.y,
                                    (mouse.modifiers & Qt.ShiftModifier) !== 0,
                                    firstNote ? "pitch"
                                              : dy >= 2 * dx ? "pitch"
                                              : dx > 2 * dy ? "timing" : "both");
                            activeKind = "note";
                            dragCursor = firstNote ? Qt.SizeVerCursor : Qt.SizeAllCursor;
                        }
                    } else if (pendingKind === "background") {
                        const maximum = Math.max(0, timelineViewport.contentWidth - timelineViewport.width);
                        const maximumY = Math.max(0, timelineViewport.contentHeight - timelineViewport.height);
                        const finger = mapToItem(timelineViewport, mouse.x, mouse.y);
                        timelineViewport.contentX = Math.max(0, Math.min(maximum,
                                panStartContentX - (finger.x - panStartFingerX)));
                        timelineViewport.contentY = Math.max(0, Math.min(maximumY,
                                panStartContentY - (finger.y - panStartFingerY)));
                        activeKind = "background";
                        dragCursor = Qt.OpenHandCursor;
                    }
                    if (activeKind === "expr") {
                        const v = root.previewUnitValueDrag(p.x, p.y, mouse.modifiers);
                        const vg = root.valueGesture;
                        if (vg && v !== undefined)
                            ToolTip.show(root.paramLabel(vg.key) + "  "
                                    + root.formatParamValue(vg.key, v));
                    } else if (activeKind === "timing" || activeKind === "note")
                        root.previewDrag(p.x, p.y, mouse.modifiers);
                }
                onReleased: {
                    ToolTip.hide();
                    if (activeKind === "frame" || pendingKind === "frame") {
                        const trimmed = root.trimmedFrames(root.manualFrames);
                        if (JSON.stringify(trimmed) !== JSON.stringify(root.trimmedFrames(frameBackup)))
                            root.framesEdited(trimmed);
                        activeKind = "";
                        pendingKind = "";
                        dragCursor = 0;
                        pressMoved = false;
                        frameLast = -1;
                        root.hudText = "";
                        root.updateTimelineHover(lastPX, lastPY, 0);
                        waveformCanvas.requestPaint();
                        return;
                    }
                    if (activeKind === "expr")
                        root.finishUnitValueDrag(true);
                    else if (activeKind === "note")
                        root.finishNoteDrag(false);
                    else if (activeKind === "timing")
                        root.finishDrag(false);
                    activeKind = "";
                    dragCursor = 0;
                    if (!pressMoved && !doublePending) {
                        pendingSeekX = lastPX;
                        seekTimer.restart();
                    }
                    pressMoved = false;
                    root.updateTimelineHover(lastPX, lastPY, 0);
                }
                onCanceled: {
                    ToolTip.hide();
                    if (activeKind === "frame" || pendingKind === "frame") {
                        root.manualFrames = frameBackup.slice();
                        activeKind = "";
                        pendingKind = "";
                        dragCursor = 0;
                        pressMoved = false;
                        frameLast = -1;
                        root.hudText = "";
                        waveformCanvas.requestPaint();
                        return;
                    }
                    if (activeKind === "expr")
                        root.finishUnitValueDrag(false);
                    else if (activeKind === "note")
                        root.finishNoteDrag(true);
                    else if (activeKind === "timing")
                        root.finishDrag(true);
                    activeKind = "";
                    dragCursor = 0;
                    seekTimer.stop();
                    pressMoved = false;
                }
                onDoubleClicked: mouse => {
                    seekTimer.stop();
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    if (root.framePaintRequested(mouse.modifiers)) {
                        const target = root.frameAtTime(root.xToTime(p.x) - root.leadingMargin);
                        if (!root.frameHasPronunciation(target))
                            return;
                        let touched = false;
                        for (let index = target - 2; index <= target + 2; ++index) {
                            if (Math.abs(root.frameManualAt(index)) > 0.5) {
                                touched = true;
                                break;
                            }
                        }
                        if (touched) {
                            root.setFrameRange(target - 2, target + 2, 0);
                            root.framesEdited(root.trimmedFrames(root.manualFrames));
                        }
                        return;
                    }
                    const n = root.noteHit(p.x, p.y);
                    if (n) {
                        root.timingEditor.resetPitchAt(n.pos);
                        waveformCanvas.requestPaint();
                        return;
                    }
                    const e = root.exprHit(p.x, p.y);
                    if (e) {
                        if (root.isFlagLaneKey(e.key)) {
                            const desc = FlagUtils.descriptorByKey(root.flagKeyFromLane(e.key), root.flagDescriptors);
                            if (desc)
                                root.editUnitFlags(e.u, FlagUtils.removeFlag(root.unitFlagEntries(e.u), desc));
                        } else {
                            root.unitValueEdited(e.u, e.key, root.paramRange(e.key).def);
                        }
                        return;
                    }
                }
}

            Timer {
                id: seekTimer
                interval: 260
                repeat: false
                onTriggered: root.seekRequested(Math.max(0, root.xToTime(timelineMouse.pendingSeekX)))
            }

            Repeater {
                model: root.visible ? root.units.length : 0
                delegate: Rectangle {
                    id: unitBand
                    required property int index
                    readonly property var unitData: root.units[index] || ({})

                    readonly property bool editable: String(unitData.role) === "mora"
                    readonly property real start: root.unitNoteStart(unitData) + root.leadingMargin
                    readonly property real end: start + Math.max(1, root.unitDuration(unitData))
                    readonly property real centerY: unitBand.editable
                            ? root.noteY(Number(unitData.position)) : 29
                    x: root.timeToX(start)
                    y: unitBand.editable ? unitBand.centerY - 11 : 24
                    width: Math.max(2, root.timeToX(end) - x - 1)
                    height: editable ? 22 : 10
                    radius: Theme.radius
                    clip: true
                    color: Qt.rgba(root.accentColor.r, root.accentColor.g, root.accentColor.b,
                                   index === root.selectedUnitIndex ? 0.45
                                   : index === root.hoveredUnit ? 0.32 : 0.2)
                    border.color: index === root.selectedUnitIndex || index === root.hoveredUnit
                                  ? root.accentColor : "transparent"
                    border.width: index === root.selectedUnitIndex || index === root.hoveredUnit ? 2 : 0
                    z: index === root.selectedUnitIndex ? 2 : 1

                    Text {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.margins: Theme.spacingXSmall
                        text: root.displayName(unitBand.unitData)
                        color: root.labelColor
                        font.pixelSize: Theme.fontXSmall
                        elide: Text.ElideRight
                        visible: parent.width >= 28 && unitBand.editable
                    }

                    Rectangle {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.rightMargin: Theme.spacingXSmall
                        width: 2
                        height: 12
                        color: root.accentColor
                        visible: unitBand.editable && parent.width > 14
                    }
                }
            }
            DragHud {
                x: Math.max(4, Math.min(parent.width - width - 4, root.hudX + 14))
                y: Math.max(4, Math.min(parent.height - height - 4, root.hudY - 30))
                hudText: root.hudText
                z: 10
            }
            }
            Item {
                objectName: "playbackCursor"
                x: 1 + root.timeToX(root.playbackMs) - timelineViewport.contentX
                y: 1
                height: timelineViewport.height
                visible: root.playbackMs >= 0 && root.playbackMs <= root.timelineDuration
                         && x >= 1 && x <= waveformFrame.width - 1
                z: 3

                Rectangle {
                    x: -1
                    width: 2
                    height: parent.height
                    color: root.accentColor
                }
                Canvas {
                    id: cursorTip
                    x: -5
                    width: 10
                    height: 8
                    onPaint: {
                        const ctx = getContext("2d");
                        ctx.reset();
                        ctx.fillStyle = root.accentColor;
                        ctx.beginPath();
                        ctx.moveTo(0, 0);
                        ctx.lineTo(10, 0);
                        ctx.lineTo(5, 8);
                        ctx.closePath();
                        ctx.fill();
                    }
                    Connections {
                        target: root
                        function onAccentColorChanged() { cursorTip.requestPaint(); }
                    }
                }
            }
            WheelHandler {
                acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                onWheel: event => {
                    const delta = event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x;
                    if ((event.modifiers & Qt.ShiftModifier) !== 0) {
                        root.scrollTimelineVertically(delta);
                    } else if ((event.modifiers & Qt.ControlModifier) !== 0) {
                        const anchor = waveformFrame.mapToItem(timelineViewport, event.x, event.y).x;
                        if (delta !== 0)
                            root.zoomAt(Math.pow(root.msPerZoomStep, delta / 120),
                                    Math.max(0, Math.min(timelineViewport.width, anchor)));
                    } else {
                        const maximum = Math.max(0, timelineViewport.contentWidth - timelineViewport.width);
                        timelineScrollAnimation.stop();
                        timelineScrollAnimation.from = timelineViewport.contentX;
                        timelineScrollAnimation.to = Math.max(0, Math.min(maximum, timelineViewport.contentX - delta));
                        timelineScrollAnimation.restart();
                    }
                    event.accepted = true;
                }
            }

            NumberAnimation {
                id: timelineScrollAnimation
                target: timelineViewport
                property: "contentX"
                duration: 130
                easing.type: Easing.OutCubic
            }

            NumberAnimation {
                id: timelineVerticalScrollAnimation
                target: timelineViewport
                property: "contentY"
                duration: 130
                easing.type: Easing.OutCubic
            }
        }

        PitchHorizontalScrollBar {
            id: extendedPitchScrollBar
            objectName: "extendedPitchScrollBar"
            Layout.fillWidth: true
            editor: root
        }

        Rectangle {
            visible: root.showDetails && !extendedPitchScrollBar.visible
            Layout.fillWidth: true
            Layout.preferredHeight: visible ? 1 : 0
            color: root.dividerColor
        }

        ScrollView {
            id: detailsPanel
            visible: root.showDetails
            Layout.fillWidth: true
            Layout.preferredHeight: root.showDetails ? 190 : 0
            contentWidth: availableWidth
            contentHeight: detailsContent.implicitHeight + Theme.spacing * 2
            clip: true
            background: Rectangle { color: "transparent" }
            ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
            ScrollBar.vertical.policy: root.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

            ColumnLayout {
                id: detailsContent
                x: Theme.spacing
                y: Theme.spacing
                width: Math.max(0, detailsPanel.availableWidth - Theme.spacing * 2)
                spacing: Theme.spacingMedium

            GridLayout {
                Layout.fillWidth: true
                columns: root.compact ? 2 : 4
                columnSpacing: Theme.spacing
                rowSpacing: root.compact ? Theme.spacing : Theme.spacingSmall

                Label {
                    text: root.translator.tr("main.pitch.position")
                }
                SpinBox {
                    id: positionSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 0
                    to: 100000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                             && Number(root.selectedUnit.position) > 0
                    value: enabled
                           ? Math.round(root.moraStartAt(Number(root.selectedUnit.position),
                                                         root.selectedUnit.note_start_ms)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: {
                        if (root.selectedUnit)
                            root.moraStartEdited(Number(root.selectedUnit.position), value);
                    }
                }
                Label {
                    text: root.translator.tr("main.pitch.duration")
                }
                SpinBox {
                    id: durationSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 1
                    to: 100000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled
                           ? Math.round(root.moraDurationAt(Number(root.selectedUnit.position),
                                                              root.selectedUnit.duration_ms)) : 1
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: {
                        if (root.selectedUnit)
                            root.moraDurationEdited(Number(root.selectedUnit.position), value);
                    }
                }

                Label { text: root.translator.tr("main.pitch.offset") }
                SpinBox {
                    id: offsetSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: -60000
                    to: 60000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "offset_ms", 0)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "offset_ms", value)
                }
                Label { text: root.translator.tr("main.pitch.cutoff") }
                SpinBox {
                    id: cutoffSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: -60000
                    to: 60000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "cutoff_ms", 0)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "cutoff_ms", value)
                }

                Label { text: root.translator.tr("main.pitch.consonant") }
                SpinBox {
                    id: consonantSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 0
                    to: 60000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "consonant_ms", 0)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "consonant_ms", value)
                }
                Label { text: root.translator.tr("main.pitch.preutterance") }
                SpinBox {
                    id: preutteranceSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 0
                    to: 60000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "preutterance_ms", 0)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "preutterance_ms", value)
                }

                Label { text: root.translator.tr("main.pitch.overlap") }
                SpinBox {
                    id: overlapSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 0
                    to: 60000
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "overlap_ms", 0)) : 0
                    textFromValue: value => value + " ms"
                    valueFromText: text => parseInt(text)
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "overlap_ms", value)
                }
                Label { text: root.translator.tr("main.pitch.pitchFactor") }
                TextField {
                    id: pitchFactorField
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    text: enabled ? root.unitNumber(root.selectedUnitIndex, "pitch_factor", 1).toFixed(3) : ""
                    validator: DoubleValidator { bottom: 0.001; top: 100.0 }
                    onEditingFinished: root.commitNumber(root.selectedUnitIndex, "pitch_factor", text, 1)
                }
                Label { text: root.translator.tr("main.pitch.energyFactor") }
                TextField {
                    id: energyFactorField
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    text: enabled ? root.unitNumber(root.selectedUnitIndex, "energy_factor", 1).toFixed(3) : ""
                    validator: DoubleValidator { bottom: 0.001; top: 100.0 }
                    onEditingFinished: root.commitNumber(root.selectedUnitIndex, "energy_factor", text, 1)
                }

                Label { text: root.translator.tr("main.pitch.volume") }
                SpinBox {
                    id: volumeSpin
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: 0
                    to: 200
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "resampler_volume", 100)) : 100
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "resampler_volume", value)
                }


                Label {
                    Layout.columnSpan: root.compact ? 2 : 4
                    Layout.fillWidth: true
                    visible: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    text: root.selectedUnit
                          ? String(root.selectedUnit.source_name || root.selectedUnit.source || "")
                          : ""
                    color: root.mutedText
                    elide: Text.ElideMiddle
                    font.pixelSize: Theme.fontXSmall
                }
            }

            ColumnLayout {
                Layout.fillWidth: true
                spacing: 4
                visible: root.flagsEnabled && root.selectedUnitIndex >= 0 && !!root.selectedUnit
                         && root.flagDescriptors.length > 0

                RowLayout {
                    Layout.fillWidth: true
                    spacing: Theme.spacingSmall
                    Label {
                        text: root.translator.tr("main.param.flags")
                              + ((root.selectedUnitIndices || []).length > 1
                                 ? (" (" + root.selectedUnitIndices.length + ")") : "")
                        font.pixelSize: Theme.fontSmall
                        font.bold: true
                        Layout.fillWidth: true
                    }
                }

                FlagLayerEditor {
                    id: unitFlagEditor
                    objectName: "unitFlagEditor"
                    Layout.fillWidth: true
                    allowedScope: "frame"
                    showSliders: true
                    translator: root.translator
                    backend: root.backend
                    rendererId: root.rendererId
                    resamplerId: root.resamplerId
                    descriptors: root.flagDescriptors
                    target: root.targetKey + "#" + root.selectedUnitIndex
                    entries: root.selectedUnitIndex >= 0 ? root.unitFlagEntries(root.selectedUnitIndex) : []
                    fallbackEntries: root.baseFlagEntries
                    // 選ぶユニットが変わった後に届いた確定は捨てる。ユニットの並びが変わっている場合があるため。
                    onEntriesEdited: (entries, target) => {
                        if (root.selectedUnitIndex < 0 || target !== unitFlagEditor.target)
                            return;
                        root.editUnitFlags(root.selectedUnitIndex, entries);
                    }
                }
            }
        }
        }
    }

    Keys.onShortcutOverride: event => {
        if (root.keyboardActive && root.selectedNoteHasManualPitch()
                && (event.key === Qt.Key_Delete || event.key === Qt.Key_Backspace))
            event.accepted = true;
    }

    Keys.onPressed: event => {
        if (!root.keyboardActive)
            return;
        const shift = (event.modifiers & Qt.ShiftModifier) !== 0;
        const control = (event.modifiers & Qt.ControlModifier) !== 0;
        switch (event.key) {
        case Qt.Key_Left:
            if (control)
                root.nudgeSelectedNoteStart(shift ? -root.fineStepMs : -root.keyboardStepMs);
            else
                root.stepUnitSelection(-1);
            event.accepted = true;
            return;
        case Qt.Key_Right:
            if (control)
                root.nudgeSelectedNoteStart(shift ? root.fineStepMs : root.keyboardStepMs);
            else
                root.stepUnitSelection(1);
            event.accepted = true;
            return;
        case Qt.Key_Up:
            root.nudgeSelectedNotePitch(shift ? root.fineStepCents : root.keyboardStepCents);
            event.accepted = true;
            return;
        case Qt.Key_Down:
            root.nudgeSelectedNotePitch(shift ? -root.fineStepCents : -root.keyboardStepCents);
            event.accepted = true;
            return;
        case Qt.Key_Delete:
        case Qt.Key_Backspace:
            root.resetSelectedNotePitch();
            event.accepted = true;
            return;
        }
    }

    onZoomFactorChanged: waveformCanvas.requestPaint()
    onPixelsPerMsChanged: waveformCanvas.requestPaint()
    onWaveformMinChanged: waveformCanvas.requestPaint()
    onWaveformMaxChanged: waveformCanvas.requestPaint()
    onLeadingMarginChanged: waveformCanvas.requestPaint()
    onWaveformDurationChanged: waveformCanvas.requestPaint()
    onMoraPositionsChanged: {
        waveformCanvas.requestPaint();
        
        scheduleSelectedFieldRefresh();
    }
    onMoraDurationsChanged: scheduleSelectedFieldRefresh()
    onSelectedUnitIndexChanged: {
        scheduleSelectedFieldRefresh();
    }
    onSelectedBoundaryChanged: {
        
        waveformCanvas.requestPaint();
    }
    onOverridesChanged: {
        scheduleSelectedFieldRefresh();
        waveformCanvas.requestPaint();
    }
    onManualFramesChanged: waveformCanvas.requestPaint()
    onFrameMsChanged: waveformCanvas.requestPaint()
    onBaseFlagEntriesChanged: waveformCanvas.requestPaint()
    onFlagDescriptorsChanged: waveformCanvas.requestPaint()
    Connections {
        target: Theme
        function onDarkChanged() { waveformCanvas.requestPaint(); }
    }
    Connections {
        target: root.timingEditor
        function onPointsChanged() { waveformCanvas.requestPaint(); }
    }
    onUnitsChanged: {
        if (!!root.gesture && !root.gestureModelMatches()) {
            root.restoreDrag();
            root.gesture = null;
            root.gesturePositions = [];
            root.gestureDurations = [];
            root.hudText = "";
        }
        if (!!root.valueGesture && root.units.length !== root.valueGesture.unitCount) {
            root.valueGesture = null;
            root.previewUnit = null;
            root.hudText = "";
        }
        ensureUnitSelection();
        waveformCanvas.requestPaint();
        scheduleSelectedFieldRefresh();
    }
    onWidthChanged: waveformCanvas.requestPaint()
}




