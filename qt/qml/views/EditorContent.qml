pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import UtauTTS.Media
import UtauTTS.Platform 1.0
    SplitView {
        id: editorSplitView
        required property var window
        readonly property bool mobileLayout: window.mobileLayout
        readonly property int cardControlHeight: mobileLayout ? Theme.mobileControlHeight : Theme.cardHeight
        readonly property int paramComboHeight: mobileLayout ? Theme.mobileControlHeight : -1
        readonly property int paramSpinHeight: mobileLayout ? Theme.mobileControlHeight : -1
        readonly property int paramSpinWidth: mobileLayout ? Theme.fieldWidthSmall + Theme.touchTarget : Theme.fieldWidthSmall
        readonly property int paramSliderHeight: mobileLayout ? 36 : -1
        readonly property int labelFontSize: mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
        readonly property int controlFontSize: mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
        readonly property bool extendedPitchEditorVisible: pitchModeTabs.currentIndex === 1
        readonly property string currentLanguage: window.utterancesModel.count
                ? window.current().language : window.defaultLanguage
        readonly property string currentMethod: window.normalizeMethod(
                window.utterancesModel.count ? window.current().method : "", currentLanguage)
        readonly property bool referenceMatching: currentMethod === window.referenceMethod
        readonly property var volumeUnits: window.hasCurrentSynthesisLayout() && window.synthesisUnits.length
                                           ? window.synthesisUnits : phonemeEditor.units

        property alias pitchEditor: pitchEditor
        property alias phonemeEditor: phonemeEditor
        property alias utteranceList: utteranceList
        property alias voiceCombo: parameters.voiceCombo
        property alias speechLanguageCombo: parameters.speechLanguageCombo
        property alias methodCombo: parameters.methodCombo
        property alias phonemizerCombo: parameters.phonemizerCombo
        property alias aliasPolicyCombo: parameters.aliasPolicyCombo
        property alias modelCombo: parameters.modelCombo
        property alias toneInput: parameters.toneInput
        property alias toneSlider: parameters.toneSlider
        property alias colorCombo: parameters.colorCombo
        property alias intonationInput: parameters.intonationInput
        property alias intonationSlider: parameters.intonationSlider
        property alias moraInput: parameters.moraInput
        property alias moraSlider: parameters.moraSlider
        property alias pauseInput: parameters.pauseInput
        property alias pauseSlider: parameters.pauseSlider
        property alias volumeSlider: parameters.volumeSlider
        property alias panSlider: parameters.panSlider
        property alias leadingPreutteranceInput: parameters.leadingPreutteranceInput
        property alias leadingPreutteranceSlider: parameters.leadingPreutteranceSlider
        property alias rendererCombo: parameters.rendererCombo
        readonly property string currentUtteranceId: window.utterancesModel.count
                ? String(window.current().utteranceId || "") : ""
        readonly property string currentRendererId: {
            void window.flagRevision;
            return window.normalizeRenderer(window.utterancesModel.count ? window.current().renderer : "");
        }
        readonly property bool currentRendererUsesTools: window.rendererUsesTools(currentRendererId)
                && window.rendererAvailable(currentRendererId)
        readonly property string currentResamplerId: {
            void window.flagRevision;
            return window.utterancesModel.count
                    ? String(window.current().resampler || "").trim() : "";
        }
        readonly property var currentFlagEntries: {
            void window.flagRevision;
            return window.utterancesModel.count ? window.utteranceFlagEntries(window.current()) : [];
        }
        readonly property var activeFlagList: window.activeFlagDescriptors(
                currentRendererId, currentResamplerId)

        function syncRendererControls() {
            const item = window.utterancesModel.count ? window.current() : null;
            window.selectCombo(rendererCombo, window.normalizeRenderer(item ? item.renderer : ""));
        }

        anchors.fill: parent
        orientation: Qt.Vertical
        SplitView {
            id: utteranceSplitView
            SplitView.fillHeight: !window.intonationLab
            SplitView.preferredHeight: window.intonationLab ? 66 : -1
            SplitView.minimumHeight: window.intonationLab ? 66 : 0
            SplitView.maximumHeight: window.intonationLab ? 66 : 16777215
            orientation: Qt.Horizontal

            TachiePanel {
                id: tachiePanel
                objectName: "tachiePanel"
                window: editorSplitView.window
                visible: !editorSplitView.mobileLayout && !window.intonationLab
                         && window.appBackend.tachieVisible
                SplitView.minimumWidth: 0
                SplitView.preferredWidth: window.appBackend.tachieWidth
                SplitView.maximumWidth: 720
                SplitHandle.onPressedChanged: {
                    if (!pressed)
                        window.appBackend.setTachieWidth(Math.round(tachiePanel.width));
                }
            }

            Pane {
                id: utterancePane
                SplitView.fillWidth: true
                SplitView.minimumWidth: 0
                padding: 0
                background: Rectangle {
                    color: window.palette.window
                }

                ListView {
                    id: utteranceList
                    objectName: "utteranceList"
                    readonly property real scrollBarWidth: utteranceScrollBar.visible ? utteranceScrollBar.width : 0
                    anchors.fill: parent
                    model: window.utterancesModel
                    clip: true
                    spacing: editorSplitView.mobileLayout ? Theme.spacingMedium : Theme.spacingSmall
                    boundsBehavior: Flickable.StopAtBounds
                    boundsMovement: Flickable.StopAtBounds
                    leftMargin: (editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge)
                                - (tachiePanel.visible ? utterancePane.x - tachiePanel.width : 0)
                    onLeftMarginChanged: contentX = -leftMargin
                    rightMargin: (editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge) + scrollBarWidth
                    topMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    bottomMargin: window.intonationLab ? Theme.spacingLarge : addButton.height + Theme.spacingLarge * 2
                    ScrollBar.vertical: ScrollBar {
                        id: utteranceScrollBar
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.bottom: parent.bottom
                        policy: window.intonationLab || editorSplitView.mobileLayout
                                ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn
                        onPressedChanged: if (pressed) utteranceWheel.stop()
                        onStepped: utteranceWheel.stop()
                    }

                    SmoothWheelArea {
                        id: utteranceWheel
                        target: utteranceList
                    }

                    delegate: Item {
                        id: card
                        required property int index
                        required property string content
                        required property string voicebankId
                        required property string imagePath
                        property alias textEditor: utteranceEditor

                        visible: !window.intonationLab || card.index === window.selectedIndex
                        width: Math.max(0, utteranceList.width - utteranceList.leftMargin - utteranceList.rightMargin)
                        height: visible ? cardRow.implicitHeight : 0

                        RowLayout {
                            id: cardRow
                            anchors.fill: parent
                            spacing: Theme.spacingMedium

                            Rectangle {
                                id: imageHandle
                                objectName: "cardImage" + card.index
                                visible: !window.intonationLab
                                Layout.preferredWidth: editorSplitView.cardControlHeight
                                Layout.preferredHeight: editorSplitView.cardControlHeight
                                radius: Theme.radius
                                color: window.palette.alternateBase
                                border.color: card.index === window.selectedIndex ? Theme.selection : Theme.border

                                Image {
                                    anchors.fill: parent
                                    anchors.margins: Theme.spacingXSmall
                                    source: window.localImageUrl(card.imagePath)
                                    fillMode: Image.PreserveAspectFit
                                    asynchronous: true
                                }

                                DragHandler {
                                    id: imageDrag
                                    enabled: !window.batchExportActive
                                    target: dragProxy
                                    onActiveChanged: {
                                        if (active) {
                                            window.selectUtterance(card.index);
                                            window.draggedUtteranceIndex = card.index;
                                            dragProxy.x = imageHandle.x;
                                            dragProxy.y = imageHandle.y;
                                        } else
                                            window.draggedUtteranceIndex = -1;
                                    }
                                }
                                ToolTip.visible: imageHover.hovered && !imageDrag.active && !cardMenu.opened
                                ToolTip.text: window.voicebankName(card.voicebankId) + "\n" + window.translator.tr("main.card.dragReorder")
                                HoverHandler {
                                    id: imageHover
                                }
                                TapHandler {
                                    acceptedButtons: Qt.RightButton
                                    enabled: !window.intonationLab && !window.batchExportActive
                                    onTapped: {
                                        window.selectUtterance(card.index);
                                        cardMenu.popup();
                                    }
                                }
                            }

                            TextField {
                                id: utteranceEditor
                                objectName: "utteranceText" + card.index
                                Accessible.name: window.translator.tr("main.textPlaceholder")
                                readOnly: window.intonationLab || window.batchExportActive
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.cardControlHeight
                                text: card.content
                                font.pixelSize: Theme.fontLarge
                                placeholderText: window.translator.tr("main.textPlaceholder")
                                selectByMouse: true

                                onActiveFocusChanged: {
                                    if (activeFocus)
                                        window.selectUtterance(card.index);
                                }
                                Keys.priority: Keys.BeforeItem
                                Keys.onPressed: event => {
                                    if (event.key === Qt.Key_Delete
                                            && event.modifiers === Qt.NoModifier
                                            && utteranceEditor.length === 0
                                            && window.qtShortcutSequence(window.appBackend.removeUtteranceShortcut).toLowerCase() === "delete"
                                            && !window.settingsWindowVisible
                                            && !window.appBackend.busy
                                            && !window.batchExportActive
                                            && !window.playbackQueueActive) {
                                        event.accepted = true;
                                        window.removeUtterance();
                                    }
                                }
                                onTextChanged: {
                                    if (card.index >= window.utterancesModel.count || window.utterancesModel.get(card.index).content === text)
                                        return;
                                    window.updateUtteranceText(card.index, text);
                                }
                            }

                            IconButton {
                                id: cardMenuButton
                                enabled: !window.batchExportActive
                                glyph: editorSplitView.mobileLayout ? "\ue3c9" : "\ue5d4"
                                glyphSize: Theme.icon
                                visible: !window.intonationLab
                                opacity: editorSplitView.mobileLayout || card.index === window.selectedIndex
                                         || cardMenuButton.hovered || cardMenu.opened ? 1 : 0
                                Layout.preferredWidth: editorSplitView.mobileLayout ? Theme.mobileControlHeight : Theme.largeButton
                                Layout.preferredHeight: editorSplitView.cardControlHeight
                                onClicked: {
                                    window.selectUtterance(card.index);
                                    if (editorSplitView.mobileLayout) {
                                        utteranceSettingsDialog.open();
                                    } else {
                                        cardMenu.popup(cardMenuButton, 0, cardMenuButton.height);
                                    }
                                }
                            }
                        }

                        Menu {
                            id: cardMenu
                            objectName: "cardMenu"
                            MenuItem {
                                text: window.translator.tr("main.card.moveUp")
                                enabled: card.index > 0
                                onTriggered: {
                                    window.selectUtterance(card.index);
                                    window.moveUtterance(-1);
                                }
                            }
                            MenuItem {
                                text: window.translator.tr("main.card.moveDown")
                                enabled: card.index < window.utterancesModel.count - 1
                                onTriggered: {
                                    window.selectUtterance(card.index);
                                    window.moveUtterance(1);
                                }
                            }
                            MenuSeparator {}
                            MenuItem {
                                text: window.translator.tr("main.card.duplicate")
                                onTriggered: window.duplicateUtterance(card.index)
                            }
                            MenuItem {
                                text: window.translator.tr("main.card.delete")
                                onTriggered: {
                                    window.selectUtterance(card.index);
                                    window.removeUtterance();
                                }
                            }
                        }

                        Rectangle {
                            id: dragProxy
                            width: imageHandle.width
                            height: imageHandle.height
                            radius: Theme.radius
                            visible: imageDrag.active
                            color: window.palette.alternateBase
                            border.color: Theme.selection
                            opacity: 0.8
                            z: 20
                            Drag.active: imageDrag.active
                            Drag.source: card
                            Drag.keys: ["utterance"]
                            Drag.hotSpot.x: width / 2
                            Drag.hotSpot.y: height / 2

                            Image {
                                anchors.fill: parent
                                anchors.margins: Theme.spacingXSmall
                                source: window.localImageUrl(card.imagePath)
                                fillMode: Image.PreserveAspectFit
                            }
                        }

                        DropArea {
                            anchors.fill: parent
                            keys: ["utterance"]
                            onEntered: drag => {
                                if (!drag.source)
                                    return;
                                const from = window.draggedUtteranceIndex;
                                const to = card.index;
                                if (from < 0 || to < 0 || from === to)
                                    return;
                                window.clearPlayback();
                                window.utterancesModel.move(from, to, 1);
                                window.selectedIndex = to;
                                window.draggedUtteranceIndex = to;
                                window.projectDirty = true;
                            }
                        }
                    }
                }

                AccentRoundButton {
                    id: addButton
                    implicitWidth: editorSplitView.mobileLayout ? Theme.mobileControlHeight : Theme.largeButton
                    implicitHeight: editorSplitView.mobileLayout ? Theme.mobileControlHeight : Theme.largeButton
                    enabled: !window.batchExportActive
                    visible: !window.intonationLab && !(editorSplitView.mobileLayout && Qt.inputMethod.visible)
                    hoverEnabled: !editorSplitView.mobileLayout
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.rightMargin: (editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge) + utteranceList.scrollBarWidth
                    anchors.bottomMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    z: 2
                    glyph: "\ue145"
                    onClicked: window.addUtterance()
                    ToolTip.visible: hovered
                    ToolTip.text: window.translator.tr("main.addTooltip")
                }
            }

            Pane {
                id: parameterPane
                enabled: !window.batchExportActive
                parent: editorSplitView.mobileLayout ? utteranceSettingsDialog.contentItem : utteranceSplitView
                anchors.fill: editorSplitView.mobileLayout ? parent : undefined
                visible: !window.intonationLab && (!editorSplitView.mobileLayout || utteranceSettingsDialog.opened)
                readonly property int contentMinimumWidth: parameters.contentMinimumWidth
                implicitWidth: contentMinimumWidth
                SplitView.preferredWidth: visible ? window.appBackend.parameterWidth : 0
                SplitView.minimumWidth: 0
                SplitView.maximumWidth: visible ? Infinity : 0
                SplitHandle.onPressedChanged: {
                    if (!pressed && !editorSplitView.mobileLayout)
                        window.appBackend.setParameterWidth(Math.round(parameterPane.width));
                }
                clip: true
                padding: 0
                background: Rectangle {
                    color: window.palette.window
                    Rectangle {
                        visible: !editorSplitView.mobileLayout
                        width: 1
                        height: parent.height
                        color: Theme.frameLine
                    }
                }

                EditorParameters {
                    id: parameters
                    window: editorSplitView.window
                    editor: editorSplitView
                    anchors.fill: parent
                    anchors.rightMargin: editorSplitView.mobileLayout ? 0 : Math.min(0, parent.width - parameters.contentMinimumWidth)
                }
            }
        }

        Pane {
            id: pitchPane
            SplitView.fillHeight: window.intonationLab
            SplitView.preferredHeight: window.intonationLab ? 0 : editorSplitView.mobileLayout
                    ? Math.min(400, Math.max(150, editorSplitView.height - 96)) : 330
            SplitView.minimumHeight: 150
            padding: 0
            clip: true
            background: Rectangle {
                color: window.palette.window
                Rectangle {
                    width: parent.width
                    height: 1
                    color: Theme.frameLine
                }
            }

            ButtonGroup {
                id: pitchToolMode
                exclusive: true
            }

            ColumnLayout {
                anchors.fill: parent
                spacing: 0

                Item {
                    id: pitchEditorStage
                    Layout.fillWidth: true
                    Layout.leftMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    Layout.rightMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    Layout.fillHeight: true
                    Layout.topMargin: Theme.spacing
                    Layout.bottomMargin: Theme.spacing

                    TabBar {
                        id: pitchModeTabs
                        objectName: "pitchModeTabs"
                        anchors.left: parent.left
                        anchors.top: parent.top
                        font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Theme.fontMedium
                        z: 3
                        spacing: -1

                        DocumentTabButton {
                            id: basicPitchTab
                            width: implicitWidth
                            compact: editorSplitView.mobileLayout
                            text: window.translator.tr("main.pitch.basic")
                        }
                        DocumentTabButton {
                            id: extendedPitchTab
                            width: implicitWidth
                            compact: editorSplitView.mobileLayout
                            text: window.translator.tr("main.pitch.extended")
                            onCheckedChanged: {
                                if (checked)
                                    window.scheduleExtendedEditorWaveform();
                            }
                        }
                    }
                    Row {
                        visible: pitchModeTabs.currentIndex === 1
                        anchors.left: pitchModeTabs.right
                        anchors.leftMargin: Theme.spacingLarge
                        anchors.bottom: pitchModeTabs.bottom
                        spacing: -1
                        z: 3

                        DocumentTabButton {
                            id: handTool
                            height: pitchModeTabs.height
                            compact: editorSplitView.mobileLayout
                            ButtonGroup.group: pitchToolMode
                            checked: true
                            glyph: "\ue925"
                            ToolTip.visible: hovered
                            ToolTip.text: window.translator.tr("tool.hand") + " (V)"
                        }
                        DocumentTabButton {
                            id: penTool
                            height: pitchModeTabs.height
                            compact: editorSplitView.mobileLayout
                            ButtonGroup.group: pitchToolMode
                            glyph: "\ue3c9"
                            ToolTip.visible: hovered
                            ToolTip.text: window.translator.tr("tool.pen") + " (P)"
                        }
                        DocumentTabButton {
                            id: eraserTool
                            objectName: "eraserTool"
                            height: pitchModeTabs.height
                            compact: editorSplitView.mobileLayout
                            ButtonGroup.group: pitchToolMode
                            glyph: ""
                            ToolTip.visible: hovered
                            ToolTip.text: window.translator.tr("tool.eraser") + " (E)"
                        }
                    }
                    Shortcut {
                        sequence: "V"
                        enabled: editorSplitView.extendedPitchEditorVisible
                        onActivated: handTool.checked = true
                    }
                    Shortcut {
                        sequence: "P"
                        enabled: editorSplitView.extendedPitchEditorVisible
                        onActivated: penTool.checked = true
                    }
                    Shortcut {
                        sequence: "E"
                        enabled: editorSplitView.extendedPitchEditorVisible
                        onActivated: eraserTool.checked = true
                    }
                    DocumentFrame {
                        id: pitchEditorSurface
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        anchors.top: pitchModeTabs.bottom
                        anchors.topMargin: -overlap
                        contentMargin: 0

                        StackLayout {
                            id: pitchModeStack
                            anchors.fill: parent
                            currentIndex: pitchModeTabs.currentIndex

                            ColumnLayout {
                                spacing: 0
                            PitchEditor {
                                id: pitchEditor
                                objectName: "pitchEditor"
                                Layout.fillWidth: true
                                Layout.fillHeight: true
                                Layout.leftMargin: Theme.spacing
                                Layout.rightMargin: Theme.spacing
                                Layout.topMargin: Theme.spacing
                                Layout.bottomMargin: basicPitchScrollBar.visible ? 0 : Theme.spacing
                                translator: window.translator
                                defaultMoraDuration: window.appBackend.defaultMoraDuration
                                defaultPauseDuration: window.appBackend.defaultPauseDuration
                                onPointsEdited: points => window.updatePitchPoints(points)
                                onTimingEdited: (durations, positions) =>
                                        window.updateMoraTiming(durations, positions)
                            }
                            PitchHorizontalScrollBar {
                                id: basicPitchScrollBar
                                objectName: "basicPitchScrollBar"
                                Layout.fillWidth: true
                                editor: pitchEditor
                            }
                        }

                            PhonemeEditor {
                            id: phonemeEditor
                            objectName: "phonemeEditor"
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            compact: editorSplitView.mobileLayout
                            translator: window.translator
                            backend: window.appBackend
                            rendererId: editorSplitView.currentRendererId
                            resamplerId: editorSplitView.currentResamplerId
                            flagDescriptors: editorSplitView.activeFlagList
                            flagsEnabled: !editorSplitView.referenceMatching
                            targetKey: editorSplitView.currentUtteranceId
                            baseFlagEntries: editorSplitView.currentFlagEntries
                            showTimelineFrame: false
                            timingEditor: pitchEditor
                            units: window.extendedEditorUnits(pitchEditor.morae,
                                                              pitchEditor.moraDurations,
                                                              pitchEditor.moraPositions,
                                                              pitchEditor.defaultMoraDuration,
                                                              pitchEditor.defaultPauseDuration)
                            waveformMin: window.hasCurrentSynthesisView()
                                         ? window.synthesisWaveformMin : []
                            waveformMax: window.hasCurrentSynthesisView()
                                         ? window.synthesisWaveformMax : []
                            waveformDuration: window.hasCurrentSynthesisView()
                                              ? window.synthesisDurationMs : 0
                            leadingMargin: window.hasCurrentSynthesisLayout()
                                           ? window.synthesisLeadingMarginMs : 0
                            pitchBase: window.hasCurrentSynthesisLayout() ? window.synthesisPitchBase : null
                            fallbackBaseMidi: toneInput.value > toneInput.automaticValue ? toneInput.value : 57
                            morae: pitchEditor.morae
                            moraDurations: pitchEditor.moraDurations
                            moraPositions: pitchEditor.moraPositions
                            overrides: window.utterancesModel.count
                                       ? window.decodeSequence(window.current().phonemeOverridesJson) : []
                            playbackMs: window.hasCurrentAudio() ? window.playerMedia.position : -1
                            showDetails: window.appBackend.extendedDetailsVisible
                            framePaintMode: penTool.checked && pitchModeTabs.currentIndex === 1
                            frameEraseMode: eraserTool.checked && pitchModeTabs.currentIndex === 1
                            onUnitValueEdited: (unitIndex, key, value) =>
                                    window.updateUnitOverride(unitIndex, key, value)
                            onUnitFlagsEdited: (unitIndices, before, after) =>
                                    window.updateUnitFlags(unitIndices, before, after)
                            onMoraStartEdited: (position, startMs) =>
                                    window.updateMoraStart(position, startMs)
                            onMoraDurationEdited: (position, durationMs) =>
                                    window.updateMoraDuration(position, durationMs)
                            onNoteGestureEdited: (durations, positions, points) =>
                                    window.updateTimingAndPitch(durations, positions, points)
                            onResetUnitRequested: (unitIndex) =>
                                    window.clearUnitOverride(unitIndex)
                            onSeekRequested: positionMs =>
                                    window.seekPreview(positionMs)
                            onFramesEdited: frames => window.updatePitchFrames(frames)
                        }
                    }
                }
            }
                PlaybackControls {
                    Layout.fillWidth: true
                    Layout.preferredHeight: editorSplitView.mobileLayout ? Theme.mobileControlHeight : Theme.touchTarget
                    Layout.leftMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    Layout.rightMargin: editorSplitView.mobileLayout ? Theme.spacing : Theme.spacingLarge
                    Layout.bottomMargin: editorSplitView.mobileLayout
                            ? Theme.spacing
                            : Theme.spacingLarge - (Theme.touchTarget - Theme.largeButton) / 2
                    compact: editorSplitView.mobileLayout
                    translator: window.translator
                    busy: window.appBackend.busy
                    playing: !window.batchExportActive
                             && window.playerMedia.playbackState === MediaPlayer.PlayingState
                    hasAudio: !window.batchExportActive && window.hasCurrentAudio()
                    canGenerate: !window.batchExportActive && window.utterancesModel.count
                                 && window.current().reading.length > 0
                                 && (!window.appBackend.busy
                                     || window.pendingUtteranceId === window.current().utteranceId
                                        && window.pendingRevision === window.current().revision)
                    position: window.playerMedia.position
                    duration: window.playerMedia.duration
                    cancellable: window.appBackend.busy && !window.batchExportActive
                                 && window.pendingUtteranceId.length > 0
                    onCancelRequested: window.cancelSynthesis()
                    onPrimaryClicked: {
                        if (window.playerMedia.playbackState === MediaPlayer.PlayingState)
                            window.playerMedia.pause();
                        else if (window.hasCurrentAudio()) {
                            if (window.playerMedia.duration > 0
                                    && window.playerMedia.position >= window.playerMedia.duration - 1)
                                window.playerMedia.position = 0;
                            window.playerMedia.play();
                        } else {
                            window.synthesizeCurrent();
                        }
                    }
                    onSeekRequested: position => window.playerMedia.position = position
                }
            }
        }

        MobilePageDialog {
            id: utteranceSettingsDialog
            title: window.translator.tr("menu.settings")
            contentItem: Item {}
            footer: Pane {
                visible: editorSplitView.mobileLayout
                leftPadding: utteranceSettingsDialog.pageMargin
                rightPadding: utteranceSettingsDialog.pageMargin
                topPadding: Theme.spacingLarge
                bottomPadding: utteranceSettingsDialog.pageMargin
                background: Rectangle {
                    color: Theme.window
                    Rectangle {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        height: 1
                        color: Theme.frameLine
                    }
                }
                contentItem: RowLayout {
                    spacing: Theme.spacing
                    Button {
                        Layout.fillWidth: true
                        Layout.preferredHeight: Theme.mobileControlHeight
                        font.pixelSize: Theme.fontMobileBody
                        text: window.translator.tr("main.card.moveUp")
                        enabled: window.selectedIndex > 0
                        onClicked: window.moveUtterance(-1)
                    }
                    Button {
                        Layout.fillWidth: true
                        Layout.preferredHeight: Theme.mobileControlHeight
                        font.pixelSize: Theme.fontMobileBody
                        text: window.translator.tr("main.card.moveDown")
                        enabled: window.selectedIndex >= 0 && window.selectedIndex < window.utterancesModel.count - 1
                        onClicked: window.moveUtterance(1)
                    }
                    Button {
                        Layout.fillWidth: true
                        Layout.preferredHeight: Theme.mobileControlHeight
                        font.pixelSize: Theme.fontMobileBody
                        text: window.translator.tr("main.card.duplicate")
                        enabled: window.selectedIndex >= 0 && window.selectedIndex < window.utterancesModel.count
                        onClicked: {
                            window.duplicateUtterance(window.selectedIndex);
                            utteranceSettingsDialog.close();
                        }
                    }
                    Button {
                        Layout.fillWidth: true
                        Layout.preferredHeight: Theme.mobileControlHeight
                        font.pixelSize: Theme.fontMobileBody
                        text: window.translator.tr("main.card.delete")
                        onClicked: {
                            window.removeUtterance();
                            utteranceSettingsDialog.close();
                        }
                    }
                }
            }
        }

        onMobileLayoutChanged: {
            if (!mobileLayout)
                utteranceSettingsDialog.close();
        }
    }
