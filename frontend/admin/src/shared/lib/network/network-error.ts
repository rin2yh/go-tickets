// public の shared/lib/network/network-error.ts と同じ内容。直すときは両方を直す。
const NETWORK_FAILURE_MESSAGE = "通信に失敗しました。接続を確かめて、もう一度お試しください";

/**
 * 応答が得られなかった失敗（fetch の TypeError「Failed to fetch」など）。
 * ブラウザの英語の文言をそのまま画面に出さないよう、表示する文言だけ日本語にし、元のエラーは cause に残す。
 */
export class NetworkError extends Error {
  constructor(cause: ErrorOptions["cause"]) {
    super(NETWORK_FAILURE_MESSAGE, { cause });
    this.name = "NetworkError";
  }
}
