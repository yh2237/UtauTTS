import QtQuick
import QtTest
import UtauTTS 1.0

TestCase {
    name: "OnboardingContent"
    when: windowShown
    visible: true
    width: 360
    height: 480

    TestBackend {
        id: testBackend
    }

    QtObject {
        id: testTranslator
        function tr(key) { return key; }
    }

    OnboardingContent {
        id: content
        width: 360
        height: 480
        compact: true
        backend: testBackend
        translator: testTranslator
    }

    SignalSpy {
        id: closes
        target: content
        signalName: "closeRequested"
    }

    function test_startClosesEvenWhenCompleted() {
        const button = findChild(content, "onboardingStartButton");
        verify(button);
        testBackend.onboardingCompleted = false;
        mouseClick(button);
        verify(testBackend.onboardingCompleted);
        compare(closes.count, 1);
        mouseClick(button);
        compare(closes.count, 2);
    }
}
