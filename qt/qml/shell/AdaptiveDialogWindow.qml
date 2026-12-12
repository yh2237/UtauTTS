pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Platform 1.0

// レイアウト切替でも内容を再生成せず、入力中の値を保持する。
ApplicationWindow {
    id: root
    required property var hostWindow
    property int dialogWidth: 720
    property int dialogHeight: 540
    property bool centerInHost: true
    // 合成ログのように、開いたまま本体を操作したい窓はfalseにする。
    property bool applicationModal: true
    property bool userMoved: false
    readonly property bool compact: Platform.isWeb && Platform.isMobile
    readonly property bool webCustomChrome: Platform.isWeb
    readonly property int titleBarHeight: webCustomChrome ? 36 : 0
    readonly property int targetWidth: root.compact
            ? Math.max(1, root.hostWindow.width - 8)
            : Platform.isWeb && root.hostWindow.width > 0
              ? Math.min(root.dialogWidth, Math.max(1, root.hostWindow.width - 16))
              : root.dialogWidth
    readonly property int targetHeight: root.compact
            ? Math.max(1, root.hostWindow.height - 16)
            : Platform.isWeb && root.hostWindow.height > 0
              ? Math.min(root.dialogHeight + root.titleBarHeight, Math.max(1, root.hostWindow.height - 24))
              : root.dialogHeight
    width: dialogWidth
    height: dialogHeight + titleBarHeight
    minimumWidth: dialogWidth
    maximumWidth: dialogWidth
    minimumHeight: dialogHeight + titleBarHeight
    maximumHeight: dialogHeight + titleBarHeight
    transientParent: hostWindow
    modality: root.applicationModal ? Qt.ApplicationModal : Qt.NonModal
    flags: Platform.isWeb ? (Qt.Dialog | Qt.FramelessWindowHint) : Qt.Dialog

    function clampMovedPosition() {
        if (!root.visible || !root.userMoved || root.compact || !root.hostWindow)
            return;
        const minX = root.hostWindow.x - root.width + 80;
        const maxX = root.hostWindow.x + root.hostWindow.width - 80;
        const minY = root.hostWindow.y;
        const maxY = Math.max(minY, root.hostWindow.y + root.hostWindow.height - root.titleBarHeight);
        root.x = Math.round(Math.max(minX, Math.min(maxX, root.x)));
        root.y = Math.round(Math.max(minY, Math.min(maxY, root.y)));
    }

    onVisibleChanged: {
        if (!visible)
            userMoved = false;
    }
    onCompactChanged: {
        if (compact)
            userMoved = false;
    }

    Connections {
        target: root.hostWindow
        function onWidthChanged() { root.clampMovedPosition(); }
        function onHeightChanged() { root.clampMovedPosition(); }
    }

    header: Rectangle {
        visible: root.webCustomChrome
        implicitHeight: visible ? root.titleBarHeight : 0
        color: Theme.window

        MouseArea {
            anchors.fill: parent
            enabled: root.webCustomChrome && !root.compact
            acceptedButtons: Qt.LeftButton
            property real pressX: 0
            property real pressY: 0
            onPressed: mouse => {
                pressX = mouse.x;
                pressY = mouse.y;
            }
            onPositionChanged: mouse => {
                if (!(mouse.buttons & Qt.LeftButton))
                    return;
                root.userMoved = true;
                const minX = root.hostWindow.x - root.width + 80;
                const maxX = root.hostWindow.x + root.hostWindow.width - 80;
                const minY = root.hostWindow.y;
                const maxY = Math.max(minY, root.hostWindow.y + root.hostWindow.height - root.titleBarHeight);
                root.x = Math.round(Math.max(minX, Math.min(maxX, root.x + mouse.x - pressX)));
                root.y = Math.round(Math.max(minY, Math.min(maxY, root.y + mouse.y - pressY)));
            }
        }

        RowLayout {
            anchors.fill: parent
            anchors.bottomMargin: 1
            spacing: 0

            Label {
                Layout.fillWidth: true
                Layout.leftMargin: Theme.spacingLarge
                Layout.rightMargin: Theme.spacing
                text: root.title
                color: Theme.windowText
                font.pixelSize: Theme.fontMedium
                elide: Text.ElideRight
                verticalAlignment: Text.AlignVCenter
            }

            Rectangle {
                Layout.preferredWidth: 46
                Layout.fillHeight: true
                color: closeMouseArea.pressed ? Theme.closeButtonPressed
                     : closeMouseArea.containsMouse ? Theme.closeButtonHover
                     : "transparent"

                Text {
                    anchors.centerIn: parent
                    text: "\ue5cd"
                    font.family: Theme.iconFont
                    font.pixelSize: Theme.iconSmall
                    color: (closeMouseArea.containsMouse || closeMouseArea.pressed)
                           ? Theme.closeButtonText
                           : Theme.windowText
                }

                MouseArea {
                    id: closeMouseArea
                    anchors.fill: parent
                    hoverEnabled: true
                    onClicked: root.close()
                }
            }
        }

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: 1
            color: Theme.frameLine
        }
    }

    // 非表示のwasm窓にはハンドルがなく、サイズ更新で削除済みDOMへの参照が残りうる。
    Binding {
        target: root
        property: "minimumWidth"
        when: root.visible
        value: root.compact ? 0 : root.targetWidth
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "maximumWidth"
        when: root.visible
        value: root.targetWidth
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "minimumHeight"
        when: root.visible
        value: root.compact ? 0 : root.targetHeight
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "maximumHeight"
        when: root.visible
        value: root.targetHeight
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "width"
        when: root.visible
        value: root.targetWidth
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "height"
        when: root.visible
        value: root.targetHeight
        restoreMode: Binding.RestoreNone
    }

    Binding {
        target: root
        property: "x"
        when: root.visible && (root.compact || (root.centerInHost && !root.userMoved))
        value: Math.max(root.hostWindow.x,
                        Math.round(root.hostWindow.x + (root.hostWindow.width - root.width) / 2))
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "y"
        when: root.visible && (root.compact || (root.centerInHost && !root.userMoved))
        value: Math.max(root.hostWindow.y,
                        Math.round(root.hostWindow.y + (root.hostWindow.height - root.height) / 2))
        restoreMode: Binding.RestoreNone
    }
}
