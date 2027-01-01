# 合成APIの開発用動作確認

## 実行手順

Go 1.27以上と、UtauTTSの音源・モデル・runtimeが必要です。

```sh
go mod tidy
go run . -assets /path/to/UtauTTS -out speech.wav
```

`-assets`には次の構成のディレクトリを指定します。

```text
UtauTTS/
  voice/       音源ディレクトリ
  models/      モデルファイル
  runtime/
    utautts-world-engine.dll またはOS用の共有ライブラリ
    utautts-openjtalk-engine.dll またはOS用の共有ライブラリ
    open_jtalk_dic_utf_8-1.11/
```

開発環境でOpen JTalkのライブラリや辞書が別の場所にある場合は、`-openjtalk-engine` と `-openjtalk-dictionary` で指定します。音源ディレクトリは `-voice-dir` で変更できます。同梱データや音源の利用・再配布条件はそれぞれのライセンスに従ってください。
