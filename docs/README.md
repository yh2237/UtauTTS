# UtauTTS ドキュメント

## はじめに
- [インストールと起動](installation.md) - OSごとの手順と必要な環境
- [GUIの使い方](gui.md) - 編集、書き出し
- [Web版（ブラウザ）](web.md) - デスクトップ版との違い
- [設定リファレンス](settings.md) - 表示と動作、音声合成の初期値、ショートカット、辞書設定

## 機能別ガイド
- [日本語以外の読み上げ](multilingual.md) - 多言語音源の使い方と発音形式
- [CLI（コマンドライン）リファレンス](cli.md) - コマンドラインでの合成と一括処理
- [HTTP APIサーバー仕様](server.md) - REST APIのエンドポイントと連携の仕様
- [トラブルシューティング](troubleshooting.md) - よくある不具合と対処
- [ボイスバンク（音源）](voicebank.md) - 音源の追加と同梱音源の利用条件

## 仕組みと開発者向け資料
- [音声合成の仕組み](how-utautts-speaks.md) - 原音の選択、抑揚の予測、波形の接続、発音補正
- [技術設計ガイド](technical-design.md) - システムの構成とデータ構造
- [抑揚モデルの追加](models.md) - 学習済みモデルの置き方
- [モデルの学習手順](model-training.md) - 独自の抑揚モデルの学習
- [開発環境とビルド](building.md) - ソースコードからのビルドとテスト
- [Qt WebAssembly版の構成](wasm-architecture.md) - Web版の非同期通信、仮想ファイルシステム
- [リリーステスト](release-testing.md) - 配布パッケージの作成と検査、更新互換性の確認
- [第三者コードの出典](third-party-provenance.md) - 互換処理で参照した公開実装
- [謝辞](acknowledgments.md) - 利用・参照したプロジェクト、コーパス、論文
- [ライセンスの適用範囲](../LICENSE-SCOPE.md) - 各コンポーネントとライセンスの対応
