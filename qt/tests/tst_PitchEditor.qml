import QtQuick
import QtTest
import "../qml/editors"

TestCase {
    name: "PitchEditor"
    when: windowShown
    visible: true
    width: 600
    height: 400

    PitchEditor {
        id: editor
        width: 560
        height: 320
    }

    SignalSpy {
        id: edits
        target: editor
        signalName: "pointsEdited"
    }

    SignalSpy {
        id: timingEdits
        target: editor
        signalName: "timingEdited"
    }

    function init() {
        editor.morae = [{mora: "か", pause: false}, {mora: "さ", pause: false},
                        {mora: "た", pause: false}];
        editor.points = [0, 0, 0];
        editor.autoPoints = [0, 0, 0];
        editor.moraDurations = [120, 120, 120];
        editor.moraPositions = [0, 120, 240];
        editor.horizontalOffset = 0;
        edits.clear();
        timingEdits.clear();
        waitForRendering(editor);
    }

    function test_dragPitchPointVertically() {
        mouseDrag(editor, editor.pointX(1), editor.pointY(1), 0, -30);
        verify(editor.points[1] > 0, "pitch point did not move vertically");
        compare(editor.points[0], 0);
        compare(edits.count, 1);
        compare(editor.moraPositions[1], 120);
    }

    function test_firstLabelIsNotClipped() {
        verify(editor.pointX(0) - editor.moraWidth / 2 >= 0,
               "the first mora label extends outside the viewport");
    }

    function test_timingBoundaryStillDragsHorizontally() {
        mouseDrag(editor, editor.pointX(1), 20, 15, 0);
        verify(editor.moraPositions[1] > 120);
        compare(editor.points[1], 0);
        compare(timingEdits.count, 1);
        compare(edits.count, 0);
    }

    function test_boundaryDragMovesFollowingByDefault() {
        mouseDrag(editor, editor.pointX(1), 20, 15, 0);
        verify(editor.moraPositions[1] > 120);
        compare(editor.moraPositions[2] - editor.moraPositions[1], 120);
        verify(editor.moraPositions[2] > 240);
        compare(timingEdits.count, 1);
    }

    function test_shiftBoundaryDragMovesOnlyBoundary() {
        mouseDrag(editor, editor.pointX(1), 20, 15, 0, Qt.LeftButton, Qt.ShiftModifier);
        verify(editor.moraPositions[1] > 120);
        compare(editor.moraPositions[2], 240);
        compare(timingEdits.count, 1);
    }

    function test_backgroundStillPans() {
        const morae = [];
        const points = [];
        const durations = [];
        const positions = [];
        for (let i = 0; i < 20; ++i) {
            morae.push({mora: "か", pause: false});
            points.push(0);
            durations.push(120);
            positions.push(i * 120);
        }
        editor.morae = morae;
        editor.points = points;
        editor.autoPoints = points;
        editor.moraDurations = durations;
        editor.moraPositions = positions;
        waitForRendering(editor);
        mouseDrag(editor, 250, 20, -70, 0);
        verify(editor.horizontalOffset > 0);
        compare(edits.count, 0);
        compare(timingEdits.count, 0);
    }

    function pinch(x, y, dx, dy) {
        const touch = touchEvent(editor);
        touch.press(0, editor, x - dx, y - dy).press(1, editor, x + dx, y + dy).commit();
        for (let step = 1; step <= 8; ++step) {
            wait(16);
            touch.move(0, editor, x - dx * (1 + step / 4), y - dy * (1 + step / 4))
                 .move(1, editor, x + dx * (1 + step / 4), y + dy * (1 + step / 4)).commit();
        }
        touch.release(0, editor, x - dx * 3, y - dy * 3).release(1, editor, x + dx * 3, y + dy * 3).commit();
    }

    function test_pinchZoomsWithoutMovingTheEditor() {
        const width = editor.moraWidth;
        const viewport = findChild(editor, "pitchViewport");
        pinch(editor.width / 2, editor.height / 2, 30, 0);
        verify(editor.moraWidth > width);
        compare(editor.verticalZoom, 1);
        compare(viewport.contentItem.scale, 1);
        compare(viewport.contentItem.rotation, 0);
        compare(viewport.contentItem.x, -viewport.contentX);
        compare(viewport.contentItem.y, 0);
        editor.moraWidth = width;
        tryCompare(editor, "moraWidth", width);
    }

    function test_uprightPinchZoomsVertically() {
        const width = editor.moraWidth;
        pinch(editor.width / 2, editor.height / 2, 0, 30);
        verify(editor.verticalZoom > 1);
        compare(editor.moraWidth, width);
        editor.verticalZoom = 1;
    }

    function test_longCanvasStaysViewportSized() {
        const morae = [], points = [], durations = [], positions = [];
        for (let i = 0; i < 500; ++i) {
            morae.push({mora: "か", pause: false});
            points.push(0);
            durations.push(120);
            positions.push(i * 120);
        }
        editor.morae = morae;
        editor.points = points;
        editor.autoPoints = points;
        editor.moraDurations = durations;
        editor.moraPositions = positions;
        waitForRendering(editor);
        const canvas = findChild(editor, "pitchCanvas");
        verify(canvas !== null);
        compare(canvas.width, editor.width);
        editor.horizontalOffset = editor.pointX(300) - 250;
        waitForRendering(editor);
        compare(canvas.x, editor.horizontalOffset);
        mouseDrag(editor, editor.pointX(300) - editor.horizontalOffset, editor.pointY(300), 0, -30);
        verify(editor.points[300] > 0);
        compare(editor.points[0], 0);
    }
}
