pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0
import "../controls"
import "../EditorValues.js" as EditorValues
import "../FlagUtils.js" as FlagUtils
import "../UnitOverrides.js" as UnitOverrides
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
    property bool hoveredEdgeFollowing: false
    property int hoveredUnit: -1
    property int timelineCursor: Qt.PointingHandCursor
    // 合成で使った音程の基準（{start_ms, frame_ms, hz}）。0 cent がこの音程になる。
    property var pitchBase: null
    property real fallbackBaseMidi: 57
    readonly property int lowestMidi: 0
    readonly property int highestMidi: 131
    readonly property int defaultRowHeight: 20
    property int rowHeight: defaultRowHeight
    readonly property int minimumRowHeight: 8
    readonly property int maximumRowHeight: 64
    readonly property real keyboardWidth: 48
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
            Math.round(timelineViewport.height - lanesSplitHandle.height - root.minimumRowHeight * 2))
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
    readonly property real horizontalMaximum: Math.max(0, timelineViewport.contentWidth - timelineViewport.width)
    readonly property real horizontalVisibleRatio: timelineViewport.contentWidth > 0
            ? Math.min(1, timelineViewport.width / timelineViewport.contentWidth) : 1
    readonly property real horizontalPosition: horizontalMaximum > 0
            ? timelineViewport.contentX / horizontalMaximum : 0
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
    readonly property real contentDuration: Math.max(1000, root.waveformDuration,
            root.leadingMargin + (root.timingEditor ? root.timingEditor.totalDuration() : 0) + 200)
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
        const base = root.pitchBase;
        const values = base && base.hz ? base.hz : [];
        const step = base ? Number(base.frame_ms) : 0;
        if (!values.length || !(step > 0))
            return root.fallbackBaseMidi;
        const position = Math.max(0, Math.min(values.length - 1, (timeMs - Number(base.start_ms || 0)) / step));
        const left = Math.floor(position);
        const right = Math.min(values.length - 1, left + 1);
        const a = Number(values[left]);
        const b = Number(values[right]);
        const hz = a > 0 && b > 0 ? Math.exp(Math.log(a) + (Math.log(b) - Math.log(a)) * (position - left))
                                  : (a > 0 ? a : b);
        return hz > 0 ? 69 + 12 * Math.log(hz / 440) / Math.LN2 : root.fallbackBaseMidi;
    }

    function midiToY(midi) {
        return root.midiToContentY(midi) - root.rollScrollY;
    }

    // 縦のスクロールを含めない y。
    function midiToContentY(midi) {
        return (root.highestMidi + 0.5 - midi) * root.rowHeight;
    }

    function yToMidi(y) {
        return root.highestMidi + 0.5 - (y + root.rollScrollY) / root.rowHeight;
    }

    function centsToY(timeMs, cents) {
        return root.midiToY(root.baseMidiAt(timeMs) + cents / 100);
    }

    function yToCents(timeMs, y) {
        return (root.yToMidi(y) - root.baseMidiAt(timeMs)) * 100;
    }

    function snapMidi(midi, enabled) {
        if (!enabled || !root.snapEnabled)
            return midi;
        const nearest = Math.round(midi);
        return Math.abs(midi - nearest) <= root.pitchSnapRadius ? nearest : midi;
    }

    function toneName(midi) {
        const nearest = Math.round(midi);
        const name = root.toneNames[((nearest % 12) + 12) % 12] + (Math.floor(nearest / 12) - 1);
        const cents = Math.round((midi - nearest) * 100);
        return cents === 0 ? name : name + " " + (cents > 0 ? "+" : "") + cents + "c";
    }

    function noteCenterTime(position) {
        return root.moraStartAt(position, 0) + root.moraDurationAt(position, 1) / 2;
    }

    function noteMidi(position) {
        if (!root.timingEditor)
            return root.fallbackBaseMidi;
        const time = root.noteCenterTime(position);
        return root.baseMidiAt(time) + (root.timingEditor.pitchAt(position) + root.unitPitchCentsAtTime(time)) / 100;
    }

    function noteY(position) {
        return root.midiToY(root.noteMidi(position));
    }

    // ノートの矩形。ノートごとの式で求めると、ドラッグで1回動かすたびに全部のノートが同じ計算を何度も繰り返すので、ここで一度に求める。
    readonly property var noteGeometry: {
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
            const center = root.midiToContentY(root.noteMidi(Number(unit.position)));
            result[index] = {x: left, y: Math.round(center - height / 2),
                             width: Math.max(2, right - left - 1), height: height};
        }
        return result;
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
        const midi = root.yToMidi(y);
        let next = Math.round(root.rowHeight * Math.pow(1.15, steps));
        if (next === root.rowHeight)
            next = root.rowHeight + (steps > 0 ? 1 : -1);
        next = Math.max(root.minimumRowHeight, Math.min(root.maximumRowHeight, next));
        if (next === root.rowHeight)
            return;
        rollScrollAnimation.stop();
        root.rowHeight = next;
        root.setRollScroll((root.highestMidi + 0.5 - midi) * next - y);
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
        waveformCanvas.requestPaint();
        curveCanvas.requestPaint();
        lanesCanvas.requestPaint();
        keyboardCanvas.requestPaint();
        rulerCanvas.requestPaint();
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

    // ペンと消しゴムはピアノロールの上でだけ使い、下のパラメーターは道具によらず操作できる。
    function frameToolAt(y, modifiers) {
        if (y > root.rollHeight)
            return "";
        if (root.frameEraseMode)
            return "erase";
        return root.framePaintRequested(modifiers) ? "pen" : "";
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

    // fromMs 間隔のフレームを、同じ時刻の toMs 間隔のフレームに並べ直す。描いていない所（0）と描いた所の境目をぼかさないよう、近いフレームの値をそのまま使う。
    function framesAtStep(values, fromMs, toMs) {
        const frames = values || [];
        if (!(fromMs > 0) || !(toMs > 0) || fromMs === toMs || !frames.length)
            return root.trimmedFrames(Array.from(frames, value => Number(value) || 0));
        const count = Math.floor((frames.length - 1) * fromMs / toMs) + 1;
        const result = new Array(count);
        for (let index = 0; index < count; ++index) {
            const source = Math.min(frames.length - 1, Math.round(index * toMs / fromMs));
            result[index] = Number(frames[source]) || 0;
        }
        return root.trimmedFrames(result);
    }

    // 合成と同じく、自動の曲線の終わりより後ろは最後の値を保つ。
    function frameAutoAt(index) {
        const frames = root.autoFrames;
        const value = frames.length ? Number(frames[Math.max(0, Math.min(index, frames.length - 1))]) : 0;
        return Number.isFinite(value) ? value : 0;
    }

    function frameManualAt(index) {
        const value = index < root.manualFrames.length ? Number(root.manualFrames[index]) : 0;
        return Number.isFinite(value) ? value : 0;
    }

    // layout は {points, positions, durations}。moraStartAt と moraDurationAt と同じ規則で区間を決める。
    function noteSpanFor(layout, unit) {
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

    function pitchAnchorsFor(layout) {
        const anchors = [];
        for (const unit of root.units || []) {
            if (!unit || String(unit.role) !== "mora")
                continue;
            const span = root.noteSpanFor(layout, unit);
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

    function currentPitchLayout() {
        const dragging = !!root.gesture;
        const layout = root.gestureLayout;
        return {
            points: root.timingEditor ? root.timingEditor.points : [],
            positions: dragging && layout.positions.length ? layout.positions : root.moraPositions,
            durations: dragging && layout.durations.length ? layout.durations : root.moraDurations
        };
    }

    // 描いた線（0 でないフレーム）は、ノートを動かしても描いた高さに残す。音程を変えたノートの区間の線だけ、その差を足す。
    function framesFollowingNotes(frames, before, after) {
        const values = (frames || []).map(value => Number(value) || 0);
        if (!values.some(value => value !== 0))
            return values;
        const anchorsBefore = root.pitchAnchorsFor(before);
        const anchorsAfter = root.pitchAnchorsFor(after);
        const moved = [];
        for (const unit of root.units || []) {
            if (!unit || String(unit.role) !== "mora")
                continue;
            const position = Number(unit.position);
            const cents = (Number(after.points[position]) || 0) - (Number(before.points[position]) || 0);
            if (cents !== 0) {
                const span = root.noteSpanFor(after, unit);
                moved.push({start: span.start, end: span.end, cents: cents});
            }
        }
        const step = root.frameStepMs();
        for (let index = 0; index < values.length; ++index) {
            if (values[index] === 0)
                continue;
            const time = index * step;
            const span = moved.find(item => time >= item.start && time < item.end);
            values[index] = Math.round((values[index] + (span ? span.cents : 0)
                    - root.centsBetweenAnchors(anchorsAfter, time)
                    + root.centsBetweenAnchors(anchorsBefore, time)) * 10) / 10;
        }
        return values;
    }

    // フレームごとに全モーラを走査しないよう、モーラの中心と音高、区間とピッチ係数を入力が変わったときに一度だけ並べる。
    readonly property var moraPitchAnchors: root.timingEditor ? root.pitchAnchorsFor(root.currentPitchLayout()) : []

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
        return root.centsBetweenAnchors(root.moraPitchAnchors, root.frameTimeMs(frame));
    }

    function unitPitchCentsAtFrame(frame) {
        return root.unitPitchCentsAtTime(root.frameTimeMs(frame));
    }

    function unitPitchCentsAtTime(time) {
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

    function frameAtTime(timeMs) {
        const target = Math.round(timeMs / root.frameStepMs());
        return Math.max(0, Math.min(root.frameDisplayCount - 1, target));
    }

    // フレームが入る発音の区間の番号。発音のない所は -1。
    function pronunciationSpanAt(index) {
        if (index < 0 || index >= root.frameDisplayCount)
            return -1;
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
        return low > 0 && time <= spans[low - 1].end ? low - 1 : -1;
    }

    function frameHasPronunciation(index) {
        return root.pronunciationSpanAt(index) >= 0;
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
        root.repaintTimeline();
    }

    function paintFrameTo(x, y, fromFrame, modifiers) {
        const target = root.frameAtTime(root.xToTime(x) - root.leadingMargin);
        if (!root.frameHasPronunciation(target)) {
            root.hudText = "";
            return -1;
        }
        // Shift では、ノートと同じく半音の線の上に描く。
        const semitone = ((modifiers || 0) & Qt.ShiftModifier) !== 0 ? Math.round(root.yToMidi(y)) : NaN;
        const desiredAt = index => Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                Number.isNaN(semitone) ? root.yToCents(root.frameTimeMs(target), y)
                                       : (semitone - root.baseMidiAt(root.frameTimeMs(index))) * 100));
        const values = root.paddedFrameManual();
        const lo = Math.max(0, fromFrame < 0 ? target : Math.min(fromFrame, target));
        const hi = Math.min(root.frameDisplayCount - 1,
                fromFrame < 0 ? target : Math.max(fromFrame, target));
        for (let index = lo; index <= hi; ++index) {
            if (root.frameHasPronunciation(index))
                values[index] = Math.round((desiredAt(index) - root.frameAutoAt(index)
                        - root.moraPitchCentsAtFrame(index) - root.unitPitchCentsAtFrame(index)) * 10) / 10;
        }
        root.manualFrames = values;
        root.updateHud(x, y, root.toneName(root.baseMidiAt(root.frameTimeMs(target))
                + root.frameTotalAt(target) / 100));
        root.repaintTimeline();
        return target;
    }

    function eraseFrameTo(x, fromFrame) {
        const target = root.frameAtTime(root.xToTime(x) - root.leadingMargin);
        const values = root.paddedFrameManual();
        const lo = fromFrame < 0 ? target : Math.min(fromFrame, target);
        const hi = fromFrame < 0 ? target : Math.max(fromFrame, target);
        for (let index = lo; index <= hi; ++index)
            values[index] = 0;
        root.manualFrames = values;
        root.repaintTimeline();
        return target;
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
        root.repaintTimeline();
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

    function updateHud(canvasX, canvasY, text) {
        root.hudText = text;
        root.hudX = canvasX;
        root.hudY = canvasY;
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
        root.updateHud(x, y, root.paramLabel(vg.key) + "  "
                + root.formatParamValue(vg.key, value)
                + (root.isOtoKey(vg.key) ? " ms" : ""));
        root.repaintTimeline();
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
        root.repaintTimeline();
    }

    function syncEdgeModifiers(mods) {
        const shift = (mods & Qt.ShiftModifier) !== 0;
        if (shift !== root.hoveredEdgeFollowing) {
            root.hoveredEdgeFollowing = shift;
            root.repaintTimeline();
        }
    }

    function setShiftPreview(down) {
        if (!!root.gesture || !!root.valueGesture || root.hoveredBoundary < 0)
            return;
        root.hoveredEdgeFollowing = down;
        root.repaintTimeline();
    }

    function noteHit(canvasX, canvasY) {
        for (let i = 0; i < root.units.length; ++i) {
            const unit = root.units[i];
            if (!unit || unit.silent || String(unit.role || "") !== "mora")
                continue;
            const startX = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin);
            const endX = root.timeToX(root.unitNoteStart(unit) + root.leadingMargin
                    + Math.max(1, root.unitDuration(unit)));
            if (canvasX < startX || canvasX > endX || canvasY < 0 || canvasY > root.rollHeight)
                continue;
            if (Math.abs(canvasY - root.noteY(Number(unit.position))) > root.rowHeight / 2)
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
        if (canvasY < root.lanesTop || canvasY > root.lanesTop + root.lanesViewHeight)
            return null;
        for (let l = 0; l < root.exprLanes.length; ++l) {
            const laneTop = root.exprLaneY(l);
            if (canvasY < laneTop || canvasY > laneTop + root.exprLaneH - 2)
                continue;
            const key = String(root.exprLanes[l].key);
            for (let u = 0; u < root.units.length; ++u) {
                const unit = root.units[u];
                if (!root.exprLaneShowsUnit(key, unit))
                    continue;
                const start = root.unitNoteStart(unit) + root.leadingMargin;
                const x0 = root.timeToX(start);
                const x1 = root.timeToX(start + Math.max(1, root.unitDuration(unit)));
                if (canvasX >= x0 && canvasX <= x1)
                    return {u: u, l: l, key: key};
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
        const frameTool = root.frameToolAt(canvasY, mods);
        const b = root.boundaryHit(canvasX);
        const n = root.noteHit(canvasX, canvasY);
        root.hoveredUnit = n ? n.unit : -1;
        if (frameTool) {
            root.hoveredBoundary = -1;
            root.hoveredEdgeFollowing = false;
        } else if (b >= 0 && (!n || Math.abs(canvasX - lineX(b)) <= 4)) {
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
                const centerY = root.noteY(Number(unit.position));
                const half = mora ? root.rowHeight / 2 : root.rowHeight / 4;
                if (canvasX >= sx && canvasX <= ex && canvasY >= centerY - half && canvasY <= centerY + half
                        && canvasY <= root.rollHeight) {
                    root.hoveredUnit = i;
                    break;
                }
            }
        }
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
        if (root.hoveredBoundary !== prevBoundary
                || root.hoveredEdgeFollowing !== prevEdgeFollowing
                || root.hoveredExpr.u !== prevExprU
                || root.hoveredExpr.l !== prevExprL)
            root.repaintTimeline();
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
        return root.sidePadding + Number(value) / root.timelineDuration * root.zoomedWidth();
    }

    function xToTime(value) {
        return Math.max(0, Math.min(root.timelineDuration,
                                    (Number(value) - root.sidePadding) / Math.max(1, root.zoomedWidth()) * root.timelineDuration));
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

    function drawTimeGrid(ctx, left, width, top, height) {
        for (const time of root.timeGridTimes(left, width))
            ctx.fillRect(Math.round(root.timeToX(time)), top, 1, height);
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
        const layout = root.timingLayout();
        const positions = layout.positions;
        const durations = layout.durations;
        root.gestureDuration = root.contentDuration;
        root.gestureLayout = {positions: positions.slice(), durations: durations.slice()};
        const notes = mode === "note" ? root.notePositionsForEdit(position) : [position];
        const midis = {};
        for (const note of notes)
            midis[note] = root.noteMidi(note);
        root.gesture = {
            position: position, mode: mode, x: x, y: y, following: following,
            positions: positions,
            durations: durations,
            notes: notes,
            midis: midis,
            frames: root.manualFrames.slice(),
            drawn: root.manualFrames.some(value => Number(value) !== 0),
            points: root.timingEditor.points.slice(),
            start: root.timingEditor.positionAt(position),
            duration: root.timingEditor.durationAt(position),
            pitch: root.timingEditor.pitchAt(position),
            midi: root.noteMidi(position),
            // 押した所の時刻と音程。表示が動いても、ポインターの下の時刻と音程で動かす。
            anchorTime: root.xToTime(x),
            anchorMidi: root.yToMidi(y),
            moraCount: root.timingEditor.morae.length
        };
    }

    function timingLayout() {
        const positions = [];
        const durations = [];
        for (let index = 0; index < root.timingEditor.morae.length; ++index) {
            positions.push(Number(root.timingEditor.positionAt(index)));
            durations.push(Number(root.timingEditor.durationAt(index)));
        }
        return {points: root.timingEditor.points, positions: positions, durations: durations};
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
        const snap = (modifiers & Qt.AltModifier) === 0;
        const pointerTime = root.xToTime(x) - root.leadingMargin;
        // ドラッグ中は timingEditor を書き換えず、離したときに確定する。書き換えると、発話の原音の並びから作り直すことになる。
        if (g.mode === "start") {
            root.gestureLayout = root.timingEditor.timingWithPositionAt(g.position,
                    Math.max(0, root.snapTime(pointerTime, snap)), g.following);
        } else if (g.mode === "duration") {
            root.gestureLayout = root.timingEditor.timingWithDurationAt(g.position,
                    root.snapTime(pointerTime - g.start, snap));
        } else if (g.mode === "note") {
            // 位置、長さ、音程は1回ずつ書き換える。書き換えるたびに、ノートと線をすべて求め直すため。
            let positions = g.positions;
            let durations = g.durations;
            if (g.lock !== "pitch") {
                // 選んだノートは、間の休止も含めてまとめて動かす。
                const first = g.notes[0];
                const last = g.notes[g.notes.length - 1];
                const count = root.timingEditor.morae.length;
                const base = g.positions.slice();
                let delta = root.xToTime(x) - g.anchorTime;
                if (!Number.isFinite(delta))
                    delta = 0;
                if (snap)
                    delta = Math.round(delta / root.dragSnapMs) * root.dragSnapMs;
                const prevMin = first > 0
                        ? root.timingEditor.minimumDurationAt(first - 1) : 0;
                let lower = -base[first];
                if (first > 0)
                    lower = Math.max(lower, base[first - 1] + prevMin - base[first]);
                let upper = Number.POSITIVE_INFINITY;
                if (last + 1 < count) {
                    const nextMin = root.timingEditor.minimumDurationAt(last + 1);
                    const nextNext = last + 2 < count
                            ? base[last + 2] - nextMin : Number.POSITIVE_INFINITY;
                    upper = Math.min(upper, nextNext - base[last + 1]);
                }
                const clamped = Math.max(lower, Math.min(upper, delta));
                const moved = base.slice();
                for (let index = first; index <= Math.min(last + 1, count - 1); ++index)
                    moved[index] += clamped;
                positions = moved;
                durations = root.durationsForPositions(moved, g.durations);
            }
            // 音程は、動かした先の時刻の基準から求めるので、位置を先に書き換える。
            root.gestureLayout = {positions: positions.slice(), durations: durations.slice()};
            let values = g.points.slice();
            if (g.lock !== "timing") {
                const midi = g.midi + root.yToMidi(y) - g.anchorMidi;
                const shift = ((modifiers & Qt.ShiftModifier) !== 0 ? Math.round(midi)
                                                                    : root.snapMidi(midi, snap)) - g.midi;
                for (const note of g.notes)
                    values = root.pointsWithNoteMidi(note, g.midis[note] + shift, values);
            }
            root.timingEditor.points = values;
        }
        if (g.drawn) {
            root.manualFrames = root.framesFollowingNotes(g.frames,
                    {points: g.points, positions: g.positions, durations: g.durations},
                    {points: root.timingEditor.points, positions: root.gesturePositions, durations: root.gestureDurations});
        }
        if (g.mode === "note") {
            const centsText = root.toneName(root.noteMidi(g.position));
            if (g.lock === "pitch")
                root.updateHud(x, y, centsText);
            else if (g.lock === "timing")
                root.updateHud(x, y, Math.round(root.gesturePositions[g.position]) + " ms / "
                        + Math.round(root.gestureDurations[g.position]) + " ms");
            else
                root.updateHud(x, y, Math.round(root.gesturePositions[g.position]) + " ms / "
                        + Math.round(root.gestureDurations[g.position]) + " ms / " + centsText);
        } else if (g.mode === "start") {
            root.updateHud(x, y, root.translator.tr("main.pitch.position") + "  "
                    + Math.round(root.gesturePositions[g.position]) + " ms"
                    + (g.following ? "  (Shift)" : ""));
        } else if (g.mode === "duration") {
            root.updateHud(x, y, root.translator.tr("main.pitch.duration") + "  "
                    + Math.round(root.gestureDurations[g.position]) + " ms");
        }
        root.repaintTimeline();
    }

    function beginNoteDrag(position, x, y, following, lock) {
        if (!root.timingEditor)
            return;
        root.beginDrag(position, "note", x, y, following);
        if (!root.gesture)
            return;
        // 最初のモーラの頭は 0 に決まっているので、含むときは時間を動かさない。
        root.gesture.lock = root.gesture.notes[0] === 0 ? "pitch"
                : lock === "pitch" || lock === "timing" ? lock : "both";
    }

    function finishNoteDrag(cancel) {
        const g = root.gesture;
        if (!g || g.mode !== "note")
            return;
        const editor = root.timingEditor;
        // 線は、確定した音程と時間から Main で計算し直す。
        if (g.drawn)
            root.manualFrames = g.frames.slice();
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
        root.gestureLayout = {positions: [], durations: []};
        root.hudText = "";
        root.repaintTimeline();
    }

    function finishDrag(cancel) {
        const g = root.gesture;
        if (!g)
            return;
        const editor = root.timingEditor;
        const layout = root.gestureLayout;
        if (g.drawn)
            root.manualFrames = g.frames.slice();
        if (!cancel && (JSON.stringify(g.positions) !== JSON.stringify(layout.positions)
                        || JSON.stringify(g.durations) !== JSON.stringify(layout.durations))) {
            editor.moraPositions = layout.positions.slice();
            editor.moraDurations = layout.durations.slice();
            editor.timingEdited(editor.moraDurations.slice(), editor.moraPositions.slice());
        }
        root.gesture = null;
        root.gestureLayout = {positions: [], durations: []};
        root.hudText = "";
        root.repaintTimeline();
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

    function selectedPitchText() {
        const unit = root.selectedUnit;
        if (root.selectedUnitIndex < 0 || !unit || String(unit.role) !== "mora")
            return "";
        const semitones = Math.round(root.pitchSemitones(root.unitNumber(root.selectedUnitIndex, "pitch_factor", 1)) * 100) / 100;
        return (semitones === 0 ? 0 : semitones).toFixed(2);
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
        pitchFactorField.text = root.selectedPitchText();
        energyFactorField.text = enabled ? root.unitNumber(root.selectedUnitIndex, "energy_factor", 1).toFixed(3) : "";
        panSpin.value = enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "pan", 0)) : 0;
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
        height: root.lanesTop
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
                    ctx.reset();
                    ctx.clearRect(0, 0, width, height);

                    // 線は引かず、鍵の種類を塗りで分ける。鍵盤は下のパラメーターの後ろまで描く。
                    ctx.fillStyle = Theme.view;
                    ctx.fillRect(0, 0, width, height);

                    const first = Math.max(root.lowestMidi, Math.floor(root.yToMidi(height)) - 1);
                    const last = Math.min(root.highestMidi, Math.ceil(root.yToMidi(0)) + 1);
                    ctx.font = Theme.fontXSmall + "px sans-serif";
                    ctx.textAlign = "right";
                    ctx.textBaseline = "middle";

                    for (let midi = first; midi <= last; ++midi) {
                        const top = Math.round(root.midiToY(midi) - root.rowHeight / 2);
                        const h = root.rowHeight;
                        const pc = ((midi % 12) + 12) % 12;
                        const black = root.toneNames[pc].length > 1;
                        // 下のパラメーターの後ろでは、音名を書かずに塗りだけを見せる。
                        const labeled = top + h / 2 < root.rollHeight;
                        if (black) {
                            ctx.fillStyle = root.accentColor;
                            ctx.fillRect(0, top, width, h);
                            ctx.fillStyle = Theme.accentText;
                        } else {
                            ctx.fillStyle = Theme.whiteKeyText;
                        }
                        if (labeled)
                            ctx.fillText(root.toneName(midi), width - 5, top + h / 2 + 0.5);
                    }

                    ctx.fillStyle = Theme.view;
                    ctx.fillRect(0, root.lanesTop, width, height - root.lanesTop);

                    ctx.save();
                    ctx.beginPath();
                    ctx.rect(0, root.lanesTop, width, root.lanesViewHeight);
                    ctx.clip();
                    ctx.font = Theme.fontXSmall + "px sans-serif";
                    ctx.textAlign = "right";
                    ctx.textBaseline = "middle";
                    for (let lane = 0; lane < root.exprLanes.length; ++lane) {
                        const ly = root.exprLaneY(lane);
                        const laneHot = root.hoveredExpr.l === lane;
                        if (laneHot) {
                            ctx.fillStyle = root.accentColor;
                            ctx.fillRect(0, ly, width, root.exprLaneH);
                        }
                        ctx.fillStyle = laneHot ? Theme.accentText : root.accentLineColor;
                        ctx.fillText(String(root.exprLanes[lane].code), width - 6, ly + root.exprLaneH / 2);
                    }
                    ctx.restore();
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
                    root.repaintTimeline();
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
                    const viewLeft = timelineViewport.contentX - 60;
                    const viewRight = timelineViewport.contentX + timelineViewport.width + 60;
                    const inView = x => x >= viewLeft && x <= viewRight;
                    const left = timelineViewport.contentX;
                    const first = Math.max(root.lowestMidi, Math.floor(root.yToMidi(height)));
                    const last = Math.min(root.highestMidi, Math.ceil(root.yToMidi(0)));
                    ctx.save();
                    ctx.beginPath();
                    ctx.rect(left, 0, width, height);
                    ctx.clip();
                    for (let midi = first; midi <= last; ++midi) {
                        const top = Math.round(root.midiToY(midi) - root.rowHeight / 2);
                        const pc = ((midi % 12) + 12) % 12;
                        if (root.toneNames[pc].length > 1) {
                            ctx.fillStyle = Theme.blackKeyRow;
                            ctx.fillRect(left, top, width, root.rowHeight);
                        }
                    }
                    ctx.fillStyle = Theme.border;
                    root.drawTimeGrid(ctx, left, width, 0, root.rollHeight);

                    const waveTop = Math.round(root.rollHeight - root.waveformHeight);
                    const waveCenter = waveTop + root.waveformHeight / 2;
                    const minimums = root.waveformMin || [];
                    const maximums = root.waveformMax || [];
                    const count = Math.min(minimums.length, maximums.length);
                    if (count > 1 && root.waveformDuration > 0) {
                        const scale = root.waveformHeight / 2 - 4;
                        ctx.strokeStyle = Theme.waveform;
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
                            ctx.moveTo(x, waveCenter - minV * scale);
                            ctx.lineTo(x, waveCenter - maxV * scale);
                        }
                        ctx.stroke();
                    }
                    ctx.restore();

                    for (let mi = 1; mi < root.morae.length; ++mi) {
                        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary
                                || (root.hoveredEdgeFollowing && root.hoveredBoundary >= 0
                                    && mi > root.hoveredBoundary);
                        if (!hot)
                            continue;
                        const bx = root.timeToX(root.boundaryTime(mi));
                        if (!inView(bx))
                            continue;
                        ctx.fillStyle = root.accentLineColor;
                        ctx.fillRect(Math.round(bx) - 1, 0, 2, root.rollHeight);
                    }
                }

                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
            }

            Canvas {
                id: curveCanvas
                x: timelineViewport.contentX
                y: 0
                z: 3
                width: timelineViewport.width
                height: timelineViewport.height

                onPaint: {
                    const ctx = getContext("2d");
                    ctx.reset();
                    ctx.clearRect(0, 0, width, height);
                    if (!root.timingEditor)
                        return;
                    ctx.translate(-x, 0);
                    const viewLeft = timelineViewport.contentX - 60;
                    const viewRight = timelineViewport.contentX + timelineViewport.width + 60;
                    const frameScale = root.timelineDuration / root.zoomedWidth() / root.frameStepMs();
                    const frameOffset = root.leadingMargin / root.frameStepMs();
                    const firstFrame = Math.max(0, Math.floor(
                            (viewLeft - root.sidePadding) * frameScale - frameOffset) - 1);
                    const lastFrame = Math.min(root.frameDisplayCount - 1, Math.ceil(
                            (viewRight - root.sidePadding) * frameScale - frameOffset) + 1);
                    const frameY = frame => root.centsToY(root.frameTimeMs(frame), root.frameTotalAt(frame));
                    // 縮小して 1 px に何フレームも入るときは、1 px に 1 点ほどに間引く。スクロールしても同じフレームを選ぶよう、間隔の倍数のフレームを使う。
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
                        if (span === previousSpan) ctx.lineTo(fx, fy);
                        else ctx.moveTo(fx, fy);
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

                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
            }

            Canvas {
                id: lanesCanvas
                x: timelineViewport.contentX
                y: 0
                z: 4
                width: timelineViewport.width
                height: timelineViewport.height

                onPaint: {
                    const ctx = getContext("2d");
                    ctx.reset();
                    ctx.clearRect(0, 0, width, height);
                    ctx.translate(-x, 0);
                    const viewLeft = timelineViewport.contentX - 60;
                    const viewRight = timelineViewport.contentX + timelineViewport.width + 60;
                    const inView = x => x >= viewLeft && x <= viewRight;
                    const left = timelineViewport.contentX;
                    ctx.fillStyle = Theme.view;
                    ctx.fillRect(left, root.lanesTop, width, height - root.lanesTop);

                    ctx.save();
                    ctx.beginPath();
                    ctx.rect(left, root.lanesTop, width, root.lanesViewHeight);
                    ctx.clip();
                    const grooveFill = Theme.viewAlternate;
                    const barNeutralFill = Theme.barNeutral;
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
                                ? FlagUtils.descriptorByKey(root.flagKeyFromLane(laneKey), root.flagDescriptors) : null;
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
                    for (let mi = 1; mi < root.morae.length; ++mi) {
                        const hot = mi === root.selectedBoundary || mi === root.hoveredBoundary
                                || (root.hoveredEdgeFollowing && root.hoveredBoundary >= 0
                                    && mi > root.hoveredBoundary);
                        const bx = root.timeToX(root.boundaryTime(mi));
                        if (hot && inView(bx))
                            ctx.fillRect(Math.round(bx) - 1, root.lanesTop, 2, root.lanesViewHeight);
                    }
                    ctx.restore();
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
                cursorShape: dragCursor !== 0 ? dragCursor : root.timelineCursor
                hoverEnabled: true

                // ドラッグ中に表示が動いたら、止まっているポインターの位置でドラッグを計算し直す。
                function followPointer() {
                    if (!pressed || (activeKind !== "note" && activeKind !== "timing"))
                        return;
                    lastPX = timelineViewport.contentX + lastViewX;
                    root.previewDrag(lastPX, lastPY, lastModifiers);
                }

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
                        dragCursor = frameErasing ? Qt.CrossCursor : Qt.SizeVerCursor;
                        if (frameErasing)
                            frameLast = root.eraseFrameTo(p.x, -1);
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
                        panLanes = p.y >= root.lanesTop;
                        panStartContentY = panLanes ? root.lanesScrollY : root.rollScrollY;
                        panStartFingerY = finger.y;
                    }
                }
                onPositionChanged: mouse => {
                    const p = mapToItem(timelineViewport.contentItem, mouse.x, mouse.y);
                    lastPX = p.x;
                    lastPY = p.y;
                    lastViewX = p.x - timelineViewport.contentX;
                    lastModifiers = mouse.modifiers;
                    if (!pressed) {
                        root.updateTimelineHover(p.x, p.y, mouse.modifiers);
                        return;
                    }
                    if (activeKind === "expr") {
                        root.previewUnitValueDrag(p.x, p.y, mouse.modifiers);
                        return;
                    }
                    if (activeKind === "timing" || activeKind === "note") {
                        root.previewDrag(p.x, p.y, mouse.modifiers);
                        return;
                    }
                    if (activeKind === "frame" || pendingKind === "frame") {
                        activeKind = "frame";
                        dragCursor = frameErasing ? Qt.CrossCursor : Qt.SizeVerCursor;
                        frameLast = frameErasing ? root.eraseFrameTo(p.x, frameLast)
                                                 : root.paintFrameTo(p.x, p.y, frameLast, mouse.modifiers);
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
                        const finger = mapToItem(timelineViewport, mouse.x, mouse.y);
                        timelineViewport.contentX = Math.max(0, Math.min(maximum,
                                panStartContentX - (finger.x - panStartFingerX)));
                        const scrollY = panStartContentY - (finger.y - panStartFingerY);
                        if (panLanes)
                            root.setLanesScroll(scrollY);
                        else
                            root.setRollScroll(scrollY);
                        activeKind = "background";
                        dragCursor = Qt.OpenHandCursor;
                    }
                    if (activeKind === "expr")
                        root.previewUnitValueDrag(p.x, p.y, mouse.modifiers);
                    else if (activeKind === "timing" || activeKind === "note")
                        root.previewDrag(p.x, p.y, mouse.modifiers);
                }
                onReleased: {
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
                        root.repaintTimeline();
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
                    if (!pressMoved && pendingSelect >= 0)
                        root.selectUnitWithModifiers(pendingSelect, pendingSelectModifiers);
                    pendingSelect = -1;
                    if (!pressMoved && !doublePending) {
                        pendingSeekX = lastPX;
                        seekTimer.restart();
                    }
                    pressMoved = false;
                    root.updateTimelineHover(lastPX, lastPY, 0);
                }
                onCanceled: {
                    if (activeKind === "frame" || pendingKind === "frame") {
                        root.manualFrames = frameBackup.slice();
                        activeKind = "";
                        pendingKind = "";
                        dragCursor = 0;
                        pressMoved = false;
                        frameLast = -1;
                        root.hudText = "";
                        root.repaintTimeline();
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

            Item {
                x: 0
                y: 0
                width: timelineViewport.contentWidth
                height: timelineViewport.height
                clip: true

                // 縦のスクロールは入れ物ごと動かし、ノートの位置を求め直さない。
                Item {
                    y: -Math.round(root.rollScrollY)
                    width: parent.width
                    height: root.rollContentHeight

                    Repeater {
                        model: root.visible ? root.units.length : 0
                        delegate: Rectangle {
                            id: unitBand
                            required property int index
                            readonly property var unitData: root.units[index] || ({})
                            readonly property var geometry: root.noteGeometry[index] || ({x: 0, y: 0, width: 0, height: 0})

                            readonly property bool editable: String(unitData.role) === "mora"
                            readonly property bool selected: index === root.selectedUnitIndex
                                    || root.selectedUnitSet[index] === true
                            x: geometry.x
                            y: geometry.y
                            width: geometry.width
                            height: geometry.height
                            radius: Theme.radius
                            clip: true
                            color: unitBand.selected ? Theme.accentSelected : root.accentColor
                            z: unitBand.selected ? 2 : 1

                            Text {
                                anchors.left: parent.left
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                anchors.margins: Theme.spacingSmall
                                text: root.displayName(unitBand.unitData)
                                color: Theme.accentText
                                font.pixelSize: Theme.fontXSmall
                                elide: Text.ElideRight
                                visible: parent.width >= 28 && unitBand.editable
                            }
                        }
                    }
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
                        ctx.reset();
                        ctx.clearRect(0, 0, width, height);
                        ctx.translate(-timelineViewport.contentX, 0);
                        ctx.fillStyle = Theme.border;
                        root.drawTimeGrid(ctx, timelineViewport.contentX, width, 0, height);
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
                        const ctx = getContext("2d");
                        ctx.reset();
                        ctx.fillStyle = root.accentLineColor;
                        ctx.beginPath();
                        ctx.moveTo(0, 0);
                        ctx.lineTo(10, 0);
                        ctx.lineTo(5, 8);
                        ctx.closePath();
                        ctx.fill();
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
                Label { text: root.translator.tr("main.pitch.pitchSemitones") }
                TextField {
                    id: pitchFactorField
                    objectName: "pitchSemitonesField"
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit && String(root.selectedUnit.role) === "mora"
                    text: root.selectedPitchText()
                    validator: DoubleValidator {
                        bottom: -root.pitchLimitSemitones
                        top: root.pitchLimitSemitones
                        decimals: 2
                    }
                    onEditingFinished: {
                        const semitones = Number(text);
                        if (Number.isFinite(semitones))
                            root.unitValueEdited(root.selectedUnitIndex, "pitch_factor", root.semitoneFactor(semitones));
                    }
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

                Label { text: root.translator.tr("main.pitch.pan") }
                SpinBox {
                    id: panSpin
                    objectName: "panSpin"
                    Layout.fillWidth: root.compact
                    Layout.preferredWidth: root.compact ? -1 : Theme.fieldWidthSmall
                    Layout.preferredHeight: root.compact ? Theme.largeButton : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMedium : Qt.application.font.pixelSize
                    from: -100
                    to: 100
                    editable: true
                    enabled: root.selectedUnitIndex >= 0 && !!root.selectedUnit
                    value: enabled ? Math.round(root.unitNumber(root.selectedUnitIndex, "pan", 0)) : 0
                    textFromValue: value => EditorValues.formatPan(value)
                    valueFromText: text => EditorValues.parsePan(text, value)
                    validator: RegularExpressionValidator { regularExpression: /^\s*([LlRr]\s*\d{1,3}|[Cc]|[-+]?\d{1,3})\s*$/ }
                    onValueModified: root.unitValueEdited(root.selectedUnitIndex, "pan", value)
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
                    editable: true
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

    onZoomFactorChanged: {
        timelineMouse.followPointer();
        root.repaintTimeline();
    }
    onPixelsPerMsChanged: root.repaintTimeline()
    onWaveformMinChanged: root.repaintTimeline()
    onWaveformMaxChanged: root.repaintTimeline()
    onLeadingMarginChanged: root.repaintTimeline()
    onWaveformDurationChanged: root.repaintTimeline()
    onMoraPositionsChanged: {
        root.repaintTimeline();
        
        scheduleSelectedFieldRefresh();
    }
    onMoraDurationsChanged: scheduleSelectedFieldRefresh()
    onSelectedUnitIndexChanged: {
        if ((root.selectedUnitIndices || []).indexOf(root.selectedUnitIndex) < 0)
            root.selectedUnitIndices = root.selectedUnitIndex >= 0 ? [root.selectedUnitIndex] : [];
        scheduleSelectedFieldRefresh();
    }
    onSelectedBoundaryChanged: {
        
        root.repaintTimeline();
    }
    onOverridesChanged: {
        scheduleSelectedFieldRefresh();
        root.repaintTimeline();
    }
    onManualFramesChanged: root.repaintTimeline()
    onFrameMsChanged: root.repaintTimeline()
    onBaseFlagEntriesChanged: root.repaintTimeline()
    onFlagDescriptorsChanged: root.repaintTimeline()
    Connections {
        target: Theme
        function onDarkChanged() { root.repaintTimeline(); }
    }
    Connections {
        target: root.timingEditor
        function onPointsChanged() { root.repaintTimeline(); }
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
    onWidthChanged: root.repaintTimeline()
    onAutoFramesChanged: root.repaintTimeline()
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
        root.repaintTimeline();
    }
    onRowHeightChanged: {
        rollScrollBar.syncFromRoll();
        timelineMouse.followPointer();
        root.repaintTimeline();
    }
    onLanesScrollMaximumChanged: {
        root.setLanesScroll(root.lanesScrollY);
        timelineVerticalScrollBar.syncFromLanes();
    }
    onLanesScrollYChanged: {
        timelineVerticalScrollBar.syncFromLanes();
        root.repaintTimeline();
    }
    Component.onCompleted: {
        root.lastRollHeight = root.rollHeight;
        root.lastBaseCenterMidi = root.baseCenterMidi();
        Qt.callLater(root.centerRollOnNotes, true);
    }
}




