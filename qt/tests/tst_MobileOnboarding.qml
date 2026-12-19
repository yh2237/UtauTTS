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
        onboardingCompleted: false
    }

    Main {
        id: appWindow
        injectedBackend: testBackend
        injectedLegalDocuments: []
        injectedAppName: "UtauTTS Qt Test"
        injectedRepositoryUrl: "https://example.invalid/"
        injectedSelfTest: false
        injectedIntonationLab: false
        injectedIntonationLabExamples: ""
        visible: true
        width: 390
        height: 844
    }

    TestCase {
        id: testCase
        name: "MobileOnboarding"
        when: windowShown

        function init() {
            Platform.setMobilePreview(true);
            tryVerify(() => appWindow.mobileLayout);
        }

        function cleanup() {
            Platform.setMobilePreview(false);
            Platform.setTestPlatform("");
        }

        function test_firstLaunchOpensOnboarding() {
            const chrome = findChild(appWindow, "mobileChrome");
            verify(chrome !== null);
            const dialog = findChild(chrome, "mobileOnboardingDialog");
            verify(dialog !== null);
            tryCompare(dialog, "opened", true);
            const start = findChild(dialog, "onboardingStartButton");
            verify(start !== null);
            mouseClick(start);
            tryCompare(dialog, "opened", false);
            compare(testBackend.onboardingCompleted, true);
        }
    }
}
