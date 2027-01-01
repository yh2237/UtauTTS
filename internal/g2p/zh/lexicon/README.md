# 同梱中国語辞書

`words.txt.gz`は、単語の区切りと読みに使う辞書です。1行に、語、頻度、読み（1字ごとの既定の読みと違うときだけ）をタブで区切って並べています。

- 語と頻度: [jieba](https://github.com/fxsjy/jieba) 0.42.1の`dict.txt`（MIT License）
- 読み: [pypinyin](https://github.com/mozillazg/python-pinyin) 0.55.0の`phrases_dict`と`pinyin_dict`（MIT License）。読みの一部には[Unihan 16.0.0](https://www.unicode.org/Public/16.0.0/ucd/)のデータが含まれます（[Unicode License v3](../../../../licenses/UNICODE.txt)）
- 読みの修正: [AISHELL-3](https://www.openslr.org/93/)のピンインの注記（Apache License 2.0）から求めた値
- 軽声の語: [PaddleSpeech](https://github.com/PaddlePaddle/PaddleSpeech/blob/develop/paddlespeech/t2s/frontend/tone_sandhi.py)の`must_neural_tone_words`（Apache License 2.0）。`冷战`や`过去`のように意味で声調が変わる語と、`计划`のように本来の声調で読む語は除いています

展開後のSHA-256: `0a390c83b945ea420fe4ddf6a95c4bd98f93e06d8f1bb69b81054bbf4caa3dc8`

利用条件は配布物の`licenses/CHINESE-LEXICON-NOTICE.txt`を参照してください。
