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
                    { id: "ja", methods: ["waveform-synthesis"], phonemizers: ["ja-kana"] },
                    { id: "en", methods: ["waveform-synthesis", "reference-matching"],
                      phonemizers: ["en-arpasing", "en-delta", "en-vccv", "en-cv"] },
                    { id: "zh", methods: ["reference-matching"], phonemizers: ["zh-cvvc"] },
                    { id: "es", methods: ["reference-matching"], phonemizers: ["es-syllable"] },
                    { id: "pt", methods: ["reference-matching"], phonemizers: ["pt-syllable"] }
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
                testBackend.referenceProviders = [
                    { id: "kokoro-en", language: "en", display_name: "Kokoro-82M" }
                ];
                testBackend.referenceIndexes = [];
                testBackend.referenceIndexJobs = [];
                testBackend.referenceIndexBuilding = false;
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
                    method: "waveform-synthesis",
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

            function test_modelChangeKeepsPhonemeOverrides() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                const overrides = '[{"position":0,"role":"mora","resampler_volume":70}]';
                testBackend.models = [{ id: "ja-model", display_name: "JA", language: "ja" }];
                setFields(0, {
                    language: "ja",
                    method: "waveform-synthesis",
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
                    method: "waveform-synthesis",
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

            function test_sameLanguageMethodChangeKeepsModel() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                testBackend.models = [{ id: "en-model", display_name: "EN", language: "en" }];
                setFields(0, {
                    language: "en",
                    phonemizer: "auto",
                    method: "waveform-synthesis",
                    modelId: "en-model"
                });
                appWindow.selectUtterance(0);
                appWindow.updateSpeechMethod("reference-matching");
                compare(model.get(0).method, "reference-matching");
                compare(model.get(0).modelId, "en-model");
            }

            function test_methodFallbackPrefersVoicebankLanguage() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                testBackend.voicebanks = [
                    { id: "en-bank", name: "EN", suggested_language: "en" },
                    { id: "zh-bank", name: "ZH", suggested_language: "zh" }
                ];
                setFields(0, {
                    language: "es",
                    phonemizer: "auto",
                    method: "reference-matching",
                    voicebankId: "en-bank"
                });
                appWindow.selectUtterance(0);
                appWindow.updateSpeechMethod("waveform-synthesis");
                compare(model.get(0).language, "en");
                compare(model.get(0).method, "waveform-synthesis");

                setFields(0, {
                    language: "es",
                    phonemizer: "auto",
                    method: "reference-matching",
                    voicebankId: "zh-bank"
                });
                appWindow.selectUtterance(0);
                appWindow.updateSpeechMethod("waveform-synthesis");
                compare(model.get(0).language, "ja");
                compare(model.get(0).method, "waveform-synthesis");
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
                testBackend.referenceProviders = [];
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
                compare(model.get(0).method, "waveform-synthesis");
                compare(model.get(0).modelId, "en-1");

                model.setProperty(0, "method", "reference-matching");
                model.setProperty(0, "modelId", "ja-1");
                appWindow.assignDefaultSynthesisSettings(true);
                compare(model.get(0).method, "waveform-synthesis");
                compare(model.get(0).modelId, "en-1");

                testBackend.voicebanks = [
                    { id: "en-bank", name: "EN", suggested_language: "en-US" }
                ];
                appWindow.metadataInitialized = true;
                model.clear();
                appWindow.selectedIndex = 0;
                appWindow.addUtterance(false);
                compare(model.get(0).language, "en");
                compare(model.get(0).method, "waveform-synthesis");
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
                    method: "waveform-synthesis",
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
                    phonemizer: "auto",
                    method: "waveform-synthesis"
                });
                appWindow.selectUtterance(0);
                const languageCombo = findChild(appWindow.contentItem, "speechLanguageCombo");
                const methodCombo = findChild(appWindow.contentItem, "methodCombo");
                const modelCombo = findChild(appWindow.contentItem, "intonationModelCombo");
                verify(languageCombo !== null && methodCombo !== null && modelCombo !== null);
                wait(1);
                compare(languageCombo.currentValue, "en");

                nonTextFocus.forceActiveFocus();
                appWindow.removeUtterance();
                wait(1);
                compare(model.count, 0);
                compare(languageCombo.currentIndex, -1);
                compare(methodCombo.currentIndex, -1);
                compare(modelCombo.currentIndex, -1);
                verify(!languageCombo.enabled);
                verify(!methodCombo.enabled);
                verify(!modelCombo.enabled);
            }

            function test_localeTaggedVoicebankNormalizesSuggestedLanguage() {
                testBackend.voicebanks = [
                    { id: "en-us-bank", name: "EN-US", suggested_language: "en-US", suggested_phonemizer: "en-arpasing" }
                ];
                compare(appWindow.defaultMethod("en", "en-us-bank"), "waveform-synthesis");
                compare(appWindow.resolvedPhonemizer("en", "auto", "en-us-bank"), "en-arpasing");
            }

            function test_phonemizerChangeClearsManualMoraEdits() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, {
                    content: "hello",
                    language: "en",
                    phonemizer: "en-arpasing",
                    reading: "HH AH0 L OW1",
                    moraeJson: JSON.stringify([{ text: "hh", vowel: "ah" }]),
                    pointsJson: "[50]",
                    pitchFramesJson: "[10, 20]",
                    moraDurationsJson: "[180]",
                    moraPositionsJson: "[0]",
                    manualPitchEdited: true,
                    manualMoraDurationEdited: true
                });
                appWindow.selectUtterance(0);
                appWindow.updateUtteranceField("phonemizer", "en-delta");
                compare(model.get(0).pointsJson, "[]");
                compare(model.get(0).pitchFramesJson, "[]");
                compare(model.get(0).moraDurationsJson, "[]");
                compare(model.get(0).moraPositionsJson, "[]");
                compare(model.get(0).manualPitchEdited, false);
                compare(model.get(0).manualMoraDurationEdited, false);
            }

            function test_staleAnalysisAfterUndoIsIgnored() {
                appWindow.addUtterance(false);
                const model = appWindow.utterancesModel;
                setFields(0, {
                    content: "hello",
                    language: "ja",
                    phonemizer: "auto",
                    method: "waveform-synthesis",
                    reading: "はろー",
                    moraeJson: JSON.stringify([{ text: "は", vowel: "a" }])
                });
                appWindow.selectUtterance(0);
                const id = model.get(0).utteranceId;
                appWindow.updateSpeechLanguage("en", "auto");
                appWindow.undoHistory();
                compare(model.get(0).language, "ja");
                compare(model.get(0).reading, "はろー");

                testBackend.analysisRequestId = id;
                testBackend.analysisSourceText = "hello";
                testBackend.analysisJson = JSON.stringify({
                    reading: "HH AH0 L OW1",
                    morae: [{ text: "hh", vowel: "ah" }]
                });
                testBackend.analysisChanged();
                compare(model.get(0).reading, "はろー");
            }
        }
    }
}
