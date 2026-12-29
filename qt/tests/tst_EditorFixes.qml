import QtQuick
import QtTest
import UtauTTS 1.0
import "../qml/SettingsIO.js" as SettingsIO

Item {
    id: root
    width: 1200
    height: 850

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
            name: "EditorFixes"
            when: windowShown

            function defaultLanguages() {
                return [
                    { id: "ja", phonemizers: ["ja-kana"] },
                    { id: "en", phonemizers: ["en-arpasing", "en-delta", "en-vccv", "en-cv"] },
                    { id: "zh", phonemizers: ["zh-cvvc"] },
                    { id: "es", phonemizers: ["es-syllable"] },
                    { id: "pt", phonemizers: ["pt-syllable"] }
                ];
            }

            function initTestCase() {
                tryCompare(appWindow, "active", true);
                waitForRendering(appWindow.contentItem);
            }

            function init() {
                testBackend.busy = false;
                testBackend.autoPreviewEnabled = false;
                testBackend.asyncParse = false;
                testBackend.parseRequests = [];
                testBackend.voicebanks = [];
                testBackend.models = [];
                testBackend.languages = defaultLanguages();
                testBackend.defaultVoicebankId = "";
                testBackend.defaultModelId = "none";
                testBackend.removeUtteranceShortcut = "Delete";
                appWindow.batchExportActive = false;
                appWindow.playbackQueueActive = false;
                appWindow.clearPlayback();
                appWindow.clearSynthesisView();
                appWindow.pendingProsodyPreviewIndex = -1;
                appWindow.pendingProsodyInFlight = false;
                appWindow.pendingProsodyUtteranceId = "";
                appWindow.pendingProsodyRevision = -1;
                appWindow.utterancesModel.clear();
                appWindow.selectedIndex = 0;
                appWindow.nextUtteranceId = 1;
                appWindow.projectDirty = false;
                appWindow.metadataInitialized = false;
                appWindow.clearEditHistory();
                appWindow.selfTestContext.textAnalysisTimer.stop();
                appWindow.selfTestContext.analyzeTimer.stop();
                nonTextFocus.forceActiveFocus();
                appWindow.requestActivate();
                tryCompare(appWindow, "active", true);
                waitForRendering(appWindow.contentItem);
                wait(1);
            }

            function cleanup() {
                appWindow.selfTestContext.textAnalysisTimer.stop();
                appWindow.selfTestContext.analyzeTimer.stop();
                appWindow.pendingProsodyPreviewIndex = -1;
                appWindow.clearPlayback();
            }

            function cleanupTestCase() {
                appWindow.closeBypass = true;
                appWindow.close();
            }

            function setFields(index, values) {
                const model = appWindow.utterancesModel;
                for (const key in values)
                    model.setProperty(index, key, values[key]);
            }

            function moraeJson(symbols) {
                return JSON.stringify(symbols.map(symbol => ({ mora: symbol, pause: false })));
            }

            function test_reanalysisKeepsEditsForUnchangedReading() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                const edited = {
                    content: "abc",
                    language: "ja",
                    phonemizer: "auto",
                    reading: "abc",
                    moraeJson: moraeJson(["a", "b", "c"]),
                    pointsJson: "[10,-20,30]",
                    pitchFramesJson: "[1,2,3]",
                    moraDurationsJson: "[100,110,120]",
                    moraPositionsJson: "[0,100,210]",
                    autoPointsJson: "[5,6,7]",
                    autoPitchFramesJson: "[7,8]",
                    autoMoraDurationsJson: "[105,115,125]",
                    autoMoraPositionsJson: "[0,105,220]",
                    phonemeOverridesJson: '[{"position":0,"role":"mora","resampler_volume":80}]',
                    manualPitchEdited: true,
                    manualMoraDurationEdited: true
                };
                setFields(0, edited);
                appWindow.selectUtterance(0);

                appWindow.reanalyzeAll();
                for (const key in edited)
                    compare(model.get(0)[key], edited[key], "reanalyze " + key);

                compare(appWindow.applyPronunciation(0, edited.reading, JSON.parse(edited.moraeJson)), false);
                for (const key in edited)
                    compare(model.get(0)[key], edited[key], "unchanged " + key);

                const changedMorae = [{ mora: "x", pause: false }, { mora: "y", pause: false }];
                compare(appWindow.applyPronunciation(0, "xy", changedMorae), true);
                compare(model.get(0).reading, "xy");
                compare(model.get(0).moraeJson, JSON.stringify(changedMorae));
                compare(model.get(0).pointsJson, "[0,0]", "changed pointsJson");
                compare(model.get(0).moraDurationsJson, "[0,0]", "changed moraDurationsJson");
                compare(appWindow.editContext.editorContent.pitchEditor.points.length, changedMorae.length);
                for (const key of ["pitchFramesJson", "moraPositionsJson",
                                   "autoPointsJson", "autoPitchFramesJson", "autoMoraDurationsJson",
                                   "autoMoraPositionsJson", "phonemeOverridesJson"])
                    compare(model.get(0)[key], "[]", "changed " + key);
                verify(!model.get(0).manualPitchEdited);
                verify(!model.get(0).manualMoraDurationEdited);
            }

            function test_undoRestoresAutomaticProsodyAndCancelAnalysis() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                const original = {
                    content: "old",
                    reading: "old-reading",
                    moraeJson: moraeJson(["o", "l", "d"]),
                    autoPointsJson: "[1,2,3]",
                    autoPitchFramesJson: "[4,5]",
                    autoFrameMs: 20,
                    autoMoraDurationsJson: "[10,20,30]",
                    autoMoraPositionsJson: "[0,10,30]"
                };
                setFields(0, original);
                appWindow.selectUtterance(0);
                appWindow.resetHistory(false);

                appWindow.updateUtteranceText(0, "new");
                verify(appWindow.selfTestContext.textAnalysisTimer.running);
                model.setProperty(0, "reading", "new-reading");
                model.setProperty(0, "moraeJson", moraeJson(["n", "e", "w"]));
                model.setProperty(0, "autoPointsJson", "[9,9,9]");
                model.setProperty(0, "autoPitchFramesJson", "[8,8]");
                model.setProperty(0, "autoFrameMs", 5);
                model.setProperty(0, "autoMoraDurationsJson", "[90,90,90]");
                model.setProperty(0, "autoMoraPositionsJson", "[0,90,180]");

                appWindow.undo();
                compare(model.get(0).content, original.content);
                for (const key of ["reading", "moraeJson", "autoPointsJson", "autoPitchFramesJson",
                                   "autoFrameMs", "autoMoraDurationsJson", "autoMoraPositionsJson"])
                    compare(model.get(0)[key], original[key], "undo " + key);
                verify(!appWindow.selfTestContext.textAnalysisTimer.running);

                appWindow.redo();
                compare(model.get(0).content, "new");
                compare(model.get(0).reading, "new-reading");
                compare(model.get(0).autoPointsJson, "[9,9,9]");
                compare(model.get(0).autoPitchFramesJson, "[8,8]");
                compare(model.get(0).autoFrameMs, 5);
                compare(model.get(0).autoMoraDurationsJson, "[90,90,90]");
                compare(model.get(0).autoMoraPositionsJson, "[0,90,180]");
            }

            function test_staleAnalysisAfterUndoIsIgnored() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, {
                    content: "hello", language: "ja", phonemizer: "auto",
                    reading: "ハロー", moraeJson: moraeJson(["ハ", "ロ", "ー"])
                });
                appWindow.selectUtterance(0);
                appWindow.resetHistory(false);
                appWindow.updateSpeechLanguage("en", "auto");
                testBackend.analysisRequestId = model.get(0).utteranceId;
                testBackend.analysisRequest = {
                    text: "hello", language: "en", phonemizer: "auto", voicebank_id: model.get(0).voicebankId
                };
                testBackend.analysisJson = JSON.stringify({
                    reading: "HH AH0 L OW1", morae: [{ mora: "hh", pause: false }]
                });

                appWindow.undo();
                testBackend.analysisChanged();
                compare(model.get(0).reading, "ハロー");

                appWindow.redo();
                testBackend.analysisChanged();
                compare(model.get(0).reading, "HH AH0 L OW1");
            }

            function test_languageChangeWhileBusyIsAnalyzedAfterwards() {
                appWindow.addUtterance(false);
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, { content: "hello", language: "ja", reading: "ハロー" });
                setFields(1, { content: "world", language: "ja", reading: "ワールド" });
                appWindow.selectUtterance(0);
                testBackend.analyzedIds = [];
                testBackend.busy = true;
                appWindow.updateSpeechLanguage("en", "auto");
                compare(model.get(0).reading, "");
                compare(testBackend.analyzedIds.length, 0);
                testBackend.busy = false;
                tryVerify(() => testBackend.analyzedIds.length === 1);
                compare(testBackend.analyzedIds[0], model.get(0).utteranceId);
                testBackend.busy = true;
                testBackend.busy = false;
                wait(20);
                compare(testBackend.analyzedIds.length, 1);
            }

            function test_settingAndVoicebankChangesInvalidateAudio() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, {
                    content: "a", reading: "ア", moraeJson: moraeJson(["ア"]), autoPointsJson: "[5]", modelId: "none"
                });
                appWindow.selectUtterance(0);
                appWindow.metadataInitialized = true;
                appWindow.projectDirty = false;
                const changes = [
                    () => testBackend.setSynthesisSetting("boundary_tone", false),
                    () => testBackend.metadataChanged()
                ];
                for (const change of changes) {
                    const revision = model.get(0).revision;
                    appWindow.audioUtteranceId = model.get(0).utteranceId;
                    appWindow.audioRevision = revision;
                    change();
                    tryVerify(() => model.get(0).revision > revision);
                    compare(appWindow.audioUtteranceId, "");
                    verify(!appWindow.projectDirty);
                }
                compare(model.get(0).autoPointsJson, "[]");
                compare(model.get(0).reading, "ア");
            }

            function test_audioFileNameFitsFileSystem() {
                const item = { voicebankId: "", utteranceId: "1", content: "あ".repeat(300) + "😀" };
                const name = appWindow.audioFileName(item);
                verify(name.endsWith("あ.wav"));
                verify(name.length <= 204);
                verify(appWindow.audioFileName({ voicebankId: "", utteranceId: "1", content: "短い文。" })
                       .endsWith("_短い文。.wav"));
            }

            function test_modelChangeKeepsPhonemeOverrides() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                const overrides = '[{"position":0,"role":"mora","resampler_volume":70}]';
                testBackend.models = [{ id: "ja-model", display_name: "JA", language: "ja" }];
                setFields(0, {
                    language: "ja",
                    modelId: "none",
                    phonemeOverridesJson: overrides,
                    autoPointsJson: "[1]",
                    autoMoraDurationsJson: "[100]",
                    autoMoraPositionsJson: "[0]"
                });
                appWindow.selectUtterance(0);
                appWindow.updateUtteranceField("modelId", "ja-model");
                compare(model.get(0).modelId, "ja-model");
                compare(model.get(0).phonemeOverridesJson, overrides);
                compare(model.get(0).autoPointsJson, "[]");
                compare(model.get(0).autoMoraDurationsJson, "[]");
                compare(model.get(0).autoMoraPositionsJson, "[]");
            }

            function test_moveUtteranceUndoRedo() {
                appWindow.addUtterance(false);
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                model.setProperty(0, "content", "first");
                model.setProperty(1, "content", "second");
                appWindow.selectUtterance(1);
                appWindow.resetHistory(false);

                appWindow.moveUtterance(-1);
                compare(model.get(0).content, "second");
                compare(model.get(1).content, "first");
                compare(appWindow.selectedIndex, 0);

                appWindow.undo();
                compare(model.get(0).content, "first");
                compare(model.get(1).content, "second");

                appWindow.redo();
                compare(model.get(0).content, "second");
                compare(model.get(1).content, "first");
            }

            function test_reselectingSameLanguageAndVoicebankKeepsEdits() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                const overrides = '[{"position":0,"role":"mora","pan":-20}]';
                testBackend.models = [{ id: "ja-model", display_name: "JA", language: "ja" }];
                testBackend.voicebanks = [{ id: "ja-bank", name: "JA", suggested_language: "ja" }];
                setFields(0, {
                    content: "a",
                    language: "ja",
                    phonemizer: "ja-kana",
                    modelId: "ja-model",
                    phonemeOverridesJson: overrides
                });
                appWindow.selectUtterance(0);

                appWindow.updateSpeechLanguage("ja", "auto");
                compare(model.get(0).language, "ja");
                compare(model.get(0).phonemizer, "ja-kana");
                compare(model.get(0).modelId, "ja-model");
                compare(model.get(0).phonemeOverridesJson, overrides);

                model.setProperty(0, "content", "");
                appWindow.updateVoicebank("ja-bank");
                compare(model.get(0).voicebankId, "ja-bank");
                compare(model.get(0).language, "ja");
                compare(model.get(0).phonemizer, "ja-kana");
                compare(model.get(0).modelId, "ja-model");
                compare(model.get(0).phonemeOverridesJson, overrides);
            }

            function test_modelLanguageNormalization() {
                testBackend.models = [
                    { id: "ja-empty", display_name: "empty", language: "" },
                    { id: "ja-locale", display_name: "ja locale", language: " JA-jp " },
                    { id: "en-us", display_name: "en us", language: "EN-us" },
                    { id: "en-other", display_name: "en other", language: "en_US" }
                ];
                compare(appWindow.modelsForLanguage("ja").map(model => model.id),
                        ["ja-empty", "ja-locale"]);
                compare(appWindow.modelsForLanguage("EN").map(model => model.id),
                        ["en-us", "en-other"]);
                compare(appWindow.modelOptions("ja").map(option => option.available),
                        [true, true, true, false, false]);
                compare(appWindow.modelOptions("en").map(option => option.available),
                        [true, false, false, true, true]);
                compare(SettingsIO.defaultModels(testBackend).map(model => model.id),
                        ["ja-empty", "ja-locale"]);

                testBackend.defaultModelId = "ja-locale";
                compare(appWindow.normalizeModelId("en-us", "en"), "en-us");
                compare(appWindow.normalizeModelId("ja-empty", "ja"), "ja-empty");
                compare(appWindow.normalizeModelId("en-us", "ja"),
                        appWindow.defaultModelIdForLanguage("ja"));
                compare(appWindow.normalizeModelId("", "ja"), "none");
                compare(appWindow.normalizeModelId("none", "ja"), "none");
            }

            function test_projectLoadAndCardAddValidateEnvironment() {
                testBackend.models = [
                    { id: "ja-1", display_name: "JA", language: "ja" },
                    { id: "en-1", display_name: "EN", language: "en" }
                ];
                testBackend.defaultModelId = "";
                const project = {
                    format_version: 10,
                    selected_index: 0,
                    utterances: [{
                        text: "hello",
                        language: "en",
                        method: "reference-matching",
                        model_id: "ja-1",
                        voicebank_id: ""
                    }]
                };
                appWindow.applyLoadedProject(project, "");
                const model = appWindow.utterancesModel;
                compare(model.count, 1);
                compare(model.get(0).language, "en");
                compare(appWindow.buildSynthesisRequest(model.get(0)).method, undefined);
                compare(model.get(0).modelId, "en-1");

                model.setProperty(0, "modelId", "ja-1");
                appWindow.assignDefaultSynthesisSettings(true);
                compare(model.get(0).modelId, "en-1");

                testBackend.voicebanks = [
                    { id: "en-bank", name: "EN", suggested_language: "en-US" }
                ];
                appWindow.metadataInitialized = true;
                model.clear();
                appWindow.selectedIndex = 0;
                appWindow.addUtterance(false);
                compare(model.get(0).language, "en");
                compare(model.get(0).modelId, "en-1");
            }

            function test_speechComboSkipsDisabledWithHomeEndAndPopup() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                testBackend.models = [
                    { id: "ja1", display_name: "Japanese", language: "ja" },
                    { id: "en1", display_name: "English 1", language: "en" },
                    { id: "en2", display_name: "English 2", language: "en" }
                ];
                setFields(0, {
                    language: "en",
                    phonemizer: "auto",
                    modelId: "none"
                });
                appWindow.selectUtterance(0);
                const combo = findChild(appWindow.contentItem, "intonationModelCombo");
                verify(combo !== null);
                tryCompare(combo, "currentValue", "none");
                combo.forceActiveFocus();
                tryCompare(combo, "activeFocus", true);

                keyClick(Qt.Key_End);
                compare(combo.currentValue, "en2");
                compare(model.get(0).modelId, "en2");
                keyClick(Qt.Key_Home);
                compare(combo.currentValue, "none");
                compare(model.get(0).modelId, "none");
                keyClick(Qt.Key_Down);
                compare(combo.currentValue, "en1");
                compare(model.get(0).modelId, "en1");
                keyClick(Qt.Key_Up);
                compare(combo.currentValue, "none");
                compare(model.get(0).modelId, "none");

                combo.popup.open();
                tryCompare(combo.popup, "visible", true);
                keyClick(Qt.Key_End);
                compare(combo.highlightedIndex, 3);
                keyClick(Qt.Key_Home);
                compare(combo.highlightedIndex, 0);
                keyClick(Qt.Key_Down);
                compare(combo.highlightedIndex, 1);
                keyClick(Qt.Key_Return);
                tryCompare(combo.popup, "visible", false);
                compare(combo.currentIndex, 0);
                compare(combo.currentValue, "none");
                compare(model.get(0).modelId, "none");

                combo.popup.open();
                tryCompare(combo.popup, "visible", true);
                keyClick(Qt.Key_Down);
                keyClick(Qt.Key_Down);
                compare(combo.highlightedIndex, 2);
                keyClick(Qt.Key_Return);
                tryCompare(combo.popup, "visible", false);
                compare(combo.currentIndex, 2);
                compare(combo.currentValue, "en1");
                compare(model.get(0).modelId, "en1");

                combo.activated(1);
                compare(combo.currentIndex, 2);
                compare(combo.currentValue, "en1");
                compare(model.get(0).modelId, "en1");
            }

            function test_zeroUtterancesSyncsAndDisablesParameters() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, {
                    language: "en",
                    phonemizer: "auto"
                });
                appWindow.selectUtterance(0);
                const languageCombo = findChild(appWindow.contentItem, "speechLanguageCombo");
                const modelCombo = findChild(appWindow.contentItem, "intonationModelCombo");
                verify(languageCombo !== null && modelCombo !== null);
                wait(1);
                compare(languageCombo.currentValue, "en");

                nonTextFocus.forceActiveFocus();
                appWindow.removeUtterance();
                wait(1);
                compare(model.count, 0);
                compare(languageCombo.currentIndex, -1);
                compare(modelCombo.currentIndex, -1);
                verify(!languageCombo.enabled);
                verify(!modelCombo.enabled);
            }
        }
    }
}
