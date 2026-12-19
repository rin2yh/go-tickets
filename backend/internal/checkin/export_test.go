package checkin

// テストから内部の関数を呼ぶための別名。
var (
	DeriveToken    = deriveToken
	NormalizeToken = normalizeToken
)

func (k Key) Fingerprint() string { return k.fingerprint() }
