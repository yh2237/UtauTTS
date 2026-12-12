pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../EditorValues.js" as EditorValues
import "../FlagUtils.js" as FlagUtils
import UtauTTS.Media
import UtauTTS.Platform 1.0
    SplitView {
        id: editorSplitView
        required property var window
        readonly property bool mobileLayout: window.mobileLayout
        readonly property int cardControlHeight: mobileLayout ? Theme.mobileControlHeight : Theme.cardHeight
        readonly property int paramComboHeight: mobileLayout ? Theme.mobileControlHeight : -1
        readonly property int paramSpinHeight: mobileLayout ? Theme.largeButton : -1
        readonly property int paramSpinWidth: mobileLayout ? 116 : Theme.fieldWidthSmall
        readonly property int paramSliderHeight: mobileLayout ? 36 : -1
        readonly property bool extendedPitchEditorVisible: pitchModeTabs.currentIndex === 1
        readonly property bool referenceMatching: methodCombo.currentValue === "reference-matching"
        readonly property var volumeUnits: window.hasCurrentSynthesisLayout() && window.synthesisUnits.length
                                           ? window.synthesisUnits : phonemeEditor.units

        property alias pitchEditor: pitchEditor
        property alias phonemeEditor: phonemeEditor
        property alias utteranceList: utteranceList
        property alias voiceCombo: voiceCombo
        property alias speechLanguageCombo: speechLanguageCombo
        property alias methodCombo: methodCombo
        property alias phonemizerCombo: phonemizerCombo
        property alias aliasPolicyCombo: aliasPolicyCombo
        property alias modelCombo: modelCombo
        property alias toneInput: toneInput
        property alias toneSlider: toneSlider
        property alias colorCombo: colorCombo
        property alias intonationInput: intonationInput
        property alias intonationSlider: intonationSlider
        property alias moraInput: moraInput
        property alias moraSlider: moraSlider
        property alias pauseInput: pauseInput
        property alias pauseSlider: pauseSlider
        property alias volumeSlider: volumeSlider
        property alias panSlider: panSlider
        property alias leadingPreutteranceInput: leadingPreutteranceInput
        property alias leadingPreutteranceSlider: leadingPreutteranceSlider
        property alias rendererCombo: rendererCombo
        property alias resamplerCombo: resamplerCombo
        property alias wavtoolCombo: wavtoolCombo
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
                    ? window.preserveResampler(window.current().resampler) : "";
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
            window.selectCombo(resamplerCombo, window.normalizeResampler(item ? item.resampler : ""));
            window.selectCombo(wavtoolCombo, window.normalizeWavtool(item ? item.wavtool : ""));
        }

        Keys.onPressed: event => {
            if (event.key === Qt.Key_Shift && !event.isAutoRepeat) {
                pitchEditor.setShiftPreview(true);
                phonemeEditor.setShiftPreview(true);
            }
        }
        Keys.onReleased: event => {
            if (event.key === Qt.Key_Shift && !event.isAutoRepeat) {
                pitchEditor.setShiftPreview(false);
                phonemeEditor.setShiftPreview(false);
            }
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
                    visible: !window.intonationLab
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
                readonly property int contentMinimumWidth: editorSplitView.paramSpinWidth + parameterScroll.contentPadding * 2
                                                  + parameterScroll.ScrollBar.vertical.width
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

                ScrollView {
                    id: parameterScroll
                    readonly property int contentPadding: editorSplitView.mobileLayout ? 0 : Theme.spacingLarge
                    anchors.fill: parent
                    anchors.rightMargin: editorSplitView.mobileLayout ? 0 : Math.min(0, parent.width - parameterPane.contentMinimumWidth)
                    contentWidth: availableWidth
                    contentHeight: parameterColumn.implicitHeight + contentPadding * 2
                    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                    ScrollBar.vertical.policy: editorSplitView.mobileLayout ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

                    ColumnLayout {
                        id: parameterColumn
                        x: parameterScroll.contentPadding
                        y: parameterScroll.contentPadding
                        width: Math.max(0, parameterScroll.availableWidth - parameterScroll.contentPadding * 2)
                        spacing: Theme.spacingLarge

                        Rectangle {
                            Layout.fillWidth: true
                            implicitHeight: primaryParamColumn.implicitHeight + (editorSplitView.mobileLayout ? Theme.spacingLarge * 2 : 0)
                            radius: editorSplitView.mobileLayout ? Theme.radiusLarge : 0
                            color: editorSplitView.mobileLayout ? Theme.view : "transparent"
                            border.width: editorSplitView.mobileLayout ? 1 : 0
                            border.color: Theme.frameLine

                        ColumnLayout {
                            id: primaryParamColumn
                            anchors.fill: parent
                            anchors.margins: editorSplitView.mobileLayout ? Theme.spacingLarge : 0
                            spacing: editorSplitView.mobileLayout ? Theme.spacingLarge : Theme.spacingMedium

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.voicebank")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: voiceCombo
                                objectName: "voicebankCombo"
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.appBackend.voicebanks
                                textRole: "name"
                                valueRole: "id"
                                onActivated: window.groupHistoryChange("voicebank:" + window.current().utteranceId, () => {
                                window.updateUtteranceField("voicebankId", currentValue);
                                const voice = window.voicebankById(currentValue);
                                window.utterancesModel.setProperty(window.selectedIndex, "imagePath", voice ? voice.image_path : "");
                                if (voice && voice.suggested_language && !String(window.current().content || "").trim().length) {
                                    const language = String(voice.suggested_language);
                                    const phonemizer = "auto";
                                    const method = window.defaultMethod(language);
                                    window.utterancesModel.setProperty(window.selectedIndex, "method", method);
                                    window.updateSpeechLanguage(language, phonemizer);
                                    Qt.callLater(function() {
                                        window.selectCombo(methodCombo, method);
                                        window.selectCombo(speechLanguageCombo, language);
                                        window.selectCombo(phonemizerCombo, phonemizer);
                                    });
                                }

                                const item = window.current();
                                if (!window.voicebankHasColor(currentValue, item.color || "")) {
                                    const options = window.voicebankTypeOptions(currentValue);
                                    window.updateUtteranceField("color", options.length ? options[0].color : "");
                                }
                                Qt.callLater(() => window.selectCombo(colorCombo,
                                        window.typeIdForColor(currentValue, window.current().color || "")));
                                })
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.method")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: methodCombo
                                objectName: "methodCombo"
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.methodOptions()
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateSpeechMethod(currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.language")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: speechLanguageCombo
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.languageOptions(methodCombo.currentValue)
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: {
                                    const selectedPhonemizer = "auto";
                                    window.updateSpeechLanguage(currentValue, selectedPhonemizer);
                                    Qt.callLater(function() {
                                        window.selectCombo(phonemizerCombo, selectedPhonemizer);
                                    });
                                }
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.voicebankType")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: colorCombo
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.voicebankTypeOptions(
                                            window.utterancesModel.count ? window.current().voicebankId : "",
                                            window.utterancesModel.count ? window.current().color || "" : "")
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: {
                                    const type = window.voicebankTypeOptionAt(window.current().voicebankId,
                                            currentIndex, window.current().color || "");
                                    window.updateUtteranceField("color", type ? type.color : "");
                                }
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: window.translator.tr("main.param.intonation")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: intonationInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: 0
                                to: Math.round(window.maxIntonationStrength * 100)
                                stepSize: 5
                                editable: true
                                value: Math.round(intonationSlider.value * 100)
                                textFromValue: value => (value / 100).toFixed(2)
                                Binding {
                                    target: intonationInput.contentItem
                                    property: "text"
                                    value: intonationInput.textFromValue(intonationInput.value, intonationInput.locale)
                                }
                                valueFromText: text => Math.round(parseFloat(text) * 100)
                                onValueModified: {
                                    intonationSlider.value = value / 100;
                                    window.updateUtteranceField("intonation", value / 100);
                                }
                            }
                        }
                        ParameterSlider {
                            id: intonationSlider
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            from: 0
                            to: window.maxIntonationStrength
                            stepSize: .05
                            onMoved: window.updateUtteranceField("intonation", value)
                            onResetRequested: window.resetIntonation()
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: window.translator.tr("main.param.tone")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ToneSpinBox {
                                id: toneInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                automaticText: window.translator.tr("main.aliasPolicy.auto")
                                value: Math.round(toneSlider.value)
                                onToneModified: tone => {
                                    toneSlider.value = value;
                                    window.updateUtteranceField("tone", tone);
                                }
                            }
                        }
                        ParameterSlider {
                            id: toneSlider
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            from: toneInput.from
                            to: toneInput.to
                            onMoved: window.updateUtteranceField("tone", toneInput.valueToTone(Math.round(value)))
                            onResetRequested: window.resetTone()
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Label {
                                text: window.translator.tr("main.param.moraDuration")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: moraInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: 60
                                to: 300
                                stepSize: 5
                                editable: true
                                value: Math.round(moraSlider.value)
                                textFromValue: value => value + " ms"
                                Binding {
                                    target: moraInput.contentItem
                                    property: "text"
                                    value: moraInput.textFromValue(moraInput.value, moraInput.locale)
                                }
                                valueFromText: text => parseInt(text)
                                onValueModified: {
                                    moraSlider.value = value;
                                    window.updateUtteranceField("moraDuration", value);
                                }
                            }
                        }
                        ParameterSlider {
                            id: moraSlider
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            from: 60
                            to: 300
                            stepSize: 5
                            onMoved: window.updateUtteranceField("moraDuration", value)
                            onResetRequested: window.resetMoraDuration()
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: !editorSplitView.referenceMatching
                            Label {
                                text: window.translator.tr("main.param.pauseDuration")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: pauseInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: 0
                                to: 800
                                stepSize: 10
                                editable: true
                                value: Math.round(pauseSlider.value)
                                textFromValue: value => value + " ms"
                                Binding {
                                    target: pauseInput.contentItem
                                    property: "text"
                                    value: pauseInput.textFromValue(pauseInput.value, pauseInput.locale)
                                }
                                valueFromText: text => parseInt(text)
                                onValueModified: {
                                    pauseSlider.value = value;
                                    window.updateUtteranceField("pauseDuration", value);
                                }
                            }
                        }
                        ParameterSlider {
                            id: pauseSlider
                            visible: !editorSplitView.referenceMatching
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            from: 0
                            to: 800
                            stepSize: 10
                            onMoved: window.updateUtteranceField("pauseDuration", value)
                            onResetRequested: window.resetPauseDuration()
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            enabled: editorSplitView.volumeUnits.length > 0
                            Label {
                                text: window.translator.tr("main.param.volume")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: volumeInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: 0
                                to: 200
                                stepSize: 5
                                editable: true
                                value: Math.round(volumeSlider.value)
                                textFromValue: value => value + " %"
                                Binding {
                                    target: volumeInput.contentItem
                                    property: "text"
                                    value: volumeInput.textFromValue(volumeInput.value, volumeInput.locale)
                                }
                                valueFromText: text => parseInt(text)
                                onValueModified: {
                                    volumeSlider.value = value;
                                    window.updateAllUnitVolume(editorSplitView.volumeUnits, value);
                                }
                            }
                        }
                        ParameterSlider {
                            id: volumeSlider
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            enabled: editorSplitView.volumeUnits.length > 0
                            from: 0
                            to: 200
                            stepSize: 5
                            onMoved: window.updateAllUnitVolume(editorSplitView.volumeUnits, value)
                            onResetRequested: window.resetAllUnitVolume()
                        }
                        Binding {
                            target: volumeSlider
                            property: "value"
                            value: window.commonUnitVolume(editorSplitView.volumeUnits, phonemeEditor.overrides)
                            when: !volumeSlider.pressed
                            restoreMode: Binding.RestoreNone
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            enabled: editorSplitView.volumeUnits.length > 0
                            Label {
                                text: window.translator.tr("main.param.pan")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: panInput
                                objectName: "panInput"
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: -100
                                to: 100
                                stepSize: 5
                                editable: true
                                value: Math.round(panSlider.value)
                                textFromValue: value => EditorValues.formatPan(value)
                                Binding {
                                    target: panInput.contentItem
                                    property: "text"
                                    value: panInput.textFromValue(panInput.value, panInput.locale)
                                }
                                valueFromText: text => EditorValues.parsePan(text, panInput.value)
                                validator: RegularExpressionValidator { regularExpression: /^\s*([LlRr]\s*\d{1,3}|[Cc]|[-+]?\d{1,3})\s*$/ }
                                onValueModified: {
                                    panSlider.value = value;
                                    window.updateAllUnitPan(editorSplitView.volumeUnits, value);
                                }
                            }
                        }
                        ParameterSlider {
                            id: panSlider
                            objectName: "panSlider"
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            enabled: editorSplitView.volumeUnits.length > 0
                            from: -100
                            to: 100
                            stepSize: 5
                            onMoved: window.updateAllUnitPan(editorSplitView.volumeUnits, value)
                            onResetRequested: window.resetAllUnitPan()
                        }
                        Binding {
                            target: panSlider
                            property: "value"
                            value: window.commonUnitPan(editorSplitView.volumeUnits, phonemeEditor.overrides)
                            when: !panSlider.pressed
                            restoreMode: Binding.RestoreNone
                        }

                        }
                        }

                        Item {
                            visible: !editorSplitView.mobileLayout
                            Layout.fillWidth: true
                            Layout.preferredHeight: Theme.spacingXLarge + Theme.spacing
                        }

                        Rectangle {
                            Layout.fillWidth: true
                            implicitHeight: advancedParamColumn.implicitHeight + (editorSplitView.mobileLayout ? Theme.spacingLarge * 2 : 0)
                            radius: editorSplitView.mobileLayout ? Theme.radiusLarge : 0
                            color: editorSplitView.mobileLayout ? Theme.view : "transparent"
                            border.width: editorSplitView.mobileLayout ? 1 : 0
                            border.color: Theme.frameLine

                        ColumnLayout {
                            id: advancedParamColumn
                            anchors.fill: parent
                            anchors.margins: editorSplitView.mobileLayout ? Theme.spacingLarge : 0
                            spacing: editorSplitView.mobileLayout ? Theme.spacingLarge : Theme.spacingMedium

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.phonemizer")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: phonemizerCombo
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.phonemizerOptions(window.utterancesModel.count
                                        ? window.current().language || "ja" : "ja")
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("phonemizer", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            visible: !editorSplitView.referenceMatching
                            spacing: Theme.spacingSmall
                            Label {
                                text: window.translator.tr("main.param.aliasPolicy")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: aliasPolicyCombo
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: [
                                    { id: "auto", display_name: window.translator.tr("main.aliasPolicy.auto") },
                                    { id: "cvvc-enhanced", display_name: window.translator.tr("main.aliasPolicy.cvvcEnhanced") },
                                    { id: "vcv-prefer", display_name: window.translator.tr("main.aliasPolicy.vcvPrefer") },
                                    { id: "cvvc-prefer", display_name: window.translator.tr("main.aliasPolicy.cvvcPrefer") },
                                    { id: "cv-only", display_name: window.translator.tr("main.aliasPolicy.cvOnly") }
                                ]
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("aliasPolicy", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            visible: !editorSplitView.referenceMatching
                            Label {
                                text: window.translator.tr("main.param.intonationModel")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: modelCombo
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: [{
                                    id: "none",
                                    display_name: window.translator.tr("main.modelNone")
                                }].concat(window.modelsForLanguage(window.utterancesModel.count
                                        ? window.current().language || "ja" : "ja"))
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("modelId", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            visible: !editorSplitView.referenceMatching && rendererCombo.count > 1
                            Label {
                                text: window.translator.tr("main.param.renderer")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: rendererCombo
                                objectName: "rendererCombo"
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.rendererOptionsFor(editorSplitView.currentRendererId)
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("renderer", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            visible: !editorSplitView.referenceMatching && editorSplitView.currentRendererUsesTools
                            Label {
                                text: window.translator.tr("main.param.resampler")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: resamplerCombo
                                objectName: "resamplerCombo"
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                readonly property var optionsList: window.resamplerOptionsFor(editorSplitView.currentResamplerId)
                                enabled: optionsList.length > 0
                                model: optionsList.length > 0
                                       ? optionsList
                                       : [{ id: "", display_name: window.translator.tr("main.param.noResamplers") }]
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("resampler", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            visible: !editorSplitView.referenceMatching && editorSplitView.currentRendererUsesTools
                            Label {
                                text: window.translator.tr("main.param.wavtool")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            ComboBox {
                                id: wavtoolCombo
                                objectName: "wavtoolCombo"
                                Layout.fillWidth: true
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramComboHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
                                model: window.wavtoolOptions()
                                textRole: "display_name"
                                valueRole: "id"
                                onActivated: window.updateUtteranceField("wavtool", currentValue)
                            }
                        }

                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: Theme.spacingSmall
                            visible: !editorSplitView.referenceMatching

                            Label {
                                text: window.translator.tr("main.param.flags")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }

                            FlagLayerEditor {
                                id: flagLayerEditor
                                objectName: "flagLayerEditor"
                                Layout.fillWidth: true
                                translator: window.translator
                                backend: window.appBackend
                                rendererId: editorSplitView.currentRendererId
                                resamplerId: editorSplitView.currentResamplerId
                                descriptors: editorSplitView.activeFlagList
                                target: editorSplitView.currentUtteranceId
                                entries: editorSplitView.currentFlagEntries
                                fallbackEntries: []
                                showSliders: true
                                mobileLayout: editorSplitView.mobileLayout
                                onEntriesEdited: (entries, target) => window.updateUtteranceFlags(entries, target)
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            visible: !editorSplitView.referenceMatching
                            Layout.topMargin: Theme.spacing
                            Label {
                                text: window.translator.tr("main.param.leadingPreutterance")
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                elide: Text.ElideRight
                                Layout.fillWidth: true
                            }
                            SpinBox {
                                id: leadingPreutteranceInput
                                Layout.preferredWidth: editorSplitView.paramSpinWidth
                                Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSpinHeight : implicitHeight
                                font.pixelSize: editorSplitView.mobileLayout ? Theme.fontMedium : Qt.application.font.pixelSize
                                from: 0
                                to: 300
                                stepSize: 5
                                editable: true
                                property string automaticText: window.translator.tr("main.aliasPolicy.auto")
                                value: Math.round(leadingPreutteranceSlider.value)
                                textFromValue: value => value === 0
                                        ? leadingPreutteranceInput.automaticText : value + " ms"
                                Binding {
                                    target: leadingPreutteranceInput.contentItem
                                    property: "text"
                                    value: leadingPreutteranceInput.textFromValue(
                                               leadingPreutteranceInput.value,
                                               leadingPreutteranceInput.locale)
                                }
                                valueFromText: text => {
                                    const parsed = parseInt(text);
                                    return isNaN(parsed) ? 0 : parsed;
                                }
                                onValueModified: {
                                    leadingPreutteranceSlider.value = value;
                                    window.updateUtteranceField("leadingPreutterance", value);
                                }
                            }
                        }
                        ParameterSlider {
                            id: leadingPreutteranceSlider
                            visible: !editorSplitView.referenceMatching
                            Layout.fillWidth: true
                            Layout.preferredHeight: editorSplitView.mobileLayout ? editorSplitView.paramSliderHeight : implicitHeight
                            from: 0
                            to: 300
                            stepSize: 5
                            onMoved: window.updateUtteranceField("leadingPreutterance", value)
                            onResetRequested: window.resetLeadingPreutterance()
                        }

                        }
                        }

                        Item {
                            Layout.fillHeight: true
                        }
                    }
                }
            }
        }

        Pane {
            id: pitchPane
            SplitView.fillHeight: window.intonationLab
            SplitView.preferredHeight: window.intonationLab ? 0 : editorSplitView.mobileLayout
                    ? Math.min(352, Math.max(150, editorSplitView.height - 96)) : 330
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
                        font.pixelSize: Theme.fontMedium
                        z: 3
                        spacing: -1

                        DocumentTabButton {
                            id: basicPitchTab
                            width: implicitWidth
                            text: window.translator.tr("main.pitch.basic")
                        }
                        DocumentTabButton {
                            id: extendedPitchTab
                            width: implicitWidth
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
                            ButtonGroup.group: pitchToolMode
                            checked: true
                            glyph: "\ue925"
                            ToolTip.visible: hovered
                            ToolTip.text: window.translator.tr("tool.hand") + " (V)"
                        }
                        DocumentTabButton {
                            id: penTool
                            height: pitchModeTabs.height
                            ButtonGroup.group: pitchToolMode
                            glyph: "\ue3c9"
                            ToolTip.visible: hovered
                            ToolTip.text: window.translator.tr("tool.pen") + " (P)"
                        }
                        DocumentTabButton {
                            id: eraserTool
                            objectName: "eraserTool"
                            height: pitchModeTabs.height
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
