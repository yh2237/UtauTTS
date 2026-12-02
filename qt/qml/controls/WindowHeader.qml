pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ToolBar {
    id: root
    property string heading: ""
    property int contentMargin: Theme.spacingLarge
    property int closeButtonMargin: Theme.spacingSmall
    signal closeClicked()

    contentHeight: Theme.touchTarget

    background: Rectangle {
        color: Theme.window
        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: 1
            color: Theme.frameLine
        }
    }

    RowLayout {
        anchors.fill: parent
        spacing: Theme.spacingSmall
        Label {
            Layout.fillWidth: true
            Layout.leftMargin: root.contentMargin
            text: root.heading
            font.pixelSize: Theme.fontLarge
            font.bold: true
            elide: Text.ElideRight
        }
        IconButton {
            Layout.rightMargin: root.closeButtonMargin
            glyph: "\ue5cd"
            glyphSize: Theme.icon
            Layout.preferredWidth: Theme.mobileControlHeight
            Layout.preferredHeight: Theme.mobileControlHeight
            onClicked: root.closeClicked()
        }
    }
}
