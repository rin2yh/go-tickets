// Package dbmodel は、ticket が書くテーブル（ticket_types・registrations）の bob の生成モデルを持つ。
// migrations/*.sql から生成し、手で書かない。設定は同じディレクトリの bobgen.yaml。
//
// CGO_ENABLED=0 は、SQL の解析器（pg_query）を cgo ではなく wasm 版で組ませるため。C のツールチェーンに頼らない。
package dbmodel

//go:generate sh -c "cd ../../.. && CGO_ENABLED=0 go tool bobgen-sql -c internal/ticket/dbmodel/bobgen.yaml"
