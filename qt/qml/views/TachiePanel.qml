pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

Pane {
    id: root
    required property var window

    readonly property var voicebank: {
        const model = root.window ? root.window.utterancesModel : null;
        if (!model || model.count === 0)
            return null;
        const item = root.window.current();
        return item ? root.window.voicebankEntry(item.voicebankId) : null;
    }
    readonly property string portraitPath: root.voicebank
            ? String(root.voicebank.portrait_path || "") : ""

    padding: 0
    clip: true
    background: Rectangle {
        color: root.window.palette.window
        Rectangle {
            anchors.right: parent.right
            width: 1
            height: parent.height
            color: Theme.frameLine
        }
    }

    Image {
        objectName: "tachiePortrait"
        visible: root.portraitPath.length > 0
        anchors.centerIn: parent
        height: Math.max(492, parent.height)
        width: height
        source: root.window ? root.window.localImageUrl(root.portraitPath) : ""
        sourceSize.height: Screen.height * Screen.devicePixelRatio
        fillMode: Image.PreserveAspectFit
        asynchronous: true
        mipmap: true
    }
}
