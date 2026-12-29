<div align="center">

[English](README.md) | **[简体中文](README_cn.md)** | 日本語 | [한국어](README_ko.md) | [Русский](README_ru.md) | [Español](README_es.md)

</div>

<div align="center">

# TestSecScan

**分散型脆弱性診断システム**

Web / ホスト脆弱性スキャン · AI ペネトレーションエージェント · コード監査 · SCA · MCP 自動化

[リリースダウンロード](https://github.com/xsssql/TestSecScan/releases)
· [クイックスタート](#クイックスタート)
· [分散デプロイ](#分散デプロイ)
· [自動化連携](#自動化連携)
· [ソースからビルド](#ソースからビルド)

</div>

> 本ツールは、明示的な書面による許可を得たセキュリティテストの場面でのみ使用できます。使用前に本文書末尾の[コンプライアンスに関する声明](#コンプライアンスに関する声明)をお読みください。
> スクリーンショット内のスキャン対象はすべてテスト環境です。

## 目次

- [概要](#概要)
- [画面プレビュー](#画面プレビュー)
- [全体アーキテクチャ](#全体アーキテクチャ)
- [機能一覧](#機能一覧)
- [クイックスタート](#クイックスタート)
- [ノードとコンポーネントの説明](#ノードとコンポーネントの説明)
- [分散デプロイ](#分散デプロイ)
- [自動化連携](#自動化連携)
- [POC テンプレート](#poc-テンプレート)
- [ソースからビルド](#ソースからビルド)
- [アップグレード](#アップグレード)
- [よくある質問](#よくある質問)
- [コンプライアンスに関する声明](#コンプライアンスに関する声明)

## 概要

TestSecScan は、**コントローラ、デスクトップ GUI、スキャンノード、AI ペネトレーションエージェント**の 4 つの部分からなる分散型脆弱性診断システムです。

Web 資産の収集、POC 脆弱性スキャン、ホストのポート・サービス識別、フィンガープリント、コード監査、SCA コンポーネント分析、AI によるペネトレーション検証、レポート出力を、同一のタスク体系にまとめています。GUI は操作と表示を担当し、コントローラはスケジューリングとデータを担当し、スキャンノードと AI ペネトレーションエージェントが実行を担当します。3 者は別々のマシンに配置してスケールアウトできます。HTTP API と MCP（Model Context Protocol）インタフェースも提供しており、CI/CD パイプラインへの組み込みや、LLM エージェントによる駆動が容易です。

**主な特長**

- **分散アーキテクチャ**：コントローラが統一的にスケジューリングし、スキャンノードと AI ペネトレーションエージェントは複数マシンに配置可能。コンポーネント間は mTLS（TLS 1.3 + HTTP/2 相互認証）で通信し、証明書は自動発行・自動更新されます。
- **多様な POC 形式**：YAML、Go（ホットロード）、WASM（サンドボックス）の 3 種類のテンプレートに対応。数万件規模の POC ライブラリを内蔵し、オンライン編集・単発テスト・POC ストア経由の配信が可能です。
- **Web とホストの両方をスキャン**：Web 側は POC スキャン、クローラ、パッシブプロキシ収集、フィンガープリントとバージョンマッチングをカバー。ホスト側はポートスキャン、サービス識別、コンポーネント脆弱性、弱認証情報の検査をカバーします。
- **AI ペネトレーションエージェント**：大規模言語モデル駆動の ReAct 型ペネトレーション検証により、「脆弱性の発見」を「悪用可能性の確認」まで進め、タスク単位のペネトレーションレポートを生成します。
- **コード監査と SCA**：ルールマッチング + AST プロシージャ間テイント解析 + 依存コンポーネント脆弱性（SCA）の照合。
- **自動化に対応**：HTTP API、CI/CD スキャンゲート、MCP サービス（200 以上のツール）。
- **中英バイリンガル**：画面・ログ・CLI ヘルプはすべて中国語と英語に対応。

## 画面プレビュー

| | |
|---|---|
| <img src="docs/images/overview.png" alt="システム全体"> | <img src="docs/images/task-template.png" alt="新規 Web タスク：スキャンテンプレート"> |
| システム全体 | 新規 Web タスク：スキャンテンプレートの選択 |
| <img src="docs/images/scan-result.png" alt="スキャン結果"> | <img src="docs/images/vuln-detail.png" alt="脆弱性詳細"> |
| スキャン結果（リアルタイムマッチ結果ツリー + タスク詳細） | 脆弱性詳細（リクエスト / レスポンスメッセージ） |
| <img src="docs/images/host-scan.png" alt="ホストスキャン"> | <img src="docs/images/ai-agent.png" alt="AI ペネトレーションエージェント"> |
| ホストスキャン：内蔵スキャンテンプレート | AI ペネトレーションエージェント：セッション履歴とタスク履歴 |

<details>
<summary>その他の画面（クリックで展開）</summary>

| | |
|---|---|
| <img src="docs/images/task-list.png" alt="タスク一覧"> | <img src="docs/images/task-advanced.png" alt="詳細設定"> |
| タスク一覧 | 新規 Web タスク：詳細設定 |
| <img src="docs/images/passive-proxy.png" alt="パッシブプロキシ設定"> | <img src="docs/images/poc-list.png" alt="POC テンプレート一覧"> |
| パッシブプロキシ、ポートリスニング、許可/拒否リスト | POC テンプレート一覧 |
| <img src="docs/images/host-vuln-template.png" alt="ホスト脆弱性テンプレート編集"> | <img src="docs/images/poc-store.png" alt="POC ストア"> |
| ホスト脆弱性テンプレート編集 | POC ストア |
| <img src="docs/images/fingerprint.png" alt="フィンガープリント"> | <img src="docs/images/ca-rules.png" alt="コード監査ルール"> |
| フィンガープリント | コード監査ルール |
| <img src="docs/images/sca-lib.png" alt="SCA コンポーネントライブラリ"> | <img src="docs/images/cve-lib.png" alt="CVE 脆弱性ライブラリ"> |
| SCA コンポーネントライブラリ | CVE 脆弱性ライブラリ |
| <img src="docs/images/ai-prompts.png" alt="プロンプトグループ設定"> | <img src="docs/images/mcp.png" alt="MCP インタフェース"> |
| AI ペネトレーションエージェント：プロンプトグループ設定 | MCP インタフェース |
| <img src="docs/images/brute.png" alt="ブルートフォース"> | <img src="docs/images/stress-report.png" alt="負荷テストレポート"> |
| ブルートフォース：パケットと変数の設定 | 負荷テストレポート |
| <img src="docs/images/plugin-store.png" alt="プラグインストア"> | <img src="docs/images/plugin-config.png" alt="内蔵プラグイン設定"> |
| プラグインストア | 内蔵プラグイン設定 |
| <img src="docs/images/path-scan.png" alt="ディレクトリスキャン辞書"> | <img src="docs/images/encoding.png" alt="エンコード / デコード"> |
| ディレクトリスキャン辞書 | エンコード / デコード |

</details>

## 全体アーキテクチャ

```
デスクトップ GUI   TestSecScanGui          タスクオーケストレーション、結果表示、システム設定。コントローラにのみ接続し、スキャンは実行しない
      │  mTLS（TLS 1.3 + HTTP/2 相互認証）、デフォルトポート 8812
      ▼
コントローラ       TestSecController       タスクキューとスケジューリング、脆弱性 DB と結果、証明書発行、HTTP API、MCP サービス
      │
      ├─ mTLS ──▶  スキャンノード（TestSecScanClient、複数台配置可）
      │            POC / クローラ / パッシブプロキシ / ホストスキャンを実行
      │
      ├─ mTLS ──▶  AI ペネトレーションエージェント（TestSecScanAiAgent、複数台配置可）
      │            LLM 駆動の脆弱性検証、コード監査、SCA
      │
      └─ HTTPS ─▶  公式クラウドサービス（TestSecVulnService、オプション）
                   POC / プラグインストア、脆弱性 DB 同期、リバースコネクションプラットフォーム、オンラインアップグレード
```

| コンポーネント | プロジェクトディレクトリ | 実行ファイル | 職責 |
|---|---|---|---|
| デスクトップ GUI | `TestSecScanGui` | `TestSecScan` | Electron + Vue 3 デスクトップアプリ。操作と表示を担当。スタンドアローンモードではローカルのコントローラ・スキャンノード・AI エージェントを起動 |
| コントローラ | `TestSecController` | `TestSecController` | システムのハブ：登録と証明書、タスクキューとスケジューリング、脆弱性と結果の保存、POC ライブラリ、HTTP API、MCP サービス |
| スキャンノード | `TestSecScanClient` | `TestSecScanClient` | 実際の作業を担当：Web / ホストスキャン、クローラ、パッシブプロキシ、ブルートフォース、負荷テスト |
| AI ペネトレーションエージェント | `TestSecScanAiAgent` | `TestSecScanAiAgent` | AI ペネトレーションセッション、コード監査、SCA 分析を実行 |
| アップデータ | `TestSecScanUpdater` | `TestSecScanUpdater` | ポータブル版とオンラインアップグレードのプログラム置換実行体 |

通信とセキュリティの仕組み：

- コントローラは内蔵 CA を兼ねます。ノード・GUI・AI エージェントは初回登録時に鍵を自動生成して証明書を申請するため、**コントローラから証明書をコピーする必要はありません**。登録後は各コンポーネントがそれぞれの証明書で通信します。
- 証明書の有効期間：ノード証明書 30 日、CA 10 年、サーバー証明書 5 年。残り 7 日を切ると自動更新します。
- 登録パスフレーズは `tss1_` で始まり、コントローラはハッシュのみ保存します。登録ウィンドウ（デフォルト 2 時間、最長 24 時間）と長期登録トークン（デフォルト 90 日、`gui` / `scan` / `ai` ロールに限定可能）に対応します。
- 「パスフレーズ不要の登録ウィンドウ」（固定 10 分）と送信元 IP 許可リスト（`ctl.AllowSourceIPs`）に対応します。

## 機能一覧

### Web スキャン

- **ターゲット収集**：URL（HTTP / WebSocket / SSE）の手動追加、またはパッシブプロキシによるブラウザトラフィックの収集。「パケット傍受」タブでは、プロキシされたリクエストを傍受・改変できます。
- **POC スキャン**：スキャンテンプレートまたは厳選 POC リストで実行し、特定 POC の除外に対応。ローカル CVE ライブラリのバージョンマッチングも有効化できます。
- **クローラと増分スキャン**：自動クローラ（深さ 1–10）、増分スキャン、定期タスク。
- **資産識別**：サイトフィンガープリントのフィルタリングと能動的なフィンガープリント検出、バージョンマッチング、リアルタイムの機密情報検出。
- **スコープ制御**：ドメイン許可/拒否リスト、マッチ & リプレイスルール、Cookie とカスタムヘッダー、Hosts、スキャン範囲の限定、スキップ設定。
- **スケジューリング**：マルチノード分散スキャン、スキャン優先度、並列 / タイムアウト / リトライ制御。

### ホストスキャン

- ターゲットは IP・ドメイン・CIDR・URL に対応し、ターゲットとポートの除外も可能です。
- TCP / SYN ポートスキャン、ping と ARP による生存確認、バナー取得とサービス識別。
- 内蔵ホストスキャンテンプレート：TOP100 クイックスキャン、よく使うポートの標準スキャン、全ポート詳細スキャン、Web サービスフィンガープリントスキャン、イントラネット弱認証情報の特化スキャン、ping 無視のダイレクトスキャン、TOP1000 標準スキャンなど。
- ホストコンポーネントテンプレート検出と CVE バージョン範囲マッチング。オプションで弱認証情報の試行（Redis、FTP、MongoDB、Memcached、HTTP Basic）と UDP コンポーネント検出（DNS、SNMP、NTP）に対応。

### フィンガープリント

独立したフィンガープリントタスクで、トップページ・`favicon.ico`・`robots.txt` の検出は固定、深掘り検出はオプションです。ルールライブラリは `lang` / `app` / `server` / `os` / `waf` / `cdn` / `device` の 7 つの軸で構成され、約 1.2 万件のルールを内蔵し、カスタムルールの追加や有効/無効の切り替えに対応します。

### POC テンプレート

- テンプレート一覧、POC ストア、スキャンテンプレート管理。
- 内蔵の Web テンプレートエディタ、ホストテンプレートエディタ、Go テンプレートと WASM テンプレートプロジェクト、単発の「テスト検証」に対応。
- 深刻度、CVE 番号、CWE、CVSS、影響コンポーネント、多言語テキストなどのメタデータに対応。テンプレートは署名してストアから配信できます。

### コード監査と SCA

- ソースパッケージ（`.zip` / `.rar` / `.7z` / `.tar.gz` / `.gz`）をアップロードすると、AI ペネトレーションエージェントが監査を実行します。
- ルールマッチング（正規表現 / 複数キーワード + パスフィルタ）+ AST プロシージャ間テイント解析。PHP、Python、Java、JavaScript / TypeScript、Go、C / C++、C#、Ruby などの言語に対応。
- SCA：監査パッケージ内の依存マニフェストを解析し、オフライン SCA 脆弱性ライブラリと照合します。
- 監査結果は深刻度とステータスの設定、抑制（除外）リストへの追加、AI 修正提案の生成、POC の一括構築が可能です。

### AI ペネトレーションエージェント

- **ノード管理**：オンラインの AI エージェントの CPU / メモリ負荷を確認し、自動または指定ノードで実行。
- **セッション**：スキャン結果の脆弱性を右クリックして「AI 分析」で検証セッションを開始。自由対話と設定セルフチェックに対応し、セッション履歴とタスクレポートを確認でき、終了後も追加質問が可能です。
- **設定可能**：プロンプトグループ、スキルライブラリ、内蔵ツール、外部ツール呼び出し、エンジニアリングフロー図。
- **安全制約**：セーフモード、危険操作の確認、外部ツールの署名。
- **モデル接続**：OpenAI Chat Completions、OpenAI Responses、Anthropic Messages の 3 種類のプロトコルに対応し、BaseURL のカスタマイズが可能です。

### その他のツール

- **リバースコネクション（OOB）プラットフォーム**：DNSLog、ICMP、TCP、UDP の 4 種類のコールバック記録。テンポラリドメインとポートリスニングに対応。
- **パケットリプレイとブルートフォース**：Intruder 方式の HTTP ブルートフォース。クラスターボム（デカルト積）とピッチフォークの 2 モード、ヒットキーワード判定に対応。
- **負荷テスト**：固定並列、固定レート、固定総量の 3 種類の負荷モデル。KPI、エラー分布、リクエスト単位の明細を出力します。
- **ディレクトリスキャン**：ディレクトリ辞書テンプレートの管理とスキャン。
- **グローバル Hook 設定**：キーワードごとのトラフィックキャプチャルールを設定し、ヒットしたトラフィックを確認できます。
- **動的プラグイン**：プラグインストア、プラグインディレクトリごとのサンドボックス権限、コントローラローカル署名。
- **レポート出力**：HTML / Markdown / Word / PDF。

## クイックスタート

### ダウンロードとインストール

[Releases](https://github.com/xsssql/TestSecScan/releases) からお使いのプラットフォームのパッケージをダウンロードしてください：

| プラットフォーム | パッケージ | 説明 |
|---|---|---|
| Windows x64 / x86 | `TestSecScan-<バージョン>-x64-setup.exe`、`-ia32-setup.exe` | NSIS ウィザード形式のインストーラー。インストール先を選択可能 |
| Windows | `TestSecScan-<バージョン>-windows-amd64-portable.zip` | ポータブル版。解凍してすぐ使用可能 |
| Linux amd64 / arm64 | `TestSecScan-<バージョン>-linux-<アーキテクチャ>-portable.zip` | ポータブル版。解凍後、ランチャー `testsecscan.sh` を実行 |
| macOS amd64 / arm64 | `TestSecScan-<バージョン>-darwin-<アーキテクチャ>-portable.zip` | ポータブル版（未署名パッケージ） |

ファイル名は Releases ページの実際の公開内容が基準です。リリースパッケージにはコントローラ・スキャンノード・AI ペネトレーションエージェント・アップデータが同梱されており、追加のダウンロードは不要です。インストールルートの構成：

```
<インストールルート>/
├─ TestSecScan                 # デスクトップ GUI
├─ Controller/                 # コントローラ（CtlConfig/ 設定とデータ、log/ ログ）
├─ ScanNode/                   # スキャンノード（ScanConfig/ 設定）
├─ AiAgent/                    # AI エージェント（AiConfig/ 設定）
└─ TestSecScanUpdater          # アップデータ
```

実行環境：Windows 10 以上、または主要な Linux / macOS ディストリビューション。デスクトップは Electron 42 ベースです。

### スタンドアローンモード（デフォルト）

1. GUI を起動し、《ユーザー規約》と《プライバシーポリシー》を読んで同意します。
2. デフォルトはスタンドアローンモードで、GUI がローカルのコントローラ・スキャンノード・AI エージェントを自動起動するため、手動設定は不要です。
3. 初回起動時には「クイックスタート」ガイドが表示され、以降は「バージョン情報」メニューからいつでも再表示できます。

### 最初の Web スキャン

製品内蔵の推奨フロー（パッシブトラフィック収集方式）：

1. **パッシブトラフィックリスニングを開始**：「新規 Web タスク」を開き、「タスク設定 > パッシブトラフィックポートリスニング設定」で「開始」をクリック。
2. **ルート証明書をインストール**：「ルート証明書を自動インストール」をクリックし、MITM ルート証明書をスキャンノードのあるマシンにインストールします。HTTPS トラフィックをプロキシする前提条件です。
3. **ブラウザのプロキシを設定**：ブラウザのプロキシをリスニングアドレス（デフォルトポート `8890`）に向けます。
4. **スキャンする URL をチェック**：「スキャン URL」タブに切り替え、スキャンしたい URL にチェックを入れます（ここで手動追加も可能）。
5. **保存して開始**：「タスク設定2」でスキャンテンプレートを選択、「詳細設定」でタスク名を入力し、「保存して開始」をクリック。
6. **結果を確認**：「タスク一覧」を開き、対象タスクを右クリックして「スキャン結果を表示」を選択します。

既知の URL だけをスキャンする場合は、手順 1〜3 を省略し、「スキャン URL」タブで URL を追加して保存して開始するだけです。

### ホストスキャンの実行

「ホスト・Web スキャン > ホストスキャン」を開き、ターゲットを入力（IP / CIDR / ドメイン / URL の混在、複数行ペーストに対応）し、内蔵ホストスキャンテンプレートとスキャン設定を選択して「保存して開始」または「定期タスクに追加」をクリックします。

### AI ペネトレーションエージェントの利用

1. 「AI ペネトレーションエージェント > 設定」でモデルプロバイダを設定します（OpenAI / Anthropic プロトコル互換、BaseURL のカスタマイズ対応）。
2. パネル上部にオンラインノードが表示されていることを確認します。
3. 「スキャン結果」の脆弱性を右クリックして「AI 分析」を選択すると、その脆弱性に対する検証セッションを開始できます。セッション履歴とレポートは「AI ペネトレーションエージェント」パネルで確認できます。

## ノードとコンポーネントの説明

### コントローラ `TestSecController`

コントローラはシステムのハブで、GUI に依存しません。コマンドラインで単独実行できます（サーバーやコンテナへのデプロイに最適）。

```bash
TestSecController            # 引数なしで起動
TestSecController --help     # ヘルプを表示
```

引数なしで起動するとコントローラが実行されます。その他の管理コマンドは以下の通りです（引数は `--flag value` または `--flag=value` 形式）。

よく使う管理コマンド：

| コマンド | 説明 |
|---|---|
| `TestSecController -reg` | コントローラを起動し、10 分間の「パスフレーズ不要」登録ウィンドウを開く（起動時にのみ開く。既に実行中の場合は終了） |
| `TestSecController enroll open [--hours 2] [--countdown 10] [--max-uses 0] [--no-start]` | 登録ウィンドウを開いて登録パスフレーズを生成。`--hours` は最長 24、`--countdown 0` は待機なし、`--max-uses` は登録可能ノード数の上限、`--no-start` はパスフレーズの生成のみ |
| `TestSecController enroll close` | 登録ウィンドウを閉じ、ウィンドウ用パスフレーズを失効させる（登録済みノードには影響しません） |
| `TestSecController token new [--role gui\|scan\|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]` | 長期登録トークンを生成。`--role` 空欄はロール制限なし |
| `TestSecController token list` | トークン一覧を表示（平文は含まれません） |
| `TestSecController token revoke <ID>` | トークンを失効させる（登録済みノードには影響しません） |
| `TestSecController node list` | ノード台帳を表示 |
| `TestSecController node revoke <UUID>` | ノード証明書を失効させます。そのノードは更新 / 再接続できなくなります |
| `TestSecController ca info` | CA 証明書のフィンガープリントと PKI ディレクトリを表示 |

補足：

- `enroll open` が表示する登録パスフレーズは**一度だけ表示されます**。すぐにコピーしてください。デフォルトでは 10 秒のカウントダウン後にコントローラが起動します。既にコントローラが実行中の場合はホットで有効になり、再起動は不要です。
- CLI の言語は環境変数 `TSS_CLI_LANG=cn|en` で強制できます。デフォルトは設定またはシステム言語に従います。

主な設定項目（`Controller/CtlConfig/CtlConfig.yaml`、初回起動時に自動生成、全項目に中国語の説明付き。起動時は不足項目のみ補完し、入力済みの値は上書きしません）：

| 設定キー | デフォルト値 | 説明 |
|---|---|---|
| `ctl.TcpSec.ListenPort` | `0.0.0.0:8812` | ノード / GUI / AI エージェントの接続ポート（mTLS）。ポートが使用中の場合は自動的に繰り上げ |
| `ctl.api.enabled` | `false` | HTTP API サービスを有効にするか |
| `ctl.api.listen` | `:8443` | HTTP API / MCP のリッスンアドレス |
| `ctl.api.httpEnabled` | `false` | 同一ポートで HTTP 平文も受け付けるか |
| `ctl.api.mcp.enabled` | `false` | MCP サービスを有効にするか（エンドポイントのデフォルトは `/mcp`） |
| `ctl.AllowSourceIPs` | 空 | グローバル送信元 IP 許可リスト（単一 IP または CIDR）。ノード接続・パッシブトラフィック・API で共用。空は全送信元許可 |
| `ctl.ScanningRange` | 空 | デフォルトのスキャン範囲制限。範囲外スキャンを防止 |
| `ctl.DBConf.DatabaseType` | `sqlite` | データベース種類：`sqlite`（デフォルト）/ `mysql`（5.6.5+）/ `postgres`（9.6+） |
| `ctl.intranetDeploy` | `false` | `true` はイントラネット配置：公式クラウドサービスに接続せず、クラウドコンテンツも取得しません |
| `Language` | システムに従う | 画面とログの言語：`cn` / `en` |

その他の関連ファイル：プロンプトグループ / スキルライブラリ / プロバイダグループは `CtlConfig/ai/*.json`。ノードごとの個別設定は `CtlConfig/nodes/<ノードUUID>.yaml`。内蔵 CA と証明書は `certs/tcpsec` にあります。

### スキャンノード `TestSecScanClient`

```bash
# コントローラのアドレスと登録パスフレーズを書き込んでから起動
TestSecScanClient -controller <コントローラIP>:8812 -token <登録パスフレーズ>
```

`ScanConfig/ScanConfig.yaml` に書き込んでから直接起動することもできます：`scan.ControllerAddr`（コントローラアドレス。空欄は `127.0.0.1:8812` にフォールバック）、`scan.TcpSec.EnrollToken`（登録パスフレーズ）、`scan.TcpSec.CertDir`（証明書ディレクトリ、デフォルト `certs/scannode`）。`-controller` と `-token` 以外の引数は無視されます。

スキャンノードが担当する実際の作業：POC スキャン、クローラ、パッシブプロキシとトラフィック傍受、ホストのポート・コンポーネント検出、フィンガープリント検出、ブルートフォース、負荷テスト。

### AI ペネトレーションエージェント `TestSecScanAiAgent`

```bash
TestSecScanAiAgent -controller <コントローラIP>:8812 -token <登録パスフレーズ>
```

設定ファイルは `AiConfig/AiAgent.yaml`：`ai.ControllerAddr`、`ai.TcpSec.EnrollToken`、`ai.TcpSec.CertDir`（デフォルト `certs/aiagent`）。AI ペネトレーションエージェントは純 Go 実装（`CGO_ENABLED=0`）でクロスコンパイル可能です。モデルは内蔵しておらず、設定されたプロバイダが提供します。

### デスクトップ GUI

GUI には 2 つの実行モードがあり、`GuiConfig/config.yaml` の `config.SingleModeConfig.RunMode` で決まります。モード変更は次回起動時に有効になります：

| モード | 値 | 動作 |
|---|---|---|
| スタンドアロン配置（デフォルト） | `single` | 起動時にローカルのコントローラ・スキャンノード・AI エージェントを起動 |
| 分散 | `distributed` | リモートコントローラにのみ接続し、ローカルコンポーネントは起動しない |

よく使う起動パラメータ：`--help` はヘルプ表示。`--debug`（`-d`、`--no-components`、`--skip-components`、`--skip-nodes`、`--tss-debug` も同様）はデバッグモードで、起動時にローカルの三端を起動せず、画面だけを調整できます。グローバルショートカット `Ctrl+Shift+I` で開発者ツールを切り替えられます。

## 分散デプロイ

### 適用シーン

- スキャンノードを異なるネットワークセグメントに配置し、ターゲットに近い場所からアクセスしたい場合。
- ノードを増やして並列性を高めたい場合や、AI ペネトレーションエージェントを LLM API にアクセスできるマシンに单独配置したい場合。
- サーバーで GUI なしのコントローラを実行し、複数人が GUI からリモート接続する場合。

### ポート一覧

| ポート | 方向 | 用途 |
|---|---|---|
| 8812/TCP | ノード・GUI・AI エージェント → コントローラ | コントローラへの接続（mTLS）。`ctl.TcpSec.ListenPort` に対応 |
| 8443/TCP | API / MCP クライアント → コントローラ | HTTP API と MCP（デフォルト無効、有効化後にリッスン） |
| 8890/TCP | ブラウザ → スキャンノード | パッシブトラフィックプロキシのリスニング（タスク単位、画面で変更可） |
| 443/TCP | コントローラ → 公式クラウドサービス | ストア、ライブラリ同期、オンラインアップグレード（オプション。イントラネット配置モードでは接続しません） |

### デプロイ手順

**ステップ 1：コントローラ側のマシンで登録パスフレーズを生成**

```bash
# 方法 A：登録ウィンドウを開いて登録パスフレーズを生成（デフォルト 2 時間有効）、その後コントローラを起動
TestSecController enroll open

# 方法 B：コントローラを起動し、10 分間の「パスフレーズ不要」ウィンドウを開く
# （ウィンドウ期間中はノードがコントローラの IP + ポートだけで登録できます）
TestSecController -reg
```

ターミナルには登録パスフレーズ（`tss1_` で始まる）とノード接続コマンドが表示されます。**パスフレーズは一度だけ表示される**ので、すぐにコピーしてください。同じパスフレーズは有効期間内に複数のノードを登録できます。

**ステップ 2：ノード側のマシンで登録して起動**

```bash
# スキャンノード
TestSecScanClient -controller <コントローラIP>:8812 -token <登録パスフレーズ>

# AI ペネトレーションエージェント
TestSecScanAiAgent -controller <コントローラIP>:8812 -token <登録パスフレーズ>
```

初回登録時にノードは鍵を自動生成して証明書を申請するため、コントローラから証明書をコピーする必要はありません。登録後はノードが独立した証明書を使用し、パスフレーズに依存しなくなります。

**ステップ 3：GUI の接続（オプション）**

GUI で「設定 > 実行設定 > 実行モード設定 > 分散モード」を開き、コントローラの IP・ポート・登録パスフレーズを入力して「コントローラに登録」をクリックします。GUI はコマンドライン不要です。

**ステップ 4：検証**

```bash
TestSecController node list      # ノード台帳を表示
TestSecController ca info        # CA 証明書のフィンガープリントを表示
```

### 日々の運用管理

- **長期トークン**：ノードを頻繁に登録する場合は、`token new` で長期登録トークンを生成（デフォルト 90 日）し、`token list` / `token revoke <ID>` で管理します。長期トークンは GUI の「コントローラに登録」にも使えます。
- **ノードの削除**：`node revoke <UUID>` でノード証明書を失効させます。そのノードは更新・再接続できなくなります。
- **送信元の制限**：`ctl.AllowSourceIPs` に許可する IP や CIDR を記入します。空欄は制限なしです。
- **ポート変更**：`ctl.TcpSec.ListenPort` を変更してコントローラを再起動します。ノード側の `-controller` も併せて変更します。

### GUI なしのデプロイ（サーバー / CI）

コントローラは GUI に依存せず、单独でデプロイできます：

1. コントローラのバイナリを用意し、`TestSecController` を直接実行します。
2. `CtlConfig/CtlConfig.yaml` で API を有効化：`ctl.api.enabled: true`。必要に応じて `ctl.api.listen` を設定。MCP を使う場合は `ctl.api.mcp.enabled` も有効化します。
3. API アカウント：最初の管理者アカウントは `admin` で、初期パスワードはランダム生成され、コントローラの**初回起動時**に赤い ERROR ログとして一度だけ出力されます（「已创建初始管理员账号」を検索）。`ctl.api.auth.apiKeys` に API Key を事前設定することもできます（初回起動時のみインポート）。
4. ノードの登録は上記と同様です。その後は HTTP API または MCP でタスクの作成と結果の取得を行います。

## 自動化連携

### HTTP API

API サービスはデフォルトで無効です。有効化は `ctl.api.enabled: true`、または GUI の「設定 > API 設定」から行います。リッスンアドレスのデフォルトは `:8443`（HTTPS、自己署名証明書）です。

| 認証方式 | 使い方 | 適用場面 |
|---|---|---|
| JWT | `Authorization: Bearer <token>`。`POST /api/v1/auth/login` で取得 | 人間の操作、短期スクリプト |
| API Key | `X-Api-Key: tss-xxxxx`。GUI「設定 > API 設定 > API Key」で作成。平文は作成時に一度だけ表示 | サービス間呼び出し、長期自動化 |

各エンドポイントには独立した権限コードがあり、権限コード一覧は GUI の権限グループ編集画面で確認できます。エンドポイント一覧は `GET /api/v1/apidoc` で取得でき、すべての MCP ツールは `POST /api/x/<ツール名>` からも呼び出せます。

```bash
BASE=https://127.0.0.1:8443

# ログインして JWT を取得（自己署名証明書の環境では -k を追加）
TOKEN=$(curl -sk $BASE/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<パスワード>"}' | jq -r .data.token)

# Word レポートをエクスポート
curl -sk "$BASE/api/report/export" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"<タスクID>","Format":"docx","Lang":"cn"}' | jq -r .data.Data.Data | base64 -d > report.docx
```

### CI/CD ゲート

パイプライン向けの 2 つのエンドポイント：`POST /api/v1/ci/scan` はスキャンタスクを作成し、`GET|POST /api/v1/ci/gate` はゲート判定を行います。

```bash
TSS_KEY=tss-xxxxxxxx

# スキャンタスクを作成（StartNow はデフォルト true：作成と同時にキューへ）
TASK=$(curl -sk -X POST "$BASE/api/v1/ci/scan" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Urls":["https://staging.example.com"],"TaskName":"ci-main-1234"}')
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')

# ゲート判定：FailOn は critical/high/medium/low をカンマ区切りで指定。デフォルト critical,high
GATE=$(curl -sk "$BASE/api/v1/ci/gate" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"'$TASKIDE'","FailOn":"critical,high"}')
echo "$GATE" | jq -r '.data.Finished, .data.Gate, .data.Reasons[]?'
# .data.Finished=true までポーリング。.data.Gate=pass が合格
```

`Gate` の値は `pass` / `fail` / `pending`：タスクが未終了の場合は `pending` かつ `Finished=false` を返すので、後で再試行してください。完全な例は GUI「設定 > API 設定 > CI/CD 接入」にあります。

### MCP

MCP サービスは Streamable HTTP（プロトコルバージョン `2025-06-18`）ベースで、システムのほとんどの機能をツールとして公開します。タスク・脆弱性・コード監査・アセットマッピング・AI ペネトレーション・ノード・POC・フィンガープリント・リバースコネクション・ブルートフォース・負荷テスト・プラグインなど 20 以上のドメイン、合計 200 以上のツールをカバーします。

| 項目 | 値 |
|---|---|
| エンドポイント | `https://<コントローラIP>:8443/mcp`（自己署名証明書のため、クライアントは証明書検証をスキップする必要があります） |
| 認証 | `X-Api-Key: <API Key>` または `Authorization: Bearer <JWT>` |
| 権限 | 呼び出し側は `mcp:read` / `mcp:write` 権限コードが必要。書き込みツールには `mcp:write` が必要 |
| トランスポート | SSE 下りストリームに対応（サーバープッシュと進捗通知） |

有効化：GUI の「MCP インタフェース」ページで「MCP サービスを有効化」をオンにし、「保存してサービスを再起動」をクリックします。または設定で `ctl.api.mcp.enabled` を有効にします。クライアント設定例：

```json
{
  "mcpServers": {
    "testsecscan": {
      "url": "https://127.0.0.1:8443/mcp",
      "headers": { "X-Api-Key": "tss-xxxxxxxx" },
      "transport": "http"
    }
  }
}
```

## POC テンプレート

### テンプレートの種類

| 種類 | 場所（コントローラディレクトリ配下） | 特徴 |
|---|---|---|
| YAML | `poc/yaml/**/*.yaml` | 宣言型。リクエスト手順とマッチルールを記述。数が最多 |
| Go | `poc/go/<VulnIde>.go` | インタプリタがホットロード。複雑な検証ロジックに適する |
| WASM | `poc/wasm/` | サンドボックスで実行。署名後にロード |

### YAML テンプレートの例

内蔵テンプレート「JBoss JMX Console 未認証アクセス」の例（抜粋）：

```yaml
VulnIde: vuln-cve-2010-0738
CVEId: CVE-2010-0738
ScanCategory: web
Level: high
Enabled: true
TestDepth: single-domain
RequestConfigs:
  - Method: GET
    Url: /jmx-console/
    Remark: JBoss 4/5/6 の JMX 管理コンソール入口。認証未設定なら直接アクセス可能
  - Method: GET
    Url: /web-console/
MatchRules:
  - MatchType: text             # text / regex / hex / status / expr / time / similarity / oob
    ResponseIndex: -100         # -100 は任意のレスポンス、-1 は最後、0..n は n 番目のリクエストのレスポンス
    Target: body
    Condition: contains_any     # contains / not_contains / equals / contains_any / regex など
    Content: |-
      JMX Agent View
      JMX Management Console
      HtmlAdaptor
    Logic: and
```

`Url` には `{{BaseURL}}`、`{{scheme}}` / `{{host}}` / `{{port}}` などのプレースホルダーが使えます。カテゴリ別に Web 脆弱性テンプレートとホスト脆弱性テンプレートに分かれます（後者はコンポーネントプローブが駆動し、プロトコル解析と CVE バージョン範囲ルールも含みます）。

### 推奨ワークフロー

1. 「POC テンプレート一覧」のエディタでテンプレートを作成するか、「POC ストア」で既成テンプレートを入手します。
2. 「テスト検証」でターゲットに単発テストを実行します。
3. タスク作成時に厳選した POC を選んで狙い撃ちのスキャンを行う（API / MCP の `PocIds` パラメータ）か、スキャンテンプレートとして保存して再利用します。

## ソースからビルド

### リポジトリ構成

| ディレクトリ | 説明 | オープンソース |
|---|---|---|
| `TestSecScanGui` | デスクトップ GUI（Electron + Vue 3 + TypeScript） | はい |
| `TestSecScanClient` | スキャンノード | はい |
| `TestSecScanAiAgent` | AI ペネトレーションエージェント | はい |
| `TestSecTcpSec` | 共有ライブラリ：mTLS トランスポート、証明書、CLI ヘルプ | はい |
| `TestSecScanUpdater` | アップグレード置換実行体 | はい |
| `TestSecBuild` | リリースビルドツール | はい |
| `TestSecController` | コントローラ | いいえ（リリースパッケージにバイナリ同梱） |
| `TestSecVulnService` | 公式クラウドサービス | いいえ |

コントローラと公式クラウドサービスはオープンソースリポジトリには含まれていません。コントローラは公式リリースパッケージにバイナリとして同梱されています（GUI インストーラーにバンドル済み）ため、**リリースパッケージを使えばフル機能が得られます**。オープンソースリポジトリから自前でビルドする場合、ビルドツールは存在しないコンポーネントを自動的にスキップします：スキャンノード・AI エージェント・アップデータ・GUI はビルドできますが、ビルドした GUI パッケージにはコントローラが同梱されません——フルのスタンドアロン体験には公式リリースパッケージを利用してください。自前ビルドのスキャンノードと AI エージェントは、既存のコントローラに登録して接続できます。

### ビルド環境

| 依存 | バージョン | 説明 |
|---|---|---|
| Go | 1.26 以上 | ワークスペース `go.work` は `go 1.26.0` を宣言。全コンポーネントは純 Go（`CGO_ENABLED=0`）で、どのホストでもクロスコンパイル可能 |
| Node.js | ≥ 22.6 | GUI ビルドのみ必要 |
| pnpm | 11.22.0 | GUI プロジェクトのパッケージマネージャー |
| Xcode Command Line Tools | — | macOS ホストで GUI をビルドする場合のみ必要 |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # 必要に応じてモジュールプロキシを設定
```

### TestSecBuild の使用（推奨）

`TestSecBuild` はカレントディレクトリから上方向に `go.work` を探してリポジトリルートを特定し、コントローラ・スキャンノード・AI エージェント・アップデータのバイナリ、および GUI のインストール版 / ポータブル版のビルドと成果物の整理を行います。

```bash
cd TestSecBuild
go run . --version 1.4.0 --list                 # 先に今回ビルドされるターゲットを確認（実ビルドなし）
go run . --version 1.4.0                       # フル：このホストで生成可能な全ターゲット
go run . --version 1.4.0 --skip-gui            # スキャンノード / AI エージェント / アップデータなどの Go バイナリのみ
go run . --version 1.4.0 --targets windows/amd64     # このプラットフォームの成果物のみ
go run . --version 1.4.0 --targets gui/windows/amd64 # GUI のみ（プラットフォームの Go コンポーネントを自動補完）
go run . --version 1.4.0 --out D:/out          # 成果物のルートをカスタマイズ
```

成果物の構成：

```
release/<バージョン>/<コンポーネント>/<os>/<arch>/<form>/
  controller/windows/amd64/binary/TestSecController.exe   # .sha256.txt が付属
  gui/windows/amd64/portable/*.zip                         # ポータブル版
  gui/windows/amd64/installer/*.exe                        # NSIS インストール版
```

Go バイナリは 7 ターゲットをカバー：Windows amd64 / 386 / arm64、Linux amd64 / arm64、macOS amd64 / arm64。GUI の Windows 成果物（インストール版 + ポータブル版）と Linux ポータブル版は Windows または Linux ホストでビルドできます。**macOS パッケージは macOS ホストでのみビルド可能**で、他のホストでは最後の SKIP サマリーに列挙されます。

### 単一コンポーネントの手動ビルド

```bash
# スキャンノード
cd TestSecScanClient && CGO_ENABLED=0 go build -o TestSecScanClient ./cmd

# AI ペネトレーションエージェント
cd TestSecScanAiAgent && CGO_ENABLED=0 go build -o TestSecScanAiAgent ./cmd
```

### GUI 開発

```bash
cd TestSecScanGui
pnpm install
pnpm dev      # 開発モードで起動
pnpm build    # vite build + electron-builder
pnpm test     # ユニットテスト
```

開発モードではローカルの三端は起動せず、デフォルトで開発者ツールが開きます（「設定 > 実行設定 > 開発者モード」でオフにできます）。三端連携をデバッグする場合は `--components` / `--with-components` 起動パラメータでコンポーネントを起動するか、環境変数 `TSS_COMPONENTS_DIR` でコンポーネントディレクトリを指定します。

## アップグレード

- **オンラインアップグレード**：GUI の「アップグレード」ページで更新を確認・適用します。アップグレードマニフェストは公式クラウドサービスから取得し、署名検証付き。コントローラが各端末へ中継し、GUI はローカルでの自己プッシュ置換に対応しています（`selfpush.enabled: false` で無効化可能）。
- **オフラインアップグレード**：リリースパッケージ内のポータブル zip を `TestSecScan-update.zip` にリネームし、`.sha256.txt` 検証ファイルと共にインストールルートに置くと、アップデータが置換を行います。
- データベースは 1.4.2 バージョン（ホストスキャン公開前）から現在のバージョンへ直接アップグレードできます。

## よくある質問

**ノードが「送信元 IP が許可リストにない」と表示する**
ノードの IP（または CIDR）を `ctl.AllowSourceIPs` に追加してください。

**ノードが登録できない**
まずコントローラログの「送信元 IP 許可リスト」の判定を確認します：許可リストが空でない場合、リスト内の IP のみ許可され、リスト外のノード IP は `403 ip_not_allowed` を受け取ります。これは `-reg` が有効かどうかとは無関係です。さらに登録ウィンドウが期限切れでないか確認し、ウィンドウが閉じている・期限切れの場合は再度 `enroll open` を実行します。

**新規デプロイで登録パスフレーズが見つからない**
新規デプロイの初回起動時、コントローラは 2 時間の登録ウィンドウを自動的に 1 回開きます。パスフレーズはそのログ（`Ctl.TcpSec-70`）と共に一度だけ出力され、GUI 設定ページの「登録の公開」でも確認できます。ウィンドウが閉じた・期限切れの場合は再度 `enroll open` を実行してください。

**同じノードが IP 変更後に接続できない**
コントローラは「同一ノード識別が異なる送信元 IP から接続」を拒否します（`duplicate_identity`）。通常はノードディレクトリ全体を別マシンにコピーした場合や、ノードの出口 IP が変わった場合に発生します。これは証明書の悪用を防ぐ保護機構です：元の出口 IP を復元するか、コントローラで `node revoke <UUID>` を実行してノードを再登録してください。

**証明書の `altnames` が一致しない**
初回登録時にノードは接続先アドレスを自動学習して証明書 SAN に書き込みます。それでもエラーになる場合は、中間のリバースプロキシが Host を書き換えていないか確認してください。

**ポートが使用中**
`ctl.TcpSec.ListenPort` を変更してコントローラを再起動します。ノード側の `-controller` も併せて変更します。

**API / MCP にデフォルトでアクセスできない**
HTTP API と MCP サービスはデフォルトで無効のため、設定または GUI で先に有効化する必要があります。MCP は自己署名証明書を使用するため、クライアント側で「TLS 検証を無視」を有効にするか、「設定 > API 設定」で HTTP 平文アクセスを有効にしてください。

**データベースの切り替え**
`ctl.DBConf.DatabaseType` を `mysql` または `postgres` に変更し、接続情報を記入します。データベースが存在しない場合は自動作成されますが、アカウントにはデータベース作成権限が必要です。

**CLI の出力言語**
デフォルトは設定またはシステム言語に従います。環境変数 `TSS_CLI_LANG=cn|en` で強制指定できます。

## コンプライアンスに関する声明

- 本ソフトウェアはプロフェッショナルなセキュリティテストツールであり、**明示的な書面による許可を得たセキュリティテストの場面でのみ使用できます**（企業内部のセキュリティ評価、許可されたペネトレーションテスト、CTF と教育実験など）。
- 許可なくコンピュータ情報システムに対してスキャン・探索・ペネトレーションテストを行うと、《中華人民共和国サイバーセキュリティ法》《中華人民共和国データセキュリティ法》《中華人民共和国刑法》などの関連法規に違反する可能性があります。
- 利用者は許可された範囲内で本ツールを使用し、自身の使用行為に責任を負う必要があります。不適切な使用によって生じた結果は利用者が負担します。
- 初回起動時に《ユーザー規約》と《プライバシーポリシー》への同意が必要です。規約の内容は公式サイト <https://www.xsssql.com> をご覧ください。

## ライセンス

<!-- TODO: リポジトリには現在 LICENSE ファイルが含まれていません。実際のライセンス条件をここに記載してください。 -->
