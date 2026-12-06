pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

// VOICEVOX風の立ち絵パネル。画像はOpenUtauと同じ規則で、
// character.yaml の portrait だけを使う（無い音源は立ち絵なしとして扱う）。
Item {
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
    readonly property int portraitHeight: root.voicebank
            ? Number(root.voicebank.portrait_height || 0) : 0
    readonly property bool portraitMissing: root.portraitPath.length === 0
            || portrait.status === Image.Error

    Rectangle {
        anchors.fill: parent
        color: Theme.viewAlternate
    }

    Image {
        id: portrait
        objectName: "tachiePortrait"
        visible: !root.portraitMissing
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Theme.spacingSmall
        width: Math.max(0, parent.width - Theme.spacingLarge * 2)
        // 音源が高さを指定していればそれに合わせ、無ければパネルの高さに合わせる。
        height: Math.max(0, Math.min(
                             parent.height - nameChip.height - Theme.spacingLarge * 2,
                             root.portraitHeight > 0 ? root.portraitHeight : parent.height))
        source: root.window ? root.window.localImageUrl(root.portraitPath) : ""
        fillMode: Image.PreserveAspectFit
        horizontalAlignment: Image.AlignHCenter
        verticalAlignment: Image.AlignBottom
        asynchronous: true
        cache: true
        smooth: true
        mipmap: true
    }

    Rectangle {
        id: nameChip
        objectName: "tachieName"
        visible: root.voicebank !== null
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.margins: Theme.spacing
        radius: Theme.radiusLarge
        color: Qt.rgba(0, 0, 0, 0.55)
        width: Math.min(parent.width - Theme.spacing * 2, nameLabel.implicitWidth + Theme.spacing * 2)
        height: nameLabel.implicitHeight + Theme.spacing

        Label {
            id: nameLabel
            anchors.centerIn: parent
            width: Math.min(implicitWidth, parent.width - Theme.spacing * 2)
            text: root.voicebank ? root.voicebank.name : ""
            color: "#ffffff"
            font.pixelSize: Theme.fontMedium
            font.bold: true
            elide: Text.ElideRight
        }
    }

    Label {
        objectName: "tachiePlaceholder"
        visible: root.portraitMissing
        anchors.centerIn: parent
        width: Math.max(0, parent.width - Theme.spacingLarge * 2)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        text: root.window ? root.window.translator.tr("tachie.empty") : ""
        color: Theme.inactiveText
        font.pixelSize: Theme.fontMedium
    }
}