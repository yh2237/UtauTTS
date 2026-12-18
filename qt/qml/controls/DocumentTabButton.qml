import QtQuick
import QtQuick.Templates as T

T.TabButton {
    id: control

    implicitWidth: Math.max(implicitContentWidth + leftPadding + rightPadding,
                            compact && glyph ? Theme.mobileControlHeight : 0)
    implicitHeight: Math.max(implicitContentHeight + topPadding + bottomPadding,
                             compact ? Theme.mobileControlHeight : 0)
    leftPadding: Theme.spacingLarge
    rightPadding: Theme.spacingLarge
    topPadding: Theme.spacingMedium + (checked ? 0 : inactiveInset)
    bottomPadding: Theme.spacingMedium
    hoverEnabled: true
    z: checked ? 1 : 0

    readonly property int inactiveInset: 2
    // glyph を入れると、文字の代わりにアイコンを出す。
    property string glyph
    property bool compact: false

    contentItem: Text {
        text: control.glyph || control.text
        font.family: control.glyph ? Theme.iconFont : control.font.family
        font.pixelSize: control.glyph ? (control.compact ? Theme.icon : Theme.iconSmall) : control.font.pixelSize
        color: control.checked ? Theme.viewText : Theme.inactiveText
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
    }

    background: Item {
        Rectangle {
            id: shape
            anchors.fill: parent
            anchors.topMargin: control.checked ? 0 : control.inactiveInset
            topLeftRadius: Theme.radiusLarge
            topRightRadius: Theme.radiusLarge
            color: control.checked ? Theme.view : control.hovered ? Theme.subtleHover : Theme.window
            border.width: Theme.borderWidth
            border.color: Theme.frameLine
        }

        // 選んだタブは、下の枠とつながって見えるように下の線を消す。
        Rectangle {
            readonly property int bleed: Number.isInteger(Screen.devicePixelRatio) ? 0 : 1
            visible: control.checked
            x: Theme.borderWidth
            y: parent.height - Theme.borderWidth - bleed
            width: parent.width - Theme.borderWidth * 2
            height: Theme.borderWidth + bleed * 2
            color: Theme.view
        }

        Rectangle {
            visible: control.visualFocus
            anchors.fill: shape
            anchors.margins: Theme.spacingXSmall + 1
            radius: Theme.radius
            color: "transparent"
            border.color: Theme.focusOutline
        }
    }
}
