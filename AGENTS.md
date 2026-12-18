# Agent Rules

このルールに記載の内容は必ず守ること。

## 基本方針

- `internal/`は機能単位で分割する。
- 機能ごとのHandlerとMiddlewareはその機能のパッケージに置く。
- 技術的な共通処理は必要に応じて`x/`に配置する。
- `util`、`utils`、`common`、`shared`、`helper`などの曖昧なパッケージは禁止。
- パッケージ名は原則単数形。
- 不必要な共通化や抽象化は禁止。
- パッケージ間の依存関係は`backend/.go-arch-lint.yml`に従う。
- README.mdへの追記は、利用者向けの基本的な使い方・仕様・セットアップ手順が変わり、既存READMEがその情報を扱う場所である場合に限る。それ以外の作業上の情報や指示は、ルートの`AGENTS.md`、または特定のファイルに結び付くものは`paths`を付けて`.claude/rules/`に記載する。
- テーマ別のルールは`.claude/rules/`にある。各ファイルの frontmatter の`paths`に合うファイルを扱うときは、そのルールにも従う。
