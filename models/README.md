# 抑揚モデルのライセンス

同梱モデルの出典とライセンス通知です。同梱モデルの重みはいずれもMIT Licenseで配布し、学習に使った音声・台本・整列結果・教師モデルと、整列に使った辞書は再配布しません。学習元コーパスの利用条件は各配布元の規約に従います。UtauTTS全体のライセンスは [ライセンスの適用範囲](../LICENSE-SCOPE.md)、学習手順は [モデルの学習](https://github.com/yh2237/UtauTTS/blob/main/docs/model-training.md) を参照してください。

## 同梱モデル

| 言語 | 既定モデル |
| --- | --- |
| 日本語 | `frame-intonation-tcn-v12` |
| 英語 | `english-prosody-v6`、`english-acoustic-v1` |
| 中国語 | `chinese-prosody-v1`、`chinese-acoustic-v1` |
| スペイン語 | `spanish-prosody-v1`、`spanish-acoustic-v1` |
| ポルトガル語 | `portuguese-prosody-v1`、`portuguese-acoustic-v1` |
| 韓国語 | `korean-prosody-v1`、`korean-acoustic-v1` |

各モデルのライセンスと通知ファイルの参照先は、JSONまたはsafetensorsのメタデータ（`license`、`license_notices`）に記録しています。

## Frame Intonation TCN v12（日本語）

`frame-intonation-tcn-v12` は、[Irodori-TTS](https://huggingface.co/Aratako/Irodori-TTS-v4.1-Small)（MIT）にBASIC5000とUtauTTS用の日常文を読ませた音声と、各種コーパスの音声からF0ヘッドを学習したモデルです。

アクセント特徴とモーラの予測には、[つくよみちゃんコーパス Vol.1 声優統計コーパス（JVSコーパス準拠）](https://tyc.rei-yumesaki.net/material/corpus/)（CV.夢前黎）と [みんなで作るJSUTコーパスbasic5000](https://tyc.rei-yumesaki.net/material/minnade-jsut/) のBASIC5000_0001-0600で学習した基準モデル（v10、モデルJSONに埋め込み済み）を使います。

- 相対ピッチ（抑揚）を学習しており、話者の声質を意図的に再現するものではありません。学習の補助に使った、スペクトル包絡と音量を予測する重みは含みません
- 子音の長さ、音素ごとの音量、子音の前後の音高の動きの表も、これらのコーパスから測った値に合わせて作成しました
- 通知: [licenses/TSUKUYOMI-CORPUS.txt](../licenses/TSUKUYOMI-CORPUS.txt)、[licenses/MINNADE-JSUT-CORPUS.txt](../licenses/MINNADE-JSUT-CORPUS.txt)、[licenses/MFA-Japanese-NOTICE.txt](../licenses/MFA-Japanese-NOTICE.txt)、[licenses/IRODORI-TEACHER-NOTICE.txt](../licenses/IRODORI-TEACHER-NOTICE.txt)

## English Prosody v6（英語）

`english-prosody-v6` は、[LibriTTS-R](https://www.openslr.org/141/)（CC BY 4.0）と [The LJ Speech Dataset](https://keithito.com/LJ-Speech-Dataset/)（パブリックドメイン）の音声から測った相対ピッチ、音素の長さ、休止の長さを学習したモデルです。

- 相対ピッチ（抑揚）と長さを学習しており、話者の声質を意図的に再現するものではありません
- 音素ごとの音量の表はLibriTTS-Rから測った値に合わせて作成しました
- 通知: [licenses/ENGLISH-PROSODY-NOTICE.txt](../licenses/ENGLISH-PROSODY-NOTICE.txt)

## English Acoustic v1（英語）

`english-acoustic-v1` は英語の発音補正に使う音響モデルで、音素とその時刻からスペクトル包絡を予測するネットワークと、音源の包絡を変換するネットワークの2つからなります。

- 予測ネットワークはKokoro-82M（声は `af_heart`）にLibriTTS-RとThe LJ Speech Datasetの台本を読ませた音声から測った包絡で学習しました
- 変換ネットワークはLibriTTS-Rの246人の音声から測った包絡で学習し、フレームの対応付けにはWavLM base+の特徴量を使いました
- 通知: [licenses/ENGLISH-ACOUSTIC-MODEL-NOTICE.txt](../licenses/ENGLISH-ACOUSTIC-MODEL-NOTICE.txt)

## Chinese Prosody v1、Chinese Acoustic v1（中国語）

`chinese-prosody-v1` は相対ピッチ、音素の長さ、休止の長さを、`chinese-acoustic-v1` はスペクトル包絡を、どちらも [AISHELL-3](https://www.openslr.org/93/)（Apache License 2.0）の音声から学習したモデルです。

- `chinese-acoustic-v1` は `english-acoustic-v1` の重みから追加学習しました
- 音素ごとの音量の表もAISHELL-3から測った値に合わせて作成しました
- 通知: [licenses/CHINESE-PROSODY-NOTICE.txt](../licenses/CHINESE-PROSODY-NOTICE.txt)

## Spanish Prosody v1、Spanish Acoustic v1（スペイン語）

`spanish-prosody-v1` は相対ピッチ、音素の長さ、休止の長さを、`spanish-acoustic-v1` はスペクトル包絡を、どちらも [CML-TTS](https://www.openslr.org/146/) のスペイン語（CC BY 4.0）の音声から学習したモデルです。

- `spanish-acoustic-v1` は `english-acoustic-v1` の重みから追加学習しました
- 音素ごとの音量の表もCML-TTSから測った値に合わせて作成しました
- 通知: [licenses/SPANISH-PROSODY-NOTICE.txt](../licenses/SPANISH-PROSODY-NOTICE.txt)

## Portuguese Prosody v1、Portuguese Acoustic v1（ポルトガル語）

`portuguese-prosody-v1` は相対ピッチ、音素の長さ、休止の長さを、`portuguese-acoustic-v1` はスペクトル包絡を学習したモデルです。両モデルに [CML-TTS](https://www.openslr.org/146/) のポルトガル語と [TTS-Portuguese Corpus](https://github.com/Edresson/TTS-Portuguese-Corpus)、抑揚モデルには [FLEURS](https://huggingface.co/datasets/google/fleurs) のブラジルポルトガル語の音声も使っています（いずれもCC BY 4.0）。

- `portuguese-acoustic-v1` は `english-acoustic-v1` の重みから追加学習しました
- 音素ごとの音量の表はCML-TTSとTTS-Portuguese Corpusから測った値に合わせて作成しました
- 強勢のある e・o の広狭を判定する表は、Montreal Forced Aligner のポルトガル語（ブラジル）辞書（CC BY 4.0）と同じ音声から作成しました
- 通知: [licenses/PORTUGUESE-PROSODY-NOTICE.txt](../licenses/PORTUGUESE-PROSODY-NOTICE.txt)

## Korean Prosody v1、Korean Acoustic v1（韓国語）

`korean-prosody-v1` は相対ピッチ、音素の長さ、休止の長さを、`korean-acoustic-v1` はスペクトル包絡を、どちらも [Zeroth-Korean](https://www.openslr.org/40/) と [FLEURS](https://huggingface.co/datasets/google/fleurs) の韓国語（いずれもCC BY 4.0）の音声から学習したモデルです。

- `korean-acoustic-v1` は `english-acoustic-v1` の重みから追加学習しました
- 音素ごとの音量の表も同じ音声から測った値に合わせて作成しました
- 例外読みの表は手作業で作成し、同じ音声の発音に合わせて直しました
- 通知: [licenses/KOREAN-PROSODY-NOTICE.txt](../licenses/KOREAN-PROSODY-NOTICE.txt)
