import QtQuick
import QtQuick.Controls

ToolTip {
    property string hudText: ""

    text: hudText
    visible: hudText.length > 0
    closePolicy: Popup.NoAutoClose
}
