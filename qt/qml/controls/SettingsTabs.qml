pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: root
    property var titles: []
    property int currentIndex: 0
    default property alias pages: stack.data

    spacing: 0

    TabBar {
        z: 1
        currentIndex: root.currentIndex
        onCurrentIndexChanged: root.currentIndex = currentIndex

        Repeater {
            model: root.titles
            delegate: TabButton {
                required property string modelData
                width: implicitWidth
                text: modelData
            }
        }
    }

    TabFrame {
        id: frame
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.topMargin: -overlap
        contentMargin: 0

        StackLayout {
            id: stack
            anchors.fill: parent
            currentIndex: root.currentIndex
        }
    }
}
