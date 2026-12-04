import QtQuick
import QtTest
import UtauTTS 1.0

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

            function test_rendererAndFlagsControlsSyncWithUtterance() {
                const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                const flagsInput = findChild(appWindow.contentItem, "flagsInput");
                const rendererCombo = findChild(appWindow.contentItem, "rendererCombo");
                verify(flagEditor !== null);
                verify(flagsInput !== null);
                verify(rendererCombo !== null);

                appWindow.selectUtterance(0);
                flagEditor.commitRawText("g-5Mt+20");
                compare(appWindow.utterancesModel.get(0).flags, "g-5Mt+20");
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
                compare(appWindow.utterancesModel.get(0).flags, "g-5");
                compare(JSON.parse(appWindow.utterancesModel.get(0).flagsJson)[0].value, -5);
                nonTextFocus.forceActiveFocus();
                compare(input.text, "g-5");
                appWindow.updateUtteranceFlags([]);
            }

            function test_duplicateUtteranceInsertsSameCard() {
                const model = appWindow.utterancesModel;
                appWindow.selectUtterance(0);
                model.setProperty(0, "content", "copy me");
                model.setProperty(0, "tone", "3");
                model.setProperty(0, "renderer", "classic");
                model.setProperty(0, "resampler", "moresampler/moresampler.exe");
                model.setProperty(0, "phonemeOverridesJson", JSON.stringify([{ unit_index: 0, flags: "g-3" }]));
                appWindow.updateUtteranceFlags([{ key: "g", value: -5, raw_value: "-5", has_value: true }]);
                const secondId = model.get(1).utteranceId;

                appWindow.duplicateUtterance(0);
                compare(model.count, 3);
                compare(appWindow.selectedIndex, 1);
                compare(model.get(2).utteranceId, secondId);
                const source = model.get(0);
                const copy = model.get(1);
                verify(copy.utteranceId !== source.utteranceId);
                for (const key of ["content", "tone", "renderer", "resampler", "wavtool", "flags", "flagsJson",
                                   "phonemeOverridesJson", "voicebankId", "language", "method",
                                   "moraDuration", "pauseDuration", "intonation", "applyPitch"])
                    compare(copy[key], source[key], key);

                appWindow.undo();
                compare(model.count, 2);
                compare(model.get(0).flags, "g-5");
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

            function test_changingToolsClearsFlags() {
                const flagsInput = findChild(appWindow.contentItem, "flagsInput");
                verify(flagsInput !== null);
                appWindow.selectUtterance(0);
                const model = appWindow.utterancesModel;
                const original = { renderer: model.get(0).renderer, resampler: model.get(0).resampler,
                    wavtool: model.get(0).wavtool, phonemeOverridesJson: model.get(0).phonemeOverridesJson };
                model.setProperty(0, "phonemeOverridesJson", JSON.stringify([
                    { unit_index: 0, flags: "g-3", duration_ms: 90 },
                    { unit_index: 1, flags: "Mt+5" }
                ]));
                for (const field of ["renderer", "resampler", "wavtool"]) {
                    const flagEditor = findChild(appWindow.contentItem, "flagLayerEditor");
                    flagEditor.commitRawText("g-5");
                    compare(model.get(0).flags, "g-5");
                    appWindow.updateUtteranceField(field, field === "wavtool" ? "simple" : "changed-" + field);
                    compare(model.get(0).flags, "", field);
                    compare(model.get(0).flagsJson, "[]", field);
                    compare(flagsInput.text, "", field);
                }
                compare(JSON.parse(model.get(0).phonemeOverridesJson),
                        [{ unit_index: 0, duration_ms: 90 }]);
                for (const key in original)
                    model.setProperty(0, key, original[key]);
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
