pragma ComponentBehavior: Bound

import QtQuick

// 縦スクロール領域の端でのバウンスを止め、累積ターゲット方式で滑らかにホイールスクロールさせる共通部品。
Item {
    id: root

    required property Flickable target
    property real stepPx: Theme.wheelScrollStep
    property int durationMs: Theme.scrollAnimationDuration

    function stop() {
        scrollAnim.stop();
    }

    function applyBounds() {
        if (!root.target)
            return;
        root.target.boundsBehavior = Flickable.StopAtBounds;
        root.target.boundsMovement = Flickable.StopAtBounds;
    }

    anchors.fill: parent
    Component.onCompleted: applyBounds()
    onTargetChanged: applyBounds()

    NumberAnimation {
        id: scrollAnim
        target: root.target
        property: "contentY"
        duration: root.durationMs
        easing.type: Easing.OutCubic
    }

    WheelHandler {
        enabled: root.enabled
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        onWheel: event => {
            const flick = root.target;
            if (!flick)
                return;
            const minY = flick.originY - (flick.topMargin || 0);
            const maxY = Math.max(minY, flick.originY + flick.contentHeight
                    + (flick.bottomMargin || 0) - flick.height);
            if (maxY <= minY)
                return;
            if (event.pixelDelta && event.pixelDelta.y !== 0) {
                scrollAnim.stop();
                flick.contentY = Math.max(minY, Math.min(maxY, flick.contentY - event.pixelDelta.y));
                event.accepted = true;
                return;
            }
            const delta = event.angleDelta.y;
            if (delta === 0)
                return;
            const base = scrollAnim.running ? scrollAnim.to : flick.contentY;
            const next = Math.max(minY, Math.min(maxY, base - delta / 120 * root.stepPx));
            if (Math.abs(next - flick.contentY) < 0.5) {
                scrollAnim.stop();
                flick.contentY = next;
                event.accepted = true;
                return;
            }
            scrollAnim.stop();
            scrollAnim.from = flick.contentY;
            scrollAnim.to = next;
            scrollAnim.restart();
            event.accepted = true;
        }
    }
}
