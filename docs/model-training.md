# モデルの学習

学習とデータ処理のコマンドは `cmd/tools/training/` にあり、Goでの学習には `gograd` を使います。

モデルの配布ライセンスとデータの出典は [モデル一覧](../models/README.md) を参照してください。

---

## 日本語フレーム抑揚モデル（v12）

日本語の標準モデル `frame-intonation-tcn-v12` のF0ヘッドはIrodori-TTSの音声と各種コーパスで学習しています。

### 手順
1. コーパスのテキストと音声をMFAで整列し、音素境界の時刻を求めます。
2. WORLDのHarvestでF0を求め、オクターブの誤推定を修正して平滑化し、目標F0を作ります。
3. `train-speech-timing` でTCNを学習します。
   ```powershell
   go run ./cmd/tools/training/train-speech-timing `
     --dataset out/irodori-teacher/train-ird.jsonl `
     --alignments "out/mfa-align/alignments,out/irodori-teacher/alignments-ird" `
     --cache out/irodori-teacher/features-ird.gob `
     --language ja --f0-teacher out/irodori-teacher/teacher-f0.jsonl `
     --valid 300 --steps 24000 --window 1000 --batch-size 8 `
     --f0-dilations "1 2 4 8 16 32 64 1 2 4 8 16 32 64" `
     --plan-augment `
     --out out/irodori-teacher/f0-v12.safetensors
   ```
4. 学習した重みを既存の基準モデルと合わせてモデルJSONを出力します。スペクトル包絡と音量を予測する重みは学習の補助にだけ使い、モデルJSONには含めません。
   ```powershell
   go run ./cmd/tools/training/package-f0-model `
     --weights out/irodori-teacher/f0-v12.safetensors `
     --base models/frame-intonation-tcn-v12.json `
     --id my-f0-v12 `
     --display-name "My Custom F0 Model" `
     --natural-scale --base-blend 0 --pitch-offset-cents -50 `
     --out out/my-f0-v12.json
   ```

`--f0-teacher` には `id` と `cents` を持つJSONLを渡します。教師F0はWORLDのHarvest（10ms、80〜800Hz）で求め、音量が最大から−40dB以下のフレームを除きます。前後150msの中央値から600cent以上離れた値をオクターブ単位で折り返し、σ20msで平滑化して発話の中央値を0にします。読み込み時に値を100で割るため、自然スケール（log/0.3）に合わせて `cents` には「セント×100/519.3」を記録し、モデルJSONへの変換時は `--natural-scale` を指定します。

- `--plan-augment`: 学習用の発話を合成時と同じ一定のモーラ長（120ms±15、休止180ms）に並べ直し、F0目標をモーラごとに伸縮した複製を学習に加えます。同梱モデルの検証では、プラン時間でのF0相関が0.59から0.75に上がりました。
- `--f0-dilations`: 受容野を広げて文全体の抑揚の流れを学習させます。
