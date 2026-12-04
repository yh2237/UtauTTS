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
                testBackend.asyncParse = false;
                testBackend.parseRequests = [];
                testBackend.removeUtteranceShortcut = "Delete";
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

            function test_deleteText_data() {
                return [
                    {
                        tag: "start",
                        text: "abcd",
                        cursor: 0,
                        expected: "bcd"
                    },
                    {
                        tag: "middle",
                        text: "abcd",
                        cursor: 2,
                        expected: "abd"
                    },
                    {
                        tag: "end",
                        text: "abcd",
                        cursor: 4,
                        expected: "abcd"
                    },
                    {
                        tag: "selection",
                        text: "abcd",
                        cursor: 0,
                        selectionStart: 1,
                        selectionEnd: 3,
                        expected: "ad"
                    },
                    {
                        tag: "all",
                        text: "abcd",
                        cursor: 0,
                        selectionStart: 0,
                        selectionEnd: 4,
                        expected: ""
                    },
                    {
                        tag: "lastCharacter",
                        text: "a",
                        cursor: 0,
                        expected: ""
                    },
                    {
                        tag: "space",
                        text: " ",
                        cursor: 0,
                        expected: ""
                    }
                ];
            }

            function test_deleteText(data) {
                const editor = editorWithText(data.text, data.cursor);
                if (data.selectionStart !== undefined)
                    editor.select(data.selectionStart, data.selectionEnd);
                const utteranceId = appWindow.current().utteranceId;
                keyClick(Qt.Key_Delete);
                compare(editor.text, data.expected);
                compare(appWindow.utterancesModel.get(0).content, data.expected);
                compare(appWindow.utterancesModel.count, 2);
                compare(appWindow.current().utteranceId, utteranceId);
            }

            function test_emptyDeleteRemovesUtterance() {
                editorWithText("", 0);
                const nextId = appWindow.utterancesModel.get(1).utteranceId;
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 1);
                compare(appWindow.current().utteranceId, nextId);
            }

            function test_deleteLastCharacterBeforeUtterance() {
                const editor = editorWithText("a", 0);
                keyClick(Qt.Key_Delete);
                compare(editor.text, "");
                compare(appWindow.utterancesModel.count, 2);
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 1);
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
                keyClick(Qt.Key_D, Qt.ControlModifier | Qt.ShiftModifier);
                compare(appWindow.utterancesModel.count, 1);
            }

            function test_changedShortcutOutsideText() {
                testBackend.removeUtteranceShortcut = "Ctrl+Shift+D";
                editorWithText("abc", 0);
                nonTextFocus.forceActiveFocus();
                compare(appWindow.focusedUtteranceText(), null);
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

            function test_emptyDeleteDuringBatchExport() {
                editorWithText("", 0);
                appWindow.batchExportActive = true;
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 2);
            }

            function test_emptyDeleteWhileBusy() {
                editorWithText("", 0);
                testBackend.busy = true;
                keyClick(Qt.Key_Delete);
                compare(appWindow.utterancesModel.count, 2);
            }

            function test_textDeleteWhileBusy() {
                const editor = editorWithText("abc", 0);
                testBackend.busy = true;
                keyClick(Qt.Key_Delete);
                compare(editor.text, "bc");
                compare(appWindow.utterancesModel.count, 2);
            }

            function test_emptyDeleteDuringPlaybackQueue() {
                editorWithText("", 0);
                appWindow.playbackQueueActive = true;
                keyClick(Qt.Key_Delete);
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

            function test_fileMenuHasRendererMenuBelowVoicebanks() {
                const fileMenu = appWindow.menuBar.menus[0];
                let voicebankIndex = -1;
                for (let index = 0; index < fileMenu.count; ++index) {
                    const submenu = fileMenu.menuAt(index);
                    if (submenu && submenu.title === "menu.file.voicebanks")
                        voicebankIndex = index;
                }
                verify(voicebankIndex >= 0);
                const rendererMenu = fileMenu.menuAt(voicebankIndex + 1);
                verify(rendererMenu !== null);
                compare(rendererMenu.objectName, "rendererMenu");
                compare(rendererMenu.title, "menu.file.renderers");
                const texts = [];
                for (let index = 0; index < rendererMenu.count; ++index) {
                    const item = rendererMenu.itemAt(index);
                    if (item.text !== undefined)
                        texts.push(item.text);
                }
                compare(texts, ["menu.file.openResamplersDirectory", "menu.file.openWavtoolsDirectory",
                                "menu.file.reloadRenderers"]);

                testBackend.openedToolDirectories = [];
                testBackend.rendererReloads = 0;
                rendererMenu.itemAt(0).triggered();
                rendererMenu.itemAt(1).triggered();
                compare(testBackend.openedToolDirectories, ["resamplers", "wavtools"]);
                rendererMenu.itemAt(3).triggered();
                compare(testBackend.rendererReloads, 1);
                testBackend.busy = true;
                verify(!rendererMenu.itemAt(3).enabled);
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
                testBackend.ustxExportFinished(true, "C:\\exports\\sample%20.ustx");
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
