import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../controls"
import "../EditorValues.js" as EditorValues

ColumnLayout {
    id: root
    property var editor: null
    spacing: Theme.spacingMedium

    function commitNumber(unitIndex, key, text, fallback) {
        const value = Number(text);
        editor.unitValueEdited(unitIndex, key, Number.isFinite(value) ? value : fallback);
    }

    function refreshSelectedFields() {
        const unit = editor.selectedUnit;
        const enabled = editor.selectedUnitIndex >= 0 && !!unit;
        positionSpin.value = enabled
                ? Math.round(editor.moraStartAt(Number(unit.position), unit.note_start_ms)) : 0;
        durationSpin.value = enabled
                ? Math.round(editor.moraDurationAt(Number(unit.position), unit.duration_ms)) : 1;
        offsetSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "offset_ms", 0)) : 0;
        cutoffSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "cutoff_ms", 0)) : 0;
        consonantSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "consonant_ms", 0)) : 0;
        preutteranceSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "preutterance_ms", 0)) : 0;
        overlapSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "overlap_ms", 0)) : 0;
        pitchFactorField.text = editor.selectedPitchText();
        energyFactorField.text = enabled ? editor.unitNumber(editor.selectedUnitIndex, "energy_factor", 1).toFixed(3) : "";
        panSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "pan", 0)) : 0;
        volumeSpin.value = enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "resampler_volume", 100)) : 100;
    }

    GridLayout {
        Layout.fillWidth: true
        columns: editor.compact ? 2 : 4
        columnSpacing: Theme.spacing
        rowSpacing: editor.compact ? Theme.spacing : Theme.spacingSmall

        Label {
            text: editor.translator.tr("main.pitch.position")
        }
        SpinBox {
            id: positionSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 0
            to: 100000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
                     && Number(editor.selectedUnit.position) > 0
            value: enabled
                   ? Math.round(editor.moraStartAt(Number(editor.selectedUnit.position),
                                                  editor.selectedUnit.note_start_ms)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: {
                if (editor.selectedUnit)
                    editor.moraStartEdited(Number(editor.selectedUnit.position), value);
            }
        }
        Label {
            text: editor.translator.tr("main.pitch.duration")
        }
        SpinBox {
            id: durationSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 1
            to: 100000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled
                   ? Math.round(editor.moraDurationAt(Number(editor.selectedUnit.position),
                                                      editor.selectedUnit.duration_ms)) : 1
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: {
                if (editor.selectedUnit)
                    editor.moraDurationEdited(Number(editor.selectedUnit.position), value);
            }
        }

        Label { text: editor.translator.tr("main.pitch.offset") }
        SpinBox {
            id: offsetSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: -60000
            to: 60000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "offset_ms", 0)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "offset_ms", value)
        }
        Label { text: editor.translator.tr("main.pitch.cutoff") }
        SpinBox {
            id: cutoffSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: -60000
            to: 60000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "cutoff_ms", 0)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "cutoff_ms", value)
        }

        Label { text: editor.translator.tr("main.pitch.consonant") }
        SpinBox {
            id: consonantSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 0
            to: 60000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "consonant_ms", 0)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "consonant_ms", value)
        }
        Label { text: editor.translator.tr("main.pitch.preutterance") }
        SpinBox {
            id: preutteranceSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 0
            to: 60000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "preutterance_ms", 0)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "preutterance_ms", value)
        }

        Label { text: editor.translator.tr("main.pitch.overlap") }
        SpinBox {
            id: overlapSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 0
            to: 60000
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "overlap_ms", 0)) : 0
            textFromValue: value => value + " ms"
            valueFromText: text => parseInt(text)
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "overlap_ms", value)
        }
        Label { text: editor.translator.tr("main.pitch.pitchSemitones") }
        TextField {
            id: pitchFactorField
            objectName: "pitchSemitonesField"
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
                     && String(editor.selectedUnit.role) === "mora"
            text: editor.selectedPitchText()
            validator: DoubleValidator {
                bottom: -editor.pitchLimitSemitones
                top: editor.pitchLimitSemitones
                decimals: 2
            }
            onEditingFinished: {
                const semitones = Number(text);
                if (Number.isFinite(semitones))
                    editor.unitValueEdited(editor.selectedUnitIndex, "pitch_factor",
                                           editor.semitoneFactor(semitones));
            }
        }
        Label { text: editor.translator.tr("main.pitch.energyFactor") }
        TextField {
            id: energyFactorField
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            text: enabled ? editor.unitNumber(editor.selectedUnitIndex, "energy_factor", 1).toFixed(3) : ""
            validator: DoubleValidator { bottom: 0.001; top: 100.0 }
            onEditingFinished: root.commitNumber(editor.selectedUnitIndex, "energy_factor", text, 1)
        }

        Label { text: editor.translator.tr("main.pitch.pan") }
        SpinBox {
            id: panSpin
            objectName: "panSpin"
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: -100
            to: 100
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "pan", 0)) : 0
            textFromValue: value => EditorValues.formatPan(value)
            valueFromText: text => EditorValues.parsePan(text, value)
            validator: RegularExpressionValidator { regularExpression: /^\s*([LlRr]\s*\d{1,3}|[Cc]|[-+]?\d{1,3})\s*$/ }
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "pan", value)
        }

        Label { text: editor.translator.tr("main.pitch.volume") }
        SpinBox {
            id: volumeSpin
            Layout.fillWidth: editor.compact
            Layout.preferredWidth: editor.compact ? -1 : Theme.fieldWidthSmall
            Layout.preferredHeight: editor.compact ? Theme.largeButton : implicitHeight
            font.pixelSize: editor.compact ? Theme.fontMedium : Qt.application.font.pixelSize
            from: 0
            to: 200
            editable: true
            enabled: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            value: enabled ? Math.round(editor.unitNumber(editor.selectedUnitIndex, "resampler_volume", 100)) : 100
            onValueModified: editor.unitValueEdited(editor.selectedUnitIndex, "resampler_volume", value)
        }

        Label {
            Layout.columnSpan: editor.compact ? 2 : 4
            Layout.fillWidth: true
            visible: editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
            text: editor.selectedUnit
                  ? String(editor.selectedUnit.source_name || editor.selectedUnit.source || "")
                  : ""
            color: editor.mutedText
            elide: Text.ElideMiddle
            font.pixelSize: Theme.fontXSmall
        }
    }

    ColumnLayout {
        Layout.fillWidth: true
        spacing: 4
        visible: editor.flagsEnabled && editor.selectedUnitIndex >= 0 && !!editor.selectedUnit
                 && editor.flagDescriptors.length > 0

        RowLayout {
            Layout.fillWidth: true
            spacing: Theme.spacingSmall
            Label {
                text: editor.translator.tr("main.param.flags")
                      + ((editor.selectedUnitIndices || []).length > 1
                         ? (" (" + editor.selectedUnitIndices.length + ")") : "")
                font.pixelSize: Theme.fontSmall
                font.bold: true
                Layout.fillWidth: true
            }
        }

        FlagLayerEditor {
            id: unitFlagEditor
            objectName: "unitFlagEditor"
            Layout.fillWidth: true
            allowedScope: "frame"
            showSliders: true
            translator: editor.translator
            backend: editor.backend
            rendererId: editor.rendererId
            resamplerId: editor.resamplerId
            descriptors: editor.flagDescriptors
            target: editor.targetKey + "#" + editor.selectedUnitIndex
            entries: editor.selectedUnitIndex >= 0 ? editor.unitFlagEntries(editor.selectedUnitIndex) : []
            fallbackEntries: editor.baseFlagEntries
            // 選ぶユニットが変わった後に届いた確定は捨てる。ユニットの並びが変わっている場合があるため。
            onEntriesEdited: (entries, target) => {
                if (editor.selectedUnitIndex < 0 || target !== unitFlagEditor.target)
                    return;
                editor.editUnitFlags(editor.selectedUnitIndex, entries);
            }
        }
    }
}
