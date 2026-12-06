.pragma library

// Android版（SentenceSplitter）と同じ規則で文章を文ごとに切り分ける。
//
// 規則:
// 1. 改行は必ず区切る
// 2. 文末記号（。！？；… と ! ? ;）の後で区切る。英語のピリオドは
//    「次が空白か末尾」のときだけ文末とみなす
// 3. 1文が MAX_LENGTH を超えたら、読点・カンマ・空白などの弱い区切りでさらに切る
//
// 区切り記号は残す。読み上げ側が文の終わりを判断できるようにするため。

var MAX_LENGTH = 48;

var WEAK_BREAKS = ["、", "，", ",", " ", "\u3000", "：", ":"];

var SENTENCE_ENDS = ["。", "！", "？", "；", "…", "!", "?", ";"];

// split は文章を文の配列にする。空文字や空白だけの文は含めない。
function split(text) {
    var sentences = [];
    if (!text)
        return sentences;

    var buffer = "";
    for (var index = 0; index < text.length; ++index) {
        var c = text.charAt(index);
        if (c === "\r")
            continue;
        if (c === "\n") {
            flush(buffer, sentences);
            buffer = "";
            continue;
        }
        buffer += c;
        if (isSentenceEnd(text, index)) {
            flush(buffer, sentences);
            buffer = "";
        }
    }
    flush(buffer, sentences);
    return sentences;
}

// normalize は文ごとに改行でつないだ文字列を返す。
// 長すぎる文は split が折ってくれるので、そのまま1行1文の表示になる。
function normalize(text) {
    return split(text).join("\n");
}

// isMultiSentence は2文以上に分かれるかどうかを返す。
function isMultiSentence(text) {
    return split(text).length > 1;
}

function isSentenceEnd(text, index) {
    var c = text.charAt(index);
    if (SENTENCE_ENDS.indexOf(c) >= 0)
        return true;
    if (c === ".") {
        // 「...」は1つの間隔として扱い、最後の点だけで切る。
        if (index + 1 < text.length && text.charAt(index + 1) === ".")
            return false;
        var next = index + 1;
        return next >= text.length || isWhitespace(text.charAt(next));
    }
    return false;
}

function isWhitespace(c) {
    return c === " " || c === "\t" || c === "\u3000" || c === "\n" || c === "\r";
}

function flush(text, out) {
    var sentence = trimSpace(text);
    while (sentence.length > MAX_LENGTH) {
        var cut = lastWeakBreak(sentence, MAX_LENGTH);
        if (cut <= 0)
            break;
        pushPiece(out, trimSpace(sentence.substring(0, cut)));
        sentence = trimSpace(sentence.substring(cut));
    }
    pushPiece(out, sentence);
}

function pushPiece(out, sentence) {
    if (sentence.length)
        out.push(sentence);
}

// lastWeakBreak は limit 以前で最後の弱い区切りを探し、その直後の位置を返す。
// 見つからなければ limit で切る。
function lastWeakBreak(sentence, limit) {
    for (var index = Math.min(limit, sentence.length - 1); index > 0; --index) {
        if (WEAK_BREAKS.indexOf(sentence.charAt(index)) >= 0)
            return index + 1;
    }
    return limit;
}

function trimSpace(text) {
    return String(text || "").replace(/^[\s\u3000]+/, "").replace(/[\s\u3000]+$/, "");
}