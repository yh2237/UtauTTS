# 謝辞

各コンポーネントのライセンス条文と通知は [ライセンスの適用範囲](../LICENSE-SCOPE.md) と [第三者通知](../THIRD_PARTY_NOTICES.txt) にまとめています。

### 個人的なお礼

- [アアアアアアア（@a7_riri）](https://x.com/a7_riri)
- [siyukatu（@siyukat）](https://x.com/siyukat)
- [WhosThat（@WndertheTree）](https://x.com/WndertheTree)

### UTAU・互換実装

- [UTAU](https://utau2008.xrea.jp/)（飴屋／菖蒲） - ボイスバンク形式（`oto.ini` 等）の基盤
- [OpenUtau](https://github.com/openutau/OpenUtau)（StAkira およびコントリビューター） - 音素タイミング、USTX入出力、Bake Pitchの互換実装で参照。英語C+Vのエイリアス探索順では Cadlaxa の English C+V Phonemizer を参照
- [足立レイ ver3.5.0](https://mechanicalgirl.jp/adachi-rei/)（みさいる / Mechanical Girl） - GUI版・Web版の初期同梱ボイスバンク

### 音声合成・言語処理エンジン・基盤

- [WORLD](https://github.com/mmorise/World)（森勢将雅） - 音声分析・再合成ボコーダー（Harvest、CheapTrick、D4C、Synthesis）
  - [General Purpose FFT package](https://www.kurims.kyoto-u.ac.jp/~ooura/fft.html)（大浦拓哉） - WORLD内のFFT実装
- [Open JTalk](https://github.com/r9y9/open_jtalk)（名古屋工業大学 HTS Working Group / r9y9） - 日本語テキスト解析フロントエンド
  - MeCab（工藤拓 / 日本電信電話株式会社）、NAIST Japanese Dictionary（奈良先端科学技術大学院大学）
- [Qt](https://www.qt.io/)（The Qt Company およびコントリビューター） - デスクトップGUIおよびQt for WebAssembly
- [Go](https://go.dev/)・[Emscripten](https://emscripten.org/) - 合成エンジン本体およびWebAssemblyビルド基盤

### 発音辞書・G2P・主要ライブラリ

- [misaki](https://github.com/hexgrad/misaki)（hexgrad） - 米国英語発音辞書（`us_gold.json`）
- [CMU Pronouncing Dictionary (CMUdict)](https://github.com/cmusphinx/cmudict)（Carnegie Mellon University） - 英語補助辞書
- [g2p-en](https://github.com/Kyubyong/g2p) / [g2p-en-plus](https://pypi.org/project/g2p-en-plus/)（Kyubyong Park、Jongseok Kim、Myron） - 英語の辞書外語用GRUモデル
- [go-pinyin](https://github.com/mozillazg/go-pinyin) / [pypinyin](https://github.com/mozillazg/python-pinyin) / [pinyin-data](https://github.com/mozillazg/pinyin-data) / [phrase-pinyin-data](https://github.com/mozillazg/phrase-pinyin-data)（mozillazg、闲耘） - 中国語ピンイン変換と読みデータ
- [jieba](https://github.com/fxsjy/jieba)（Sun Junyi） - 中国語単語・頻度辞書
- [Unicode Unihan Database](https://www.unicode.org/Public/16.0.0/ucd/)（Unicode Consortium） - 漢字読みデータ
- [g2pK](https://github.com/Kyubyong/g2pK)（Kyubyong Park）・[g2pkk](https://github.com/harmlessman/g2pkk)（harmlessman） - 韓国語の読みの規則の参考
- 各種Goライブラリ: [yaml.v3](https://github.com/go-yaml/yaml/tree/v3.0.1)、go-audio/aiff、go-mp3、oggvorbis、vorbis、flac、gopus

### 学習元コーパス・教師モデル・整列ツール

学習に使った音声・台本・整列結果・教師モデル自体はUtauTTSの配布物に含めず、各配布元の規約に従って利用しています。

- [つくよみちゃんコーパス Vol.1](https://tyc.rei-yumesaki.net/material/corpus/)（CV. 夢前黎） - 日本語抑揚モデルの学習
- [みんなで作るJSUTコーパス basic5000](https://tyc.rei-yumesaki.net/material/minnade-jsut/)（夢前黎）・[jsut-label](https://github.com/sarulab-speech/jsut-label)（sarulab-speech） - 日本語抑揚モデルの学習・台本
- [Irodori-TTS v4.1-Small](https://huggingface.co/Aratako/Irodori-TTS-v4.1-Small) / [Semantic-DACVAE-Japanese-32dim](https://huggingface.co/Aratako/Semantic-DACVAE-Japanese-32dim)（Aratako） - 日本語抑揚モデル（v12）の教師データ生成
- [Kokoro-82M](https://huggingface.co/hexgrad/Kokoro-82M)（hexgrad） - 英語音響モデルの教師データ生成
- [WavLM base+](https://github.com/microsoft/unilm/tree/master/wavlm)（Microsoft） - 英語音響モデル学習時のフレーム対応付け
- [Montreal Forced Aligner (MFA)](https://github.com/MontrealCorpusTools/Montreal-Forced-Aligner)（Michael McAuliffe、Morgan Sonderegger / Montreal Corpus Tools） - 各言語の音素整列とポルトガル語強勢母音辞書
- [LibriTTS-R](https://www.openslr.org/141/)・[The LJ Speech Dataset](https://keithito.com/LJ-Speech-Dataset/)（Keith Ito、Linda Johnson） - 英語モデルの学習
- [AISHELL-3](https://www.openslr.org/93/)（Beijing Shell Shell Technology）・[PaddleSpeech](https://github.com/PaddlePaddle/PaddleSpeech/tree/develop/examples/aishell3/tts3) - 中国語モデルの学習・整列
- [CML-TTS](https://www.openslr.org/146/) - スペイン語・ポルトガル語モデルの学習
- [TTS-Portuguese Corpus](https://github.com/Edresson/TTS-Portuguese-Corpus) - ポルトガル語モデルの学習
- [Zeroth-Korean](https://www.openslr.org/40/)（Lucas Jo、Wonkyum Lee） - 韓国語モデルの学習
- [FLEURS](https://huggingface.co/datasets/google/fleurs)（Google） - ポルトガル語・韓国語モデルの学習

### フォント・アイコン

- [LINE Seed JP](https://github.com/line/seed)（LY Corporation、RixFont、Fontworks） - UIフォント
- [Noto Sans CJK](https://github.com/notofonts/noto-cjk)（Adobe、Google） - Web版のフォールバックフォント（Noto Sans KR / Noto Sans SC）
- [Material Symbols](https://github.com/google/material-design-icons)（Google） - UIアイコンフォント

### 参考文献・論文

- Andrew J. Hunt and Alan W. Black, *"Unit selection in a concatenative speech synthesis system using a large speech database"*, ICASSP 1996. [PDF](https://www.cstr.ed.ac.uk/downloads/publications/1996/Hunt_1996_a.pdf)
- Tim Capes et al. (Apple), *"Siri On-Device Deep Learning-Guided Unit Selection Text-to-Speech System"*, Interspeech 2017. [ISCA Archive](https://www.isca-archive.org/interspeech_2017/capes17_interspeech.html) / [Apple Machine Learning Research](https://machinelearning.apple.com/research/siri-voices)
- Masanori Morise, Fumiya Yokomori, and Kenji Ozawa, *"WORLD: A Vocoder-Based High-Quality Speech Synthesis System for Real-Time Applications"*, IEICE Transactions on Information and Systems, E99-D(7), 1877–1884, 2016. [J-STAGE](https://www.jstage.jst.go.jp/article/transinf/E99.D/7/E99.D_2015EDP7457/_article) / [WORLD Publications](https://www.isc.meiji.ac.jp/~mmorise/world/english/publications.html)
- Yi Ren et al., *"FastSpeech 2: Fast and High-Quality End-to-End Text to Speech"*, ICLR 2021. [arXiv:2006.04558](https://arxiv.org/abs/2006.04558)
- Michael McAuliffe et al., *"Montreal Forced Aligner: Trainable Text-Speech Alignment Using Kaldi"*, Interspeech 2017. [ISCA Archive](https://www.isca-archive.org/interspeech_2017/mcauliffe17_interspeech.html)
- Yuma Koizumi et al., *"LibriTTS-R: A Restored Multi-Speaker Text-to-Speech Corpus"*, 2023. [OpenSLR 141](https://www.openslr.org/141/)
- Yao Shi et al., *"AISHELL-3: A Multi-speaker Mandarin TTS Corpus and the Baselines"*, 2020. [arXiv:2010.11567](https://arxiv.org/abs/2010.11567)
- Frederico S. Oliveira et al., *"CML-TTS: A Multilingual Dataset for Speech Synthesis in Low-Resource Languages"*, 2023. [arXiv:2306.10097](https://arxiv.org/abs/2306.10097)
- Edresson Casanova et al., *"TTS-Portuguese Corpus: a corpus for speech synthesis in Brazilian Portuguese"*, 2020. [arXiv:2005.05144](https://arxiv.org/abs/2005.05144)
- Alexis Conneau et al., *"FLEURS: Few-shot Learning Evaluation of Universal Representations of Speech"*, 2022. [arXiv:2205.12446](https://arxiv.org/abs/2205.12446)
