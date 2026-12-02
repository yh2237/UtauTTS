pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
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
    readonly property bool compact: Platform.isWeb && Platform.isMobile
    readonly property int targetWidth: root.compact
            ? Math.max(1, root.hostWindow.width - 8)
            : Platform.isWeb && root.hostWindow.width > 0
              ? Math.min(root.dialogWidth, Math.max(1, root.hostWindow.width - 16))
              : root.dialogWidth
    readonly property int targetHeight: root.compact
            ? Math.max(1, root.hostWindow.height - 32)
            : Platform.isWeb && root.hostWindow.height > 0
              ? Math.min(root.dialogHeight, Math.max(1, root.hostWindow.height - 48))
              : root.dialogHeight
    width: dialogWidth
    height: dialogHeight
    minimumWidth: dialogWidth
    maximumWidth: dialogWidth
    minimumHeight: dialogHeight
    maximumHeight: dialogHeight
    transientParent: hostWindow
    modality: root.applicationModal ? Qt.ApplicationModal : Qt.NonModal
    flags: Platform.isWeb ? Qt.Dialog | Qt.WindowTitleHint | Qt.WindowCloseButtonHint : Qt.Dialog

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
        when: root.visible && (root.compact || root.centerInHost)
        value: Math.max(root.hostWindow.x,
                        Math.round(root.hostWindow.x + (root.hostWindow.width - root.width) / 2))
        restoreMode: Binding.RestoreNone
    }
    Binding {
        target: root
        property: "y"
        when: root.visible && (root.compact || root.centerInHost)
        value: Math.max(root.hostWindow.y,
                        Math.round(root.hostWindow.y + (root.hostWindow.height - root.height) / 2))
        restoreMode: Binding.RestoreNone
    }
}
