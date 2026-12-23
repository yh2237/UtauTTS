import QtQuick
import QtQuick.Controls
import QtTest
import "../qml/editors"
import "../qml/UnitOverrides.js" as UnitOverrides

TestCase {
    name: "PhonemeEditor"
    when: windowShown
    visible: true
    width: 600
    height: 420

    QtObject {
        id: translations
        function tr(key) { return key; }
    }

    PitchEditor {
        id: timing
        visible: false
    }

    PhonemeEditor {
        id: editor
        width: 560
        height: 400
        translator: translations
        timingEditor: timing
    }

    function init() {
        timing.morae = [{mora: "あ"}, {mora: "い"}, {mora: "う"}];
        timing.points = [100, 0, -100];
        timing.autoPoints = [500, 500, 500];
        timing.moraDurations = [100, 100, 100];
        timing.moraPositions = [0, 100, 200];
        editor.morae = timing.morae;
        editor.moraDurations = timing.moraDurations;
        editor.moraPositions = timing.moraPositions;
        editor.units = [
            {position: 0, role: "mora", note_start_ms: 0, duration_ms: 100, pitch_factor: 1},
            {position: 1, role: "mora", note_start_ms: 100, duration_ms: 100, pitch_factor: 1},
            {position: 2, role: "mora", note_start_ms: 200, duration_ms: 100, pitch_factor: 1}
        ];
        editor.autoFrames = Array(31).fill(50);
        editor.manualFrames = Array(31).fill(25);
        editor.overrides = [];
        editor.frameMs = 10;
        editor.leadingMargin = 0;
        editor.gesture = null;
        editor.pitchBase = null;
        editor.fallbackBaseMidi = 57;
        editor.selectedUnitIndex = -1;
        editor.selectedUnitIndices = [];
        editor.rowHeight = editor.defaultRowHeight;
        editor.lanesPreferredHeight = -1;
        waitForRendering(editor);
    }

    function test_altWheelZoomsRowsAroundPointer() {
        const rollBar = findChild(editor, "rollScrollBar");
        const point = rollBar.mapToItem(editor, -editor.width / 2, editor.rollHeight / 2);
        const midi = editor.yToMidi(editor.rollHeight / 2);
        mouseWheel(editor, point.x, point.y, 120, 0, Qt.NoButton, Qt.AltModifier);
        verify(editor.rowHeight > editor.defaultRowHeight);
        fuzzyCompare(editor.yToMidi(editor.rollHeight / 2), midi, 0.05);
        const zoomed = editor.rowHeight;
        mouseWheel(editor, point.x, point.y, 0, 120, Qt.NoButton, Qt.AltModifier);
        verify(editor.rowHeight > zoomed);
        const twice = editor.rowHeight;
        const keyboardPoint = rollBar.mapToItem(editor, 0, editor.rollHeight / 2);
        mouseWheel(editor, editor.contentMargin + editor.frameInset + editor.keyboardWidth / 2,
                   keyboardPoint.y, 120, 0, Qt.NoButton, Qt.AltModifier);
        verify(editor.rowHeight > twice);
        fuzzyCompare(editor.yToMidi(editor.rollHeight / 2), midi, 0.05);
        for (let step = 0; step < 40; ++step)
            editor.zoomRowsAt(-1, 0);
        compare(editor.rowHeight, editor.minimumRowHeight);
    }

    function test_splitHandleResizesLanes() {
        const handle = findChild(editor, "lanesSplitHandle");
        verify(handle !== null);
        const before = editor.lanesViewHeight;
        const rollBefore = editor.rollHeight;
        // 仕切りはドラッグで動くので、動かない editor の座標で押して動かす。
        const start = handle.mapToItem(editor, handle.width / 2, handle.height / 2);
        mousePress(editor, start.x, start.y);
        mouseMove(editor, start.x, start.y - 20);
        mouseMove(editor, start.x, start.y - 40);
        mouseRelease(editor, start.x, start.y - 40);
        compare(editor.lanesViewHeight, before + 40);
        compare(editor.rollHeight, rollBefore - 40);
        const again = handle.mapToItem(editor, handle.width / 2, handle.height / 2);
        mousePress(editor, again.x, again.y);
        mouseMove(editor, again.x, again.y + 200);
        mouseMove(editor, again.x, editor.height - 1);
        mouseRelease(editor, again.x, editor.height - 1);
        compare(editor.lanesViewHeight, editor.lanesMinimumHeight);
    }

    function test_rollScrollBarStopsAboveSplitHandle() {
        const scrollBar = findChild(editor, "rollScrollBar");
        const handle = findChild(editor, "lanesSplitHandle");
        verify(scrollBar !== null && handle !== null);
        compare(scrollBar.height, editor.rollHeight);
        const scrollBarBottom = scrollBar.mapToItem(editor, 0, scrollBar.height).y;
        const handleTop = handle.mapToItem(editor, 0, 0).y;
        fuzzyCompare(scrollBarBottom, handleTop, 0.5);
    }

    function test_combinedCurveDoesNotCountAutomaticPitchTwice() {
        compare(editor.frameTotalAt(5), 175);
        compare(editor.frameTotalAt(15), 75);
        compare(editor.frameTotalAt(25), -25);
    }

    function test_penTargetsTheCombinedCurve() {
        editor.overrides = [{unit_index: 0, pitch_factor: 2}];
        const time = 50;
        const desired = 200;
        const y = editor.centsToY(time, desired);
        const target = editor.paintFrameTo(editor.timeToX(time), y, -1);
        compare(target, 5);
        fuzzyCompare(editor.frameTotalAt(target), desired, 0.1);
        compare(editor.manualFrames[target], -1150);
    }

    function test_penWithoutShiftKeepsPitchAcrossBaseChanges() {
        editor.pitchBase = {start_ms: 0, frame_ms: 10,
                            hz: Array.from({length: 40}, (_, frame) => 220 * Math.pow(2, frame / 600))};
        const y = editor.midiToY(60.3);
        const drawnMidi = frame => editor.baseMidiAt(editor.frameTimeMs(frame)) + editor.frameTotalAt(frame) / 100;
        const last = editor.paintFrameTo(editor.timeToX(120), y, -1, 0);
        editor.paintFrameTo(editor.timeToX(180), y, last, 0);
        for (let frame = 12; frame <= 18; ++frame)
            fuzzyCompare(drawnMidi(frame), 60.3, 0.002);
    }

    function test_penWithShiftDrawsOnSemitones() {
        editor.pitchBase = {start_ms: 0, frame_ms: 10,
                            hz: Array.from({length: 40}, (_, frame) => 220 * Math.pow(2, frame / 600))};
        const y = editor.midiToY(60.3);
        const drawnMidi = frame => editor.baseMidiAt(editor.frameTimeMs(frame)) + editor.frameTotalAt(frame) / 100;
        const last = editor.paintFrameTo(editor.timeToX(120), y, -1, Qt.ShiftModifier);
        editor.paintFrameTo(editor.timeToX(180), y, last, Qt.ShiftModifier);
        for (let frame = 12; frame <= 18; ++frame)
            fuzzyCompare(drawnMidi(frame), 60, 0.002);
        editor.paintFrameTo(editor.timeToX(220), y, -1, 0);
        fuzzyCompare(drawnMidi(22), 60.3, 0.002);
    }

    SignalSpy {
        id: framesSpy
        target: editor
        signalName: "framesEdited"
    }

    function test_eraserRestoresDrawnPitch() {
        editor.horizontalOffset = 0;
        editor.frameEraseMode = true;
        framesSpy.clear();
        const rollBar = findChild(editor, "rollScrollBar");
        const xAt = time => editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(time) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.rollHeight / 2).y;
        mousePress(editor, xAt(100), y);
        mouseMove(editor, xAt(130), y);
        mouseMove(editor, xAt(150), y);
        mouseRelease(editor, xAt(150), y);
        compare(framesSpy.count, 1);
        compare(framesSpy.signalArguments[0][0].slice(8, 18), [25, 25, 0, 0, 0, 0, 0, 0, 25, 25]);
        const laneY = rollBar.mapToItem(editor, 0, editor.exprLaneY(0) + editor.exprLaneH / 2).y;
        mousePress(editor, xAt(250), laneY, Qt.LeftButton, Qt.NoModifier, 500);
        mouseMove(editor, xAt(270), laneY);
        mouseRelease(editor, xAt(270), laneY);
        compare(framesSpy.count, 1);
        compare(editor.manualFrames[25], 25);
        editor.frameEraseMode = false;
    }

    function test_penDrawsOnClick() {
        editor.horizontalOffset = 0;
        editor.manualFrames = [];
        editor.framePaintMode = true;
        framesSpy.clear();
        const rollBar = findChild(editor, "rollScrollBar");
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(50) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.rollHeight / 2).y;
        mousePress(editor, x, y);
        mouseRelease(editor, x, y);
        compare(framesSpy.count, 1);
        verify(editor.manualFrames.length > 5 && editor.manualFrames[5] !== 0);
        editor.framePaintMode = false;
    }

    function test_pitchBaseGivesAbsolutePitch() {
        editor.fallbackBaseMidi = 60;
        fuzzyCompare(editor.noteMidi(0), 66, 1e-9);
        editor.pitchBase = {start_ms: -20, frame_ms: 10, hz: Array(40).fill(220)};
        fuzzyCompare(editor.baseMidiAt(150), 57, 1e-9);
        fuzzyCompare(editor.noteMidi(0), 63, 1e-9);
        compare(editor.toneName(57), "A3");
        compare(editor.toneName(57.25), "A3 +25c");
        compare(editor.toneName(0), "C-1");
        compare(editor.toneName(131), "B9");
        fuzzyCompare(editor.yToMidi(editor.midiToY(63.4)), 63.4, 1e-9);
    }

    function test_noteDragSnapsNearSemitones() {
        const x = editor.timeToX(50);
        const y = editor.noteY(0);
        compare(editor.noteMidi(0), 63);
        editor.beginNoteDrag(0, x, y, false, "pitch");
        editor.previewDrag(x, y - editor.rowHeight * 1.1, 0);
        compare(timing.points[0], 200);
        editor.previewDrag(x, y - editor.rowHeight * 1.25, 0);
        compare(timing.points[0], 200);
        editor.previewDrag(x, y - editor.rowHeight * 1.5, 0);
        compare(timing.points[0], 250);
        editor.previewDrag(x, y - editor.rowHeight * 1.1, Qt.AltModifier);
        compare(timing.points[0], 210);
        editor.previewDrag(x, y - editor.rowHeight * 1.4, Qt.ShiftModifier);
        compare(timing.points[0], 200);
        editor.previewDrag(x, y - editor.rowHeight * 1.6, Qt.ShiftModifier);
        compare(timing.points[0], 300);
        editor.finishNoteDrag(true);
        compare(timing.points[0], 100);
    }

    function test_heldNoteFollowsScroll() {
        const rollBar = findChild(editor, "rollScrollBar");
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(50) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.noteY(0)).y;
        compare(editor.noteMidi(0), 63);
        mousePress(editor, x, y);
        mouseMove(editor, x, y - 4);
        mouseMove(editor, x, y - 4);
        compare(timing.points[0], 100);
        // ポインターを止めたまま1行分スクロールすると、ポインターの下の音程へ動く。
        editor.setRollScroll(editor.rollScrollY - editor.rowHeight);
        compare(timing.points[0], 200);
        mouseRelease(editor, x, y - 4);
    }

    function test_shiftWheelWhileHoldingNoteScrollsVertically() {
        editor.horizontalOffset = 0;
        editor.zoomAt(3, 120);
        const rollBar = findChild(editor, "rollScrollBar");
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(150) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.noteY(1)).y;
        const contentX = editor.currentScrollX;
        const scrollY = editor.rollScrollY;
        mousePress(editor, x, y, Qt.LeftButton, Qt.ShiftModifier);
        mouseMove(editor, x, y - 4, -1, Qt.LeftButton, Qt.ShiftModifier);
        verify(editor.gesture && editor.gesture.mode === "note");
        mouseWheel(editor, x, y - 4, 0, 120, Qt.LeftButton, Qt.ShiftModifier);
        tryVerify(() => editor.rollScrollY < scrollY - 1);
        compare(editor.currentScrollX, contentX);
        mouseRelease(editor, x, y - 4, Qt.LeftButton, Qt.ShiftModifier);
        mouseWheel(editor, x, y, 0, -120, Qt.NoButton, Qt.ShiftModifier);
        tryVerify(() => editor.currentScrollX > contentX);
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
    }

    function test_arrowKeysMoveToNextSemitone() {
        editor.selectedUnitIndex = 1;
        timing.points = [100, 30, -100];
        compare(editor.noteMidi(1), 62.3);
        editor.nudgeSelectedNotePitch(1, 0);
        compare(timing.points[1], 100);
        editor.nudgeSelectedNotePitch(0, 10);
        compare(timing.points[1], 110);
        editor.nudgeSelectedNotePitch(-1, 0);
        compare(timing.points[1], 100);
        editor.nudgeSelectedNotePitch(-1, 0);
        compare(timing.points[1], 0);
    }

    function test_selectedNotesMoveTogether() {
        editor.selectUnitWithModifiers(0, 0);
        editor.selectUnitWithModifiers(1, Qt.ShiftModifier);
        compare(editor.selectedUnitIndices, [0, 1]);
        editor.nudgeSelectedNotePitch(1, 0);
        compare(timing.points, [200, 100, -100]);
        const x = editor.timeToX(150);
        const y = editor.noteY(1);
        editor.beginNoteDrag(1, x, y, false, "both");
        compare(editor.gesture.lock, "pitch");
        editor.previewDrag(x, y + editor.rowHeight * 1.1, 0);
        compare(timing.points, [100, 0, -100]);
        editor.finishNoteDrag(true);
        editor.resetSelectedNotePitch();
        compare(timing.points, [0, 0, -100]);
        editor.selectedUnitIndex = 2;
        compare(editor.selectedUnitIndices, [2]);
    }

    function test_shiftDragKeepsTheSelection() {
        editor.selectUnitWithModifiers(1, 0);
        editor.selectUnitWithModifiers(2, Qt.ShiftModifier);
        const rollBar = findChild(editor, "rollScrollBar");
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(150) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.noteY(1)).y;
        mousePress(editor, x, y, Qt.LeftButton, Qt.ShiftModifier);
        mouseMove(editor, x, y - 4, -1, Qt.LeftButton, Qt.ShiftModifier);
        mouseMove(editor, x, y - 4 - editor.rowHeight * 1.4, -1, Qt.LeftButton, Qt.ShiftModifier);
        mouseRelease(editor, x, y - 4 - editor.rowHeight * 1.4, Qt.LeftButton, Qt.ShiftModifier);
        compare(timing.points, [100, 100, 0]);
        compare(editor.selectedUnitIndices, [1, 2]);
        // ダブルクリックにならないよう間を空ける。
        const moved = rollBar.mapToItem(editor, 0, editor.noteY(1)).y;
        mousePress(editor, x, moved, Qt.LeftButton, Qt.NoModifier, 500);
        mouseRelease(editor, x, moved, Qt.LeftButton, Qt.NoModifier);
        compare(editor.selectedUnitIndices, [1]);
    }

    function test_selectedNotesMoveTogetherInTime() {
        editor.selectUnitWithModifiers(1, 0);
        editor.selectUnitWithModifiers(2, Qt.ShiftModifier);
        const x = editor.timeToX(150);
        const y = editor.noteY(1);
        editor.beginNoteDrag(1, x, y, false, "timing");
        editor.previewDrag(editor.timeToX(170), y, 0);
        compare(editor.gesturePositions, [0, 120, 220]);
        editor.finishNoteDrag(true);
    }

    function test_drawnLinesFollowOnlyTheMovedNote() {
        const totals = [5, 8, 12, 15, 25].map(frame => editor.frameTotalAt(frame));
        compare(totals, [175, 145, 105, 75, -25]);
        const x = editor.timeToX(150);
        const y = editor.noteY(1);
        editor.beginNoteDrag(1, x, y, false, "pitch");
        editor.previewDrag(x, y - editor.rowHeight * 1.1, 0);
        compare(timing.points, [100, 100, -100]);
        // 動かしたノートの区間の線だけ 100 セント上がり、隣の区間の線は変わらない。
        compare([5, 8, 12, 15, 25].map(frame => editor.frameTotalAt(frame)), [175, 145, 205, 175, -25]);
        editor.finishNoteDrag(true);
        compare(editor.manualFrames, Array(31).fill(25));
    }

    SignalSpy {
        id: timingSpy
        target: timing
        signalName: "timingEdited"
    }

    function test_boundaryDragChangesTimingOnRelease() {
        timingSpy.clear();
        const x = editor.timeToX(editor.boundaryTime(1));
        editor.beginDrag(1, "start", x, 10, false);
        editor.previewDrag(editor.timeToX(150), 10, 0);
        compare(editor.moraStartAt(1, 0), 150);
        compare(editor.moraDurationAt(0, 0), 150);
        compare(timing.moraPositions, [0, 100, 200]);
        editor.finishDrag(true);
        compare(timingSpy.count, 0);
        compare(editor.moraStartAt(1, 0), 100);

        editor.beginDrag(1, "start", x, 10, false);
        editor.previewDrag(editor.timeToX(150), 10, 0);
        editor.finishDrag(false);
        compare(timingSpy.count, 1);
        compare(timing.moraPositions, [0, 150, 200]);
        compare(timing.moraDurations, [150, 50, 100]);
    }

    function test_boundaryDragMovesFollowingByDefault() {
        timingSpy.clear();
        editor.horizontalOffset = 0;
        const rollBar = findChild(editor, "rollScrollBar");
        const xAt = time => editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(time) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.rollHeight / 2).y;
        mousePress(editor, xAt(100), y);
        mouseMove(editor, xAt(150), y);
        mouseRelease(editor, xAt(150), y);
        compare(timingSpy.count, 1);
        compare(timing.moraPositions, [0, 150, 250]);
        compare(timing.moraDurations, [150, 100, 100]);
    }

    function test_shiftBoundaryDragMovesOnlyBoundary() {
        timingSpy.clear();
        editor.horizontalOffset = 0;
        const rollBar = findChild(editor, "rollScrollBar");
        const xAt = time => editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(time) - editor.horizontalOffset;
        const y = rollBar.mapToItem(editor, 0, editor.rollHeight / 2).y;
        mousePress(editor, xAt(100), y, Qt.LeftButton, Qt.ShiftModifier);
        mouseMove(editor, xAt(150), y, -1, Qt.LeftButton, Qt.ShiftModifier);
        mouseRelease(editor, xAt(150), y, Qt.LeftButton, Qt.ShiftModifier);
        compare(timingSpy.count, 1);
        compare(timing.moraPositions, [0, 150, 200]);
        compare(timing.moraDurations, [150, 50, 100]);
    }

    function test_noteDragMovesFollowingLikeTheBoundary() {
        timing.morae = [{mora: "あ"}, {mora: "い"}, {mora: "う"}, {mora: "え"}];
        timing.points = [0, 0, 0, 0];
        timing.autoPoints = [500, 500, 500, 500];
        timing.moraDurations = [100, 100, 100, 100];
        timing.moraPositions = [0, 100, 200, 300];
        editor.morae = timing.morae;
        editor.moraDurations = timing.moraDurations;
        editor.moraPositions = timing.moraPositions;
        editor.units = [0, 1, 2, 3].map(position => ({position: position, role: "mora",
                note_start_ms: position * 100, duration_ms: 100, pitch_factor: 1}));
        editor.horizontalOffset = 0;
        const rollBar = findChild(editor, "rollScrollBar");
        const xAt = time => editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(time) - editor.horizontalOffset;
        const drag = (from, to, modifiers, delay) => {
            const y = rollBar.mapToItem(editor, 0, editor.noteY(1)).y;
            mousePress(editor, xAt(from), y, Qt.LeftButton, modifiers, delay);
            mouseMove(editor, xAt(from) + 4, y, -1, Qt.LeftButton, modifiers);
            mouseMove(editor, xAt(to) + 4, y, -1, Qt.LeftButton, modifiers);
            mouseRelease(editor, xAt(to) + 4, y, Qt.LeftButton, modifiers);
        };
        drag(150, 200, Qt.NoModifier, -1);
        compare(timing.moraPositions, [0, 150, 250, 350]);
        timing.moraPositions = [0, 100, 200, 300];
        timing.moraDurations = [100, 100, 100, 100];
        drag(150, 200, Qt.ShiftModifier, 500);
        compare(timing.moraPositions, [0, 150, 250, 300]);
    }

    function test_frameStepChangeKeepsDrawnTimes() {
        compare(editor.framesAtStep([0, 0, 30, 30], 10, 5), [0, 0, 0, 30, 30, 30, 30]);
        compare(editor.framesAtStep([0, 0, 0, 30, 30, 30, 30], 5, 10), [0, 0, 30, 30]);
        compare(editor.framesAtStep([0, 25, 0], 10, 10), [0, 25]);
    }

    function test_automaticCurveHoldsItsLastValue() {
        editor.autoFrames = [10, 20];
        compare(editor.frameAutoAt(1), 20);
        compare(editor.frameAutoAt(5), 20);
        editor.autoFrames = [];
        compare(editor.frameAutoAt(5), 0);
    }

    function test_overrideLookupMatchesFind() {
        const units = [
            {unit_index: 0, position: 0, role: "mora"},
            {unit_index: 1, position: 1, role: "transition"},
            {unit_index: 2, position: 1, role: "mora"},
            {unit_index: 3, position: 1, role: "transition"},
            {unit_index: 4, position: 2, role: "pause", silent: true},
            {unit_index: 5, position: 3, role: "mora"},
            {unit_index: 6, position: 3, role: "ending"}
        ];
        const overrides = [
            {position: 1, role: "transition", ordinal: 1, pitch_factor: 2},
            {unit_index: 2, pitch_factor: 3},
            {position: 1, role: "mora", pitch_factor: 4},
            {position: 2, role: "pause", pitch_factor: 5},
            {unit_index: 6, pitch_factor: 6},
            {position: 3, role: "ending", pitch_factor: 7}
        ];
        const lookup = UnitOverrides.findByUnit(overrides, units);
        for (let index = 0; index < units.length; ++index)
            compare(lookup[index], UnitOverrides.find(overrides, units, index), "unit " + index);
        editor.units = units;
        editor.overrides = overrides;
        compare(editor.overrideAt(3).pitch_factor, 2);
        compare(editor.overrideAt(2).pitch_factor, 3);
    }

    function test_drawnLinesKeepTheirPitchWhenTimingChanges() {
        const before = {points: [100, 0, -100], positions: [0, 100, 200], durations: [100, 100, 100]};
        const after = {points: [100, 0, -100], positions: [0, 150, 200], durations: [150, 50, 100]};
        const frames = Array(31).fill(40);
        const moved = editor.framesFollowingNotes(frames, before, after);
        const anchorsBefore = editor.pitchAnchorsFor(before);
        const anchorsAfter = editor.pitchAnchorsFor(after);
        for (const frame of [5, 12, 18, 25])
            fuzzyCompare(moved[frame] + editor.centsBetweenAnchors(anchorsAfter, frame * 10),
                         40 + editor.centsBetweenAnchors(anchorsBefore, frame * 10), 0.06);
        compare(editor.framesFollowingNotes([0, 0, 0], before, after), [0, 0, 0]);
    }

    function test_sparseFramesKeepTheirTimelinePosition() {
        editor.manualFrames = [0, 25, 0];
        compare(editor.frameManualAt(1), 25);
        compare(editor.frameManualAt(10), 0);
        compare(editor.frameManualAt(25), 0);
    }

    function test_allFrameFlagsGetLanesBelowVolume() {
        const numerical = key => ({ flag: key, type: "numerical", scope: "frame", min: -100, max: 100 });
        editor.flagDescriptors = [numerical("g"), numerical("Mt"),
                                  { flag: "P", type: "numerical", scope: "phrase", min: 0, max: 100 },
                                  { flag: "e", type: "toggle", scope: "frame" }];
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "PAN", "VOL", "g", "Mt"]);
        compare(editor.exprLaneY(3) - editor.exprLaneY(2), editor.exprLaneH + editor.flagLaneGap);
        compare(editor.exprLaneY(4) - editor.exprLaneY(3), editor.exprLaneH);

        editor.flagDescriptors = [numerical("g")];
        const scrollBar = findChild(editor, "phonemeVerticalScrollBar");
        verify(scrollBar !== null);
        compare(scrollBar.policy, ScrollBar.AlwaysOff);
        const many = [];
        for (let index = 0; index < 17; ++index)
            many.push(numerical("F" + index));
        editor.flagDescriptors = many;
        compare(editor.exprLanes.length, 20);
        verify(editor.lanesContentHeight > editor.lanesViewHeight);
        compare(scrollBar.policy, ScrollBar.AlwaysOn);
        const topRight = scrollBar.mapToItem(editor, scrollBar.width, 0);
        compare(topRight.x, editor.width);
        const rollBar = findChild(editor, "rollScrollBar");
        fuzzyCompare(topRight.y, rollBar.mapToItem(editor, 0, 0).y + editor.lanesTop, 0.5);
        const horizontalBar = findChild(editor, "extendedPitchScrollBar");
        fuzzyCompare(scrollBar.mapToItem(editor, 0, scrollBar.height).y,
                     horizontalBar.mapToItem(editor, 0, 0).y, 1);
        const scrolled = () => scrollBar.position * editor.lanesContentHeight;
        const onLanes = scrollBar.mapToItem(editor, -editor.width / 2, scrollBar.height / 2);
        const contentX = editor.currentScrollX;
        mouseWheel(editor, onLanes.x, onLanes.y, 0, -120);
        tryVerify(() => Math.abs(scrolled() - editor.exprLaneH * 2) < 0.5);
        compare(editor.currentScrollX, contentX);
        const onBar = scrollBar.mapToItem(editor, scrollBar.width / 2, scrollBar.height / 2);
        mouseWheel(editor, onBar.x, onBar.y, 0, -120);
        tryVerify(() => Math.abs(scrolled() - editor.exprLaneH * 4) < 0.5);
        editor.flagDescriptors = [];
        tryCompare(scrollBar, "position", 0);
    }

    function test_flagLanesFollowFlagsEnabledAndKeyedOverrides() {
        const numerical = key => ({ flag: key, type: "numerical", scope: "frame", min: -100, max: 100, default: 0 });
        editor.flagDescriptors = [numerical("g")];
        editor.overrides = [{ position: 1, role: "mora",
                              flag_entries: [{ key: "g", value: 30, raw_value: "30", has_value: true }] }];
        compare(editor.unitValue(1, "flag:g"), 30);
        compare(editor.unitValue(0, "flag:g"), 0);
        editor.flagsEnabled = false;
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "PAN", "VOL"]);
        editor.flagsEnabled = true;
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "PAN", "VOL", "g"]);
        editor.flagDescriptors = [];
        editor.overrides = [];
    }

    function test_pitchLaneMovesBySemitones() {
        const x = editor.timeToX(150);
        const perSemitone = Math.max(4, editor.exprSpanPx(1) / 2 / editor.pitchLaneSemitones);
        editor.beginUnitValueDrag(1, "pitch_factor", x, 0);
        let value = editor.previewUnitValueDrag(x + perSemitone * 2.3, 0, 0);
        fuzzyCompare(value, Math.pow(2, 2 / 12), 1e-12);
        compare(editor.formatParamValue("pitch_factor", value), "+2");
        value = editor.previewUnitValueDrag(x - perSemitone * 1.5, 0, Qt.AltModifier);
        fuzzyCompare(value, Math.pow(2, -1.5 / 12), 1e-12);
        compare(editor.formatParamValue("pitch_factor", value), "-1.50");
        value = editor.previewUnitValueDrag(x + perSemitone * 100, 0, 0);
        fuzzyCompare(value, 4, 1e-12);
        editor.finishUnitValueDrag(false);
        compare(editor.formatParamValue("pitch_factor", 1), "0");

        editor.overrides = [{unit_index: 1, pitch_factor: Math.pow(2, -3 / 12)}];
        editor.selectedUnitIndex = 1;
        tryCompare(findChild(editor, "pitchSemitonesField"), "text", "-3.00");
    }

    function test_panLaneEditsLeftAndRight() {
        const x = editor.timeToX(150);
        const perUnit = editor.exprSpanPx(1) / 200;
        editor.beginUnitValueDrag(1, "pan", x, 0);
        let value = editor.previewUnitValueDrag(x - perUnit * 30, 0, 0);
        compare(value, -30);
        compare(editor.formatParamValue("pan", value), "L30");
        value = editor.previewUnitValueDrag(x + perUnit * 300, 0, 0);
        compare(value, 100);
        editor.finishUnitValueDrag(false);
        compare(editor.formatParamValue("pan", 0), "C");

        editor.overrides = [{position: 1, role: "mora", pan: 40}];
        editor.selectedUnitIndex = 1;
        const spin = findChild(editor, "panSpin");
        tryCompare(spin, "value", 40);
        compare(spin.displayText, "R40");
        compare(spin.valueFromText("l25", spin.locale), -25);
        compare(spin.valueFromText("c", spin.locale), 0);
        compare(spin.valueFromText("-150", spin.locale), -100);
        compare(spin.valueFromText("R", spin.locale), 40);
        editor.overrides = [];
    }

    function test_pitchLaneSkipsTransitions() {
        editor.units = [
            {position: 0, role: "mora", note_start_ms: 0, duration_ms: 100, pitch_factor: 1},
            {position: 1, role: "transition", note_start_ms: 100, duration_ms: 40, pitch_factor: 1},
            {position: 1, role: "mora", note_start_ms: 100, duration_ms: 100, pitch_factor: 1},
            {position: 2, role: "mora", note_start_ms: 200, duration_ms: 100, pitch_factor: 1}
        ];
        const x = editor.timeToX(120);
        compare(editor.exprHit(x, editor.exprLaneY(0) + editor.exprLaneH / 2).u, 2);
        compare(editor.exprHit(x, editor.exprLaneY(1) + editor.exprLaneH / 2).u, 1);
        editor.selectedUnitIndex = 1;
        compare(findChild(editor, "pitchSemitonesField").enabled, false);
    }

    function test_horizontalScrollBarMetricsSyncWithZoomAndOffset() {
        editor.zoomAt(3, 120);
        verify(editor.horizontalMaximum > 0);
        verify(editor.horizontalVisibleRatio < 1);
        editor.horizontalOffset = editor.horizontalMaximum / 2;
        fuzzyCompare(editor.currentScrollX, editor.horizontalOffset, 0.01);
        fuzzyCompare(editor.horizontalPosition, 0.5, 0.01);
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
    }

    SignalSpy {
        id: seekSpy
        target: editor
        signalName: "seekRequested"
    }

    function test_rulerMovesThePlaybackPosition() {
        editor.horizontalOffset = 0;
        const ruler = findChild(editor, "timeRulerMouse");
        verify(ruler !== null);
        const rollBar = findChild(editor, "rollScrollBar");
        fuzzyCompare(rollBar.mapToItem(editor, 0, 0).y, ruler.mapToItem(editor, 0, ruler.height).y, 0.5);
        seekSpy.clear();
        const y = ruler.height / 2;
        mousePress(ruler, editor.timeToX(200), y);
        mouseMove(ruler, editor.timeToX(400), y);
        mouseRelease(ruler, editor.timeToX(400), y);
        verify(seekSpy.count >= 2);
        fuzzyCompare(seekSpy.signalArguments[0][0], 200, 1);
        fuzzyCompare(seekSpy.signalArguments[seekSpy.count - 1][0], 400, 1);
        compare(editor.timeGridStepMs(), 100);
        editor.leadingMargin = 250;
        const times = editor.timeGridTimes(0, editor.timeToX(600));
        compare(times[0], 250);
        compare(times[1], 350);
        compare(times[times.length - 1], 550);
        editor.playbackMs = 200;
        const cursor = findChild(editor, "playbackCursor");
        verify(cursor.visible);
        fuzzyCompare(cursor.mapToItem(editor, 0, 0).y, ruler.mapToItem(editor, 0, 0).y, 0.5);
        editor.playbackMs = -1;
    }

    function viewXAt(time) {
        return editor.contentMargin + editor.frameInset + editor.keyboardWidth
                + editor.timeToX(time) - editor.horizontalOffset;
    }

    function rollYAt(y) {
        return findChild(editor, "rollScrollBar").mapToItem(editor, 0, y).y;
    }

    // 最後のノートの終わり（1200 ms）が表示の右端の近くに来るようにする。
    function useLongNotes() {
        timing.moraDurations = [400, 400, 400];
        timing.moraPositions = [0, 400, 800];
        editor.moraDurations = timing.moraDurations;
        editor.moraPositions = timing.moraPositions;
        editor.zoomFactor = 1;
        waitForRendering(editor);
        editor.horizontalOffset = editor.horizontalMaximum;
    }

    function test_lastNoteGrowsPastTheTimelineEnd() {
        timingSpy.clear();
        useLongNotes();
        const y = editor.noteY(2);
        editor.beginDrag(2, "duration", editor.timeToX(1200), y, false);
        editor.previewDrag(editor.timeToX(1500), y, 0);
        compare(editor.gestureDurations[2], 700);
        verify(editor.timelineDuration >= 1700);
        editor.finishDrag(false);
        compare(timingSpy.count, 1);
        compare(timing.moraDurations, [400, 400, 700]);
        editor.horizontalOffset = 0;
    }

    function test_holdingAtTheRightEdgeKeepsGrowingTheLastNote() {
        timingSpy.clear();
        useLongNotes();
        const start = editor.horizontalOffset;
        const y = rollYAt(editor.noteY(2));
        const end = viewXAt(1200);
        const edge = findChild(editor, "rollScrollBar").mapToItem(editor, 0, 0).x - 6;
        mousePress(editor, end - 2, y);
        mouseMove(editor, end + 10, y);
        mouseMove(editor, edge, y);
        tryVerify(() => editor.gestureDurations[2] === editor.timingEditor.maximumMoraDuration, 5000);
        verify(editor.horizontalOffset > start);
        mouseRelease(editor, edge, y);
        compare(timing.moraDurations, [400, 400, 1000]);
        editor.horizontalOffset = 0;
    }

    function test_lastNoteEndHasADraggableLine() {
        timingSpy.clear();
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
        const y = rollYAt(editor.noteY(2) > editor.rollHeight / 2 ? 6 : editor.rollHeight - 6);
        const touch = touchEvent(editor);
        const end = viewXAt(300);
        touch.press(0, editor, end + 8, y).commit();
        compare(editor.selectedBoundary, 3);
        touch.move(0, editor, end + 30, y).commit();
        touch.move(0, editor, end + 60, y).commit();
        touch.release(0, editor, end + 60, y).commit();
        compare(timingSpy.count, 1);
        compare(timing.moraDurations, [100, 100, 210]);
    }

    function test_touchLongPressActsAsShift() {
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
        editor.selectUnitWithModifiers(0, 0);
        seekSpy.clear();
        const x = viewXAt(240);
        const y = rollYAt(editor.noteY(2));
        const touch = touchEvent(editor);
        touch.press(0, editor, x, y).commit();
        wait(1000);
        touch.release(0, editor, x, y).commit();
        compare(editor.selectedUnitIndices, [0, 1, 2]);
        wait(350);
        compare(seekSpy.count, 0);
    }

    function test_twoFingerPinchZoomsAroundTheFingers() {
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
        const left = editor.contentMargin + editor.frameInset + editor.keyboardWidth;
        const x = viewXAt(150);
        const y = rollYAt(editor.rollHeight / 2);
        const time = editor.xToTime(editor.horizontalOffset + x - left);
        const touch = touchEvent(editor);
        touch.press(0, editor, x - 30, y).press(1, editor, x + 30, y).commit();
        for (let step = 1; step <= 8; ++step) {
            wait(16);
            touch.move(0, editor, x - 30 - step * 8, y).move(1, editor, x + 30 + step * 8, y).commit();
        }
        touch.release(0, editor, x - 94, y).release(1, editor, x + 94, y).commit();
        verify(editor.zoomFactor > 1.5);
        fuzzyCompare(editor.xToTime(editor.horizontalOffset + x - left), time, 5);
        compare(timing.moraPositions, [0, 100, 200]);
        compare(timing.points, [100, 0, -100]);
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
    }

    function test_pinchOnTheKeyboardChangesRowHeight() {
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth / 2;
        const y = rollYAt(editor.rollHeight / 2);
        const before = editor.rowHeight;
        const touch = touchEvent(editor);
        touch.press(0, editor, x, y - 20).press(1, editor, x, y + 20).commit();
        for (let step = 1; step <= 8; ++step) {
            wait(16);
            touch.move(0, editor, x, y - 20 - step * 6).move(1, editor, x, y + 20 + step * 6).commit();
        }
        touch.release(0, editor, x, y - 68).release(1, editor, x, y + 68).commit();
        verify(editor.rowHeight > before);
    }

    function test_uprightPinchOnTheRollChangesRowHeight() {
        editor.zoomFactor = 1;
        const x = viewXAt(150);
        const y = rollYAt(editor.rollHeight / 2);
        const before = editor.rowHeight;
        const touch = touchEvent(editor);
        touch.press(0, editor, x, y - 20).press(1, editor, x + 4, y + 20).commit();
        for (let step = 1; step <= 8; ++step) {
            wait(16);
            touch.move(0, editor, x, y - 20 - step * 6).move(1, editor, x + 4, y + 20 + step * 6).commit();
        }
        touch.release(0, editor, x, y - 68).release(1, editor, x + 4, y + 68).commit();
        verify(editor.rowHeight > before);
        compare(editor.zoomFactor, 1);
        compare(timing.moraPositions, [0, 100, 200]);
        compare(timing.points, [100, 0, -100]);
        editor.rowHeight = editor.defaultRowHeight;
    }

    function pinchOnTheRoll(from, to) {
        const x = viewXAt(150);
        const y = rollYAt(editor.rollHeight / 2);
        const touch = touchEvent(editor);
        touch.press(0, editor, x - from.x, y - from.y).press(1, editor, x + from.x, y + from.y).commit();
        for (let step = 1; step <= 8; ++step) {
            const dx = from.x + (to.x - from.x) * step / 8;
            const dy = from.y + (to.y - from.y) * step / 8;
            wait(16);
            touch.move(0, editor, x - dx, y - dy).move(1, editor, x + dx, y + dy).commit();
        }
        touch.release(0, editor, x - to.x, y - to.y).release(1, editor, x + to.x, y + to.y).commit();
    }

    function test_diagonalPinchZoomsBothAxes() {
        editor.zoomFactor = 1;
        const before = editor.rowHeight;
        pinchOnTheRoll({x: 30, y: 30}, {x: 90, y: 90});
        verify(editor.zoomFactor > 1.5);
        verify(editor.rowHeight > before * 1.5);
        compare(timing.moraPositions, [0, 100, 200]);
        compare(timing.points, [100, 0, -100]);
        editor.zoomFactor = 1;
        editor.rowHeight = editor.defaultRowHeight;
    }

    function test_turningTheFingersMovesTheZoomToTheOtherAxis() {
        editor.zoomFactor = 1;
        const before = editor.rowHeight;
        pinchOnTheRoll({x: 40, y: 40}, {x: 90, y: 0});
        verify(editor.zoomFactor > 1.5);
        verify(editor.rowHeight < before);
        editor.zoomFactor = 1;
        editor.rowHeight = editor.defaultRowHeight;
    }

    function test_draggingTheKeyboardColumnScrolls() {
        const x = editor.contentMargin + editor.frameInset + editor.keyboardWidth / 2;
        const touch = touchEvent(editor);
        editor.setRollScroll(editor.rollScrollMaximum / 2);
        const roll = editor.rollScrollY;
        const y = rollYAt(editor.rollHeight / 2);
        touch.press(0, editor, x, y).commit();
        touch.move(0, editor, x, y + 20).commit();
        touch.move(0, editor, x, y + 40).commit();
        touch.release(0, editor, x, y + 40).commit();
        compare(editor.rollScrollY, roll - 40);

        editor.lanesPreferredHeight = editor.lanesMinimumHeight;
        waitForRendering(editor);
        verify(editor.lanesScrollMaximum > 0);
        editor.setLanesScroll(0);
        const laneY = rollYAt(editor.lanesTop + editor.lanesViewHeight / 2);
        touch.press(0, editor, x, laneY).commit();
        touch.move(0, editor, x, laneY - 10).commit();
        touch.move(0, editor, x, laneY - 20).commit();
        touch.release(0, editor, x, laneY - 20).commit();
        compare(editor.lanesScrollY, Math.min(editor.lanesScrollMaximum, 20));
    }

    function test_touchFlickKeepsScrolling() {
        editor.zoomFactor = 3;
        editor.horizontalOffset = 0;
        const y = rollYAt(Math.abs(editor.noteY(1) - 6) > editor.rollHeight / 2 ? 6 : editor.rollHeight - 6);
        const x = viewXAt(250);
        const touch = touchEvent(editor);
        touch.press(0, editor, x, y).commit();
        for (let step = 1; step <= 5; ++step) {
            wait(16);
            touch.move(0, editor, x - step * 30, y).commit();
        }
        touch.release(0, editor, x - 150, y).commit();
        const released = editor.horizontalOffset;
        tryVerify(() => editor.horizontalOffset > released + 20, 1000);
        editor.zoomFactor = 1;
        editor.horizontalOffset = 0;
    }
}
