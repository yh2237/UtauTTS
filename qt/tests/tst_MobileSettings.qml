import QtQuick
import QtTest
import UtauTTS 1.0
import UtauTTS.Platform 1.0

Item {
    id: root
    width: 390
    height: 844

    TestBackend {
        id: testBackend
    }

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
        width: 390
        height: 844
    }

    SettingsDraft {
        id: pending
        backend: testBackend
        translator: appWindow.translator
        audioOutputDevices: [{id: "speaker", description: "Speaker"}]
    }
    SettingValue {
        id: strength
        draft: pending
        definition: ({id: "intonation_strength", type: "number", min: 0, max: 8, step: 0.01, default: 4})
    }

    TestCase {
        id: testCase
        name: "MobileSettings"
        when: windowShown

        function initTestCase() {
            appWindow.utterancesModel.clear();
            appWindow.selectedIndex = 0;
            appWindow.addUtterance(false);
            testBackend.voicebanks = [{id: "rei", name: "足立レイ"}];
            testBackend.models = [{id: "ja-model", display_name: "ja", language: "ja"}];
            testBackend.settingDefinitions = [
                {id: "mora_duration_ms", type: "integer", group: "timing", default: 120,
                 min: 20, max: 1000, label: "settings.defaultMoraDuration"},
                {id: "pause_duration_ms", type: "integer", group: "timing", default: 180,
                 min: 0, max: 3000, label: "settings.defaultPauseDuration"},
                {id: "leading_preutterance_ms", type: "integer", group: "timing", default: 0,
                 min: 0, max: 300, label: "settings.defaultLeadingPreutterance"},
                {id: "intonation_strength", type: "number", group: "prosody", default: 4.0,
                 min: 0, max: 8, step: 0.01, label: "settings.defaultIntonation"},
                {id: "boundary_tone", type: "boolean", group: "correction", default: true,
                 label: "settings.boundaryTone", languages: ["ja"]},
                {id: "stretch_adapt", type: "boolean", group: "correction", default: true,
                 label: "settings.stretchAdapt", languages: ["ja"]},
                {id: "pause_context", type: "boolean", group: "correction", default: true,
                 label: "settings.pauseContext"},
                {id: "timing_warp", type: "boolean", group: "correction", default: true,
                 label: "settings.timingWarp", renderers: ["world"]},
                {id: "microprosody", type: "boolean", group: "prosody", default: true,
                 label: "settings.microprosody", renderers: ["world"], languages: ["ja"]}
            ];
        }

        function init() {
            Platform.setMobilePreview(true);
            tryVerify(() => appWindow.mobileLayout);
            waitForRendering(appWindow.contentItem);
        }

        function cleanup() {
            Platform.setMobilePreview(false);
            Platform.setTestPlatform("");
            testBackend.recentProjects = [];
            appWindow.webSavePending = false;
            appWindow.webSaveName = "";
            appWindow.statusNotice = "";
            wait(1);
        }

        function findTextItem(item, text, predicate) {
            if (!item)
                return null;
            let matches = false;
            try {
                matches = item.text === text;
            } catch (error) {
                matches = false;
            }
            if (matches && predicate(item))
                return item;
            const children = item.children || [];
            for (let index = 0; index < children.length; ++index) {
                const found = findTextItem(children[index], text, predicate);
                if (found)
                    return found;
            }
            return null;
        }

        function test_sharedSettingValues() {
            compare(strength.maximum, 800);
            compare(strength.step, 1);
            compare(strength.parse("1.27"), 127);
            compare(strength.format(127), "1.27");
            strength.set(0);
            compare(strength.current, 0);
            strength.reset();
            compare(strength.scaled, 400);
            pending.audioOutputDeviceId = "speaker";
            compare(pending.audioOutputIndex, 1);
            pending.audioOutputDeviceId = "missing";
            compare(pending.audioOutputIndex, 0);
        }

        function test_expandedMobileSettingsOpensWithCards() {
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            chrome.openSettings();
            const dialog = findChild(chrome, "mobileSettingsDialog");
            verify(dialog !== null);
            tryCompare(dialog, "opened", true);
            compare(dialog.draft.sections.common.length, 2);
            compare(dialog.draft.sections.groups.map(group => group.id), ["timing", "correction", "prosody"]);
            const encodingLabel = findTextItem(dialog.contentItem, "settings.exportTextEncoding",
                                               item => item.elide === Text.ElideRight);
            verify(encodingLabel !== null);
            dialog.close();
            tryCompare(dialog, "opened", false);
        }

        function test_mobileSettingsControlsApply() {
            testBackend.autoPreviewEnabled = true;
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            chrome.openSettings();
            const dialog = findChild(chrome, "mobileSettingsDialog");
            verify(dialog !== null);
            tryCompare(dialog, "opened", true);
            wait(50);
            const autoPreview = findTextItem(dialog.contentItem, "settings.autoPreview",
                                             item => typeof item.checked === "boolean");
            verify(autoPreview !== null);
            compare(autoPreview.checked, true);
            mouseClick(autoPreview);
            compare(autoPreview.checked, false);
            dialog.draft.exportTextWithWav = true;
            dialog.draft.exportLabWithWav = true;
            dialog.draft.setSetting("pause_duration_ms", 210);
            const ok = findTextItem(dialog.contentItem, "common.ok",
                                    item => item.checkable === false);
            verify(ok !== null);
            mouseClick(ok);
            tryCompare(dialog, "opened", false);
            compare(testBackend.autoPreviewEnabled, false);
            compare(testBackend.exportTextWithWav, true);
            compare(testBackend.exportLabWithWav, true);
            compare(testBackend.synthesisSetting("pause_duration_ms", 0), 210);
        }

        function test_mobileSettingsReset() {
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            chrome.openSettings();
            const dialog = findChild(chrome, "mobileSettingsDialog");
            verify(dialog !== null);
            tryCompare(dialog, "opened", true);
            wait(50);
            dialog.draft.previewCacheFileCount = 99;
            chrome.resetDraftField("previewCacheFileCount");
            compare(dialog.draft.previewCacheFileCount, 32);
            dialog.close();
        }

        function test_mobileMenuShowsRecentProjects() {
            testBackend.recentProjects = [
                "/storage/emulated/0/Download/UtauTTS/first.utautts",
                "C:\\work\\second.utautts"
            ];
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            chrome.openMenu();
            wait(50);
            const drawer = findChild(chrome, "mobileMenuDrawer");
            verify(drawer !== null);
            tryCompare(drawer, "opened", true);
            const clear = findTextItem(drawer.contentItem, "menu.file.recent.clear",
                                       item => item.visible !== false);
            verify(clear !== null);
            mouseClick(clear);
            compare(testBackend.recentProjects.length, 0);
            const empty = findTextItem(drawer.contentItem, "menu.file.recent.empty",
                                       item => item.visible !== false);
            verify(empty !== null);
            drawer.close();
        }

        function test_androidMenuListsProjectsWithoutClear() {
            Platform.setTestPlatform("android");
            testBackend.recentProjects = ["/data/user/0/app/files/documents/first.utautts"];
            const chrome = findChild(appWindow, "mobileChrome");
            chrome.openMenu();
            const drawer = findChild(chrome, "mobileMenuDrawer");
            tryCompare(drawer, "opened", true);
            verify(findTextItem(drawer.contentItem, "first.utautts", item => item.visible) !== null);
            compare(findTextItem(drawer.contentItem, "menu.file.recent.clear", item => item.visible), null);
            drawer.close();
            tryCompare(drawer, "opened", false);
        }

        function test_overwriteIsConfirmedOnlyOnAndroid() {
            const dialogs = findChild(appWindow, "mainDialogs");
            verify(dialogs !== null);
            const nameDialog = dialogs.projectNameDialog;
            const overwriteDialog = dialogs.projectOverwriteDialog;
            testBackend.existingFiles = ["first.utautts"];
            testBackend.savedProjects = [];
            try {
                Platform.setTestPlatform("android");
                appWindow.projectFile = "";
                appWindow.saveCurrentProject();
                tryCompare(nameDialog, "opened", true);
                nameDialog.projectName = "first";
                nameDialog.accept();
                tryCompare(overwriteDialog, "opened", true);
                compare(testBackend.savedProjects.length, 0);

                overwriteDialog.reject();
                tryCompare(nameDialog, "opened", true);
                compare(nameDialog.projectName, "first");
                nameDialog.projectName = "second";
                nameDialog.accept();
                tryCompare(testBackend, "savedProjects", ["second.utautts"]);
                compare(overwriteDialog.visible, false);

                appWindow.saveProjectAsNamed("first");
                tryCompare(overwriteDialog, "opened", true);
                overwriteDialog.accept();
                compare(testBackend.savedProjects, ["second.utautts", "first.utautts"]);

                Platform.setTestPlatform("web-mobile");
                appWindow.saveProjectAsNamed("first");
                compare(testBackend.savedProjects.length, 3);
                compare(overwriteDialog.opened, false);
            } finally {
                testBackend.existingFiles = [];
                testBackend.savedProjects = [];
                appWindow.projectFile = "";
            }
        }

        function test_platformCapabilitiesDriveRendererChoices() {
            const originalRenderers = testBackend.renderers;
            try {
                testBackend.renderers = [
                    {id: "world", display_name: "UtauTTS WORLD", available: true, uses_tools: false},
                    {id: "classic", display_name: "Classic", available: true, uses_tools: true}
                ];
                Platform.setTestPlatform("android");
                compare(appWindow.rendererAvailable("classic"), false);
                compare(appWindow.availableRendererOptions().map(renderer => renderer.id), ["world"]);

                Platform.setTestPlatform("web");
                compare(appWindow.rendererAvailable("classic"), false);

                Platform.setTestPlatform("desktop");
                compare(appWindow.rendererAvailable("classic"), true);
                compare(appWindow.availableRendererOptions().map(renderer => renderer.id),
                        ["world", "classic"]);
            } finally {
                Platform.setTestPlatform("");
                testBackend.renderers = originalRenderers;
            }
        }

        function test_engineListsDriveLanguageAndModelChoices() {
            const originalLanguages = testBackend.languages;
            const originalModels = testBackend.models;
            const originalDefaultModelId = testBackend.defaultModelId;
            try {
                testBackend.languages = originalLanguages.concat([
                    {id: "fr", phonemizers: ["fr-cvvc", "fr-syllable"]}
                ]);
                compare(appWindow.languageOptions().map(option => option.id), ["ja", "en", "zh", "es", "pt", "fr"]);
                compare(appWindow.phonemizerOptions("fr").filter(o => o.available).map(option => option.display_name),
                        ["auto", "fr-cvvc", "fr-syllable"]);
                compare(appWindow.phonemizerOptions("en").filter(o => o.available)[1].display_name, "English ARPAsing");

                testBackend.models = [{id: "ja-1", language: "ja"}, {id: "ja-2", language: "ja"},
                                      {id: "en-1", language: "en"}];
                compare(appWindow.modelOptions("ja").map(o => o.available), [true, true, true, false]);
                compare(appWindow.modelOptions("en").map(o => o.available), [true, false, false, true]);
                for (const [configured, expected] of [["", ["ja-1", "en-1", "none"]],
                                                      ["ja-2", ["ja-2", "en-1", "none"]],
                                                      ["none", ["none", "none", "none"]]]) {
                    testBackend.defaultModelId = configured;
                    compare(["ja", "en", "fr"].map(id => appWindow.defaultModelIdForLanguage(id)), expected);
                }
            } finally {
                testBackend.languages = originalLanguages;
                testBackend.models = originalModels;
                testBackend.defaultModelId = originalDefaultModelId;
            }
        }

        function test_webSaveWaitsForAsyncResult() {
            Platform.setTestPlatform("web");
            testBackend.savedPreviews = [];
            compare(appWindow.saveAudioTo("file:///tmp/utautts.wav", true), true);
            compare(appWindow.webSavePending, true);
            compare(appWindow.statusNotice, "");
            compare(testBackend.savedPreviews.length, 1);
            testBackend.savePreviewFinished(false, "utautts.wav", "sidecar failed");
            compare(appWindow.webSavePending, false);
            compare(appWindow.statusNotice, "sidecar failed");

            compare(appWindow.saveAudioTo("file:///tmp/utautts.wav", false), true);
            testBackend.savePreviewFinished(true, "utautts.wav", "");
            compare(appWindow.statusNotice, appWindow.translator.tr("main.saveWavDone", "utautts.wav"));
        }
    }
}
