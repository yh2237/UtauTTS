import QtQuick
import QtQuick.Templates as T

T.ScrollView {
    id: control

    implicitWidth: Math.max(implicitBackgroundWidth + leftInset + rightInset,
                            contentWidth + leftPadding + rightPadding)
    implicitHeight: Math.max(implicitBackgroundHeight + topInset + bottomInset,
                             contentHeight + topPadding + bottomPadding)

    rightPadding: effectiveScrollBarWidth
    bottomPadding: effectiveScrollBarHeight

    function configureFlickable() {
        const flick = control.contentItem;
        if (!flick || flick.boundsBehavior === undefined)
            return;
        flick.boundsBehavior = Flickable.StopAtBounds;
        if (flick.boundsMovement !== undefined)
            flick.boundsMovement = Flickable.StopAtBounds;
    }

    Component.onCompleted: configureFlickable()
    onContentItemChanged: configureFlickable()

    // contentData（既定プロパティ）へ子要素を足すと QQuickScrollView の中身と競合するため background に置く。
    background: Item {
        NumberAnimation {
            id: smoothScrollY
            target: control.contentItem
            property: "contentY"
            duration: 140
            easing.type: Easing.OutCubic
        }

        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => {
                const flick = control.contentItem;
                if (!flick || flick.contentY === undefined)
                    return;
                const contentH = Math.max(flick.contentHeight, control.contentHeight);
                const minY = flick.originY - (flick.topMargin || 0);
                const maxY = Math.max(minY, flick.originY + contentH + (flick.bottomMargin || 0) - flick.height);
                if (maxY <= minY)
                    return;
                if (event.pixelDelta && event.pixelDelta.y !== 0) {
                    smoothScrollY.stop();
                    flick.contentY = Math.max(minY, Math.min(maxY, flick.contentY - event.pixelDelta.y));
                    event.accepted = true;
                    return;
                }
                const delta = event.angleDelta.y;
                if (delta === 0)
                    return;
                const base = smoothScrollY.running ? smoothScrollY.to : flick.contentY;
                const next = Math.max(minY, Math.min(maxY, base - delta / 120 * 72));
                if (Math.abs(next - flick.contentY) < 0.5) {
                    smoothScrollY.stop();
                    flick.contentY = next;
                    event.accepted = true;
                    return;
                }
                smoothScrollY.stop();
                smoothScrollY.from = flick.contentY;
                smoothScrollY.to = next;
                smoothScrollY.restart();
                event.accepted = true;
            }
        }
    }

    ScrollBar.vertical: ScrollBar {
        parent: control
        x: control.mirrored ? 0 : control.width - width
        y: 0
        height: control.height - (control.ScrollBar.horizontal.visible ? control.ScrollBar.horizontal.height : 0)
        active: control.ScrollBar.horizontal.active
        policy: T.ScrollBar.AlwaysOn
        onPressedChanged: if (pressed) smoothScrollY.stop()
        onStepped: smoothScrollY.stop()
    }

    ScrollBar.horizontal: ScrollBar {
        parent: control
        x: 0
        y: control.height - height
        width: control.width - (control.ScrollBar.vertical.visible ? control.ScrollBar.vertical.width : 0)
        active: control.ScrollBar.vertical.active
        policy: T.ScrollBar.AlwaysOff
    }
}
