import QtQuick
import QtQuick.Controls
import QtTest
import "../qml/editors"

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
        waitForRendering(editor);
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
        const y = editor.frameY(desired);
        const target = editor.paintFrameTo(editor.timeToX(time), y, -1);
        compare(target, 5);
        fuzzyCompare(editor.frameTotalAt(target), desired, 0.1);
        compare(editor.manualFrames[target], -1150);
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
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "VOL", "g", "Mt"]);
        compare(editor.exprLaneY(2) - editor.exprLaneY(1), editor.exprLaneH + editor.flagLaneGap);
        compare(editor.exprLaneY(3) - editor.exprLaneY(2), editor.exprLaneH);

        const scrollBar = findChild(editor, "phonemeVerticalScrollBar");
        verify(scrollBar !== null);
        compare(scrollBar.policy, ScrollBar.AlwaysOff);
        const many = [];
        for (let index = 0; index < 17; ++index)
            many.push(numerical("F" + index));
        editor.flagDescriptors = many;
        compare(editor.exprLanes.length, 19);
        verify(editor.timelineContentHeight > editor.height);
        compare(scrollBar.policy, ScrollBar.AlwaysOn);
        const topRight = scrollBar.mapToItem(editor, scrollBar.width, 0);
        compare(topRight.x, editor.width);
        compare(topRight.y, 0);
        const horizontalBar = findChild(editor, "extendedPitchScrollBar");
        compare(scrollBar.mapToItem(editor, 0, scrollBar.height).y, horizontalBar.mapToItem(editor, 0, 0).y);
        const scrolled = () => scrollBar.position * editor.timelineContentHeight;
        mouseWheel(editor, editor.width / 2, editor.height / 2, 0, -120, Qt.NoButton, Qt.ShiftModifier);
        tryVerify(() => Math.abs(scrolled() - editor.exprLaneH * 2) < 0.5);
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
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "VOL"]);
        editor.flagsEnabled = true;
        compare(editor.exprLanes.map(lane => lane.code), ["PIT", "VOL", "g"]);
        editor.flagDescriptors = [];
        editor.overrides = [];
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
}
