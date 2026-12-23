import QtQuick
import QtTest
import UtauTTS 1.0
import "../qml/FlagUtils.js" as FlagUtils

Item {
    Main {
        id: appWindow
        injectedBackend: testBackend
        injectedLegalDocuments: []
        injectedAppName: "UtauTTS Qt Test"
        injectedRepositoryUrl: "https://example.invalid/"
        injectedSelfTest: true
        injectedIntonationLab: false
        injectedIntonationLabExamples: ""
        visible: true

        TestBackend {
            id: testBackend
        }

        Item {
            id: nonTextFocus
        }

        TestCase {
            name: "EditorContent"
            when: windowShown

            function init() {
                testBackend.busy = false;
                testBackend.autoPreviewEnabled = false;
                testBackend.asyncParse = false;
                testBackend.parseRequests = [];
                testBackend.removeUtteranceShortcut = "Delete";
                testBackend.nativeAboutResult = false;
                appWindow.batchExportActive = false;
                appWindow.playbackQueueActive = false;
                appWindow.clearPlayback();
                appWindow.utterancesModel.clear();
                appWindow.selectedIndex = 0;
                appWindow.addUtterance(false);
                appWindow.addUtterance(false);
                appWindow.requestActivate();
                tryCompare(appWindow, "active", true);
                waitForRendering(appWindow.contentItem);
                wait(1);
            }

            function editorWithText(text, cursor) {
                const editor = findChild(appWindow.contentItem, "utteranceText0");
                verify(editor !== null);
                editor.text = text;
                editor.forceActiveFocus();
                editor.deselect();
                editor.cursorPosition = cursor;
                tryCompare(editor, "activeFocus", true);
                compare(appWindow.selectedIndex, 0);
                return editor;
            }

            function test_deleteLastCharacterBeforeUtterance() {
                const editor = editorWithText("a", 0);
                const nextId = appWindow.utterancesModel.get(1).utteranceId;
                keyClick(Qt.Key_Delete);
                compare(editor.text, "");
                compare(appWindow.current().content, "");
                compare(appWindow.utterancesModel.count, 2);
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 1);
                compare(appWindow.current().utteranceId, nextId);
            }

            function test_modifiedDeleteKeepsTextEditing() {
                const editor = editorWithText("alpha beta", 0);
                keyClick(Qt.Key_Delete, Qt.ControlModifier);
                verify(editor.text.length < "alpha beta".length);
                compare(appWindow.utterancesModel.count, 2);
            }

            function test_changedShortcutLeavesDeleteForText() {
                testBackend.removeUtteranceShortcut = "Ctrl+Shift+D";
                const editor = editorWithText("abc", 0);
                keyClick(Qt.Key_Delete);
                compare(editor.text, "bc");
                compare(appWindow.utterancesModel.count, 2);
                editor.text = "";
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 2);
                nonTextFocus.forceActiveFocus();
                keyClick(Qt.Key_D, Qt.ControlModifier | Qt.ShiftModifier);
                compare(appWindow.utterancesModel.count, 1);
            }

            function test_defaultShortcutOutsideText() {
                editorWithText("abc", 0);
                nonTextFocus.forceActiveFocus();
                compare(appWindow.focusedUtteranceText(), null);
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 1);
            }

            function test_lastEmptyUtteranceCanBeDeleted() {
                editorWithText("", 0);
                appWindow.utterancesModel.remove(1);
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 0);
                compare(appWindow.selectedIndex, 0);
            }

            function test_emptyDeleteKeepsUtteranceDuringOperations() {
                editorWithText("", 0);
                for (const [owner, state] of [
                    [appWindow, "batchExportActive"],
                    [testBackend, "busy"],
                    [appWindow, "playbackQueueActive"]
                ]) {
                    owner[state] = true;
                    keyClick(Qt.Key_Delete);
                    compare(appWindow.utterancesModel.count, 2, state);
                    owner[state] = false;
                }
            }

            function test_textDeleteWhileBusy() {
                const editor = editorWithText("abc", 0);
                testBackend.busy = true;
                keyClick(Qt.Key_Delete);
                compare(editor.text, "bc");
                compare(appWindow.utterancesModel.count, 2);
            }

            function test_pitchScrollBarsAlwaysVisibleInBothModes() {
                const basicBar = findChild(appWindow.contentItem, "basicPitchScrollBar");
                const extendedBar = findChild(appWindow.contentItem, "extendedPitchScrollBar");
                const tabs = findChild(appWindow.contentItem, "pitchModeTabs");
                const phonemeEditor = findChild(appWindow.contentItem, "phonemeEditor");
                verify(basicBar !== null);
                verify(extendedBar !== null);
                verify(tabs !== null);
                verify(phonemeEditor !== null);
                compare(tabs.currentIndex, 0);
                compare(basicBar.visible, true);
                tabs.currentIndex = 1;
                waitForRendering(appWindow.contentItem);
                compare(extendedBar.visible, true);
                compare(extendedBar.editor, phonemeEditor);
                tabs.currentIndex = 0;
            }

            function test_utteranceEditorsAlignWidthAcrossSelection() {
                const editor0 = findChild(appWindow.contentItem, "utteranceText0");
                const editor1 = findChild(appWindow.contentItem, "utteranceText1");
                verify(editor0 !== null);
                verify(editor1 !== null);
                appWindow.selectUtterance(0);
                waitForRendering(appWindow.contentItem);
                compare(appWindow.selectedIndex, 0);
                fuzzyCompare(editor0.width, editor1.width, 0.5);
                appWindow.selectUtterance(1);
                waitForRendering(appWindow.contentItem);
                compare(appWindow.selectedIndex, 1);
                fuzzyCompare(editor0.width, editor1.width, 0.5);
            }

            function flagsOf(index) {
                return FlagUtils.formatEntries(FlagUtils.decodeEntries(appWindow.utterancesModel.get(index).flagEntriesJson));
            }

            function test_rendererAndFlagsControlsSyncWithUtterance() {
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                const flagsInput = findChild(appWindow.contentItem, "flagsInput");
                const rendererCombo = findChild(appWindow.contentItem, "rendererCombo");
                verify(flagEditor !== null);
                verify(flagsInput !== null);
                verify(rendererCombo !== null);

                appWindow.selectUtterance(0);
                flagEditor.commitRawText("g-5Mt+20", flagEditor.target);
                compare(flagsOf(0), "g-5Mt+20");
                compare(flagsInput.text, "g-5Mt+20");

                appWindow.selectUtterance(1);
                compare(flagsInput.text, "");
                appWindow.selectUtterance(0);
                compare(flagsInput.text, "g-5Mt+20");
            }

            function test_typedFlagsApplyToUtterance() {
                appWindow.selectUtterance(0);
                const input = findChild(appWindow.contentItem, "flagsInput");
                verify(input !== null);
                input.forceActiveFocus();
                tryCompare(input, "activeFocus", true);
                keyClick(Qt.Key_G);
                keyClick(Qt.Key_Minus);
                keyClick(Qt.Key_5);
                keyClick(Qt.Key_Return);
                compare(flagsOf(0), "g-5");
                compare(JSON.parse(appWindow.utterancesModel.get(0).flagEntriesJson)[0].value, -5);
                nonTextFocus.forceActiveFocus();
                compare(input.text, "g-5");
                appWindow.updateUtteranceFlags([]);
            }

            function test_flagEditsGoToTheUtteranceBeingEdited() {
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                const input = findChild(appWindow.contentItem, "flagsInput");
                appWindow.selectUtterance(0);
                appWindow.updateUtteranceFlags([], appWindow.utterancesModel.get(0).utteranceId);
                appWindow.updateUtteranceFlags([], appWindow.utterancesModel.get(1).utteranceId);
                input.forceActiveFocus();
                tryCompare(input, "activeFocus", true);
                keyClick(Qt.Key_G);
                keyClick(Qt.Key_Plus);
                appWindow.selectUtterance(1);
                input.text = "g+3";
                nonTextFocus.forceActiveFocus();
                compare(flagsOf(0), "g+3");
                compare(flagsOf(1), "");
                appWindow.updateUtteranceFlags([], appWindow.utterancesModel.get(0).utteranceId);
            }

            function test_asyncFlagParseGoesToRequestedUtterance() {
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                const firstId = model.get(0).utteranceId;
                testBackend.asyncParse = true;
                flagEditor.commitRawText("g3", flagEditor.target);
                compare(testBackend.parseRequests.length, 1);
                appWindow.selectUtterance(1);
                flagEditor.commitRawText("g5", flagEditor.target);
                compare(testBackend.parseRequests.length, 2);
                testBackend.flagsParsed(testBackend.parseRequests[1].id,
                                        { entries: [{ key: "g", value: 5, raw_value: "5", has_value: true }] });
                testBackend.flagsParsed(testBackend.parseRequests[0].id,
                                        { entries: [{ key: "g", value: 3, raw_value: "3", has_value: true }] });
                testBackend.asyncParse = false;
                compare(flagsOf(0), "g3");
                compare(flagsOf(1), "g5");
                appWindow.updateUtteranceFlags([], firstId);
            }

            function test_asyncFlagParseKeepsLatestEdit_data() {
                return [
                    { tag: "clear empty field", initial: "", next: "", expected: "" },
                    { tag: "clear existing flags", initial: "g2", next: "", expected: "" },
                    { tag: "reset with button", initial: "g2", next: null, expected: "" }
                ];
            }

            function test_asyncFlagParseKeepsLatestEdit(data) {
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                appWindow.selectUtterance(0);
                flagEditor.commitRawText(data.initial, flagEditor.target);
                compare(flagsOf(0), data.initial);
                testBackend.asyncParse = true;
                flagEditor.commitRawText("g3", flagEditor.target);
                compare(testBackend.parseRequests.length, 1);
                if (data.next === null)
                    flagEditor.emitEntries([], flagEditor.target);
                else
                    flagEditor.commitRawText(data.next, flagEditor.target);
                testBackend.flagsParsed(testBackend.parseRequests[0].id,
                                        { entries: [{ key: "g", value: 3, raw_value: "3", has_value: true }] });
                compare(flagsOf(0), data.expected);
            }

            function test_asyncFlagParseDoesNotCrossProjects() {
                const project = { format_version: 10, utterances: [{ text: "" }] };
                appWindow.applyLoadedProject(project, "");
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                testBackend.asyncParse = true;
                flagEditor.commitRawText("g3", flagEditor.target);
                compare(testBackend.parseRequests.length, 1);

                appWindow.applyLoadedProject(project, "");
                testBackend.flagsParsed(testBackend.parseRequests[0].id,
                                        { entries: [{ key: "g", value: 3, raw_value: "3", has_value: true }] });
                compare(flagsOf(0), "");
            }

            function test_unitFlagEditsChangeOnlyEditedKeys() {
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                const original = model.get(0).phonemeOverridesJson;
                const pitchEditor = findChild(appWindow.contentItem, "pitchEditor");
                const originalMorae = pitchEditor.morae;
                pitchEditor.morae = [{ mora: "あ", pause: false }, { mora: "い", pause: false }];
                const units = appWindow.editorUnits();
                compare(units.length, 2);
                const g = value => ({ key: "g", value: value, raw_value: String(value), has_value: true });
                const B = value => ({ key: "B", value: value, raw_value: String(value), has_value: true });
                model.setProperty(0, "phonemeOverridesJson", JSON.stringify([
                    { position: Number(units[0].position), role: "mora", flag_entries: [g(-3)] },
                    { position: Number(units[1].position), role: "mora", flag_entries: [g(7)] }
                ]));
                appWindow.updateUnitFlags([0, 1], [g(-3)], [g(-3), B(60)]);
                const values = JSON.parse(model.get(0).phonemeOverridesJson);
                compare(FlagUtils.formatEntries(values[0].flag_entries), "g-3B60");
                compare(FlagUtils.formatEntries(values[1].flag_entries), "g7B60");
                appWindow.undo();
                compare(JSON.parse(model.get(0).phonemeOverridesJson).length, 2);
                compare(FlagUtils.formatEntries(JSON.parse(model.get(0).phonemeOverridesJson)[1].flag_entries), "g7");
                model.setProperty(0, "phonemeOverridesJson", original);
                pitchEditor.morae = originalMorae;
            }

            function test_pausesHaveNoNotes() {
                appWindow.selectUtterance(0);
                const pitchEditor = findChild(appWindow.contentItem, "pitchEditor");
                const originalMorae = pitchEditor.morae;
                pitchEditor.morae = [{ mora: "あ", pause: false }, { mora: "", pause: true },
                    { mora: "い", pause: false }];
                const units = appWindow.editorUnits();
                compare(units.map(unit => unit.position), [0, 2]);
                compare(units.map(unit => unit.role), ["mora", "mora"]);
                pitchEditor.morae = originalMorae;
            }

            function test_duplicateUtteranceInsertsSameCard() {
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                model.setProperty(0, "content", "copy me");
                model.setProperty(0, "tone", "3");
                model.setProperty(0, "renderer", "classic");
                model.setProperty(0, "resampler", "moresampler/moresampler.exe");
                model.setProperty(0, "phonemeOverridesJson", JSON.stringify([
                    { position: 0, role: "mora", flag_entries: [{ key: "g", value: -3, raw_value: "-3", has_value: true }] }]));
                appWindow.updateUtteranceFlags([{ key: "g", value: -5, raw_value: "-5", has_value: true }]);
                const secondId = model.get(1).utteranceId;

                appWindow.duplicateUtterance(0);
                compare(model.count, 3);
                compare(appWindow.selectedIndex, 1);
                compare(model.get(2).utteranceId, secondId);
                const source = model.get(0);
                const copy = model.get(1);
                verify(copy.utteranceId !== source.utteranceId);
                for (const key of ["content", "tone", "renderer", "resampler", "wavtool", "flagEntriesJson",
                                   "phonemeOverridesJson", "voicebankId", "language", "method",
                                   "moraDuration", "pauseDuration", "intonation", "applyPitch"])
                    compare(copy[key], source[key], key);

                appWindow.undo();
                compare(model.count, 2);
                compare(flagsOf(0), "g-5");
                compare(model.get(1).utteranceId, secondId);
            }

            function test_imageRightClickOpensCardMenu() {
                appWindow.selectUtterance(1);
                const image = findChild(appWindow.contentItem, "cardImage0");
                verify(image !== null);
                mouseClick(image, image.width / 2, image.height / 2, Qt.RightButton);
                compare(appWindow.selectedIndex, 0);
                const card = image.parent.parent;
                const menu = card.data.find(object => object && object.objectName === "cardMenu");
                verify(menu !== undefined);
                tryCompare(menu, "opened", true);
                menu.close();
                tryCompare(menu, "opened", false);
            }

            function test_deprecatedRendererLabel() {
                const original = testBackend.renderers;
                testBackend.renderers = original.concat([
                    { id: "classic", display_name: "Classic", available: true, deprecated: true, flags: [] }
                ]);
                const options = appWindow.availableRendererOptions();
                compare(options[0].display_name, "UtauTTS WORLD");
                compare(options[1].display_name,
                        appWindow.translator.tr("main.param.deprecatedRenderer", "Classic"));
                verify(options[1].display_name !== "Classic");
                compare(testBackend.renderers[1].display_name, "Classic");
                testBackend.renderers = original;
            }

            function test_aboutFallsBackToDialogWhenNativeFails() {
                const dialogs = findChild(appWindow, "mainDialogs");
                verify(dialogs !== null);
                const about = dialogs.aboutDialog;
                testBackend.nativeAboutResult = false;
                appWindow.showAbout();
                tryCompare(about, "opened", true);
                about.close();
                tryCompare(about, "opened", false);
                testBackend.nativeAboutResult = true;
                appWindow.showAbout();
                compare(about.opened, false);
                testBackend.nativeAboutResult = false;
            }

            function test_fileMenuRunsRendererActions() {
                const fileMenu = appWindow.menuBar.menus[0];
                let rendererMenu = null;
                for (let index = 0; index < fileMenu.count; ++index) {
                    const submenu = fileMenu.menuAt(index);
                    if (submenu && submenu.objectName === "rendererMenu")
                        rendererMenu = submenu;
                }
                verify(rendererMenu !== null);
                const actions = new Map();
                for (let index = 0; index < rendererMenu.count; ++index) {
                    const item = rendererMenu.itemAt(index);
                    actions.set(item.text, item);
                }
                testBackend.openedToolDirectories = [];
                testBackend.rendererReloads = 0;
                actions.get("menu.file.openResamplersDirectory").triggered();
                actions.get("menu.file.openWavtoolsDirectory").triggered();
                compare(testBackend.openedToolDirectories, ["resamplers", "wavtools"]);
                const reload = actions.get("menu.file.reloadRenderers");
                reload.triggered();
                compare(testBackend.rendererReloads, 1);
                testBackend.busy = true;
                verify(!reload.enabled);
                testBackend.busy = false;
            }

            function test_errorsUseStatusNotice() {
                appWindow.statusNotice = "";
                testBackend.error = "render failed";
                compare(appWindow.statusNotice, "render failed");
                testBackend.error = "";
                appWindow.playbackError = "playback failed";
                compare(appWindow.statusNotice, "playback failed");
                appWindow.playbackError = "";
                appWindow.statusNotice = "";
            }

            function test_ustxExportUsesStatusNotice() {
                testBackend.ustxExportFinished(true, "exports\\sample%20.ustx");
                compare(appWindow.statusNotice, "USTX exported.\nsample%20.ustx");
                testBackend.ustxExportFinished(false, "Invalid output path");
                compare(appWindow.statusNotice, "Failed to export USTX.\nInvalid output path");
                appWindow.statusNotice = "";
            }

            function test_changingToolsKeepsFlags() {
                const flagsInput = findChild(appWindow.contentItem, "flagsInput");
                verify(flagsInput !== null);
                appWindow.selectUtterance(0);
                const model = appWindow.utterancesModel;
                const original = { renderer: model.get(0).renderer, resampler: model.get(0).resampler,
                    wavtool: model.get(0).wavtool, phonemeOverridesJson: model.get(0).phonemeOverridesJson,
                    flagEntriesJson: model.get(0).flagEntriesJson };
                const overrides = JSON.stringify([{ position: 0, role: "mora", duration_ms: 90,
                    flag_entries: [{ key: "g", value: -3, raw_value: "-3", has_value: true }] }]);
                model.setProperty(0, "phonemeOverridesJson", overrides);
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                flagEditor.commitRawText("g-5", flagEditor.target);
                for (const field of ["renderer", "resampler", "wavtool"]) {
                    appWindow.updateUtteranceField(field, "changed-" + field);
                    compare(flagsOf(0), "g-5", field);
                    compare(flagsInput.text, "g-5", field);
                    compare(model.get(0).phonemeOverridesJson, overrides, field);
                }
                for (const key in original)
                    model.setProperty(0, key, original[key]);
            }

            function test_missingToolSelectionSurvivesReload() {
                appWindow.selectUtterance(0);
                const model = appWindow.utterancesModel;
                for (const field of ["resampler", "wavtool"]) {
                    const combo = findChild(appWindow.contentItem, field + "Combo");
                    const previous = model.get(0)[field];
                    const list = field + "s";
                    const tools = testBackend[list];
                    const id = "nested/" + field + ".exe";
                    try {
                        appWindow.updateUtteranceField(field, id);
                        tryCompare(combo, "currentValue", id);
                        verify(combo.options[combo.currentIndex].missing);
                        testBackend[list] = [{id: "other", display_name: "Other"}, {id: id, display_name: "Found"}];
                        testBackend.metadataChanged();
                        tryCompare(combo, "currentText", "Found");
                        compare(model.get(0)[field], id);
                        combo.activated(0);
                        compare(model.get(0)[field], "other");
                    } finally {
                        testBackend[list] = tools;
                        appWindow.updateUtteranceField(field, previous);
                    }
                }
            }

            function test_missingRendererStaysSelectedAndSynthesizesWithDefault() {
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                const original = model.get(0).renderer;
                model.setProperty(0, "renderer", "gone");
                appWindow.selectUtterance(0);
                const options = appWindow.rendererOptionsFor("gone");
                compare(options[0].id, "gone");
                verify(options[0].missing);
                compare(appWindow.buildSynthesisRequest(model.get(0)).renderer, "");
                compare(appWindow.effectiveRenderer(""), "");
                compare(appWindow.effectiveRenderer("WORLD"), "world");
                model.setProperty(0, "renderer", original);
            }

            function test_languageChangeDropsMoraEditsAndUndoRestoresThem() {
                const model = appWindow.utterancesModel;
                const edited = {
                    language: "ja", phonemizer: "auto", method: "waveform-synthesis",
                    content: "あい", reading: "アイ",
                    moraeJson: JSON.stringify([{ mora: "あ", position: 0 }, { mora: "い", position: 1 }]),
                    pointsJson: "[100,-100]", pitchFramesJson: "[5,5,5]",
                    moraDurationsJson: "[100,120]", moraPositionsJson: "[0,100]",
                    manualPitchEdited: true, manualMoraDurationEdited: true,
                    autoPointsJson: "[1,2]", autoMoraDurationsJson: "[110,110]", autoMoraPositionsJson: "[0,110]"
                };
                for (const key in edited)
                    model.setProperty(0, key, edited[key]);
                appWindow.selectUtterance(0);
                verify(appWindow.buildSynthesisRequest(model.get(0)).manual_pitch !== undefined);

                appWindow.updateSpeechMethod("reference-matching");
                compare(model.get(0).method, "waveform-synthesis");
                appWindow.updateSpeechLanguage("en", "auto");
                const switched = model.get(0);
                compare(switched.method, "waveform-synthesis");
                for (const key of ["moraeJson", "pointsJson", "pitchFramesJson", "moraDurationsJson",
                                   "moraPositionsJson", "autoPointsJson"])
                    compare(switched[key], "[]", key);
                verify(!switched.manualPitchEdited);
                verify(!switched.manualMoraDurationEdited);
                const request = appWindow.buildSynthesisRequest(switched);
                compare(request.manual_pitch, undefined);
                compare(request.mora_durations_ms.length, 0);

                appWindow.undo();
                const restored = model.get(0);
                for (const key in edited)
                    compare(restored[key], edited[key], key);
            }

            function test_methodChangeKeepsMoraEdits() {
                const model = manualTimingUtterance("waveform-synthesis", "en");
                const method = findChild(appWindow.contentItem, "methodCombo");
                tryCompare(method, "count", 2);
                compare(method.currentValue, "waveform-synthesis");
                model.setProperty(0, "phonemeOverridesJson", '[{"position":0,"role":"mora","volume":50}]');
                appWindow.clearEditHistory();

                appWindow.updateSpeechMethod("reference-matching");
                compare(model.get(0).moraDurationsJson, "[100,200,120]");
                compare(model.get(0).phonemeOverridesJson, "[]");
                tryCompare(method, "currentValue", "reference-matching");
                appWindow.undo();
                compare(model.get(0).method, "waveform-synthesis");
                compare(JSON.parse(model.get(0).phonemeOverridesJson).length, 1);
                tryCompare(method, "currentValue", "waveform-synthesis");
                verify(!appWindow.canUndo);
            }

            function test_automaticMethodFollowsVoicebankLanguage() {
                const model = manualTimingUtterance("waveform-synthesis", "en");
                const banks = testBackend.voicebanks;
                const bankId = model.get(0).voicebankId;
                testBackend.voicebanks = [{id: "ja-bank", name: "ja", suggested_language: "ja"},
                                          {id: "en-bank", name: "en", suggested_language: "en"},
                                          {id: "en-other", name: "en 2", suggested_language: "en"}];
                appWindow.updateVoicebank("en-bank");
                compare(model.get(0).method, "waveform-synthesis");
                appWindow.updateVoicebank("ja-bank");
                compare(model.get(0).method, "reference-matching");
                appWindow.updateVoicebank("en-bank");
                compare(model.get(0).method, "waveform-synthesis");
                appWindow.updateSpeechMethod("reference-matching");
                appWindow.updateVoicebank("en-other");
                compare(model.get(0).method, "reference-matching");
                testBackend.voicebanks = banks;
                model.setProperty(0, "voicebankId", bankId);
            }

            function manualTimingUtterance(method, language) {
                const model = appWindow.utterancesModel;
                const values = {
                    language: language, phonemizer: "auto", method: method, content: "あ、い", reading: "ア、イ",
                    moraeJson: JSON.stringify([{ mora: "あ", position: 0 }, { mora: "、", position: 1, pause: true },
                                               { mora: "い", position: 2 }]),
                    moraDurationsJson: "[100,200,120]", moraPositionsJson: "[0,100,300]",
                    manualMoraDurationEdited: true, moraDuration: 120, pauseDuration: 180
                };
                for (const key in values)
                    model.setProperty(0, key, values[key]);
                appWindow.selectUtterance(0);
                return model;
            }

            function test_durationParametersScaleManualTiming() {
                const model = manualTimingUtterance("waveform-synthesis", "ja");
                const pitchEditor = findChild(appWindow.contentItem, "pitchEditor");
                appWindow.updateUtteranceField("moraDuration", 150);
                compare(JSON.parse(model.get(0).moraDurationsJson), [125, 200, 150]);
                compare(JSON.parse(model.get(0).moraPositionsJson), [0, 125, 325]);
                compare(pitchEditor.moraDurations, [125, 200, 150]);
                appWindow.updateUtteranceField("pauseDuration", 90);
                compare(JSON.parse(model.get(0).moraDurationsJson), [125, 100, 150]);
                compare(JSON.parse(model.get(0).moraPositionsJson), [0, 125, 225]);

                manualTimingUtterance("reference-matching", "en");
                appWindow.updateUtteranceField("moraDuration", 60);
                compare(JSON.parse(model.get(0).moraDurationsJson), [50, 100, 60]);
                compare(JSON.parse(model.get(0).moraPositionsJson), [0, 50, 150]);
            }

            function test_rightMenuValuesUndo() {
                const model = manualTimingUtterance("waveform-synthesis", "ja");
                const pitchEditor = findChild(appWindow.contentItem, "pitchEditor");
                model.setProperty(0, "intonation", 4);
                model.setProperty(0, "autoPointsJson", "[1,2,3]");
                model.setProperty(0, "flagEntriesJson", "[]");
                appWindow.clearEditHistory();

                appWindow.updateUtteranceField("intonation", 6);
                compare(model.get(0).autoPointsJson, "[]");
                appWindow.undo();
                compare(model.get(0).intonation, 4);
                compare(model.get(0).autoPointsJson, "[1,2,3]");
                appWindow.redo();
                compare(model.get(0).intonation, 6);

                appWindow.updateUtteranceField("moraDuration", 150);
                compare(JSON.parse(model.get(0).moraDurationsJson), [125, 200, 150]);
                appWindow.undo();
                compare(model.get(0).moraDuration, 120);
                compare(pitchEditor.defaultMoraDuration, 120);
                compare(JSON.parse(model.get(0).moraDurationsJson), [100, 200, 120]);
                compare(JSON.parse(model.get(0).moraPositionsJson), [0, 100, 300]);

                appWindow.updateUtteranceFlags([{ key: "g", value: -5, raw_value: "-5", has_value: true }]);
                compare(flagsOf(0), "g-5");
                appWindow.undo();
                compare(flagsOf(0), "");

                const tone = model.get(0).tone;
                const color = model.get(0).color;
                appWindow.groupHistoryChange("group", () => {
                    appWindow.updateUtteranceField("tone", "C5");
                    appWindow.updateUtteranceField("color", "grouped");
                });
                appWindow.undo();
                compare(model.get(0).tone, tone);
                compare(model.get(0).color, color);
                const depth = appWindow.undoStack.length;
                appWindow.groupHistoryChange("group", () => appWindow.updateUtteranceField("tone", tone));
                compare(appWindow.undoStack.length, depth);
            }

            function test_parameterEditsResynthesize() {
                manualTimingUtterance("waveform-synthesis", "ja");
                testBackend.synthesisRequests = [];
                testBackend.autoPreviewEnabled = true;
                appWindow.updateUtteranceField("resampler", "changed");
                tryVerify(() => testBackend.synthesisRequests.length === 1);
                compare(testBackend.synthesisRequests[0].resampler, "changed");
            }

            function test_panSetsEveryUnit() {
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                const original = model.get(0).phonemeOverridesJson;
                const pitchEditor = findChild(appWindow.contentItem, "pitchEditor");
                const originalMorae = pitchEditor.morae;
                pitchEditor.morae = [{ mora: "あ", pause: false }, { mora: "い", pause: false }];
                model.setProperty(0, "phonemeOverridesJson", "[]");
                const units = appWindow.editorUnits();
                compare(units.length, 2);
                const slider = findChild(appWindow.contentItem, "panSlider");
                const input = findChild(appWindow.contentItem, "panInput");
                compare(input.displayText, "C");

                appWindow.updateAllUnitPan(units, -30);
                compare(JSON.parse(model.get(0).phonemeOverridesJson).map(value => value.pan), [-30, -30]);
                tryCompare(slider, "value", -30);
                compare(input.displayText, "L30");
                compare(input.valueFromText("r45"), 45);
                verify(input.validator.regularExpression.test("L30"));
                verify(!input.validator.regularExpression.test("L"));
                verify(!input.validator.regularExpression.test(""));

                appWindow.resetAllUnitPan();
                compare(model.get(0).phonemeOverridesJson, "[]");
                tryCompare(slider, "value", 0);
                model.setProperty(0, "phonemeOverridesJson", original);
                pitchEditor.morae = originalMorae;
            }

            function test_automaticFramePitchSetsTheEditorStep() {
                const model = appWindow.utterancesModel;
                const editor = findChild(appWindow.contentItem, "phonemeEditor");
                verify(editor !== null);
                model.setProperty(0, "pitchFramesJson", "[0,0,30,30]");
                model.setProperty(0, "autoFrameMs", 10);
                appWindow.selectUtterance(0);
                compare(editor.frameMs, 10);

                appWindow.applyAutomaticFramePitch(0, [1, 2, 3, 4, 5, 6, 7, 8], 5);
                compare(editor.frameMs, 5);
                compare(model.get(0).autoFrameMs, 5);
                compare(editor.autoFrames, [1, 2, 3, 4, 5, 6, 7, 8]);
                compare(JSON.parse(model.get(0).pitchFramesJson), [0, 0, 0, 30, 30, 30, 30]);
                compare(editor.manualFrames, [0, 0, 0, 30, 30, 30, 30]);

                appWindow.clearAutomaticArrays(0);
                compare(editor.autoFrames, []);
            }

            function cleanupTestCase() {
                testBackend.busy = false;
                appWindow.playbackQueueActive = false;
                appWindow.projectDirty = false;
                appWindow.closeBypass = true;
                appWindow.close();
            }
        }
    }
}
