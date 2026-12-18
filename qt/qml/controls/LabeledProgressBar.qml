pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

Item {
    id: root
    property alias from: bar.from
    property alias to: bar.to
    property alias value: bar.value
    property alias indeterminate: bar.indeterminate
    property string text: ""
    implicitHeight: bar.implicitHeight

    ProgressBar {
        id: bar
        anchors.fill: parent
    }

    Label {
        id: baseText
        anchors.centerIn: parent
        text: root.text
        font.pixelSize: Theme.fontSmall
        color: Theme.windowText
        visible: !bar.indeterminate && root.text.length > 0
    }

    Item {
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: Math.round(bar.visualPosition * parent.width)
        clip: true
        visible: !bar.indeterminate && root.text.length > 0

        Label {
            x: baseText.x
            anchors.verticalCenter: parent.verticalCenter
            text: root.text
            font.pixelSize: Theme.fontSmall
            color: Theme.selectionText
        }
    }
}
