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

    TestCase {
        id: testCase
        name: "MobileSettings"
        when: windowShown

        function initTestCase() {
            appWindow.utterancesModel.clear();
            appWindow.selectedIndex = 0;
            appWindow.addUtterance(false);
            testBackend.voicebanks = [{id: "rei", name: "足立レイ"}];
            testBackend.models = [{id: "frame-intonation-tcn-v12", display_name: "v12"}];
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

        function test_expandedMobileSettingsOpensWithCards() {
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            chrome.openSettings();
            const dialog = findChild(chrome, "mobileSettingsDialog");
            verify(dialog !== null);
            tryCompare(dialog, "opened", true);
            compare(dialog.commonSettings().length, 2);
            const groups = dialog.settingGroups();
            compare(groups.length, 3);
            compare(groups.map(group => group.id), ["timing", "correction", "prosody"]);
            verify(dialog.audioOutputDeviceModel().length >= 1);
            dialog.loadCurrent();
            compare(dialog.draft.exportTextWithWav, false);
            compare(dialog.draft.exportLabWithWav, false);
            verify(findTextItem(dialog.contentItem, "settings.page.shortcuts",
                                item => item.visible !== false) === null);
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
            dialog.setPendingSynthesisSetting("pause_duration_ms", 210);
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
            const previousCache = testBackend.previewCacheFileCount;
            testBackend.previewCacheFileCount = 32;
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
            compare(testBackend.previewCacheFileCount, 32);
            dialog.applyCurrent(false);
            compare(testBackend.previewCacheFileCount, 32);
            dialog.draft.previewCacheFileCount = 77;
            dialog.applyCurrent(false);
            compare(testBackend.previewCacheFileCount, 77);
            dialog.close();
            testBackend.previewCacheFileCount = previousCache;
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

        function test_platformCapabilitiesDriveMethodAndRendererChoices() {
            const originalRenderers = testBackend.renderers;
            const originalProviders = testBackend.referenceProviders;
            try {
                testBackend.renderers = [
                    {id: "world", display_name: "UtauTTS WORLD", available: true, uses_tools: false},
                    {id: "classic", display_name: "Classic", available: true, uses_tools: true}
                ];
                testBackend.referenceProviders = [];
                Platform.setTestPlatform("android");
                compare(Platform.isAndroid, true);
                compare(Platform.isDesktop, false);
                compare(Platform.isMobile, true);
                compare(Platform.isTouch, true);
                compare(Platform.hasExternalTools, false);
                compare(Platform.hasNativeFileDialog, false);
                compare(Platform.supportsUpdateCheck, false);
                compare(Platform.supportsReferenceIndexBuild, false);
                compare(appWindow.methodOptions("en", "").map(option => option.id), ["waveform-synthesis"]);
                compare(appWindow.languageOptions("ja").map(option => option.id), ["ja", "en"]);
                compare(appWindow.languageOptions("zh").map(option => option.id), ["ja", "en", "zh"]);
                compare(appWindow.methodOptions("en", "reference-matching").map(option => option.id),
                        ["waveform-synthesis", "reference-matching"]);
                compare(appWindow.rendererAvailable("classic"), false);
                compare(appWindow.availableRendererOptions().map(renderer => renderer.id), ["world"]);

                testBackend.referenceProviders = [{id: "kokoro-en", language: "en"}, {id: "kokoro-zh", language: "zh"}];
                compare(appWindow.methodOptions("ja", "").map(option => option.id), ["waveform-synthesis"]);
                compare(appWindow.methodOptions("en", "").map(option => option.id),
                        ["waveform-synthesis", "reference-matching"]);
                compare(appWindow.methodOptions("zh", "").map(option => option.id), ["reference-matching"]);
                compare(appWindow.languageOptions("ja").map(option => option.id), ["ja", "en", "zh"]);

                Platform.setTestPlatform("web");
                compare(Platform.isWeb, true);
                compare(Platform.isDesktop, false);
                compare(Platform.isMobile, false);
                compare(Platform.hasExternalTools, false);
                compare(Platform.supportsUpdateCheck, false);
                compare(Platform.supportsReferenceIndexBuild, false);
                compare(appWindow.rendererAvailable("classic"), false);

                Platform.setTestPlatform("web-mobile");
                compare(Platform.isWeb, true);
                compare(Platform.isMobile, true);
                compare(Platform.isTouch, true);
                compare(Platform.hasExternalTools, false);

                Platform.setTestPlatform("desktop");
                compare(Platform.isDesktop, true);
                compare(Platform.isWeb, false);
                compare(Platform.isAndroid, false);
                compare(Platform.isMobile, false);
                compare(Platform.hasExternalTools, true);
                compare(Platform.supportsUpdateCheck, true);
                compare(Platform.supportsReferenceIndexBuild, true);
                compare(appWindow.rendererAvailable("classic"), true);
                compare(appWindow.availableRendererOptions().map(renderer => renderer.id),
                        ["world", "classic"]);
            } finally {
                Platform.setTestPlatform("");
                testBackend.renderers = originalRenderers;
                testBackend.referenceProviders = originalProviders;
            }
        }

        function test_webSaveWaitsForAsyncResult() {
            Platform.setTestPlatform("web");
            try {
                appWindow.webSavePending = false;
                appWindow.statusNotice = "";
                testBackend.savedPreviews = [];
                compare(appWindow.saveAudioTo("file:///tmp/utautts.wav", true), true);
                compare(appWindow.webSavePending, true);
                compare(testBackend.savedPreviews.length, 1);
                testBackend.savePreviewFinished(false, "utautts.wav", "sidecar failed");
                compare(appWindow.webSavePending, false);
                compare(appWindow.statusNotice, "sidecar failed");
            } finally {
                Platform.setTestPlatform("");
                appWindow.webSavePending = false;
                appWindow.webSaveName = "";
            }
        }
    }
}
