pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

GridLayout {
    id: content
    property var documents: []
    property int currentIndex: 0
    property bool compact: width < 600
    readonly property var currentDocument: currentIndex >= 0 && currentIndex < documents.length
            ? documents[currentIndex] : null
    onDocumentsChanged: currentIndex = documents.length ? Math.max(0, Math.min(currentIndex, documents.length - 1)) : -1

    anchors.margins: content.compact ? 0 : Theme.spacingLarge
    columns: compact ? 1 : 2
    columnSpacing: Theme.spacingLarge
    rowSpacing: Theme.spacingLarge

    ComboBox {
        id: documentSelector
        visible: content.compact
        Layout.fillWidth: true
        Layout.preferredHeight: Theme.mobileControlHeight
        font.pixelSize: Theme.fontMobileBody
        model: content.documents
        textRole: "name"
        currentIndex: content.currentIndex
        enabled: count > 0
        onActivated: {
            content.currentIndex = currentIndex;
            documentScroll.contentItem.contentY = 0;
        }
    }

    SideList {
        id: licenseList
        visible: !content.compact
        Layout.preferredWidth: Theme.sidebarWidth
        Layout.fillHeight: true
        model: content.documents
        textRole: "name"
        currentIndex: content.currentIndex
        onClicked: index => content.currentIndex = index
    }

    ListFrame {
        Layout.fillWidth: true
        Layout.fillHeight: true
        ScrollView {
            id: documentScroll
            anchors.fill: parent
            contentWidth: -1
            ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
            ScrollBar.vertical.policy: content.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn
            TextArea {
                width: documentScroll.availableWidth
                text: content.currentDocument ? content.currentDocument.text : ""
                textFormat: TextEdit.PlainText
                font: content.compact ? Qt.font({family: Qt.application.font.family, pixelSize: Theme.fontMedium}) : Qt.application.font
                leftPadding: content.compact ? Theme.spacingLarge : Theme.spacingMedium
                rightPadding: content.compact ? Theme.spacingLarge : Theme.spacingMedium
                topPadding: content.compact ? Theme.spacing : Theme.spacingMedium
                bottomPadding: content.compact ? Theme.spacing : Theme.spacingMedium
                readOnly: true
                selectByMouse: true
                wrapMode: TextEdit.Wrap
            }
        }
    }
    Button {
        Layout.columnSpan: content.columns
        Layout.alignment: Qt.AlignRight
        visible: !!content.currentDocument?.sourceUrl
        text: "GitHub ↗"
        onClicked: Qt.openUrlExternally(content.currentDocument.sourceUrl)
    }
}
