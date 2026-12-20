.pragma library
.import "EditorCommon.js" as EditorCommon

function timingLayout(editor) {
    const model = editor.timingEditor;
    const positions = [];
    const durations = [];
    for (let index = 0; index < model.morae.length; ++index) {
        positions.push(Number(model.positionAt(index)));
        durations.push(Number(model.durationAt(index)));
    }
    return {points: model.points, positions: positions, durations: durations};
}

function beginDrag(editor, position, mode, x, y, following) {
    if (!editor.timingEditor)
        return;
    if (mode === "start" && position === 0)
        return;
    const layout = timingLayout(editor);
    const positions = layout.positions;
    const durations = layout.durations;
    editor.gestureDuration = editor.contentDuration;
    editor.gestureLayout = {positions: positions.slice(), durations: durations.slice()};
    const notes = mode === "note" ? editor.notePositionsForEdit(position) : [position];
    const midis = {};
    for (const note of notes)
        midis[note] = editor.noteMidi(note);
    editor.gesture = {
        position: position, mode: mode, x: x, y: y, following: following,
        positions: positions,
        durations: durations,
        notes: notes,
        midis: midis,
        frames: editor.manualFrames.slice(),
        drawn: editor.manualFrames.some(value => Number(value) !== 0),
        anchorsBefore: editor.pitchAnchorsFor(layout),
        points: editor.timingEditor.points.slice(),
        start: editor.timingEditor.positionAt(position),
        duration: editor.timingEditor.durationAt(position),
        pitch: editor.timingEditor.pitchAt(position),
        midi: editor.noteMidi(position),
        // 押した所の時刻と音程。表示が動いても、ポインターの下の時刻と音程で動かす。
        anchorTime: editor.xToDragTime(x),
        anchorMidi: editor.yToMidi(y),
        moraCount: editor.timingEditor.morae.length
    };
}

function restoreDrag(editor) {
    const g = editor.gesture;
    if (!g || !editor.timingEditor)
        return;
    editor.timingEditor.moraPositions = g.positions.slice();
    editor.timingEditor.moraDurations = g.durations.slice();
    editor.timingEditor.points = g.points.slice();
}

function previewDrag(editor, x, y, snap, shift) {
    const g = editor.gesture;
    if (!g)
        return;
    const pointerTime = editor.xToDragTime(x) - editor.leadingMargin;
    // ドラッグ中は timingEditor を書き換えず、離したときに確定する。書き換えると、発話の原音の並びから作り直すことになる。
    if (g.mode === "start") {
        editor.gestureLayout = editor.timingEditor.timingWithPositionAt(g.position,
                Math.max(0, editor.snapTime(pointerTime, snap)), g.following);
    } else if (g.mode === "duration") {
        editor.gestureLayout = editor.timingEditor.timingWithDurationAt(g.position,
                editor.snapTime(pointerTime - g.start, snap));
    } else if (g.mode === "note") {
        // 位置、長さ、音程は1回ずつ書き換える。書き換えるたびに、ノートと線をすべて求め直すため。
        let positions = g.positions;
        let durations = g.durations;
        if (g.lock !== "pitch") {
            // 選んだノートは、間の休止も含めてまとめて動かす。
            const first = g.notes[0];
            const last = g.notes[g.notes.length - 1];
            const count = editor.timingEditor.morae.length;
            const base = g.positions.slice();
            let delta = editor.xToDragTime(x) - g.anchorTime;
            if (!Number.isFinite(delta))
                delta = 0;
            if (snap)
                delta = EditorCommon.snap(delta, editor.dragSnapMs, true);
            const prevMin = first > 0
                    ? editor.timingEditor.minimumDurationAt(first - 1) : 0;
            let lower = -base[first];
            if (first > 0)
                lower = Math.max(lower, base[first - 1] + prevMin - base[first]);
            let upper = Number.POSITIVE_INFINITY;
            if (g.following) {
                if (first > 0)
                    upper = base[first - 1] + editor.timingEditor.maximumDurationAt(first - 1) - base[first];
            } else if (last + 1 < count) {
                const nextMin = editor.timingEditor.minimumDurationAt(last + 1);
                const nextNext = last + 2 < count
                        ? base[last + 2] - nextMin : Number.POSITIVE_INFINITY;
                upper = Math.min(upper, nextNext - base[last + 1]);
            }
            const clamped = Math.max(lower, Math.min(upper, delta));
            const moved = base.slice();
            const end = g.following ? count - 1 : Math.min(last + 1, count - 1);
            for (let index = first; index <= end; ++index)
                moved[index] += clamped;
            positions = moved;
            durations = editor.durationsForPositions(moved, g.durations);
        }
        // 音程は、動かした先の時刻の基準から求めるので、位置を先に書き換える。
        editor.gestureLayout = {positions: positions.slice(), durations: durations.slice()};
        let values = g.points.slice();
        if (g.lock !== "timing") {
            const midi = g.midi + editor.yToMidi(y) - g.anchorMidi;
            const offset = (shift ? Math.round(midi) : editor.snapMidi(midi, snap)) - g.midi;
            for (const note of g.notes)
                values = editor.pointsWithNoteMidi(note, g.midis[note] + offset, values);
        }
        editor.timingEditor.points = values;
    }
    editor.growGestureTimeline(editor.gestureLayout);
    if (g.drawn) {
        editor.manualFrames = editor.framesFollowingNotes(g.frames,
                {points: g.points, positions: g.positions, durations: g.durations},
                {points: editor.timingEditor.points, positions: editor.gesturePositions,
                 durations: editor.gestureDurations},
                g.anchorsBefore);
    }
    if (g.mode === "note") {
        const centsText = editor.toneName(editor.noteMidi(g.position));
        if (g.lock === "pitch") {
            EditorCommon.showHud(editor, x, y, centsText);
        } else {
            EditorCommon.showHud(editor, x, y, Math.round(editor.gesturePositions[g.position]) + " ms / "
                    + Math.round(editor.gestureDurations[g.position]) + " ms"
                    + (g.lock === "timing" ? "" : " / " + centsText)
                    + (!g.following ? "  (Shift)" : ""));
        }
    } else if (g.mode === "start") {
        EditorCommon.showHud(editor, x, y, editor.translator.tr("main.pitch.position") + "  "
                + Math.round(editor.gesturePositions[g.position]) + " ms"
                + (!g.following ? "  (Shift)" : ""));
    } else if (g.mode === "duration") {
        EditorCommon.showHud(editor, x, y, editor.translator.tr("main.pitch.duration") + "  "
                + Math.round(editor.gestureDurations[g.position]) + " ms");
    }
    if (g.mode === "note" && g.lock === "pitch")
        editor.repaintCurve();
    else
        editor.repaintHorizontal();
}

