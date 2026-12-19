pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../EditorValues.js" as EditorValues
import UtauTTS.Platform 1.0

ScrollView {
    id: parameterScroll

    required property var window
    required property var editor
    readonly property int contentPadding: editor.mobileLayout ? 0 : Theme.spacingLarge
    readonly property int contentMinimumWidth: editor.paramSpinWidth + contentPadding * 2
                                              + parameterScroll.ScrollBar.vertical.width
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
    anchors.fill: parent
    anchors.rightMargin: editor.mobileLayout ? 0 : Math.min(0, parent.width - parameterScroll.contentMinimumWidth)
    contentWidth: availableWidth
    contentHeight: parameterColumn.implicitHeight + contentPadding * 2
    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
    ScrollBar.vertical.policy: editor.mobileLayout ? ScrollBar.AlwaysOff : ScrollBar.AlwaysOn

    ColumnLayout {
        id: parameterColumn
        x: parameterScroll.contentPadding
        y: parameterScroll.contentPadding
        width: Math.max(0, parameterScroll.availableWidth - parameterScroll.contentPadding * 2)
        spacing: Theme.spacingLarge

        Rectangle {
            Layout.fillWidth: true
            implicitHeight: primaryParamColumn.implicitHeight + (editor.mobileLayout ? Theme.spacingLarge * 2 : 0)
            radius: editor.mobileLayout ? Theme.radiusLarge : 0
            color: editor.mobileLayout ? Theme.view : "transparent"
            border.width: editor.mobileLayout ? 1 : 0
            border.color: Theme.frameLine

        ColumnLayout {
            id: primaryParamColumn
            anchors.fill: parent
            anchors.margins: editor.mobileLayout ? Theme.spacingLarge : 0
            spacing: editor.mobileLayout ? Theme.spacingLarge : Theme.spacingMedium

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            Label {
                text: window.translator.tr("main.param.voicebank")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: voiceCombo
                objectName: "voicebankCombo"
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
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
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: methodCombo
                objectName: "methodCombo"
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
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
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: speechLanguageCombo
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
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
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: colorCombo
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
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
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: intonationInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: 0
                to: Math.round(window.maxIntonationStrength * 100)
                stepSize: 5
                value: Math.round(intonationSlider.value * 100)
                textFromValue: value => (value / 100).toFixed(2)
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
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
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
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ToneSpinBox {
                id: toneInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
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
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
            from: toneInput.from
            to: toneInput.to
            onMoved: window.updateUtteranceField("tone", toneInput.valueToTone(Math.round(value)))
            onResetRequested: window.resetTone()
        }

        RowLayout {
            Layout.fillWidth: true
            Label {
                text: window.translator.tr("main.param.moraDuration")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: moraInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: 60
                to: 300
                stepSize: 5
                value: Math.round(moraSlider.value)
                textFromValue: value => value + " ms"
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
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
            from: 60
            to: 300
            stepSize: 5
            onMoved: window.updateUtteranceField("moraDuration", value)
            onResetRequested: window.resetMoraDuration()
        }

        RowLayout {
            Layout.fillWidth: true
            visible: !editor.referenceMatching
            Label {
                text: window.translator.tr("main.param.pauseDuration")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: pauseInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: 0
                to: 800
                stepSize: 10
                value: Math.round(pauseSlider.value)
                textFromValue: value => value + " ms"
                valueFromText: text => parseInt(text)
                onValueModified: {
                    pauseSlider.value = value;
                    window.updateUtteranceField("pauseDuration", value);
                }
            }
        }
        ParameterSlider {
            id: pauseSlider
            visible: !editor.referenceMatching
            Layout.fillWidth: true
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
            from: 0
            to: 800
            stepSize: 10
            onMoved: window.updateUtteranceField("pauseDuration", value)
            onResetRequested: window.resetPauseDuration()
        }

        RowLayout {
            Layout.fillWidth: true
            enabled: editor.volumeUnits.length > 0
            Label {
                text: window.translator.tr("main.param.volume")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: volumeInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: 0
                to: 200
                stepSize: 5
                value: Math.round(volumeSlider.value)
                textFromValue: value => value + " %"
                valueFromText: text => parseInt(text)
                onValueModified: {
                    volumeSlider.value = value;
                    window.updateAllUnitVolume(editor.volumeUnits, value);
                }
            }
        }
        ParameterSlider {
            id: volumeSlider
            Layout.fillWidth: true
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
            enabled: editor.volumeUnits.length > 0
            from: 0
            to: 200
            stepSize: 5
            onMoved: window.updateAllUnitVolume(editor.volumeUnits, value)
            onResetRequested: window.resetAllUnitVolume()
        }
        Binding {
            target: volumeSlider
            property: "value"
            value: window.commonUnitVolume(editor.volumeUnits, editor.phonemeEditor.overrides)
            when: !volumeSlider.pressed
            restoreMode: Binding.RestoreNone
        }

        RowLayout {
            Layout.fillWidth: true
            enabled: editor.volumeUnits.length > 0
            Label {
                text: window.translator.tr("main.param.pan")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: panInput
                objectName: "panInput"
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: -100
                to: 100
                stepSize: 5
                value: Math.round(panSlider.value)
                textFromValue: value => EditorValues.formatPan(value)
                valueFromText: text => EditorValues.parsePan(text, panInput.value)
                validator: RegularExpressionValidator { regularExpression: /^\s*([LlRr]\s*\d{1,3}|[Cc]|[-+]?\d{1,3})\s*$/ }
                onValueModified: {
                    panSlider.value = value;
                    window.updateAllUnitPan(editor.volumeUnits, value);
                }
            }
        }
        ParameterSlider {
            id: panSlider
            objectName: "panSlider"
            Layout.fillWidth: true
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
            enabled: editor.volumeUnits.length > 0
            from: -100
            to: 100
            stepSize: 5
            onMoved: window.updateAllUnitPan(editor.volumeUnits, value)
            onResetRequested: window.resetAllUnitPan()
        }
        Binding {
            target: panSlider
            property: "value"
            value: window.commonUnitPan(editor.volumeUnits, editor.phonemeEditor.overrides)
            when: !panSlider.pressed
            restoreMode: Binding.RestoreNone
        }

        }
        }

        Item {
            visible: !editor.mobileLayout
            Layout.fillWidth: true
            Layout.preferredHeight: Theme.spacingXLarge + Theme.spacing
        }

        Rectangle {
            Layout.fillWidth: true
            implicitHeight: advancedParamColumn.implicitHeight + (editor.mobileLayout ? Theme.spacingLarge * 2 : 0)
            radius: editor.mobileLayout ? Theme.radiusLarge : 0
            color: editor.mobileLayout ? Theme.view : "transparent"
            border.width: editor.mobileLayout ? 1 : 0
            border.color: Theme.frameLine

        ColumnLayout {
            id: advancedParamColumn
            anchors.fill: parent
            anchors.margins: editor.mobileLayout ? Theme.spacingLarge : 0
            spacing: editor.mobileLayout ? Theme.spacingLarge : Theme.spacingMedium

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            Label {
                text: window.translator.tr("main.param.phonemizer")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: phonemizerCombo
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
                model: window.phonemizerOptions(window.utterancesModel.count
                        ? window.current().language || "ja" : "ja")
                textRole: "display_name"
                valueRole: "id"
                onActivated: window.updateUtteranceField("phonemizer", currentValue)
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            visible: !editor.referenceMatching
            spacing: Theme.spacingSmall
            Label {
                text: window.translator.tr("main.param.aliasPolicy")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: aliasPolicyCombo
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
                model: window.aliasPolicyOptions()
                textRole: "display_name"
                valueRole: "id"
                onActivated: window.updateUtteranceField("aliasPolicy", currentValue)
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            visible: !editor.referenceMatching
            Label {
                text: window.translator.tr("main.param.intonationModel")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: modelCombo
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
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
            visible: !editor.referenceMatching
                     && (Platform.hasExternalTools
                         || window.rendererOptionsFor(editor.currentRendererId).length > 1)
            Label {
                text: window.translator.tr("main.param.renderer")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ComboBox {
                id: rendererCombo
                objectName: "rendererCombo"
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
                model: window.rendererOptionsFor(editor.currentRendererId)
                textRole: "display_name"
                valueRole: "id"
                onActivated: window.updateUtteranceField("renderer", currentValue)
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            visible: !editor.referenceMatching && editor.currentRendererUsesTools
            Label {
                text: window.translator.tr("main.param.resampler")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ToolComboBox {
                objectName: "resamplerCombo"
                hostWindow: editor.window
                tool: "resampler"
                selectedId: editor.currentResamplerId
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
                onSelected: toolId => editor.window.updateUtteranceField(tool, toolId)
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            visible: !editor.referenceMatching && editor.currentRendererUsesTools
            Label {
                text: window.translator.tr("main.param.wavtool")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ToolComboBox {
                objectName: "wavtoolCombo"
                hostWindow: editor.window
                tool: "wavtool"
                selectedId: String(window.current()?.wavtool || "").trim()
                Layout.fillWidth: true
                Layout.preferredHeight: editor.mobileLayout ? editor.paramComboHeight : implicitHeight
                font.pixelSize: editor.controlFontSize
                onSelected: toolId => editor.window.updateUtteranceField(tool, toolId)
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            visible: !editor.referenceMatching

            Label {
                text: window.translator.tr("main.param.flags")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }

            FlagLayerEditor {
                id: flagLayerEditor
                objectName: "flagLayerEditor"
                Layout.fillWidth: true
                translator: window.translator
                backend: window.appBackend
                rendererId: editor.currentRendererId
                resamplerId: editor.currentResamplerId
                descriptors: editor.activeFlagList
                target: editor.currentUtteranceId
                entries: editor.currentFlagEntries
                fallbackEntries: []
                showSliders: true
                mobileLayout: editor.mobileLayout
                onEntriesEdited: (entries, target) => window.updateUtteranceFlags(entries, target)
            }
        }

        RowLayout {
            Layout.fillWidth: true
            visible: !editor.referenceMatching
            Layout.topMargin: Theme.spacing
            Label {
                text: window.translator.tr("main.param.leadingPreutterance")
                font.pixelSize: editor.labelFontSize
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            ValueSpinBox {
                id: leadingPreutteranceInput
                Layout.preferredWidth: editor.paramSpinWidth
                Layout.preferredHeight: editor.mobileLayout ? editor.paramSpinHeight : implicitHeight
                font.pixelSize: editor.labelFontSize
                from: 0
                to: 300
                stepSize: 5
                property string automaticText: window.translator.tr("main.aliasPolicy.auto")
                value: Math.round(leadingPreutteranceSlider.value)
                textFromValue: value => value === 0
                        ? leadingPreutteranceInput.automaticText : value + " ms"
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
            visible: !editor.referenceMatching
            Layout.fillWidth: true
            Layout.preferredHeight: editor.mobileLayout ? editor.paramSliderHeight : implicitHeight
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
