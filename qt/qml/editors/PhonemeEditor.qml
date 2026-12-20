pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0
import "../controls"
import "../EditorValues.js" as EditorValues
import "../FlagUtils.js" as FlagUtils
import "../UnitOverrides.js" as UnitOverrides
import "EditorCommon.js" as EditorCommon
import "EditorTiming.js" as EditorTiming
import "PhonemeData.js" as PhonemeData
import "PhonemeGestures.js" as PhonemeGestures
import "PhonemePainter.js" as PhonemePainter
import UtauTTSStyle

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
    property var frameWorkBuffer: null
    property real frameMs: 10
    property bool framePaintMode: false
    property bool frameEraseMode: false
    property var overrides: []
    property color accentColor: Theme.accent
    property color accentLineColor: Theme.accentForeground
    property color labelColor: Theme.viewText
    property color mutedText: Theme.inactiveText
    property color dividerColor: Theme.border
    property bool showTimelineFrame: true
    property bool compact: false
    readonly property int contentMargin: 0
    readonly property int frameInset: showTimelineFrame ? 1 : 0
    property int selectedUnitIndex: -1
    property real zoomFactor: 1
    property int hoveredBoundary: -1
    property int timelineCursor: Qt.PointingHandCursor
    // 合成で使った音程の基準（{start_ms, frame_ms, hz}）。0 cent がこの音程になる。
    property var pitchBase: null
    readonly property var pitchBaseMidi: PhonemeData.buildPitchBaseMidi(root.pitchBase)
    property real fallbackBaseMidi: 57
    readonly property int lowestMidi: 0
    readonly property int highestMidi: 131
    readonly property int defaultRowHeight: 20
    property int rowHeight: defaultRowHeight
    readonly property int minimumRowHeight: 8
    readonly property int maximumRowHeight: 64
    readonly property real keyboardWidth: 48
    readonly property int labelFontSize: compact ? Theme.fontMedium : Theme.fontXSmall
    readonly property real waveformHeight: 40
    // 半音の線に吸い付く範囲（半音単位）。
    readonly property real pitchSnapRadius: 0.3
    readonly property real rollContentHeight: (root.highestMidi - root.lowestMidi + 1) * root.rowHeight
    readonly property int rollHeight: Math.round(Math.max(root.rowHeight * 2,
            timelineViewport.height - lanesSplitHandle.height - root.lanesViewHeight))
    property real rollScrollY: 0
    readonly property real rollScrollMaximum: Math.max(0, root.rollContentHeight - root.rollHeight)
    readonly property int lanesTop: root.rollHeight + lanesSplitHandle.height
    readonly property real lanesContentHeight: root.exprLaneOffset(root.exprLanes.length) + 4
    readonly property int lanesShadowSize: 8
    // 負の値は、高さを自動で決める。
    property real lanesPreferredHeight: -1
    readonly property int lanesMinimumHeight: Math.round(root.exprLaneOffset(1) + 4)
    readonly property int lanesMaximumHeight: Math.max(root.lanesMinimumHeight,
            Math.round(timelineViewport.height - lanesSplitHandle.height - root.rowHeight * 2))
    readonly property int lanesViewHeight: Math.round(Math.max(root.lanesMinimumHeight,
            Math.min(root.lanesMaximumHeight, root.lanesPreferredHeight >= 0 ? root.lanesPreferredHeight
            : Math.min(root.lanesContentHeight, Math.max(root.exprLaneOffset(Math.min(root.fixedExprLaneCount + 1,
                                                                                    root.exprLanes.length)) + 4,
                                                         timelineViewport.height * 0.3)))))
    property real lanesScrollY: 0
    readonly property real lanesScrollMaximum: Math.max(0, root.lanesContentHeight - root.lanesViewHeight)
    property bool snapEnabled: true
    property real currentScrollX: 0
    property alias horizontalOffset: timelineViewport.contentX
    readonly property real contentWidth: timelineViewport.contentWidth
    readonly property real horizontalMaximum: EditorCommon.scrollMaximum(timelineViewport.contentWidth, timelineViewport.width)
    readonly property real horizontalVisibleRatio: EditorCommon.visibleRatio(timelineViewport.contentWidth, timelineViewport.width)
    readonly property real horizontalPosition: EditorCommon.scrollPosition(timelineViewport.contentX, horizontalMaximum)
    property var timingEditor: null
    readonly property real maximumPitchCents: 4800
    readonly property real sidePadding: timingEditor ? timingEditor.sidePadding : 36
    property var gesture: null
    property real gestureDuration: 0
    // ノートのドラッグ中の位置と長さ。2つを別々に書き換えると、そのたびにノートと線を求め直すので、まとめて持つ。
    property var gestureLayout: ({positions: [], durations: []})
    readonly property var gesturePositions: root.gestureLayout.positions
    readonly property var gestureDurations: root.gestureLayout.durations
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
    readonly property real trailingMs: 200
    readonly property real contentDuration: Math.max(1000, root.waveformDuration,
            root.leadingMargin + (root.timingEditor ? root.timingEditor.totalDuration() : 0) + root.trailingMs)
    readonly property real touchSlop: Theme.touchTarget / 2
    readonly property real autoScrollEdge: 40
    readonly property real pixelsPerMs: root.timingEditor && root.timingEditor.durationScale > 0
            ? root.timingEditor.durationScale : 0.5
    readonly property var numericalFrameDescriptors: root.flagsEnabled ? FlagUtils.filterDescriptorsByScope(
            root.flagDescriptors, "frame").filter(d => d && String(d.type || "numerical") === "numerical") : []
    readonly property var exprLanes: {
        const lanes = [
            {key: "pitch_factor", code: "PIT"},
            {key: "pan", code: "PAN"},
            {key: "resampler_volume", code: "VOL"}
        ];
        for (const descriptor of root.numericalFrameDescriptors) {
            const key = String(descriptor.flag || "");
            if (key.length)
                lanes.push({key: "flag:" + key, code: key});
        }
        return lanes;
    }
    readonly property real exprLaneH: 22
    // PIT のレーンは中央が 0。棒の半分の長さで ±pitchLaneSemitones を表し、それを超える値は端で止めて描く。
    readonly property real pitchLaneSemitones: 12
    readonly property real pitchLimitSemitones: 24
    readonly property int rulerHeight: Math.round(root.exprLaneH)
    readonly property int fixedExprLaneCount: 3
    readonly property real flagLaneGap: 4
    property var hoveredExpr: ({u: -1, l: -1})
    readonly property var toneNames: ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"]

    function baseMidiAt(timeMs) {
        return PhonemeData.baseMidiAt(root, timeMs);
    }

    function midiToY(midi) {
        return PhonemeData.midiToY(root, midi);
    }

    // 縦のスクロールを含めない y。
    function midiToContentY(midi) {
        return PhonemeData.midiToContentY(root, midi);
    }

    function yToMidi(y) {
        return PhonemeData.yToMidi(root, y);
    }

    function centsToY(timeMs, cents) {
        return PhonemeData.centsToY(root, timeMs, cents);
    }

    function yToCents(timeMs, y) {
        return PhonemeData.yToCents(root, timeMs, y);
    }

    function snapMidi(midi, enabled) {
        return PhonemeData.snapMidi(root, midi, enabled);
    }

    function toneName(midi) {
        return PhonemeData.toneName(root, midi);
    }

    function noteCenterTime(position) {
        return PhonemeData.noteCenterTime(root, position);
    }

    function noteMidi(position) {
        return PhonemeData.noteMidi(root, position);
    }

    function noteY(position) {
        return PhonemeData.noteY(root, position);
    }

    readonly property var selectedUnitSet: {
        const set = {};
        for (const index of root.selectedUnitIndices || [])
            set[index] = true;
        return set;
    }

    function setRollScroll(value) {
        root.rollScrollY = Math.max(0, Math.min(root.rollScrollMaximum, value));
    }

    // y の位置にある音程を動かさずに、行の高さを変える。
    function zoomRowsAt(steps, y) {
        let next = Math.round(root.rowHeight * Math.pow(1.15, steps));
        if (next === root.rowHeight)
            next = root.rowHeight + (steps > 0 ? 1 : -1);
        root.setRowHeightAt(next, y);
    }

    function setLanesScroll(value) {
        root.lanesScrollY = Math.max(0, Math.min(root.lanesScrollMaximum, value));
    }

    function centerRollOnNotes(force) {
        const values = [];
        for (const unit of root.units || []) {
            if (unit && !unit.silent && String(unit.role || "") === "mora")
                values.push(root.noteMidi(Number(unit.position)));
        }
        const center = values.length ? values.reduce((sum, value) => sum + value, 0) / values.length
                                     : root.fallbackBaseMidi;
        if (!force && values.some(value => {
                const y = root.midiToY(value);
                return y >= 0 && y <= root.rollHeight;
            }))
            return;
        root.setRollScroll((root.highestMidi + 0.5 - center) * root.rowHeight - root.rollHeight / 2);
    }

    function repaintTimeline() {
        if (!root.visible)
            return;
        waveformCanvas.requestPaint();
        curveCanvas.requestPaint();
        lanesCanvas.requestPaint();
        keyboardCanvas.requestPaint();
        rulerCanvas.requestPaint();
    }

    function repaintCurve() {
        if (!root.visible)
            return;
        curveCanvas.requestPaint();
    }

    function repaintRoll() {
        if (!root.visible)
            return;
        waveformCanvas.requestPaint();
        curveCanvas.requestPaint();
        keyboardCanvas.requestPaint();
    }

    function repaintLanes() {
        if (!root.visible)
            return;
        lanesCanvas.requestPaint();
        keyboardCanvas.requestPaint();
    }

    function repaintLanesOnly() {
        if (!root.visible)
            return;
        lanesCanvas.requestPaint();
    }

    function repaintHorizontal() {
        if (!root.visible)
            return;
        waveformCanvas.requestPaint();
        curveCanvas.requestPaint();
        lanesCanvas.requestPaint();
        rulerCanvas.requestPaint();
    }

    function repaintBoundary() {
        if (!root.visible)
            return;
        waveformCanvas.requestPaint();
        lanesCanvas.requestPaint();
    }

    function repaintWaveformOnly() {
        if (!root.visible)
            return;
        waveformCanvas.requestPaint();
    }

    readonly property int frameDisplayCount: Math.max(root.autoFrames.length,
            root.manualFrames.length, root.frameCapacity(), 2)

    readonly property var pronunciationSpans: PhonemeData.pronunciationSpans(root)

    function frameStepMs() {
        return PhonemeData.frameStepMs(root);
    }

    function framePaintRequested(modifiers) {
        return root.framePaintMode || (modifiers & Qt.ControlModifier) !== 0;
    }

    // ペンと消しゴムはピアノロールの上でだけ使い、下のパラメーターは道具によらず操作できる。
    function frameToolAt(y, modifiers) {
        if (y > root.rollHeight)
            return "";
        if (root.frameEraseMode)
            return "erase";
        return root.framePaintRequested(modifiers) ? "pen" : "";
    }

    function frameCapacity() {
        return PhonemeData.frameCapacity(root);
    }

    function trimmedFrames(values) {
        return PhonemeData.trimmedFrames(values);
    }

    // fromMs 間隔のフレームを、同じ時刻の toMs 間隔のフレームに並べ直す。描いていない所（0）と描いた所の境目をぼかさないよう、近いフレームの値をそのまま使う。
    function framesAtStep(values, fromMs, toMs) {
        return PhonemeData.framesAtStep(root, values, fromMs, toMs);
    }

    // 合成と同じく、自動の曲線の終わりより後ろは最後の値を保つ。
    function frameAutoAt(index) {
        return PhonemeData.frameAutoAt(root, index);
    }

    function frameManualAt(index) {
        return PhonemeData.frameManualAt(root, index);
    }

    function pitchAnchorsFor(layout) {
        return PhonemeData.pitchAnchorsFor(root, layout);
    }

    function centsBetweenAnchors(anchors, time) {
        return PhonemeData.centsBetweenAnchors(anchors, time);
    }

    function currentPitchLayout() {
        return PhonemeData.currentPitchLayout(root);
    }

    // 描いた線（0でないフレーム）は、ノートを動かしても描いた高さに残す。音程を変えたノートの区間の線だけ、その差を足す。
    function framesFollowingNotes(frames, before, after, cachedAnchorsBefore) {
        return PhonemeData.framesFollowingNotes(root, frames, before, after, cachedAnchorsBefore);
    }

    // フレームごとに全モーラを走査しないよう、モーラの中心と音高、区間とピッチ係数を入力が変わったときに一度だけ並べる。
    readonly property var moraPitchAnchors: root.timingEditor ? root.pitchAnchorsFor(root.currentPitchLayout()) : []

    readonly property var unitPitchSpans: PhonemeData.unitPitchSpans(root)

    function moraPitchCentsAtFrame(frame) {
        return PhonemeData.moraPitchCentsAtFrame(root, frame);
    }

    function unitPitchCentsAtFrame(frame) {
        return PhonemeData.unitPitchCentsAtFrame(root, frame);
    }

    function unitPitchCentsAtTime(time) {
        return PhonemeData.unitPitchCentsAtTime(root, time);
    }

    function frameTotalAt(index) {
        return PhonemeData.frameTotalAt(root, index);
    }

    function frameTimeMs(index) {
        return PhonemeData.frameTimeMs(root, index);
    }

    function frameAtTime(timeMs) {
        return PhonemeData.frameAtTime(root, timeMs);
    }

    // フレームが入る発音の区間の番号。発音のない所は -1。
    function pronunciationSpanAt(index) {
        return PhonemeData.pronunciationSpanAt(root, index);
    }

    function frameHasPronunciation(index) {
        return PhonemeData.frameHasPronunciation(root, index);
    }

    function setFrameRange(from, to, cents) {
        PhonemeData.setFrameRange(root, from, to, cents);
    }

    function paintFrameTo(x, y, fromFrame, modifiers) {
        return PhonemeData.paintFrameTo(root, x, y, fromFrame,
                ((modifiers || 0) & Qt.ShiftModifier) !== 0);
    }

    function eraseFrameTo(x, fromFrame) {
        return PhonemeData.eraseFrameTo(root, x, fromFrame);
    }

    function exprLaneOffset(lane) {
        return 4 + lane * root.exprLaneH + (lane >= root.fixedExprLaneCount ? root.flagLaneGap : 0);
    }

    function exprLaneY(lane) {
        return root.lanesTop + root.exprLaneOffset(lane) - root.lanesScrollY;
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

    function unitAt(index) {
        return EditorValues.unitAt(root.units, index);
    }

    readonly property var unitOverrideList: UnitOverrides.findByUnit(root.overrides, root.units)

    function overrideAt(index) {
        const list = root.unitOverrideList;
        return index >= 0 && index < list.length ? list[index] : null;
    }

    function isFlagLaneKey(key) {
        return String(key || "").indexOf("flag:") === 0;
    }

    function flagKeyFromLane(key) {
        return String(key || "").slice(5);
    }

    readonly property var unitFlagEntriesList: {
        const list = root.unitOverrideList;
        const result = new Array(list.length);
        for (let i = 0; i < list.length; ++i)
            result[i] = list[i] ? FlagUtils.decodeEntries(list[i].flag_entries) : [];
        return result;
    }

    function unitFlagEntries(unitIndex) {
        const list = root.unitFlagEntriesList;
        return unitIndex >= 0 && unitIndex < list.length ? list[unitIndex] : [];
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
        root.repaintCurve();
        root.repaintLanesOnly();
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
            pitch_factor: "pitchSemitones", energy_factor: "energyFactor",
            resampler_volume: "volume", pan: "pan"
        };
        const suffix = names[String(key)] || String(key);
        return root.translator.tr("main.pitch." + suffix);
    }

    // PIT は合成ではモーラの原音にだけかかるので、レーンにもモーラの原音だけを出す。
    function exprLaneShowsUnit(key, unit) {
        return !!unit && !unit.silent && (String(key) !== "pitch_factor" || String(unit.role) === "mora");
    }

    function pitchSemitones(factor) {
        return Number(factor) > 0 ? 12 * Math.log(Number(factor)) / Math.LN2 : 0;
    }

    function semitoneFactor(semitones) {
        return Math.pow(2, Number(semitones) / 12);
    }

    function formatSemitones(semitones) {
        const rounded = Math.round(Number(semitones) * 100) / 100;
        if (rounded === 0)
            return "0";
        const text = Number.isInteger(rounded) ? String(Math.abs(rounded)) : Math.abs(rounded).toFixed(2);
        return (rounded > 0 ? "+" : "-") + text;
    }

    function formatParamValue(key, value) {
        if (String(key) === "pitch_factor")
            return root.formatSemitones(root.pitchSemitones(value));
        if (String(key) === "pan")
            return EditorValues.formatPan(value);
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
        if (vg.key === "pitch_factor") {
            const pxPerSemitone = Math.max(4, root.exprSpanPx(vg.index) / 2 / root.pitchLaneSemitones);
            let semitones = root.pitchSemitones(vg.start) + (x - vg.x) / pxPerSemitone;
            semitones = useSnap ? Math.round(semitones) : Math.round(semitones * 100) / 100;
            value = root.semitoneFactor(Math.max(-root.pitchLimitSemitones,
                                                 Math.min(root.pitchLimitSemitones, semitones)));
        } else if (root.isOtoKey(vg.key)) {
            value = vg.start + (x - vg.x) / root.pixelsPerMs;
            value = root.snapTime(value, useSnap);
        } else {
            const pxPerUnit = root.exprSpanPx(vg.index) / Math.max(1e-9, range.max - range.min);
            value = vg.start + (x - vg.x) / pxPerUnit;
        }
        if (vg.key !== "pitch_factor") {
            value = Math.max(range.min, Math.min(range.max, value));
            value = range.isFloat ? Math.round(value * 1000) / 1000 : Math.round(value);
        }
        root.previewUnit = {index: vg.index, key: vg.key, value: value};
        EditorCommon.showHud(root, x, y, root.paramLabel(vg.key) + "  "
                + root.formatParamValue(vg.key, value)
                + (root.isOtoKey(vg.key) ? " ms" : ""));
        root.repaintLanesOnly();
        if (String(vg.key) === "pitch_factor")
            root.repaintCurve();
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
        EditorCommon.hideHud(root);
        root.repaintLanesOnly();
        if (vg && String(vg.key) === "pitch_factor")
            root.repaintCurve();
    }

    // 指では、ノートの上下と右端の外も少し広く拾う。右端の外は、そこに別のノートがないときだけ。
    function noteHit(canvasX, canvasY, touch) {
        if (canvasY < 0 || canvasY > root.rollHeight)
            return null;
        const reach = touch === true ? root.touchSlop : 0;
        const pxPerMs = root.pixelsPerMs * root.zoomFactor;
        const sidePadding = root.sidePadding;
        const leadingMargin = root.leadingMargin;
        const positions = root.gesture && root.gestureLayout.positions.length
                ? root.gestureLayout.positions : root.moraPositions;
        const durations = root.gesture && root.gestureLayout.durations.length
                ? root.gestureLayout.durations : root.moraDurations;
        const posLen = positions ? positions.length : 0;
        const durLen = durations ? durations.length : 0;
        const units = root.units || [];
        let outside = null;
        for (let i = 0; i < units.length; ++i) {
            const unit = units[i];
            if (!unit || unit.silent || String(unit.role || "") !== "mora")
                continue;
            const pos = Number(unit.position);
            let noteStart = 0;
            if (pos > 0) {
                const pVal = pos < posLen ? Number(positions[pos]) : NaN;
                noteStart = Number.isFinite(pVal) ? Math.max(0, pVal) : Math.max(0, Number(unit.note_start_ms) || 0);
            }
            const startX = sidePadding + (noteStart + leadingMargin) * pxPerMs;
            if (startX > canvasX)
                break;
            const dVal = pos >= 0 && pos < durLen ? Number(durations[pos]) : NaN;
            const noteDur = (Number.isFinite(dVal) && dVal > 0) ? dVal : Math.max(1, Number(unit.duration_ms) || 1);
            const endX = sidePadding + (noteStart + leadingMargin + noteDur) * pxPerMs;
            if (canvasX > endX + reach / 2)
                continue;
            if (Math.abs(canvasY - root.noteY(pos)) > Math.max(root.rowHeight / 2, reach))
                continue;
            const w = Math.max(1, endX - startX);
            const edgeWidth = reach > 0 ? Math.min(reach / 2, Math.max(6, w * 0.4))
                                        : Math.min(8, Math.max(4, w * 0.3));
            const hit = {pos: pos, unit: i, edge: canvasX >= endX - edgeWidth};
            if (canvasX <= endX)
                return hit;
            outside = hit;
        }
        return outside;
    }

    function boundaryHit(canvasX, touch) {
        let best = -1;
        let bestDistance = touch === true ? root.touchSlop * 2 / 3 : 7;
        const pxPerMs = root.pixelsPerMs * root.zoomFactor;
        const sidePadding = root.sidePadding;
        const leadingMargin = root.leadingMargin;
        const count = root.morae.length;
        for (let i = 1; i <= count; ++i) {
            const bx = sidePadding + root.boundaryTime(i) * pxPerMs;
            const distance = Math.abs(bx - canvasX);
            if (distance <= bestDistance) {
                bestDistance = distance;
                best = i;
            } else if (bx > canvasX + bestDistance) {
                break;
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
        if (canvasY < root.lanesTop || canvasY > root.lanesTop + root.lanesViewHeight)
            return null;
        let laneIndex = -1;
        for (let l = 0; l < root.exprLanes.length; ++l) {
            const laneTop = root.exprLaneY(l);
            if (canvasY >= laneTop && canvasY <= laneTop + root.exprLaneH - 2) {
                laneIndex = l;
                break;
            }
        }
        if (laneIndex < 0)
            return null;
        const key = String(root.exprLanes[laneIndex].key);
        const pxPerMs = root.pixelsPerMs * root.zoomFactor;
        const sidePadding = root.sidePadding;
        const leadingMargin = root.leadingMargin;
        const positions = root.gesture && root.gestureLayout.positions.length
                ? root.gestureLayout.positions : root.moraPositions;
        const durations = root.gesture && root.gestureLayout.durations.length
                ? root.gestureLayout.durations : root.moraDurations;
        const posLen = positions ? positions.length : 0;
        const durLen = durations ? durations.length : 0;
        const units = root.units || [];
        for (let u = 0; u < units.length; ++u) {
            const unit = units[u];
            if (!root.exprLaneShowsUnit(key, unit))
                continue;
            const pos = Number(unit.position);
            let noteStart = 0;
            if (pos > 0) {
                const pVal = pos < posLen ? Number(positions[pos]) : NaN;
                noteStart = Number.isFinite(pVal) ? Math.max(0, pVal) : Math.max(0, Number(unit.note_start_ms) || 0);
            }
            const x0 = sidePadding + (noteStart + leadingMargin) * pxPerMs;
            if (x0 > canvasX)
                break;
            const dVal = pos >= 0 && pos < durLen ? Number(durations[pos]) : NaN;
            const noteDur = (Number.isFinite(dVal) && dVal > 0) ? dVal : Math.max(1, Number(unit.duration_ms) || 1);
            const x1 = sidePadding + (noteStart + leadingMargin + noteDur) * pxPerMs;
            if (canvasX <= x1)
                return {u: u, l: laneIndex, key: key};
        }
        return null;
    }

    function updateTimelineHover(canvasX, canvasY, mods) {
        const prevBoundary = root.hoveredBoundary;
        const prevExprU = root.hoveredExpr ? root.hoveredExpr.u : -1;
        const prevExprL = root.hoveredExpr ? root.hoveredExpr.l : -1;
        const lineX = (index) => root.timeToX(root.boundaryTime(index));
        const frameTool = root.frameToolAt(canvasY, mods);
        const b = root.boundaryHit(canvasX);
        const n = root.noteHit(canvasX, canvasY);
        if (frameTool)
            root.hoveredBoundary = -1;
        else if (b >= 0 && (!n || Math.abs(canvasX - lineX(b)) <= 4))
            root.hoveredBoundary = b;
        else if (n)
            root.hoveredBoundary = n.pos;
        else
            root.hoveredBoundary = -1;
        const e = (!n && b < 0) ? root.exprHit(canvasX, canvasY) : null;
        root.hoveredExpr = e ? {u: e.u, l: e.l} : {u: -1, l: -1};
        if (frameTool)
            root.timelineCursor = frameTool === "erase" ? Qt.CrossCursor : Qt.SizeVerCursor;
        else if (e)
            root.timelineCursor = Qt.SizeHorCursor;
        else if (n)
            root.timelineCursor = n.edge ? Qt.SizeHorCursor
                                         : n.pos === 0 ? Qt.SizeVerCursor : Qt.SizeAllCursor;
        else if (b >= 0)
            root.timelineCursor = Qt.SizeHorCursor;
        else
            root.timelineCursor = Qt.PointingHandCursor;
        const boundaryChanged = root.hoveredBoundary !== prevBoundary;
        const exprLaneChanged = root.hoveredExpr.l !== prevExprL;
        const exprUnitChanged = root.hoveredExpr.u !== prevExprU;
        if (boundaryChanged)
            root.repaintBoundary();
        if (exprLaneChanged)
            root.repaintLanes();
        else if (exprUnitChanged && !boundaryChanged)
            root.repaintLanesOnly();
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

    // 線の番号はモーラの頭。モーラの数と同じ番号は、最後のモーラの終わり。
    function boundaryTime(position) {
        const last = root.morae.length - 1;
        if (last >= 0 && position > last)
            return root.moraStartAt(last, 0) + root.moraDurationAt(last, 0) + root.leadingMargin;
        return root.moraStartAt(position, 0) + root.leadingMargin;
    }

    function unitNumber(index, key, fallback) {
        const value = Number(root.unitValue(index, key));
        return Number.isFinite(value) ? value : fallback;
    }

    function moraStartAt(position, fallback) {
        if (position === 0)
            return 0;
        const positions = root.gesture && root.gestureLayout.positions.length
                ? root.gestureLayout.positions : root.moraPositions;
        if (position >= 0 && position < positions.length) {
            const value = Number(positions[position]);
            if (Number.isFinite(value))
                return Math.max(0, value);
        }
        return Number.isFinite(Number(fallback)) ? Math.max(0, Number(fallback)) : 0;
    }

    function moraDurationAt(position, fallback) {
        const durations = root.gesture && root.gestureLayout.durations.length
                ? root.gestureLayout.durations : root.moraDurations;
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
        return EditorCommon.positionToX(value, root.sidePadding,
                                        root.pixelsPerMs * root.zoomFactor);
    }

    function xToTime(value) {
        return Math.max(0, Math.min(root.timelineDuration, root.xToDragTime(value)));
    }

    // ドラッグでは表示の右端で止めない。伸ばした分は growGestureTimeline で表示を広げる。
    function xToDragTime(value) {
        return Math.max(0, EditorCommon.xToPosition(value, root.sidePadding,
                                                    root.pixelsPerMs * root.zoomFactor));
    }

    function growGestureTimeline(layout) {
        const last = layout.positions.length - 1;
        if (last < 0)
            return;
        const end = Number(layout.positions[last]) + Number(layout.durations[last]);
        if (Number.isFinite(end))
            root.gestureDuration = Math.max(root.gestureDuration, root.leadingMargin + end + root.trailingMs);
    }

    function setRowHeightAt(height, y, midi) {
        const anchor = midi === undefined ? root.yToMidi(y) : midi;
        const next = Math.max(root.minimumRowHeight, Math.min(root.maximumRowHeight, Math.round(height)));
        if (next === root.rowHeight && midi === undefined)
            return;
        rollScrollAnimation.stop();
        root.rowHeight = next;
        root.setRollScroll((root.highestMidi + 0.5 - anchor) * next - y);
    }

    // 100 ms が詰まりすぎる倍率では、1 秒ごとに引く。
    function timeGridStepMs() {
        return 100 * root.zoomedWidth() / Math.max(1, root.timelineDuration) >= 4 ? 100 : 1000;
    }

    // 縦線は最初のノートの頭から数える。内容の終わりを過ぎても、表示の右端まで引く。
    function timeGridTimes(left, width) {
        const step = root.timeGridStepMs();
        const origin = root.leadingMargin;
        const right = (left + width - root.sidePadding) / Math.max(1, root.zoomedWidth()) * root.timelineDuration;
        const times = [];
        for (let k = Math.max(0, Math.ceil((root.xToTime(left) - origin) / step)); origin + k * step <= right; ++k)
            times.push(origin + k * step);
        return times;
    }

    function snapTime(value, enabled) {
        return EditorCommon.snap(value, root.dragSnapMs,
                                 enabled !== false && root.snapEnabled);
    }

    function zoomAt(factor, anchorX) {
        timelineScrollAnimation.stop();
        const next = EditorCommon.clamp(root.zoomFactor * factor,
                                        root.minimumZoom, root.maximumZoom);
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
        PhonemeGestures.beginDrag(root, position, mode, x, y, following);
    }

    // 押したノートが選択に入っていれば選んだノート全部、なければ押したノートだけ。
    function notePositionsForEdit(position) {
        const positions = [];
        for (const index of root.selectedUnitIndices || []) {
            const unit = root.unitAt(index);
            if (unit && !unit.silent && String(unit.role || "") === "mora")
                positions.push(Number(unit.position));
        }
        const editable = positions.filter((value, index) => positions.indexOf(value) === index
                                          && root.timingEditor.pointIsEditable(value))
                .sort((a, b) => a - b);
        return editable.indexOf(position) >= 0 ? editable : [position];
    }

    function gestureModelMatches() {
        const g = root.gesture;
        if (!g || !root.timingEditor)
            return false;
        return root.timingEditor.morae.length === g.moraCount;
    }

    function restoreDrag() {
        PhonemeGestures.restoreDrag(root);
    }

    function durationsForPositions(positions, fallbackDurations) {
        return EditorTiming.durationsForPositions(root.timingEditor, root.timingEditor.timing,
                                                  positions, fallbackDurations);
    }

    function previewDrag(x, y, modifiers) {
        PhonemeGestures.previewDrag(root, x, y, (modifiers & Qt.AltModifier) === 0,
                                    (modifiers & Qt.ShiftModifier) !== 0);
    }

    function beginNoteDrag(position, x, y, following, lock) {
        PhonemeGestures.beginNoteDrag(root, position, x, y, following, lock);
    }

    function finishNoteDrag(cancel) {
        PhonemeGestures.finishNoteDrag(root, cancel);
    }

    function finishDrag(cancel) {
        PhonemeGestures.finishDrag(root, cancel);
    }

    function displayName(unit) {
        if (!unit)
            return "";
        const alias = String(unit.alias || "");
        const mora = String(unit.mora || "");
        return alias.length ? alias : mora;
    }

    function selectedPitchText() {
        const unit = root.selectedUnit;
        if (root.selectedUnitIndex < 0 || !unit || String(unit.role) !== "mora")
            return "";
        const semitones = Math.round(root.pitchSemitones(root.unitNumber(root.selectedUnitIndex, "pitch_factor", 1)) * 100) / 100;
        return (semitones === 0 ? 0 : semitones).toFixed(2);
    }

    function refreshSelectedFields() {
        detailsContent.refreshSelectedFields();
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
        root.selectedUnitIndices = [indices[next]];
        root.selectedUnitIndex = indices[next];
        root.selectedBoundary = Number(root.units[indices[next]].position);
        return true;
    }

    function selectedNotePositions() {
        const unit = root.selectedUnit;
        if (!unit || !root.timingEditor)
            return [];
        const position = Number(unit.position);
        return root.timingEditor.pointIsEditable(position) ? root.notePositionsForEdit(position) : [];
    }

    function selectedNoteHasManualPitch() {
        return root.selectedNotePositions().some(position => {
            const value = Number(root.timingEditor.points[position]);
            return Number.isFinite(value) && value !== 0;
        });
    }

    // ノートの音程を midi の高さにした手動の補正を返す。points は書き換える前の手動の補正。
    function pointsWithNoteMidi(position, midi, points) {
        const values = points.slice();
        const time = root.noteCenterTime(position);
        const automatic = Number(root.timingEditor.autoPoints[position]) || 0;
        const total = Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                (midi - root.baseMidiAt(time)) * 100 - root.unitPitchCentsAtTime(time)));
        values[position] = Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                Math.round(total - automatic)));
        return values;
    }

    // semitones は半音の線へ動かす数。0 なら cents だけ動かす。選んだノートは、操作しているノートと同じだけ動かす。
    function nudgeSelectedNotePitch(semitones, cents) {
        const positions = root.selectedNotePositions();
        if (!positions.length)
            return;
        const current = root.noteMidi(Number(root.selectedUnit.position));
        let target = current + cents / 100;
        if (semitones > 0)
            target = Math.floor(current + 0.005) + semitones;
        else if (semitones < 0)
            target = Math.ceil(current - 0.005) + semitones;
        let values = root.timingEditor.points.slice();
        for (const position of positions)
            values = root.pointsWithNoteMidi(position, root.noteMidi(position) + target - current, values);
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
        const positions = root.selectedNotePositions();
        if (positions.length)
            root.timingEditor.resetPoints(positions);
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

    function altWheelZoom(event, y) {
        if ((event.modifiers & Qt.AltModifier) === 0)
            return false;
        const delta = event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x;
        if (delta !== 0 && y < root.rollHeight)
            root.zoomRowsAt(delta / 120, y);
        return true;
    }

    // y はタイムラインの中の位置。発音の下の帯にあれば帯を、なければピアノロールを動かす。
    function scrollTimelineVertically(delta, y) {
        if (y !== undefined && y >= root.lanesTop && root.lanesScrollMaximum > 0) {
            const base = lanesScrollAnimation.running ? lanesScrollAnimation.to : root.lanesScrollY;
            const next = Math.max(0, Math.min(root.lanesScrollMaximum,
                    base - delta / 120 * root.exprLaneH * 2));
            lanesScrollAnimation.stop();
            lanesScrollAnimation.from = root.lanesScrollY;
            lanesScrollAnimation.to = next;
            lanesScrollAnimation.restart();
            return;
        }
        const base = rollScrollAnimation.running ? rollScrollAnimation.to : root.rollScrollY;
        const next = Math.max(0, Math.min(root.rollScrollMaximum,
                base - delta / 120 * root.rowHeight * 3));
        rollScrollAnimation.stop();
        rollScrollAnimation.from = root.rollScrollY;
        rollScrollAnimation.to = next;
        rollScrollAnimation.restart();
    }

    NumberAnimation {
        id: rollScrollAnimation
        target: root
        property: "rollScrollY"
        duration: Theme.scrollAnimationDuration
        easing.type: Easing.OutCubic
    }

    NumberAnimation {
        id: lanesScrollAnimation
        target: root
        property: "lanesScrollY"
        duration: Theme.scrollAnimationDuration
        easing.type: Easing.OutCubic
    }

    Rectangle {
        id: rightScrollGutter
        x: root.width - rollScrollBar.width
        y: waveformFrame.y + root.frameInset
        width: rollScrollBar.width
        height: Math.max(0, waveformFrame.height - root.frameInset * 2)
        color: Theme.window
        z: 0
    }

    Rectangle {
        objectName: "lanesShadow"
        x: waveformFrame.x + root.frameInset
        y: lanesSplitHandle.y - height
        z: 2
        width: waveformFrame.width - root.frameInset * 2
        height: root.lanesShadowSize
        gradient: Gradient {
            GradientStop { position: 0; color: "transparent" }
            GradientStop { position: 1; color: Qt.rgba(Theme.shadow.r, Theme.shadow.g, Theme.shadow.b, 0.3) }
        }
    }

    StyleItem {
        id: lanesSplitHandle
        objectName: "lanesSplitHandle"
        x: 0
        y: waveformFrame.y + root.frameInset + root.rulerHeight + root.rollHeight
        z: 2
        // 右のスクロールバーの列は、上下のスクロールバーを続けて並べる。
        width: root.width - rollScrollBar.width
        height: extent + 2
        element: StyleItem.Splitter
        orientation: Qt.Vertical
        hovered: lanesSplitMouse.containsMouse
        pressed: lanesSplitMouse.pressed

        MouseArea {
            id: lanesSplitMouse
            anchors.fill: parent
            anchors.topMargin: root.compact ? -8 : 0
            anchors.bottomMargin: root.compact ? -8 : 0
            hoverEnabled: true
            cursorShape: Qt.SplitVCursor
            property real pressY: 0
            property real pressHeight: 0
            onPressed: mouse => {
                pressY = mapToItem(root, mouse.x, mouse.y).y;
                pressHeight = root.lanesViewHeight;
            }
            onPositionChanged: mouse => {
                if (!pressed)
                    return;
                const y = mapToItem(root, mouse.x, mouse.y).y;
                root.lanesPreferredHeight = Math.max(root.lanesMinimumHeight,
                        Math.min(root.lanesMaximumHeight, pressHeight - (y - pressY)));
            }
        }
    }

    ScrollBar {
        id: rollScrollBar
        objectName: "rollScrollBar"
        orientation: Qt.Vertical
        x: root.width - width
        y: waveformFrame.y + root.frameInset + root.rulerHeight
        z: 1
        height: root.rollHeight
        size: root.rollHeight / Math.max(1, root.rollContentHeight)
        stepSize: root.rowHeight / Math.max(1, root.rollContentHeight)
        policy: ScrollBar.AlwaysOn
        property bool syncing: false

        function syncFromRoll() {
            if (pressed)
                return;
            const target = root.rollScrollMaximum > 0
                    ? (1 - size) * (root.rollScrollY / root.rollScrollMaximum) : 0;
            if (Math.abs(position - target) <= 1e-6)
                return;
            syncing = true;
            position = target;
            syncing = false;
        }

        onPressedChanged: if (pressed) rollScrollAnimation.stop()
        onStepped: rollScrollAnimation.stop()
        onSizeChanged: syncFromRoll()
        onPositionChanged: {
            if (syncing)
                return;
            rollScrollAnimation.stop();
            const travel = 1 - size;
            const ratio = travel > 0 ? Math.max(0, Math.min(1, position / travel)) : 0;
            root.setRollScroll(ratio * root.rollScrollMaximum);
        }

        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => root.scrollTimelineVertically(
                    event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x)
        }
    }

    ScrollBar {
        id: timelineVerticalScrollBar
        objectName: "phonemeVerticalScrollBar"
        orientation: Qt.Vertical
        x: root.width - width
        y: waveformFrame.y + root.frameInset + root.rulerHeight + root.lanesTop
        z: 1
        height: root.lanesViewHeight
        size: root.lanesViewHeight / Math.max(1, root.lanesContentHeight)
        stepSize: root.exprLaneH / Math.max(1, root.lanesContentHeight)
        policy: root.lanesScrollMaximum > 0 ? ScrollBar.AlwaysOn : ScrollBar.AlwaysOff
        property bool syncing: false

        function syncFromLanes() {
            if (pressed)
                return;
            const target = root.lanesScrollMaximum > 0
                    ? (1 - size) * (root.lanesScrollY / root.lanesScrollMaximum) : 0;
            if (Math.abs(position - target) <= 1e-6)
                return;
            syncing = true;
            position = target;
            syncing = false;
        }

        onPressedChanged: if (pressed) lanesScrollAnimation.stop()
        onStepped: lanesScrollAnimation.stop()
        onSizeChanged: syncFromLanes()
        onPositionChanged: {
            if (syncing)
                return;
            lanesScrollAnimation.stop();
            const travel = 1 - size;
            const ratio = travel > 0 ? Math.max(0, Math.min(1, position / travel)) : 0;
            root.setLanesScroll(ratio * root.lanesScrollMaximum);
        }

        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => root.scrollTimelineVertically(
                    event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x, root.lanesTop)
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Rectangle {
            id: waveformFrame
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: root.rulerHeight + root.defaultRowHeight * 4 + lanesSplitHandle.height + root.exprLaneOffset(2) + 8
            Layout.leftMargin: root.contentMargin
            Layout.rightMargin: rollScrollBar.width
            Layout.topMargin: root.contentMargin
            Layout.bottomMargin: extendedPitchScrollBar.visible ? 0 : root.contentMargin
            color: "transparent"
            border.width: root.showTimelineFrame ? 1 : 0
            border.color: root.dividerColor
            clip: true

            Canvas {
                id: keyboardCanvas
                x: root.frameInset
                y: root.frameInset + root.rulerHeight
                width: root.keyboardWidth
                height: timelineViewport.height

                onPaint: {
                    const ctx = getContext("2d");
                    PhonemePainter.paintKeyboard(ctx, root, Theme, width, height);
                }

                WheelHandler {
                    acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                    orientation: Qt.Horizontal
                    onWheel: event => {
                        if (event.angleDelta.y === 0 && event.pixelDelta.y === 0)
                            root.altWheelZoom(event, event.y);
                    }
                }
                WheelHandler {
                    acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                    onWheel: event => {
                        if (!root.altWheelZoom(event, event.y))
                            root.scrollTimelineVertically(event.angleDelta.y, event.y);
                    }
                }

                MouseArea {
                    id: keyboardDrag
                    objectName: "keyboardDrag"
                    anchors.fill: parent
                    property bool touchInput: false
                    property bool lanes: false
                    property bool dragging: false
                    property real pressY: 0
                    property real startScroll: 0
                    property var samples: []
                    cursorShape: dragging ? Qt.ClosedHandCursor : Qt.ArrowCursor

                    onPressed: mouse => {
                        flickTimer.stop();
                        rollScrollAnimation.stop();
                        lanesScrollAnimation.stop();
                        touchInput = mouse.source !== Qt.MouseEventNotSynthesized;
                        lanes = mouse.y >= root.lanesTop;
                        dragging = false;
                        pressY = mouse.y;
                        startScroll = lanes ? root.lanesScrollY : root.rollScrollY;
                        samples = [{t: Date.now(), x: 0, y: mouse.y}];
                    }
                    onPositionChanged: mouse => {
                        if (!dragging && Math.abs(mouse.y - pressY) < (touchInput ? 8 : 3))
                            return;
                        dragging = true;
                        const value = startScroll - (mouse.y - pressY);
                        if (lanes)
                            root.setLanesScroll(value);
                        else
                            root.setRollScroll(value);
                        const now = Date.now();
                        samples = samples.filter(sample => now - sample.t <= 100)
                                .concat([{t: now, x: 0, y: mouse.y}]);
                    }
                    onReleased: {
                        if (dragging && touchInput)
                            flickTimer.fling(samples, lanes);
                        dragging = false;
                        samples = [];
                    }
                    onCanceled: {
                        dragging = false;
                        samples = [];
                    }
                }
            }

            Flickable {
                id: timelineViewport
                anchors.fill: parent
                anchors.margins: root.frameInset
                anchors.leftMargin: root.keyboardWidth + root.frameInset
                anchors.topMargin: root.frameInset + root.rulerHeight
                clip: true
                contentWidth: Math.max(width, root.sidePadding * 2 + root.zoomedWidth())
                contentHeight: height
                boundsBehavior: Flickable.StopAtBounds
                boundsMovement: Flickable.StopAtBounds
                interactive: false
                onContentXChanged: {
                    root.currentScrollX = contentX;
                    timelineMouse.followPointer();
                    root.repaintHorizontal();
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
                height: root.rollHeight

                onPaint: {
                    const ctx = getContext("2d");
                    PhonemePainter.paintWaveform(ctx, root, timelineViewport, x, y, Theme, width, height);
                }

                onWidthChanged: root.repaintWaveformOnly()
                onHeightChanged: root.repaintWaveformOnly()
            }

            Canvas {
                id: curveCanvas
                x: timelineViewport.contentX
                y: 0
                z: 3
                width: timelineViewport.width
                height: root.rollHeight

                onPaint: {
                    const ctx = getContext("2d");
                    PhonemePainter.paintCurve(ctx, root, timelineViewport, x, Theme, width, height);
                }

                onWidthChanged: root.repaintCurve()
                onHeightChanged: root.repaintCurve()
            }

            Canvas {
                id: lanesCanvas
                x: timelineViewport.contentX
                y: root.lanesTop
                z: 4
                width: timelineViewport.width
                height: root.lanesViewHeight

                onPaint: {
                    const ctx = getContext("2d");
                    PhonemePainter.paintLanes(ctx, root, timelineViewport, x, Theme, width, height);
                }

                onWidthChanged: root.repaintLanesOnly()
                onHeightChanged: root.repaintLanesOnly()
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
                property int pendingSelect: -1
                property int pendingSelectModifiers: 0
                property string activeKind: ""
                property bool pressMoved: false
                property bool doublePending: false
                property real lastPX: -1
                property real lastPY: -1
                property real lastViewX: 0
                property int lastModifiers: 0
                property real pendingSeekX: 0
                property int dragCursor: 0
                property real panStartContentX: 0
                property real panStartFingerX: 0
                property real panStartContentY: 0
                property bool panLanes: false
                property real panStartFingerY: 0
                property var frameBackup: []
                property int frameLast: -1
                property bool frameErasing: false
                property bool touchInput: false
                // 指の長押しは Shift と同じに扱う。
                property bool held: false
                property int pendingUnit: -1
                property var selectionBefore: ({index: -1, indices: []})
                property var panSamples: []
                readonly property real edgeSpeed: pressed && (activeKind === "timing" || activeKind === "frame"
                        || activeKind === "note" && !!root.gesture && root.gesture.lock !== "pitch")
                        ? PhonemeGestures.edgeScrollSpeed(lastViewX, timelineViewport.width, root.autoScrollEdge) : 0
                cursorShape: dragCursor !== 0 ? dragCursor : root.timelineCursor
                hoverEnabled: true

                function effectiveModifiers(mouse) {
                    return mouse.modifiers | (held ? Qt.ShiftModifier : 0);
                }

                // ドラッグ中に表示が動いたら、止まっているポインターの位置でドラッグを計算し直す。
                function followPointer() {
                    if (!pressed)
                        return;
                    if (activeKind === "note" || activeKind === "timing") {
                        lastPX = timelineViewport.contentX + lastViewX;
                        root.previewDrag(lastPX, lastPY, lastModifiers);
                    } else if (activeKind === "frame") {
                        lastPX = timelineViewport.contentX + lastViewX;
                        frameLast = frameErasing ? root.eraseFrameTo(lastPX, frameLast)
                                                 : root.paintFrameTo(lastPX, lastPY, frameLast, lastModifiers);
                    }
                }

                onPressed: mouse => {
                    root.forceActiveFocus();
                    flickTimer.stop();
                    doublePending = seekTimer.running;
                    seekTimer.stop();
                    touchInput = mouse.source !== Qt.MouseEventNotSynthesized;
                    held = false;
                    pendingUnit = -1;
                    selectionBefore = {index: root.selectedUnitIndex, indices: root.selectedUnitIndices.slice()};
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
                    lastViewX = p.x - timelineViewport.contentX;
                    lastModifiers = mouse.modifiers;
                    pressMoved = false;
                    pendingKind = "";
                    pendingSelect = -1;
                    frameLast = -1;
                    const frameTool = root.frameToolAt(p.y, mouse.modifiers);
                    if (frameTool) {
                        const target = root.frameAtTime(root.xToTime(p.x) - root.leadingMargin);
                        if (frameTool === "pen" && !root.frameHasPronunciation(target))
                            return;
                        pendingKind = "frame";
                        frameErasing = frameTool === "erase";
                        pressMoved = true;
                        frameBackup = root.manualFrames.slice();
                        root.frameWorkBuffer = PhonemeData.paddedFrameManual(root);
                        dragCursor = frameErasing ? Qt.CrossCursor : Qt.SizeVerCursor;
                        if (frameErasing)
                            frameLast = root.eraseFrameTo(p.x, -1);
                        else
                            frameLast = root.paintFrameTo(p.x, p.y, -1, mouse.modifiers);
                        return;
                    }
                    root.updateTimelineHover(p.x, p.y, mouse.modifiers);
                    const b = root.boundaryHit(p.x, touchInput);
                    const n = root.noteHit(p.x, p.y, touchInput);
                    if (b >= 0 && (!n || Math.abs(p.x - root.timeToX(root.boundaryTime(b)))
                                   <= (touchInput ? root.touchSlop / 2 : 4))) {
                        root.selectedBoundary = b;
                        const ui = root.unitIndexForPosition(Math.min(b, root.morae.length - 1));
                        if (ui >= 0)
                            root.selectedUnitIndex = ui;
                        pendingKind = "boundary";
                        pendingPos = b;
                    } else if (n) {
                        // 選んだノートを押したときは、まとめて動かせるよう選択を残す。動かさずに離したら、クリックとして選び直す。
                        const shift = (mouse.modifiers & Qt.ShiftModifier) !== 0;
                        if (root.selectedUnitIndices.indexOf(n.unit) >= 0
                                && (shift || root.selectedUnitIndices.length > 1)) {
                            if (!shift)
                                root.selectedUnitIndex = n.unit;
                            pendingSelect = n.unit;
                            pendingSelectModifiers = mouse.modifiers;
                        } else {
                            root.selectUnitWithModifiers(n.unit, mouse.modifiers);
                        }
                        root.selectedBoundary = n.pos;
                        pendingKind = "note";
                        pendingPos = n.pos;
                        pendingUnit = n.unit;
                        pendingEdge = n.edge;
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
                        panLanes = p.y >= root.lanesTop;
                        panStartContentY = panLanes ? root.lanesScrollY : root.rollScrollY;
                        panStartFingerY = finger.y;
                        panSamples = [{t: Date.now(), x: finger.x, y: finger.y}];
                    }
                }
                onPressAndHold: {
                    if (!touchInput || pressMoved || activeKind !== ""
                            || (pendingKind !== "note" && pendingKind !== "boundary"))
                        return;
                    held = true;
                    pendingSelect = -1;
                    if (pendingKind === "note") {
                        root.selectedUnitIndices = selectionBefore.indices;
                        root.selectedUnitIndex = selectionBefore.index;
                        root.selectUnitWithModifiers(pendingUnit, Qt.ShiftModifier);
                    }
                }
                onPositionChanged: mouse => {
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    const modifiers = effectiveModifiers(mouse);
                    lastPX = p.x;
                    lastPY = p.y;
                    lastViewX = p.x - timelineViewport.contentX;
                    lastModifiers = modifiers;
                    if (!pressed) {
                        root.updateTimelineHover(p.x, p.y, modifiers);
                        return;
                    }
                    if (activeKind === "expr") {
                        root.previewUnitValueDrag(p.x, p.y, modifiers);
                        return;
                    }
                    if (activeKind === "timing" || activeKind === "note") {
                        root.previewDrag(p.x, p.y, modifiers);
                        return;
                    }
                    if (activeKind === "frame" || pendingKind === "frame") {
                        activeKind = "frame";
                        dragCursor = frameErasing ? Qt.CrossCursor : Qt.SizeVerCursor;
                        frameLast = frameErasing ? root.eraseFrameTo(p.x, frameLast)
                                                 : root.paintFrameTo(p.x, p.y, frameLast, modifiers);
                        return;
                    }
                    if (!!root.gesture || !!root.valueGesture)
                        return;
                    if (Math.max(Math.abs(p.x - pressCX), Math.abs(p.y - pressCY)) < (touchInput ? 8 : 3))
                        return;
                    pressMoved = true;
                    if (pendingKind === "expr") {
                        root.beginUnitValueDrag(pendingEU,
                                String(root.exprLanes[pendingEL].key), p.x, p.y);
                        activeKind = "expr";
                        dragCursor = Qt.SizeHorCursor;
                    } else if (pendingKind === "boundary") {
                        if (pendingPos >= root.morae.length)
                            root.beginDrag(pendingPos - 1, "duration", p.x, p.y, false);
                        else
                            root.beginDrag(pendingPos, "start", p.x, p.y,
                                    (modifiers & Qt.ShiftModifier) === 0);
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
                                    (modifiers & Qt.ShiftModifier) === 0,
                                    firstNote ? "pitch"
                                              : dy >= 2 * dx ? "pitch"
                                              : dx > 2 * dy ? "timing" : "both");
                            activeKind = "note";
                            dragCursor = firstNote ? Qt.SizeVerCursor : Qt.SizeAllCursor;
                        }
                    } else if (pendingKind === "background") {
                        const maximum = Math.max(0, timelineViewport.contentWidth - timelineViewport.width);
                        const finger = mapToItem(timelineViewport, mouse.x, mouse.y);
                        timelineViewport.contentX = Math.max(0, Math.min(maximum,
                                panStartContentX - (finger.x - panStartFingerX)));
                        const scrollY = panStartContentY - (finger.y - panStartFingerY);
                        if (panLanes)
                            root.setLanesScroll(scrollY);
                        else
                            root.setRollScroll(scrollY);
                        const now = Date.now();
                        panSamples = panSamples.filter(sample => now - sample.t <= 100)
                                .concat([{t: now, x: finger.x, y: finger.y}]);
                        activeKind = "background";
                        dragCursor = Qt.OpenHandCursor;
                    }
                    if (activeKind === "expr")
                        root.previewUnitValueDrag(p.x, p.y, modifiers);
                    else if (activeKind === "timing" || activeKind === "note")
                        root.previewDrag(p.x, p.y, modifiers);
                }
                onReleased: {
                    if (activeKind === "frame" || pendingKind === "frame") {
                        const sourceFrames = root.frameWorkBuffer || root.manualFrames;
                        const trimmed = root.trimmedFrames(sourceFrames);
                        root.frameWorkBuffer = null;
                        root.manualFrames = trimmed;
                        if (JSON.stringify(trimmed) !== JSON.stringify(root.trimmedFrames(frameBackup)))
                            root.framesEdited(trimmed);
                        activeKind = "";
                        pendingKind = "";
                        dragCursor = 0;
                        pressMoved = false;
                        frameLast = -1;
                        root.hudText = "";
                        root.updateTimelineHover(lastPX, lastPY, 0);
                        root.repaintCurve();
                        return;
                    }
                    if (activeKind === "expr")
                        root.finishUnitValueDrag(true);
                    else if (activeKind === "note")
                        root.finishNoteDrag(false);
                    else if (activeKind === "timing")
                        root.finishDrag(false);
                    else if (activeKind === "background" && touchInput)
                        flickTimer.fling(panSamples, panLanes);
                    panSamples = [];
                    activeKind = "";
                    dragCursor = 0;
                    if (!pressMoved && pendingSelect >= 0)
                        root.selectUnitWithModifiers(pendingSelect, pendingSelectModifiers);
                    pendingSelect = -1;
                    if (!pressMoved && !doublePending && !held) {
                        pendingSeekX = lastPX;
                        seekTimer.restart();
                    }
                    pressMoved = false;
                    held = false;
                    root.updateTimelineHover(lastPX, lastPY, 0);
                }
                onCanceled: {
                    held = false;
                    panSamples = [];
                    if (activeKind === "frame" || pendingKind === "frame") {
                        root.frameWorkBuffer = null;
                        root.manualFrames = frameBackup.slice();
                        activeKind = "";
                        pendingKind = "";
                        dragCursor = 0;
                        pressMoved = false;
                        frameLast = -1;
                        root.hudText = "";
                        root.repaintCurve();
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
                    pendingSelect = -1;
                }
                onDoubleClicked: mouse => {
                    seekTimer.stop();
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    if (root.frameToolAt(p.y, mouse.modifiers)) {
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
                        root.repaintTimeline();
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

            Timer {
                id: edgeScrollTimer
                interval: 16
                repeat: true
                running: timelineMouse.edgeSpeed !== 0
                onTriggered: {
                    const next = Math.max(0, Math.min(root.horizontalMaximum,
                            timelineViewport.contentX + timelineMouse.edgeSpeed));
                    if (next !== timelineViewport.contentX)
                        timelineViewport.contentX = next;
                }
            }

            Timer {
                id: flickTimer
                interval: 16
                repeat: true
                property real vx: 0
                property real vy: 0
                property bool lanes: false

                function fling(samples, inLanes) {
                    const velocity = PhonemeGestures.releaseVelocity(samples, Date.now());
                    if (Math.abs(velocity.x) < 0.1 && Math.abs(velocity.y) < 0.1)
                        return;
                    vx = velocity.x;
                    vy = velocity.y;
                    lanes = inLanes;
                    restart();
                }

                onTriggered: {
                    const x = Math.max(0, Math.min(root.horizontalMaximum, timelineViewport.contentX - vx * interval));
                    if (x === timelineViewport.contentX)
                        vx = 0;
                    else
                        timelineViewport.contentX = x;
                    const before = lanes ? root.lanesScrollY : root.rollScrollY;
                    if (lanes)
                        root.setLanesScroll(before - vy * interval);
                    else
                        root.setRollScroll(before - vy * interval);
                    if ((lanes ? root.lanesScrollY : root.rollScrollY) === before)
                        vy = 0;
                    vx *= 0.94;
                    vy *= 0.94;
                    if (Math.abs(vx) < 0.02 && Math.abs(vy) < 0.02)
                        stop();
                }
            }

            DragHud {
                parent: timelineViewport.contentItem
                x: Math.max(4, Math.min(parent.width - width - 4, root.hudX + 14))
                y: Math.max(4, Math.min(parent.height - height - 4, root.hudY - 30))
                hudText: root.hudText
                z: 10
            }
            }

            Rectangle {
                id: timeRuler
                objectName: "timeRuler"
                x: root.frameInset
                y: root.frameInset
                width: Math.max(0, waveformFrame.width - root.frameInset * 2)
                height: root.rulerHeight
                color: Theme.view

                Canvas {
                    id: rulerCanvas
                    x: root.keyboardWidth
                    width: timelineViewport.width
                    height: parent.height

                    onPaint: {
                        const ctx = getContext("2d");
                        PhonemePainter.paintRuler(ctx, root, timelineViewport, Theme, width, height);
                    }

                    onWidthChanged: requestPaint()
                }

                MouseArea {
                    objectName: "timeRulerMouse"
                    x: rulerCanvas.x
                    width: rulerCanvas.width
                    height: parent.height
                    onPressed: mouse => seekAt(mouse.x)
                    onPositionChanged: mouse => {
                        if (pressed)
                            seekAt(mouse.x);
                    }

                    function seekAt(x) {
                        root.seekRequested(root.xToTime(timelineViewport.contentX + x));
                    }
                }
            }

            Rectangle {
                objectName: "rulerShadow"
                x: timeRuler.x
                y: timeRuler.y + timeRuler.height
                z: 2
                width: timeRuler.width
                height: root.lanesShadowSize
                gradient: Gradient {
                    GradientStop { position: 0; color: Qt.rgba(Theme.shadow.r, Theme.shadow.g, Theme.shadow.b, 0.3) }
                    GradientStop { position: 1; color: "transparent" }
                }
            }

            Item {
                objectName: "playbackCursor"
                x: root.frameInset + root.keyboardWidth + root.timeToX(root.playbackMs) - timelineViewport.contentX
                y: root.frameInset
                height: root.rulerHeight + timelineViewport.height
                visible: root.playbackMs >= 0 && root.playbackMs <= root.timelineDuration
                         && x >= root.frameInset + root.keyboardWidth && x <= waveformFrame.width - root.frameInset
                z: 3

                Rectangle {
                    x: -1
                    width: 2
                    height: parent.height
                    color: root.accentLineColor
                }
                Canvas {
                    id: cursorTip
                    x: -5
                    width: 10
                    height: 8
                    onPaint: {
                        PhonemePainter.paintCursorTip(getContext("2d"), root);
                    }
                    Connections {
                        target: root
                        function onAccentLineColorChanged() { cursorTip.requestPaint(); }
                    }
                }
            }
            // Windows の Qt は Alt + ホイールを横の回転として渡すので、横向きでも受ける。
            WheelHandler {
                acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                orientation: Qt.Horizontal
                onWheel: event => {
                    if (event.angleDelta.y === 0 && event.pixelDelta.y === 0)
                        timelineWheel.handle(event);
                }
            }
            WheelHandler {
                id: timelineWheel
                acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                onWheel: event => handle(event)
                function handle(event) {
                    event.accepted = true;
                    flickTimer.stop();
                    if (root.altWheelZoom(event, Math.max(0, event.y - root.frameInset - root.rulerHeight)))
                        return;
                    const delta = event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x;
                    // タッチパッドの横の操作は、Shift なしでも左右に動かす。
                    const sideways = Math.abs(event.angleDelta.x) > Math.abs(event.angleDelta.y);
                    // ノートをつかんでいる間の Shift は半音ずつ動かすためのキーなので、ホイールはピアノロールを縦に動かす。
                    const holdingNote = !!root.gesture && root.gesture.mode === "note";
                    if (holdingNote && (event.modifiers & Qt.ShiftModifier) !== 0
                            && (event.modifiers & (Qt.ControlModifier | Qt.AltModifier)) === 0) {
                        root.scrollTimelineVertically(delta);
                    } else if ((event.modifiers & Qt.ControlModifier) !== 0) {
                        const anchor = waveformFrame.mapToItem(timelineViewport, event.x, event.y).x;
                        if (delta !== 0)
                            root.zoomAt(Math.pow(root.msPerZoomStep, delta / 120),
                                    Math.max(0, Math.min(timelineViewport.width, anchor)));
                    } else if ((event.modifiers & Qt.ShiftModifier) === 0 && !sideways) {
                        root.scrollTimelineVertically(delta, event.y - root.frameInset - root.rulerHeight);
                    } else {
                        const maximum = Math.max(0, timelineViewport.contentWidth - timelineViewport.width);
                        if (event.pixelDelta && (event.pixelDelta.x !== 0 || event.pixelDelta.y !== 0)) {
                            const pd = event.pixelDelta.x !== 0 ? event.pixelDelta.x : event.pixelDelta.y;
                            timelineScrollAnimation.stop();
                            timelineViewport.contentX = Math.max(0, Math.min(maximum, timelineViewport.contentX - pd));
                        } else {
                            const base = timelineScrollAnimation.running
                                    ? timelineScrollAnimation.to : timelineViewport.contentX;
                            const next = Math.max(0, Math.min(maximum, base - delta));
                            timelineScrollAnimation.stop();
                            timelineScrollAnimation.from = timelineViewport.contentX;
                            timelineScrollAnimation.to = next;
                            timelineScrollAnimation.restart();
                        }
                    }
                }
            }

            PinchHandler {
                id: timelinePinch
                objectName: "timelinePinch"
                target: null
                property var fingers: ({})
                property var startSpan: null
                property bool keyboard: false
                property bool lanes: false
                property real startZoom: 1
                property real startRowHeight: 0
                property real startTime: 0
                property real startMidi: 0
                property real startY: 0
                property real startScrollY: 0

                function viewPoint() {
                    return timelineViewport.mapFromItem(null, centroid.scenePosition);
                }

                function scales() {
                    if (startSpan)
                        return EditorCommon.pinchAxisScales(startSpan, activeScale, activeRotation, Theme.touchTarget);
                    return keyboard ? {x: 1, y: activeScale} : {x: activeScale, y: 1};
                }

                function follow() {
                    if (!active)
                        return;
                    const point = viewPoint();
                    const scale = scales();
                    if (keyboard) {
                        root.setRowHeightAt(startRowHeight * scale.y, point.y);
                        return;
                    }
                    root.zoomFactor = EditorCommon.clamp(startZoom * scale.x, root.minimumZoom, root.maximumZoom);
                    timelineViewport.contentX = EditorCommon.clamp(root.timeToX(startTime) - point.x,
                                                                   0, root.horizontalMaximum);
                    if (lanes)
                        root.setLanesScroll(startScrollY - (point.y - startY));
                    else
                        root.setRowHeightAt(startRowHeight * scale.y, point.y, startMidi);
                }

                onActiveChanged: {
                    if (!active)
                        return;
                    flickTimer.stop();
                    timelineScrollAnimation.stop();
                    rollScrollAnimation.stop();
                    lanesScrollAnimation.stop();
                    const point = viewPoint();
                    keyboard = point.x < 0 && point.y < root.rollHeight;
                    lanes = point.y >= root.lanesTop;
                    startSpan = EditorCommon.fingerSpan(fingers);
                    startZoom = root.zoomFactor;
                    startRowHeight = root.rowHeight;
                    startTime = root.xToTime(timelineViewport.contentX + point.x);
                    startMidi = root.yToMidi(point.y);
                    startY = point.y;
                    startScrollY = root.lanesScrollY;
                }
                onGrabChanged: (transition, point) => {
                    if (transition === PointerDevice.GrabExclusive)
                        fingers[point.id] = {x: point.scenePosition.x, y: point.scenePosition.y};
                    else if (transition === PointerDevice.UngrabExclusive
                             || transition === PointerDevice.CancelGrabExclusive)
                        delete fingers[point.id];
                }
                onCentroidChanged: follow()
                onScaleChanged: follow()
                onRotationChanged: follow()
            }

            NumberAnimation {
                id: timelineScrollAnimation
                target: timelineViewport
                property: "contentX"
                duration: Theme.scrollAnimationDuration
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

            PhonemeDetailsPanel {
                id: detailsContent
                editor: root
                x: Theme.spacing
                y: Theme.spacing
                width: Math.max(0, detailsPanel.availableWidth - Theme.spacing * 2)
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
            root.nudgeSelectedNotePitch(shift ? 0 : 1, shift ? root.keyboardStepCents : 0);
            event.accepted = true;
            return;
        case Qt.Key_Down:
            root.nudgeSelectedNotePitch(shift ? 0 : -1, shift ? -root.keyboardStepCents : 0);
            event.accepted = true;
            return;
        case Qt.Key_Delete:
        case Qt.Key_Backspace:
            root.resetSelectedNotePitch();
            event.accepted = true;
            return;
        }
    }

    onVisibleChanged: {
        if (visible)
            root.repaintTimeline();
    }
    onZoomFactorChanged: {
        timelineMouse.followPointer();
        root.repaintHorizontal();
    }
    onPixelsPerMsChanged: root.repaintHorizontal()
    onWaveformMinChanged: root.repaintWaveformOnly()
    onWaveformMaxChanged: root.repaintWaveformOnly()
    onLeadingMarginChanged: root.repaintHorizontal()
    onWaveformDurationChanged: root.repaintWaveformOnly()
    onMoraPositionsChanged: {
        root.repaintHorizontal();
        scheduleSelectedFieldRefresh();
    }
    onMoraDurationsChanged: scheduleSelectedFieldRefresh()
    onSelectedUnitIndexChanged: {
        if ((root.selectedUnitIndices || []).indexOf(root.selectedUnitIndex) < 0)
            root.selectedUnitIndices = root.selectedUnitIndex >= 0 ? [root.selectedUnitIndex] : [];
        root.repaintCurve();
        root.repaintLanesOnly();
        scheduleSelectedFieldRefresh();
    }
    onSelectedUnitIndicesChanged: {
        root.repaintCurve();
        root.repaintLanesOnly();
    }
    onSelectedBoundaryChanged: root.repaintBoundary()
    onOverridesChanged: {
        scheduleSelectedFieldRefresh();
        root.repaintLanesOnly();
        root.repaintCurve();
    }
    onManualFramesChanged: root.repaintCurve()
    onFrameMsChanged: root.repaintCurve()
    onBaseFlagEntriesChanged: root.repaintLanesOnly()
    onFlagDescriptorsChanged: root.repaintLanes()
    Connections {
        target: Theme
        function onDarkChanged() { root.repaintTimeline(); }
    }
    Connections {
        target: root.timingEditor
        function onPointsChanged() { root.repaintCurve(); }
    }
    onUnitsChanged: {
        if (!!root.gesture && !root.gestureModelMatches()) {
            root.restoreDrag();
            root.gesture = null;
            root.gestureLayout = {positions: [], durations: []};
            root.hudText = "";
        }
        if (!!root.valueGesture && root.units.length !== root.valueGesture.unitCount) {
            root.valueGesture = null;
            root.previewUnit = null;
            root.hudText = "";
        }
        ensureUnitSelection();
        root.repaintTimeline();
        scheduleSelectedFieldRefresh();
        if (!root.gesture)
            Qt.callLater(root.centerRollOnNotes, false);
    }
    onWidthChanged: root.repaintHorizontal()
    onAutoFramesChanged: root.repaintCurve()
    // 基準の音程の平均（MIDIノート番号）。基準が変わったら、その分だけ表示を動かしてノートを同じ位置に保つ。
    function baseCenterMidi() {
        const values = root.pitchBase && root.pitchBase.hz ? root.pitchBase.hz : [];
        let sum = 0;
        let count = 0;
        for (const value of values) {
            const hz = Number(value);
            if (hz > 0) {
                sum += Math.log2(hz / 440);
                ++count;
            }
        }
        return count ? 69 + 12 * sum / count : root.fallbackBaseMidi;
    }
    property real lastBaseCenterMidi: NaN
    function followBaseCenter() {
        const next = root.baseCenterMidi();
        if (isFinite(root.lastBaseCenterMidi) && next !== root.lastBaseCenterMidi) {
            rollScrollAnimation.stop();
            root.setRollScroll(root.rollScrollY - (next - root.lastBaseCenterMidi) * root.rowHeight);
        }
        root.lastBaseCenterMidi = next;
    }
    onFallbackBaseMidiChanged: {
        root.followBaseCenter();
        root.repaintTimeline();
    }
    onPitchBaseChanged: {
        root.followBaseCenter();
        root.repaintTimeline();
        Qt.callLater(root.centerRollOnNotes, false);
    }
    onTargetKeyChanged: Qt.callLater(root.centerRollOnNotes, true)
    // 高さが変わっても、見ている音程の中心を動かさない。
    property int lastRollHeight: 0
    onRollHeightChanged: {
        const previous = root.lastRollHeight;
        root.lastRollHeight = root.rollHeight;
        rollScrollAnimation.stop();
        root.setRollScroll(previous > 0 ? root.rollScrollY + (previous - root.rollHeight) / 2 : root.rollScrollY);
        rollScrollBar.syncFromRoll();
        root.repaintTimeline();
    }
    onRollScrollYChanged: {
        rollScrollBar.syncFromRoll();
        timelineMouse.followPointer();
        root.repaintRoll();
    }
    onRowHeightChanged: {
        rollScrollBar.syncFromRoll();
        timelineMouse.followPointer();
        root.repaintRoll();
    }
    onLanesScrollMaximumChanged: {
        root.setLanesScroll(root.lanesScrollY);
        timelineVerticalScrollBar.syncFromLanes();
    }
    onLanesScrollYChanged: {
        timelineVerticalScrollBar.syncFromLanes();
        root.repaintLanes();
    }
    Component.onCompleted: {
        root.lastRollHeight = root.rollHeight;
        root.lastBaseCenterMidi = root.baseCenterMidi();
        Qt.callLater(root.centerRollOnNotes, true);
    }
}