// ドラッグ中のポインターが表示の端に近いほど速く送る（px / 回）。端の外では最大の速さ。
function edgeScrollSpeed(x, width, edge) {
    const maximum = 18;
    if (!(width > edge * 2))
        return 0;
    if (x < edge)
        return -maximum * Math.min(1, (edge - x) / edge);
    if (x > width - edge)
        return maximum * Math.min(1, (x - (width - edge)) / edge);
    return 0;
}

// 指を離す直前の動きから、慣性で流す速さ（px / ms）を求める。止めてから離したら流さない。
function releaseVelocity(samples, now) {
    if (!samples || samples.length < 2)
        return {x: 0, y: 0};
    const last = samples[samples.length - 1];
    if (now - last.t > 60)
        return {x: 0, y: 0};
    let first = last;
    for (let index = samples.length - 1; index >= 0 && last.t - samples[index].t <= 100; --index)
        first = samples[index];
    const elapsed = last.t - first.t;
    if (elapsed < 10)
        return {x: 0, y: 0};
    return {x: (last.x - first.x) / elapsed, y: (last.y - first.y) / elapsed};
}

function beginNoteDrag(editor, position, x, y, following, lock) {
    if (!editor.timingEditor)
        return;
    beginDrag(editor, position, "note", x, y, following);
    if (!editor.gesture)
        return;
    // 最初のモーラの頭は 0 に決まっているので、含むときは時間を動かさない。
    editor.gesture.lock = editor.gesture.notes[0] === 0 ? "pitch"
            : lock === "pitch" || lock === "timing" ? lock : "both";
}

function finishNoteDrag(editor, cancel) {
    const g = editor.gesture;
    if (!g || g.mode !== "note")
        return;
    const timingEditor = editor.timingEditor;
    // 線は、確定した音程と時間から Main で計算し直す。
    if (g.drawn)
        editor.manualFrames = g.frames.slice();
    if (cancel) {
        restoreDrag(editor);
    } else {
        const positions = editor.gesturePositions.slice();
        const durations = editor.gestureDurations.slice();
        timingEditor.moraPositions = positions.slice();
        timingEditor.moraDurations = durations.slice();
        editor.noteGestureEdited(durations, positions, timingEditor.points.slice());
    }
    editor.gesture = null;
    editor.gestureLayout = {positions: [], durations: []};
    editor.hudText = "";
    if (g.mode === "note" && g.lock === "pitch")
        editor.repaintCurve();
    else
        editor.repaintHorizontal();
}

function finishDrag(editor, cancel) {
    const g = editor.gesture;
    if (!g)
        return;
    const timingEditor = editor.timingEditor;
    const layout = editor.gestureLayout;
    if (g.drawn)
        editor.manualFrames = g.frames.slice();
    if (!cancel && (JSON.stringify(g.positions) !== JSON.stringify(layout.positions)
                    || JSON.stringify(g.durations) !== JSON.stringify(layout.durations))) {
        timingEditor.moraPositions = layout.positions.slice();
        timingEditor.moraDurations = layout.durations.slice();
        timingEditor.timingEdited(timingEditor.moraDurations.slice(),
                                  timingEditor.moraPositions.slice());
    }
    editor.gesture = null;
    editor.gestureLayout = {positions: [], durations: []};
    editor.hudText = "";
    if (g.mode === "note" && g.lock === "pitch")
        editor.repaintCurve();
    else
        editor.repaintHorizontal();
}
