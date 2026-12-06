import QtQuick
import QtTest
import "../qml/SentenceFlow.js" as SentenceFlow

TestCase {
    name: "SentenceFlow"

    function test_splitOnSentenceEnd() {
        // 日本語の句点・疑問符・感嘆符で切れ、記号は文に残る。
        compare(SentenceFlow.split("こんにちは。元気ですか？はい！"),
                ["こんにちは。", "元気ですか？", "はい！"]);
    }

    function test_splitOnNewline() {
        // 改行は句点が無くても区切る。CRLFも同じ扱いにする。
        compare(SentenceFlow.split("一行目\r\n二行目\n三行目"),
                ["一行目", "二行目", "三行目"]);
    }

    function test_splitEnglishPeriod() {
        // 英語のピリオドは、次が空白か末尾のときだけ文末にする。
        compare(SentenceFlow.split("Hello world. 次です."), ["Hello world.", "次です."]);
        compare(SentenceFlow.split("3.14です。"), ["3.14です。"]);
        // 「...」は文末にしない。Android版と同じく、次が空白か末尾の点だけを文末にする。
        compare(SentenceFlow.split("ちょっと...そうですね。"),
                ["ちょっと...そうですね。"]);
    }

    function test_skipBlankPieces() {
        compare(SentenceFlow.split("　\n\n  。  "), ["。"]);
        compare(SentenceFlow.split(""), []);
        compare(SentenceFlow.split("   "), []);
    }

    function test_foldLongSentence() {
        // 48文字を超えたら読点で折る。
        const longText = "あ".repeat(30) + "、"
                   + "い".repeat(30) + "。";
        const pieces = SentenceFlow.split(longText);
        compare(pieces.length, 2);
        compare(pieces[0], "あ".repeat(30) + "、");
        compare(pieces[1], "い".repeat(30) + "。");
    }

    function test_foldWithoutWeakBreak() {
        // 弱い区切りが無ければ上限で切る。
        const pieces = SentenceFlow.split("う".repeat(60));
        compare(pieces.length, 2);
        compare(pieces[0].length, SentenceFlow.MAX_LENGTH);
        compare(pieces[0].length + pieces[1].length, 60);
    }

    function test_normalizeJoinsWithNewline() {
        compare(SentenceFlow.normalize("あ。い。う。"), "あ。\nい。\nう。");
        // すでに1文1行なら変わらない。
        compare(SentenceFlow.normalize("あ。\nい。"), "あ。\nい。");
    }

    function test_isMultiSentence() {
        compare(SentenceFlow.isMultiSentence("あ。い。"), true);
        compare(SentenceFlow.isMultiSentence("あ。"), false);
        compare(SentenceFlow.isMultiSentence(""), false);
    }
}