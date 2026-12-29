pragma ComponentBehavior: Bound

import QtQuick
import "../controls"
import "../QmlCore.js" as QmlCore
import "EditorCommon.js" as EditorCommon
import "EditorTiming.js" as EditorTiming
import "PitchPainter.js" as PitchPainter

Item {
    id: root
    activeFocusOnTab: true
    property var translator: ({})
    property string hudText: ""
    property real hudX: 0
    property real hudY: 0
    property int hoveredStrip: -1
    property int hoveredPoint: -1
    property bool hoveredEnd: false
    property var points: []
    property var autoPoints: []
    // 選択中の点（インデックス）。複数選択できる。
    property var selectedPoints: []
    // 矩形選択の範囲（グラフ座標）。ドラッグ中だけ値が入る。
    property var selectionBand: null
    // 縦方向の倍率。1 で全体を表示する。
    property real verticalZoom: 1
    readonly property real minimumVerticalZoom: 1
    readonly property real maximumVerticalZoom: 8
    // ピッチのスナップ。ドラッグ中だけ効く。
    property bool snapEnabled: true
    readonly property int snapCents: 10
    readonly property int keyboardStepCents: 10
    readonly property int fineStepCents: 1
    // 縦の表示範囲と編集できる範囲（±セント）。
    readonly property real pitchRange: 800
    readonly property real maximumPitchCents: 800
    property var morae: []
    property var moraDurations: []
    property var moraPositions: []
    property int defaultMoraDuration: 120
    property int defaultPauseDuration: 180
    readonly property int minimumMoraDuration: QmlCore.settingRange("mora_duration_ms").min
    readonly property int maximumMoraDuration: QmlCore.settingRange("mora_duration_ms").max
    readonly property int maximumPauseDuration: QmlCore.settingRange("pause_duration_ms").max
    property color accentColor: Theme.accentForeground
    property color axisColor: Theme.axisLine
    property color labelColor: Theme.viewText
    property real moraWidth: 64
    Behavior on moraWidth {
        // ピンチ中は指の動きに直接追従させる。
        enabled: !pinch.active
        NumberAnimation { duration: 90; easing.type: Easing.OutCubic }
    }
    property real sidePadding: moraWidth / 2 + 4
    signal pointsEdited(var points)
    signal pitchPointTouched(int index)
    signal timingEdited(var durations, var positions)
    property alias horizontalOffset: viewport.contentX
    readonly property real contentWidth: viewport.contentWidth
    readonly property real horizontalMaximum: EditorCommon.scrollMaximum(viewport.contentWidth, viewport.width)
    readonly property real horizontalVisibleRatio: EditorCommon.visibleRatio(viewport.contentWidth, viewport.width)
    readonly property real horizontalPosition: EditorCommon.scrollPosition(viewport.contentX, horizontalMaximum)

    readonly property real durationScale: defaultMoraDuration > 0 ? moraWidth / defaultMoraDuration : 0.5
    readonly property real graphWidth: Math.max(width, sidePadding * 2 + root.totalDuration() * durationScale)

    // モーラの長さ・位置・累積を入力が変わったときに一度だけ求め、描画のたびに先頭から足し直さない。
    readonly property var timing: EditorTiming.timingState(root)

    function normalizedPositions(values) {
        return EditorTiming.normalizedPositions(values);
    }

    function positionAt(index) {
        return EditorTiming.positionAt(root, root.timing, index);
    }

    function endTime() {
        return EditorTiming.endTime(root, root.timing);
    }

    function durationAt(index) {
        return EditorTiming.durationAt(root, root.timing, index);
    }

    function durationFromPositions(index) {
        return EditorTiming.durationFromPositions(root, root.timing, index);
    }

    function totalDuration() {
        return EditorTiming.totalDuration(root, root.timing);
    }

    function durationIsEditable(index) {
        return EditorTiming.durationIsEditable(root, index);
    }

    function minimumDurationAt(index) {
        return EditorTiming.minimumDurationAt(root, index);
    }

    function maximumDurationAt(index) {
        return EditorTiming.maximumDurationAt(root, index);
    }

    function pointIsEditable(index) {
        return EditorTiming.pointIsEditable(root, index);
    }

    function editablePointIndices() {
        const values = [];
        for (let index = 0; index < root.points.length; ++index) {
            if (root.pointIsEditable(index))
                values.push(index);
        }
        return values;
    }

    function isPointSelected(index) {
        return root.selectedPoints.indexOf(index) >= 0;
    }

    function setSelectedPoints(values) {
        const unique = [];
        for (const value of values) {
            const index = Number(value);
            if (index >= 0 && index < root.points.length && root.pointIsEditable(index)
                    && unique.indexOf(index) < 0)
                unique.push(index);
        }
        unique.sort((a, b) => a - b);
        if (unique.length === root.selectedPoints.length
                && unique.every((value, position) => value === root.selectedPoints[position]))
            return;
        root.selectedPoints = unique;
        canvas.requestPaint();
    }

    function selectPoint(index, additive) {
        if (!root.pointIsEditable(index))
            return;
        if (!additive) {
            root.setSelectedPoints([index]);
            return;
        }
        const values = root.selectedPoints.slice();
        const position = values.indexOf(index);
        if (position >= 0)
            values.splice(position, 1);
        else
            values.push(index);
        root.setSelectedPoints(values);
    }

    function clearSelection() {
        root.setSelectedPoints([]);
    }

    function selectAllPoints() {
        root.setSelectedPoints(root.editablePointIndices());
    }

    // stepSelectionは、選択を隣の点へ移す。端まで来たら false を返してフォーカス移動に譲る。
    function stepSelection(direction) {
        const indices = root.editablePointIndices();
        if (!indices.length)
            return false;
        const current = root.selectedPoints.length
                ? root.selectedPoints[root.selectedPoints.length - 1] : -1;
        let position = indices.indexOf(current);
        if (position < 0)
            position = direction > 0 ? -1 : indices.length;
        const next = position + direction;
        if (next < 0 || next >= indices.length)
            return false;
        root.setSelectedPoints([indices[next]]);
        return true;
    }

    // extendSelectionは、Shift+矢印で選択範囲を広げる・縮める。
    function extendSelection(direction) {
        const indices = root.editablePointIndices();
        if (!indices.length)
            return false;
        if (direction < 0) {
            if (!root.selectedPoints.length)
                return false;
            const values = root.selectedPoints.slice();
            values.pop();
            root.setSelectedPoints(values);
            return true;
        }
        const last = root.selectedPoints.length
                ? root.selectedPoints[root.selectedPoints.length - 1] : -1;
        const next = indices.indexOf(last) + 1;
        if (next >= indices.length)
            return false;
        const values = root.selectedPoints.slice();
        values.push(indices[next]);
        root.setSelectedPoints(values);
        return true;
    }

    function pointsInBand(band) {
        const values = [];
        if (!band)
            return values;
        const left = Math.min(band.x0, band.x1);
        const right = Math.max(band.x0, band.x1);
        const top = Math.min(band.y0, band.y1);
        const bottom = Math.max(band.y0, band.y1);
        for (let index = 0; index < root.points.length; ++index) {
            if (!root.pointIsEditable(index))
                continue;
            const x = root.pointX(index);
            const y = root.pointY(index);
            if (x >= left && x <= right && y >= top && y <= bottom)
                values.push(index);
        }
        return values;
    }

    function snapPitch(cents) {
        return EditorCommon.snap(cents, root.snapCents, root.snapEnabled);
    }

    function zoomVertical(factor) {
        const next = EditorCommon.clamp(root.verticalZoom * factor,
                                        root.minimumVerticalZoom, root.maximumVerticalZoom);
        if (next === root.verticalZoom)
            return;
        root.verticalZoom = next;
        canvas.requestPaint();
    }

    // 横方向の倍率を変え、指の下の時刻が動かないようにスクロール位置を合わせる。
    function zoomHorizontal(factor, anchorX, anchorTime) {
        const next = EditorCommon.clamp(root.moraWidth * factor, 32, 192);
        if (next === root.moraWidth)
            return;
        root.moraWidth = next;
        // 倍率は Behavior で補間されるため、新しい倍率から直接計算する。
        const scale = root.defaultMoraDuration > 0 ? next / root.defaultMoraDuration : 0.5;
        const padding = next / 2 + 4;
        const contentWidth = Math.max(root.width, padding * 2 + root.totalDuration() * scale);
        const maximum = EditorCommon.scrollMaximum(contentWidth, viewport.width);
        viewport.contentX = Math.max(0, Math.min(maximum, padding + anchorTime * scale - anchorX));
    }

    function timeAtViewportX(x) {
        return Math.max(0, EditorCommon.xToPosition(viewport.contentX + x, root.sidePadding,
                                                    root.durationScale));
    }

    function pointX(index) {
        return EditorCommon.positionToX(root.positionAt(index), root.sidePadding, root.durationScale);
    }

    function columnWidth(index) {
        let width = root.moraWidth;
        if (index > 0)
            width = Math.min(width, root.pointX(index) - root.pointX(index - 1));
        if (index + 1 < root.morae.length)
            width = Math.min(width, root.pointX(index + 1) - root.pointX(index));
        return Math.max(0, width);
    }

    function durationValuesFromPositions() {
        return EditorTiming.durationValuesFromPositions(root, root.timing);
    }

    function currentPositionValues() {
        return EditorTiming.currentPositionValues(root, root.timing);
    }

    function updatePositionAt(index, x, moveFollowing) {
        if (!root.durationIsEditable(index))
            return;
        if (index === 0)
            return;
        const next = root.timingWithPositionAt(index, (x - root.sidePadding) / root.durationScale, moveFollowing);
        root.moraPositions = next.positions;
        root.moraDurations = next.durations;
        canvas.requestPaint();
    }

    function timingWithPositionAt(index, cursor, moveFollowing) {
        return EditorTiming.timingWithPositionAt(root, root.timing, index, cursor, moveFollowing);
    }

    function setPositionAtMS(index, value, moveFollowing, preview) {
        if (!Number.isFinite(Number(value)) || !root.durationIsEditable(index))
            return;
        root.updatePositionAt(index,
                root.sidePadding + Math.max(0, Number(value)) * root.durationScale,
                moveFollowing === true);
        if (preview === true) {
            canvas.requestPaint();
            return;
        }
        root.timingEdited(root.moraDurations.slice(), root.moraPositions.slice());
        canvas.requestPaint();
    }

    function timingWithDurationAt(index, value) {
        return EditorTiming.timingWithDurationAt(root, root.timing, index, value);
    }

    function setDurationAtMS(index, value, preview) {
        if (!Number.isFinite(Number(value)) || !root.durationIsEditable(index))
            return;
        const next = root.timingWithDurationAt(index, value);
        root.moraPositions = next.positions;
        root.moraDurations = next.durations;
        if (preview === true) {
            canvas.requestPaint();
            return;
        }
        root.timingEdited(root.moraDurations.slice(), root.moraPositions.slice());
        canvas.requestPaint();
    }

    function updateEndPositionAt(x) {
        const count = root.morae.length;
        if (!count || !root.durationIsEditable(count - 1))
            return;
        const start = root.positionAt(count - 1);
        const cursor = (x - root.sidePadding) / root.durationScale;
        const durations = root.moraDurations.slice();
        durations[count - 1] = Math.max(root.minimumDurationAt(count - 1),
                                        Math.min(root.maximumDurationAt(count - 1),
                                                 cursor - start));
        root.moraDurations = durations;
        canvas.requestPaint();
    }

    function resetSingleDurationAt(index) {
        if (!root.durationIsEditable(index))
            return false;
        const count = root.morae.length;
        const positions = (root.moraPositions || []).slice();
        for (let position = 0; position < count; ++position)
            positions[position] = root.positionAt(position);
        const targetDuration = root.morae[index].pause
                ? root.defaultPauseDuration : root.defaultMoraDuration;
        const current = root.durationFromPositions(index);
        if (Math.abs(current - targetDuration) < 0.5)
            return false;
        if (index + 1 < count) {
            const lower = positions[index] + root.minimumDurationAt(index);
            const upper = index + 2 < count
                          ? positions[index + 2] - root.minimumDurationAt(index + 1)
                          : Math.max(positions[index] + targetDuration,
                                     root.endTime() + root.maximumDurationAt(index));
            positions[index + 1] = Math.max(lower, Math.min(upper, positions[index] + targetDuration));
        } else {
            const durations = (root.moraDurations || []).slice();
            durations[index] = targetDuration;
            root.moraDurations = durations;
        }
        root.moraPositions = root.normalizedPositions(positions);
        return true;
    }

    function resetDurationAt(index) {
        if (!root.durationIsEditable(index))
            return;
        const start = Math.max(0, index - 1);
        const end = Math.min(root.morae.length - 1, index + 1);
        let changed = false;
        for (let position = start; position <= end; ++position) {
            if (!root.durationIsEditable(position))
                continue;
            if (root.resetSingleDurationAt(position))
                changed = true;
        }
        if (!changed)
            return;
        root.moraDurations = root.durationValuesFromPositions();
        root.timingEdited(root.moraDurations.slice(), root.moraPositions.slice());
        canvas.requestPaint();
    }

    function updatePitchAt(index, y, snap) {
        if (index < 0 || index >= root.points.length || !root.pointIsEditable(index))
            return;
        const center = canvas.height / 2;
        const desired = Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents,
                (center - y) / root.pitchScale(canvas.height)));
        const automatic = index < root.autoPoints.length ? Number(root.autoPoints[index]) : 0;
        const target = Math.round((snap === false ? desired : root.snapPitch(desired))
                - (Number.isFinite(automatic) ? automatic : 0));
        root.moveSelectedPoints(index, target);
    }

    // pitchMoveRangeは、選択中の点が編集範囲を出ない移動量を返す。
    function pitchMoveRange(indices, values) {
        let lower = Number.NEGATIVE_INFINITY;
        let upper = Number.POSITIVE_INFINITY;
        for (const position of indices) {
            const automatic = position < root.autoPoints.length
                    ? Number(root.autoPoints[position]) : 0;
            const base = Number.isFinite(automatic) ? automatic : 0;
            const value = Number(values[position]) || 0;
            lower = Math.max(lower, -root.maximumPitchCents - base - value);
            upper = Math.min(upper, root.maximumPitchCents - base - value);
        }
        return {lower: lower, upper: upper};
    }

    function moveSelectedPoints(index, target) {
        const values = root.points.slice();
        const current = Number(values[index]);
        const delta = Number(target) - (Number.isFinite(current) ? current : 0);
        if (!Number.isFinite(delta))
            return;
        const indices = root.isPointSelected(index) ? root.selectedPoints.slice() : [index];
        const range = root.pitchMoveRange(indices, values);
        const moved = Math.max(range.lower, Math.min(range.upper, delta));
        if (Math.abs(moved) < 1e-9)
            return;
        for (const position of indices)
            values[position] = (Number(values[position]) || 0) + moved;
        root.pitchPointTouched(index);
        root.points = values;
        canvas.requestPaint();
    }

    function nudgeSelectedPitch(deltaCents) {
        const indices = root.selectedPoints.slice();
        if (!indices.length)
            return;
        const values = root.points.slice();
        const range = root.pitchMoveRange(indices, values);
        const moved = Math.max(range.lower, Math.min(range.upper, deltaCents));
        if (Math.abs(moved) < 1e-9)
            return;
        for (const position of indices)
            values[position] = (Number(values[position]) || 0) + moved;
        root.pitchPointTouched(indices[0]);
        root.points = values;
        root.pointsEdited(values.slice());
        canvas.requestPaint();
    }

    function resetPoints(indices) {
        const values = root.points.slice();
        let changed = false;
        for (const position of indices) {
            if (!root.pointIsEditable(position))
                continue;
            if (Number(values[position]) !== 0) {
                values[position] = 0;
                changed = true;
            }
        }
        if (!changed)
            return;
        root.pitchPointTouched(indices[0]);
        root.points = values;
        root.pointsEdited(values.slice());
        canvas.requestPaint();
    }

    function resetPitchAt(index) {
        if (!root.pointIsEditable(index))
            return;
        root.resetPoints([index]);
    }

    function resetSelectedPoints() {
        root.resetPoints(root.selectedPoints.slice());
    }

    function pitchScale(height) {
        return Math.max(.05, Math.min(.36, height / 760)) * 300 / root.pitchRange
                * root.verticalZoom;
    }

    function pitchAt(index) {
        const automatic = index < root.autoPoints.length ? Number(root.autoPoints[index]) : 0;
        const manual = index < root.points.length ? Number(root.points[index]) : 0;
        return (Number.isFinite(automatic) ? automatic : 0)
                + (Number.isFinite(manual) ? manual : 0);
    }

    function nearestEditablePoint(x) {
        let best = -1;
        let distance = Number.POSITIVE_INFINITY;
        for (let index = 0; index < root.points.length; ++index) {
            if (!root.pointIsEditable(index))
                continue;
            const candidateDistance = Math.abs(root.pointX(index) - x);
            if (candidateDistance < distance) {
                best = index;
                distance = candidateDistance;
            }
        }
        return best;
    }

    function pitchTextAt(index) {
        const value = Math.round(root.pitchAt(index));
        return (value >= 0 ? "+" : "") + value + " cent";
    }

    function timingTextAt(index) {
        return Math.round(root.positionAt(index)) + " ms / "
                + Math.round(root.durationAt(index)) + " ms";
    }

    function pointY(index) {
        return canvas.height / 2 - root.pitchAt(index) * root.pitchScale(canvas.height);
    }

    function grabbablePoint(x, y) {
        const best = root.nearestEditablePoint(x);
        if (best < 0)
            return -1;
        if (Math.abs(x - root.pointX(best)) > 16)
            return -1;
        if (Math.abs(y - root.pointY(best)) > 20)
            return -1;
        return best;
    }

    function hoverPointForStrip(index, canvasX, canvasY) {
        if (!root.pointIsEditable(index))
            return -1;
        return root.grabbablePoint(canvasX, canvasY) === index ? index : -1;
    }

    Flickable {
        id: viewport
        objectName: "pitchViewport"
        anchors.fill: parent
        clip: true
        contentWidth: root.graphWidth
        contentHeight: height
        boundsBehavior: Flickable.StopAtBounds
        interactive: false
        onContentXChanged: canvas.requestPaint()

        Item {
            id: graph
            width: root.graphWidth
            height: viewport.height

            Canvas {
                id: canvas
                objectName: "pitchCanvas"
                x: viewport.contentX
                width: viewport.width
                height: Math.max(0, viewport.height - 64)
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
                onPaint: PitchPainter.paint(getContext("2d"), root, viewport, x, Qt, Theme,
                                            width, height)
            }

            // 編集を優先するため、背景操作はハンドルより下に置く。
            MouseArea {
                id: backgroundPan
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 64
                z: 1
                cursorShape: Qt.OpenHandCursor
                property real startContentX: 0
                property real startFingerX: 0
                property real pressX: 0
                property real pressY: 0
                property bool moved: false
                property bool banding: false
                property bool additive: false
                onPressed: mouse => {
                    root.forceActiveFocus();
                    startContentX = viewport.contentX;
                    startFingerX = mapToItem(viewport, mouse.x, mouse.y).x;
                    const point = mapToItem(graph, mouse.x, mouse.y);
                    pressX = point.x;
                    pressY = point.y;
                    moved = false;
                    banding = false;
                    additive = (mouse.modifiers & Qt.ShiftModifier) !== 0;
                }
                onPositionChanged: mouse => {
                    if (!pressed)
                        return;
                    const point = mapToItem(graph, mouse.x, mouse.y);
                    if (Math.max(Math.abs(point.x - pressX), Math.abs(point.y - pressY)) >= 3)
                        moved = true;
                    // Shift+ドラッグは矩形選択、それ以外は横スクロール。
                    if (additive) {
                        if (!moved)
                            return;
                        banding = true;
                        root.selectionBand = {x0: pressX, y0: pressY,
                                              x1: point.x, y1: point.y};
                        canvas.requestPaint();
                        return;
                    }
                    const maximum = Math.max(0, viewport.contentWidth - viewport.width);
                    if (maximum <= 0)
                        return;
                    const fingerX = mapToItem(viewport, mouse.x, mouse.y).x;
                    viewport.contentX = Math.max(0, Math.min(maximum,
                            startContentX - (fingerX - startFingerX)));
                }
                onReleased: {
                    if (banding) {
                        const values = root.selectedPoints.slice();
                        for (const index of root.pointsInBand(root.selectionBand)) {
                            if (values.indexOf(index) < 0)
                                values.push(index);
                        }
                        root.setSelectedPoints(values);
                    } else if (!additive && !moved) {
                        root.clearSelection();
                    }
                    banding = false;
                    root.selectionBand = null;
                    canvas.requestPaint();
                }
                onCanceled: {
                    banding = false;
                    root.selectionBand = null;
                    canvas.requestPaint();
                }
            }

            Item {
                width: root.graphWidth
                height: 64
                anchors.left: parent.left
                anchors.bottom: parent.bottom
                Repeater {
                    model: root.visible ? root.morae.length : 0
                    delegate: Column {
                        id: pointColumn
                        required property int index
                        readonly property var moraData: root.morae[index] || ({})
                        width: root.columnWidth(pointColumn.index)
                        height: parent.height
                        x: root.pointX(pointColumn.index) - width / 2
                        spacing: 1
                        clip: true

                        Text {
                            width: parent.width
                            text: pointColumn.moraData.mora || root.translator.tr("pitch.emptyMora")
                            horizontalAlignment: Text.AlignHCenter
                            color: root.labelColor
                            elide: Text.ElideRight
                        }
                        TextInput {
                            width: Math.max(0, parent.width - 8)
                            height: 24
                            anchors.horizontalCenter: parent.horizontalCenter
                            visible: root.pointIsEditable(pointColumn.index)
                            text: pointColumn.index < root.points.length ? Math.round(root.pitchAt(pointColumn.index)).toString() : "0"
                            horizontalAlignment: TextInput.AlignHCenter
                            color: root.labelColor
                            selectByMouse: true
                            validator: IntValidator {
                                bottom: -root.maximumPitchCents
                                top: root.maximumPitchCents
                            }
                            onEditingFinished: {
                                const parsed = parseInt(text);
                                if (isNaN(parsed)) {
                                    text = Math.round(root.pitchAt(pointColumn.index)).toString();
                                    return;
                                }
                                const values = root.points.slice();
                                const automatic = pointColumn.index < root.autoPoints.length
                                        ? Number(root.autoPoints[pointColumn.index]) : 0;
                                values[pointColumn.index] = Math.round(
                                        Math.max(-root.maximumPitchCents, Math.min(root.maximumPitchCents, parsed))
                                        - (Number.isFinite(automatic) ? automatic : 0));
                                root.points = values;
                                root.pitchPointTouched(pointColumn.index);
                                root.pointsEdited(values.slice());
                            }
                        }
                        Text {
                            width: parent.width
                            text: root.durationIsEditable(pointColumn.index)
                                  ? Math.round(root.durationAt(pointColumn.index)) + " ms" : ""
                            horizontalAlignment: Text.AlignHCenter
                            elide: Text.ElideRight
                            color: root.labelColor
                            opacity: 0.75
                            font.pixelSize: Theme.fontXSmall

                            MouseArea {
                                anchors.fill: parent
                                onDoubleClicked: root.resetDurationAt(pointColumn.index)
                            }
                        }
                    }
                }
            }

            Repeater {
                model: root.visible ? root.morae.length : 0
                delegate: Item {
                    required property int index
                    visible: index > 0 && root.durationIsEditable(index)
                    x: root.pointX(index) - width / 2
                    width: 14
                    height: parent.height - 64
                    z: 2

                    MouseArea {
                        id: stripArea
                        anchors.fill: parent
                        property real pressX: 0
                        property bool dragging: false
                        property bool moveFollowing: true
                        cursorShape: Qt.SizeHorCursor
                        hoverEnabled: true
                        onContainsMouseChanged: {
                            if (!containsMouse && !pressed) {
                                const prevStrip = root.hoveredStrip;
                                const prevPoint = root.hoveredPoint;
                                if (root.hoveredStrip === index)
                                    root.hoveredStrip = -1;
                                if (root.hoveredPoint === index)
                                    root.hoveredPoint = -1;
                                if (root.hoveredStrip !== prevStrip
                                        || root.hoveredPoint !== prevPoint)
                                    canvas.requestPaint();
                            }
                        }
                        onPressed: mouse => {
                            const canvasPoint = mapToItem(graph, mouse.x, mouse.y);
                            if (root.hoverPointForStrip(index, canvasPoint.x, canvasPoint.y) === index) {
                                mouse.accepted = false;
                                return;
                            }
                            const point = mapToItem(graph, mouse.x, mouse.y);
                            pressX = point.x;
                            dragging = false;
                            moveFollowing = true;
                            root.hoveredStrip = index;
                            canvas.requestPaint();
                        }
                        onPositionChanged: mouse => {
                            if (!pressed) {
                                const prevStrip = root.hoveredStrip;
                                const prevPoint = root.hoveredPoint;
                                root.hoveredStrip = index;
                                const canvasPoint = mapToItem(graph, mouse.x, mouse.y);
                                root.hoveredPoint = root.hoverPointForStrip(
                                        index, canvasPoint.x, canvasPoint.y);
                                if (root.hoveredStrip !== prevStrip
                                        || root.hoveredPoint !== prevPoint)
                                    canvas.requestPaint();
                                return;
                            }
                            const point = mapToItem(graph, mouse.x, mouse.y);
                            if (!dragging && Math.abs(point.x - pressX) < 3)
                                return;
                            if (!dragging) {
                                dragging = true;
                                moveFollowing = (mouse.modifiers & Qt.ShiftModifier) === 0;
                            }
                            root.updatePositionAt(index, point.x, moveFollowing);
                            EditorCommon.showHud(root, point.x + 14, point.y - 40,
                                    root.timingTextAt(index)
                                    + (!moveFollowing ? "  (Shift)" : ""));
                        }
                        onReleased: {
                            if (dragging) {
                                root.timingEdited(root.moraDurations.slice(),
                                                  root.moraPositions.slice());
                            }
                            dragging = false;
                            moveFollowing = true;
                            EditorCommon.hideHud(root);
                            if (!containsMouse) {
                                if (root.hoveredStrip === index)
                                    root.hoveredStrip = -1;
                                if (root.hoveredPoint === index)
                                    root.hoveredPoint = -1;
                                canvas.requestPaint();
                            }
                        }
                        onCanceled: {
                            dragging = false;
                            moveFollowing = true;
                            EditorCommon.hideHud(root);
                        }
                    }
                }
            }

            Item {
                visible: root.morae.length > 0 && root.durationIsEditable(root.morae.length - 1)
                x: root.sidePadding + root.endTime() * root.durationScale - width / 2
                width: 14
                height: parent.height - 64
                z: 2

                MouseArea {
                    id: endArea
                    anchors.fill: parent
                    property real pressX: 0
                    property bool dragging: false
                    cursorShape: Qt.SizeHorCursor
                    hoverEnabled: true
                    onContainsMouseChanged: {
                        if (!pressed) {
                            root.hoveredEnd = containsMouse;
                            canvas.requestPaint();
                        }
                    }
                    onPressed: mouse => {
                        pressX = mapToItem(graph, mouse.x, mouse.y).x;
                        dragging = false;
                        root.hoveredEnd = true;
                        canvas.requestPaint();
                    }
                    onPositionChanged: mouse => {
                        if (!pressed)
                            return;
                        const point = mapToItem(graph, mouse.x, mouse.y);
                        if (!dragging && Math.abs(point.x - pressX) < 3)
                            return;
                        dragging = true;
                        root.updateEndPositionAt(point.x);
                        EditorCommon.showHud(root, point.x + 14, point.y - 40,
                                Math.round(root.durationAt(root.morae.length - 1)) + " ms");
                    }
                    onReleased: {
                        if (dragging) {
                            root.timingEdited(root.moraDurations.slice(),
                                              root.moraPositions.slice());
                        }
                        dragging = false;
                        EditorCommon.hideHud(root);
                        if (!containsMouse) {
                            root.hoveredEnd = false;
                            canvas.requestPaint();
                        }
                    }
                    onCanceled: {
                        dragging = false;
                        EditorCommon.hideHud(root);
                        root.hoveredEnd = false;
                        canvas.requestPaint();
                    }
                    onDoubleClicked: root.resetDurationAt(root.morae.length - 1)
                }
            }

            Item {
                width: graph.width
                height: canvas.height
                // 点の周囲だけ前面に置き、線と背景の操作を遮らない。
                z: 3

                Repeater {
                    model: root.visible ? root.morae.length : 0
                    delegate: MouseArea {
                        required property int index
                        visible: root.pointIsEditable(index)
                        x: root.pointX(index) - width / 2
                        y: root.pointY(index) - height / 2
                        width: 32
                        height: 40
                        hoverEnabled: true
                        preventStealing: true
                        cursorShape: Qt.SizeVerCursor
                        property real pressX: 0
                        property real pressY: 0
                        property bool dragging: false
                        property bool additive: false
                        property bool wasSelected: false

                        onEntered: {
                            if (root.hoveredPoint !== index) {
                                root.hoveredPoint = index;
                                canvas.requestPaint();
                            }
                        }
                        onExited: {
                            if (!pressed && root.hoveredPoint === index) {
                                root.hoveredPoint = -1;
                                canvas.requestPaint();
                            }
                        }
                        // 押下では選択だけ行い、値は動かさない。
                        onPressed: mouse => {
                            const point = mapToItem(graph, mouse.x, mouse.y);
                            pressX = point.x;
                            pressY = point.y;
                            dragging = false;
                            additive = (mouse.modifiers & Qt.ShiftModifier) !== 0;
                            wasSelected = root.isPointSelected(index);
                            root.forceActiveFocus();
                            if (additive)
                                root.selectPoint(index, true);
                            else if (!wasSelected)
                                root.selectPoint(index, false);
                            root.hoveredPoint = index;
                            canvas.requestPaint();
                        }
                        onPositionChanged: mouse => {
                            if (!pressed)
                                return;
                            const point = mapToItem(graph, mouse.x, mouse.y);
                            if (!dragging) {
                                if (Math.max(Math.abs(point.x - pressX),
                                             Math.abs(point.y - pressY)) < 3)
                                    return;
                                dragging = true;
                            }
                            root.hoveredPoint = index;
                            root.updatePitchAt(index, point.y,
                                    (mouse.modifiers & Qt.AltModifier) === 0);
                            EditorCommon.showHud(root, point.x + 14, point.y - 40,
                                                 root.pitchTextAt(index));
                        }
                        onReleased: {
                            if (dragging) {
                                root.pointsEdited(root.points.slice());
                                EditorCommon.hideHud(root);
                            } else if (!additive && wasSelected) {
                                root.selectPoint(index, false);
                            }
                            dragging = false;
                            if (!containsMouse)
                                root.hoveredPoint = -1;
                            canvas.requestPaint();
                        }
                        onDoubleClicked: root.resetPitchAt(index)
                        onCanceled: {
                            dragging = false;
                            EditorCommon.hideHud(root);
                            root.hoveredPoint = -1;
                            canvas.requestPaint();
                        }
                    }
                }
            }

            DragHud {
                x: Math.max(4, Math.min(graph.width - width - 4, root.hudX))
                y: Math.max(4, Math.min(graph.height - height - 4, root.hudY))
                hudText: root.hudText
                z: 10
            }
        }

        PinchHandler {
            id: pinch
            target: null
            property var fingers: ({})
            property bool vertical: false
            property real lastScale: 1
            property real anchorX: 0
            property real anchorTime: 0
            onGrabChanged: (transition, point) => {
                if (transition === PointerDevice.GrabExclusive)
                    fingers[point.id] = {x: point.scenePosition.x, y: point.scenePosition.y};
                else if (transition === PointerDevice.UngrabExclusive
                         || transition === PointerDevice.CancelGrabExclusive)
                    delete fingers[point.id];
            }
            onActiveChanged: {
                if (!active)
                    return;
                lastScale = 1;
                vertical = EditorCommon.fingersUpright(fingers);
                // centroid は contentItem の座標なので、表示位置に直す。
                anchorX = viewport.mapFromItem(null, centroid.scenePosition).x;
                anchorTime = root.timeAtViewportX(anchorX);
            }
            onScaleChanged: {
                if (!active || activeScale <= 0 || lastScale <= 0)
                    return;
                const factor = activeScale / lastScale;
                lastScale = activeScale;
                if (vertical)
                    root.zoomVertical(factor);
                else
                    root.zoomHorizontal(factor, anchorX, anchorTime);
            }
        }

        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => {
                if ((event.modifiers & Qt.ControlModifier) !== 0) {
                    const factor = event.angleDelta.y > 0 ? 1.15 : 1 / 1.15;
                    root.moraWidth = Math.max(32, Math.min(192, root.moraWidth * factor));
                } else if ((event.modifiers & Qt.ShiftModifier) !== 0) {
                    const delta = event.angleDelta.y !== 0 ? event.angleDelta.y
                                                           : event.angleDelta.x;
                    if (delta !== 0)
                        root.zoomVertical(delta > 0 ? 1.25 : 1 / 1.25);
                } else {
                    const delta = event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x;
                    const maximum = Math.max(0, viewport.contentWidth - viewport.width);
                    scrollAnimation.stop();
                    scrollAnimation.from = viewport.contentX;
                    scrollAnimation.to = Math.max(0, Math.min(maximum, viewport.contentX - delta));
                    scrollAnimation.restart();
                }
                event.accepted = true;
            }
        }

        NumberAnimation {
            id: scrollAnimation
            target: viewport
            property: "contentX"
            duration: 130
            easing.type: Easing.OutCubic
        }
    }

    // 文字入力中はキー操作を奪わない。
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

    // Delete は発話削除のショートカットと競合する。点を選んでいるときだけ編集側が受け取る。
    Keys.onShortcutOverride: event => {
        if (root.keyboardActive && root.selectedPoints.length > 0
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
            if (shift ? root.extendSelection(-1) : root.stepSelection(-1))
                event.accepted = true;
            return;
        case Qt.Key_Right:
            if (shift ? root.extendSelection(1) : root.stepSelection(1))
                event.accepted = true;
            return;
        case Qt.Key_Up:
            root.nudgeSelectedPitch(shift ? root.fineStepCents : root.keyboardStepCents);
            event.accepted = true;
            return;
        case Qt.Key_Down:
            root.nudgeSelectedPitch(shift ? -root.fineStepCents : -root.keyboardStepCents);
            event.accepted = true;
            return;
        case Qt.Key_Delete:
        case Qt.Key_Backspace:
            root.resetSelectedPoints();
            event.accepted = true;
            return;
        case Qt.Key_A:
            if (control) {
                root.selectAllPoints();
                event.accepted = true;
            }
            return;
        case Qt.Key_Escape:
            root.clearSelection();
            event.accepted = true;
            return;
        case Qt.Key_S:
            if (!control) {
                root.snapEnabled = !root.snapEnabled;
                event.accepted = true;
            }
            return;
        case Qt.Key_Plus:
        case Qt.Key_Equal:
            root.zoomVertical(1.25);
            event.accepted = true;
            return;
        case Qt.Key_Minus:
            root.zoomVertical(1 / 1.25);
            event.accepted = true;
            return;
        case Qt.Key_0:
            root.verticalZoom = 1;
            event.accepted = true;
            return;
        }
    }

    function requestCanvasPaint() {
        if (root.visible)
            canvas.requestPaint();
    }

    onVisibleChanged: {
        if (visible)
            canvas.requestPaint();
    }
    onPointsChanged: {
        // 点が減ったら選択から外す。
        if (root.selectedPoints.length)
            root.setSelectedPoints(root.selectedPoints);
        root.requestCanvasPaint();
    }
    onAutoPointsChanged: root.requestCanvasPaint()
    onAccentColorChanged: root.requestCanvasPaint()
    onAxisColorChanged: root.requestCanvasPaint()
    onMoraeChanged: {
        if (root.selectedPoints.length)
            root.setSelectedPoints(root.selectedPoints);
        root.requestCanvasPaint();
    }
    onMoraDurationsChanged: root.requestCanvasPaint()
    onMoraPositionsChanged: root.requestCanvasPaint()
    onMoraWidthChanged: root.requestCanvasPaint()
    onDefaultMoraDurationChanged: root.requestCanvasPaint()
    onDefaultPauseDurationChanged: root.requestCanvasPaint()
    onSelectedPointsChanged: root.requestCanvasPaint()
    onVerticalZoomChanged: root.requestCanvasPaint()
    Connections {
        target: Theme
        function onDarkChanged() { root.requestCanvasPaint(); }
    }
}
