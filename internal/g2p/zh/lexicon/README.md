# 同梱中国語辞書

`words.txt.gz`は、単語の区切りと読みに使う辞書です。1行に、語、頻度、読み（1字ごとの既定の読みと違うときだけ）をタブで区切って並べています。

- 語と頻度: [jieba](https://github.com/fxsjy/jieba) 0.42.1の`dict.txt`（MIT License）
- 読み: [pypinyin](https://github.com/mozillazg/python-pinyin) 0.55.0の`phrases_dict`と`pinyin_dict`（MIT License）。読みの一部には[Unihan 16.0.0](https://www.unicode.org/Public/16.0.0/ucd/)のデータが含まれます（[Unicode License v3](../../../../licenses/UNICODE.txt)）
- 読みの修正: [AISHELL-3](https://www.openslr.org/93/)のピンインの注記（Apache License 2.0）から求めた値

展開後のSHA-256: `5473dd4b1da843ce5a23f3df7fd8068848e0f4c5daad846aa4fcb1d2ac0c3a02`

利用条件は配布物の`licenses/CHINESE-LEXICON-NOTICE.txt`を参照してください。
