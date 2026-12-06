import QtQuick
import QtQuick.Controls
import QtQuick.Dialogs
import QtQuick.Layouts

Item {
    id: root
    required property var host
    readonly property bool compact: !!host && host.mobileLayout === true
    visible: false

    // 標準ボタンの文言は Qt の翻訳ファイルから来るので、アプリの翻訳で置き換える。
    function translateStandardButtons(dialog) {
        const ok = dialog.standardButton(Dialog.Ok);
        if (ok) {
            ok.text = root.host.translator.tr("common.ok");
            if (root.compact) {
                ok.implicitHeight = Theme.mobileControlHeight;
                ok.font.pixelSize = Theme.fontMobileBody;
            }
        }
        const cancel = dialog.standardButton(Dialog.Cancel);
        if (cancel) {
            cancel.text = root.host.translator.tr("common.cancel");
            if (root.compact) {
                cancel.implicitHeight = Theme.mobileControlHeight;
                cancel.font.pixelSize = Theme.fontMobileBody;
            }
        }
    }
    property alias saveDialog : saveDialog
    property alias saveAllDialog : saveAllDialog
    property alias dragSaveDialog : dragSaveDialog
    property alias voicebankAddDialog : voicebankAddDialog
    property alias frameRateDialog : frameRateDialog
    property alias projectSaveDialog : projectSaveDialog
    property alias projectNameDialog : projectNameDialog
    property alias ustxExportFileDialog : ustxExportFileDialog
    property alias vvprojOpenFileDialog : vvprojOpenFileDialog
    property alias vvprojExportFileDialog : vvprojExportFileDialog
    property alias projectOpenDialog : projectOpenDialog
    property alias diagnosticSaveDialog : diagnosticSaveDialog
    property alias diagnosticResultDialog : diagnosticResultDialog
    property alias closeWarningDialog : closeWarningDialog
    property alias shortcutConflictDialog : shortcutConflictDialog
    property alias projectLoadErrorDialog : projectLoadErrorDialog
    property alias projectSaveErrorDialog : projectSaveErrorDialog
    property alias projectOpenWarningDialog : projectOpenWarningDialog
    property alias missingVoicebankDialog : missingVoicebankDialog
    property alias aboutDialog : aboutDialog
    property alias updateDialog : updateDialog
    property alias updateProgressDialog : updateProgressDialog
    property alias metadataReloadDialog : metadataReloadDialog
    property alias batchExportProgressDialog : batchExportProgressDialog

    FileDialog {
        id: saveDialog
        fileMode: FileDialog.SaveFile
        nameFilters: [host.translator.tr("main.wavFilter")]
        defaultSuffix: "wav"
        onAccepted: host.saveAudioTo(selectedFile, host.saveWithSidecars)
    }

    FolderDialog {
        id: saveAllDialog
        onAccepted: host.startBatchExport(selectedFolder, host.saveAllWithSidecars)
    }

    FolderDialog {
        id: dragSaveDialog
        onAccepted: host.startDragExport(selectedFolder)
    }

    FileDialog {
        id: voicebankAddDialog
        objectName: "voicebankAddDialog"
        title: host.translator.tr("menu.file.addVoicebank")
        fileMode: FileDialog.OpenFiles
        nameFilters: [host.translator.tr("main.zipFilter")]
        // QtのURLリストを通常の配列に変換し、C++側のQVariantの二重化を避ける。
        onAccepted: host.appBackend.installVoicebankArchives(Array.from(selectedFiles))
    }

    Dialog {
        id: frameRateDialog
        onAboutToShow: root.translateStandardButtons(frameRateDialog)
        title: host.translator.tr("main.exoFrameRateTitle")
        modal: true
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.CloseOnEscape
        standardButtons: Dialog.Ok | Dialog.Cancel
        onAccepted: {
            host.dragExportFrameRate = frameRateSpin.value;
            dragSaveDialog.open();
        }

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            RowLayout {
                Layout.fillWidth: true
                spacing: Theme.spacing

                Label {
                    text: host.translator.tr("main.frameRate")
                }
                SpinBox {
                    id: frameRateSpin
                    Layout.preferredWidth: Theme.fieldWidthSmall
                    from: 1
                    to: 240
                    stepSize: 1
                    value: 60
                    editable: true
                }
                Label {
                    text: host.translator.tr("main.fps")
                    color: Theme.inactiveText
                }
                Item {
                    Layout.fillWidth: true
                }
            }
        }
    }

    readonly property var dragTargetWindow: dragTargetWindowLoader.item

    FileDialog {
        id: projectSaveDialog
        fileMode: FileDialog.SaveFile
        nameFilters: [host.translator.tr("main.projectFilter")]
        defaultSuffix: "utautts"
        onAccepted: host.saveProjectTo(selectedFile)
        onRejected: host.cancelProjectSave()
    }

    // Web版は保存先を選べないため、保存名だけを決める。
    Dialog {
        id: projectNameDialog
        onAboutToShow: root.translateStandardButtons(projectNameDialog)
        title: root.host.translator.tr("main.projectNameTitle")
        modal: true
        width: Math.min(root.host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.CloseOnEscape
        standardButtons: Dialog.Ok | Dialog.Cancel
        property alias projectName: projectNameField.text
        onOpened: {
            projectNameField.forceActiveFocus();
            projectNameField.selectAll();
        }
        onAccepted: root.host.saveProjectAsNamed(projectNameField.text)

        contentItem: ColumnLayout {
            spacing: Theme.spacing

            RowLayout {
                Layout.fillWidth: true
                spacing: Theme.spacingMedium

                TextField {
                    id: projectNameField
                    Layout.fillWidth: true
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    placeholderText: root.host.translator.tr("main.untitled")
                    selectByMouse: true
                    onAccepted: projectNameDialog.accept()
                }

                Label {
                    text: ".utautts"
                    color: Theme.inactiveText
                }
            }
        }
    }

    FileDialog {
        id: ustxExportFileDialog
        fileMode: FileDialog.SaveFile
        nameFilters: [host.translator.tr("main.ustxFilter")]
        defaultSuffix: "ustx"
        onAccepted: host.exportUstxTo(selectedFile)
    }

    FileDialog {
        id: vvprojOpenFileDialog
        fileMode: FileDialog.OpenFile
        nameFilters: [host.translator.tr("main.vvprojFilter")]
        onAccepted: host.importVvprojFrom(selectedFile)
    }

    FileDialog {
        id: vvprojExportFileDialog
        fileMode: FileDialog.SaveFile
        nameFilters: [host.translator.tr("main.vvprojFilter")]
        defaultSuffix: "vvproj"
        onAccepted: host.exportVvprojTo(selectedFile)
    }

    FileDialog {
        id: projectOpenDialog
        fileMode: FileDialog.OpenFile
        nameFilters: [host.translator.tr("main.projectFilter")]
        onAccepted: host.requestProjectLoad(selectedFile)
    }

    FileDialog {
        id: diagnosticSaveDialog
        fileMode: FileDialog.SaveFile
        nameFilters: [host.translator.tr("diagnostics.filter")]
        defaultSuffix: "json"
        onAccepted: host.exportDiagnosticsTo(selectedFile)
    }

    MessageDialog {
        id: diagnosticResultDialog
        buttons: MessageDialog.Ok
    }

    Dialog {
        id: closeWarningDialog
        title: host.translator.tr("main.closeConfirmTitle")
        modal: true
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidthWide)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.CloseOnEscape
        focus: true
        onOpened: closeWarningCancelButton.forceActiveFocus()

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            Label {
                Layout.fillWidth: true
                text: host.appBackend.busy || host.batchExportActive
                      ? host.translator.tr("main.closeWhileBusy")
                      : host.translator.tr("main.closeUnsaved")
                wrapMode: Text.WordWrap
            }

            GridLayout {
                Layout.fillWidth: true
                columns: root.compact ? 1 : 4
                columnSpacing: Theme.spacingMedium
                rowSpacing: Theme.spacing

                Item {
                    visible: !root.compact
                    Layout.fillWidth: true
                }

                Button {
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    text: host.translator.tr("main.saveAndQuit")
                    highlighted: enabled
                    enabled: host.projectDirty && !host.appBackend.busy && !host.batchExportActive
                    Keys.onReturnPressed: closeWarningDialog.close()
                    Keys.onEnterPressed: closeWarningDialog.close()
                    onClicked: {
                        closeWarningDialog.close();
                        host.closeAfterProjectSave = true;
                        host.saveCurrentProject();
                    }
                }

                Button {
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    text: host.translator.tr("main.quitWithoutSaving")
                    Keys.onReturnPressed: closeWarningDialog.close()
                    Keys.onEnterPressed: closeWarningDialog.close()
                    onClicked: {
                        closeWarningDialog.close();
                        host.quitWithoutWarning();
                    }
                }

                Button {
                    id: closeWarningCancelButton
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    // EscとEnterは安全側の「中止」に割り当てる。
                    focus: true
                    text: host.translator.tr("common.cancel")
                    Keys.onReturnPressed: closeWarningDialog.close()
                    Keys.onEnterPressed: closeWarningDialog.close()
                    onClicked: closeWarningDialog.close()
                }
            }
        }
    }

    MessageDialog {
        id: shortcutConflictDialog
        title: host.translator.tr("main.shortcutConflictTitle")
        text: host.translator.tr("main.shortcutConflictText")
        buttons: MessageDialog.Ok
    }

    MessageDialog {
        id: projectLoadErrorDialog
        title: host.translator.tr("main.projectOpenErrorTitle")
        buttons: MessageDialog.Ok
    }

    MessageDialog {
        id: projectSaveErrorDialog
        title: host.translator.tr("main.projectSaveErrorTitle")
        buttons: MessageDialog.Ok
    }

    MessageDialog {
        id: missingVoicebankDialog
        title: host.translator.tr("main.missingVoicebanksTitle")
        buttons: MessageDialog.Ok
    }

    Dialog {
        id: projectOpenWarningDialog
        title: host.translator.tr(host.pendingNewProject ? "main.projectNewConfirmTitle" : "main.projectOpenConfirmTitle")
        modal: true
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidthWide)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.CloseOnEscape
        focus: true
        onOpened: projectOpenCancelButton.forceActiveFocus()
        onClosed: host.cancelPendingProjectLoad()

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            Label {
                Layout.fillWidth: true
                text: host.translator.tr(host.pendingNewProject ? "main.projectNewUnsaved" : "main.projectOpenUnsaved")
                wrapMode: Text.WordWrap
            }

            GridLayout {
                Layout.fillWidth: true
                columns: root.compact ? 1 : 4
                columnSpacing: Theme.spacingMedium
                rowSpacing: Theme.spacing

                Item {
                    visible: !root.compact
                    Layout.fillWidth: true
                }

                Button {
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    text: host.translator.tr(host.pendingNewProject ? "main.saveAndNew" : "main.saveAndOpen")
                    highlighted: enabled
                    enabled: !host.appBackend.busy && !host.batchExportActive
                    Keys.onReturnPressed: projectOpenWarningDialog.close()
                    Keys.onEnterPressed: projectOpenWarningDialog.close()
                    onClicked: host.saveAndContinueProjectLoad()
                }

                Button {
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    text: host.translator.tr(host.pendingNewProject ? "main.newWithoutSaving" : "main.openWithoutSaving")
                    Keys.onReturnPressed: projectOpenWarningDialog.close()
                    Keys.onEnterPressed: projectOpenWarningDialog.close()
                    onClicked: host.finishPendingProjectLoad(true)
                }

                Button {
                    id: projectOpenCancelButton
                    Layout.fillWidth: root.compact
                    Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                    font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                    // EscとEnterは安全側の「中止」に割り当てる。
                    focus: true
                    text: host.translator.tr("common.cancel")
                    Keys.onReturnPressed: projectOpenWarningDialog.close()
                    Keys.onEnterPressed: projectOpenWarningDialog.close()
                    onClicked: projectOpenWarningDialog.close()
                }
            }
        }
    }

    Dialog {
        id: aboutDialog
        onAboutToShow: root.translateStandardButtons(aboutDialog)
        title: host.translator.tr("main.aboutTitle")
        modal: true
        anchors.centerIn: Overlay.overlay
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        closePolicy: Popup.CloseOnEscape
        standardButtons: Dialog.Ok

        contentItem: ColumnLayout {
            spacing: Theme.spacing
            Label {
                Layout.fillWidth: true
                wrapMode: Text.WordWrap
                text: host.translator.tr("main.aboutText", Qt.application.version)
            }
            Label {
                Layout.fillWidth: true
                wrapMode: Text.WordWrap
                color: Theme.inactiveText
                text: host.translator.tr("main.aboutInformative")
            }
        }
    }

    Dialog {
        id: updateDialog
        title: host.translator.tr("update.title")
        modal: true
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidthWide)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.CloseOnEscape
        standardButtons: Dialog.NoButton

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            Label {
                Layout.fillWidth: true
                text: host.translator.tr("update.message", host.updateAvailableVersion)
                wrapMode: Text.WordWrap
            }

            Label {
                Layout.fillWidth: true
                visible: host.updateAvailablePreRelease
                text: host.translator.tr("update.preReleaseNotice")
                wrapMode: Text.WordWrap
                color: Theme.inactiveText
                font.pixelSize: Theme.fontSmall
            }

            ListFrame {
                Layout.fillWidth: true
                Layout.preferredHeight: 150
                ScrollView {
                    id: updateNotesScroll
                    anchors.fill: parent
                    contentWidth: -1
                    clip: true
                    TextArea {
                        width: updateNotesScroll.availableWidth
                        readOnly: true
                        wrapMode: Text.WordWrap
                        text: host.updateReleaseNotes + (host.updateReleaseNotes.length ? "\n\n" : "") + host.updateReleaseUrl
                    }
                }
            }

            Label {
                Layout.fillWidth: true
                text: host.translator.tr("update.preserveNote")
                wrapMode: Text.WordWrap
                color: Theme.inactiveText
                font.pixelSize: Theme.fontSmall
            }

            CheckBox {
                id: suppressUpdateVersionCheckBox
                Layout.fillWidth: true
                text: host.translator.tr("update.suppressVersion")
                checked: host.updateSuppressVersion
                onToggled: {
                    host.updateSuppressVersion = checked;
                    host.appBackend.setSuppressedUpdateVersion(checked ? host.updateAvailableVersion : "");
                }
            }

            RowLayout {
                Layout.fillWidth: true
                spacing: Theme.spacingMedium

                Item {
                    Layout.fillWidth: true
                }

                Button {
                    text: host.translator.tr("update.button")
                    highlighted: true
                    onClicked: host.performUpdate()
                }
                Button {
                    text: host.translator.tr("update.openRelease")
                    onClicked: Qt.openUrlExternally(host.updateReleaseUrl)
                }
                Button {
                    text: host.translator.tr("update.later")
                    onClicked: updateDialog.close()
                }
            }
        }
    }

    component DialogProgressBar: Item {
        id: barContainer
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
            text: barContainer.text
            font.pixelSize: Theme.fontSmall
            color: Theme.windowText
            visible: !bar.indeterminate && barContainer.text.length > 0
        }

        Item {
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: Math.round(bar.visualPosition * parent.width)
            clip: true
            visible: !bar.indeterminate && barContainer.text.length > 0

            Label {
                x: baseText.x
                anchors.verticalCenter: parent.verticalCenter
                text: barContainer.text
                font.pixelSize: Theme.fontSmall
                color: Theme.selectionText
            }
        }
    }

    Dialog {
        id: updateProgressDialog
        title: host.translator.tr("update.title")
        modal: true
        width: Math.min(host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.NoAutoClose
        standardButtons: Dialog.NoButton

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            Label {
                Layout.fillWidth: true
                text: host.translator.tr("update.downloading")
                wrapMode: Text.WordWrap
            }

            DialogProgressBar {
                Layout.fillWidth: true
                from: 0
                to: 1
                value: host.updateDownloadTotal > 0 ? host.updateDownloadReceived / host.updateDownloadTotal : 0
                indeterminate: host.updateDownloadTotal <= 0
                text: host.updateDownloadTotal > 0
                    ? Math.round((host.updateDownloadReceived / host.updateDownloadTotal) * 100) + "% ("
                      + Math.floor(host.updateDownloadReceived / 1048576) + " / "
                      + Math.floor(host.updateDownloadTotal / 1048576) + " MB)"
                    : ""
            }

            Button {
                Layout.alignment: Qt.AlignRight
                text: host.translator.tr("common.cancel")
                onClicked: {
                    host.appBackend.cancelUpdateDownload();
                    updateProgressDialog.close();
                }
            }
        }
    }

    Dialog {
        id: metadataReloadDialog
        title: root.host.translator.tr("metadata.loading." + root.host.metadataReloadStage)
        modal: true
        width: Math.min(root.host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.NoAutoClose
        standardButtons: Dialog.NoButton

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            DialogProgressBar {
                Layout.fillWidth: true
                from: 0
                to: 1
                indeterminate: root.host.metadataReloadStage !== "referenceIndex"
                value: root.host.appBackend.referenceIndexProgress
                text: root.host.metadataReloadStage === "referenceIndex"
                      ? Math.round(root.host.appBackend.referenceIndexProgress * 100) + "%"
                      : ""
            }

            Button {
                Layout.fillWidth: root.compact
                Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                Layout.alignment: root.compact ? Qt.AlignVCenter : Qt.AlignRight
                font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                visible: root.host.metadataReloadStage === "referenceIndex"
                enabled: (root.host.appBackend.referenceIndexJobs || []).some(
                    job => job.state === "queued" || job.state === "building")
                text: root.host.translator.tr("common.cancel")
                onClicked: root.host.cancelActiveReferenceIndexes()
            }
        }
    }

    Dialog {
        id: batchExportProgressDialog
        title: root.host.translator.tr("main.batchExport.running")
        modal: true
        width: Math.min(root.host.width - Theme.spacingXLarge * 2, Theme.dialogWidth)
        anchors.centerIn: Overlay.overlay
        closePolicy: Popup.NoAutoClose
        standardButtons: Dialog.NoButton

        contentItem: ColumnLayout {
            spacing: Theme.spacingLarge

            DialogProgressBar {
                Layout.fillWidth: true
                from: 0
                to: Math.max(1, root.host.batchExportQueue.length)
                value: root.host.batchExportCompleted
                text: root.host.translator.tr("main.batchExport.count",
                                              root.host.batchExportCompleted,
                                              root.host.batchExportQueue.length)
                      + " (" + Math.round((root.host.batchExportCompleted
                                           / Math.max(1, root.host.batchExportQueue.length)) * 100) + "%)"
            }

            Button {
                Layout.fillWidth: root.compact
                Layout.preferredHeight: root.compact ? Theme.mobileControlHeight : implicitHeight
                Layout.alignment: root.compact ? Qt.AlignVCenter : Qt.AlignRight
                font.pixelSize: root.compact ? Theme.fontMobileBody : Qt.application.font.pixelSize
                text: root.host.translator.tr("common.cancel")
                onClicked: root.host.cancelBatchExport()
            }
        }
    }

}
