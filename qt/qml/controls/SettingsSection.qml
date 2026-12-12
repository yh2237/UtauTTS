pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ScrollView {
    id: root
    property bool compact: false
    default property alias rows: column.data

    contentWidth: availableWidth
    contentHeight: column.implicitHeight + 2 * Theme.spacingLarge
    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
    ScrollBar.vertical.policy: root.compact ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

    ColumnLayout {
        id: column
        x: Theme.spacingLarge
        y: Theme.spacingLarge
        width: Math.max(0, root.availableWidth - 2 * Theme.spacingLarge)
        spacing: Theme.spacing
    }
}
