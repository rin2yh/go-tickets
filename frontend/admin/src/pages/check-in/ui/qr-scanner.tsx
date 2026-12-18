import { useEffect, useRef, useState } from "react";
import { Result } from "@praha/byethrow";
import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";

interface DetectedBarcode {
  rawValue: string;
}

interface BarcodeDetectorInstance {
  detect(source: HTMLVideoElement): Promise<DetectedBarcode[]>;
}

interface BarcodeDetectorConstructor {
  new (options: { formats: string[] }): BarcodeDetectorInstance;
  getSupportedFormats?(): Promise<string[]>;
}

declare global {
  interface Window {
    BarcodeDetector?: BarcodeDetectorConstructor;
  }
}

type FrameReader = (video: HTMLVideoElement) => Promise<string | null>;

type ScannerStatus = "idle" | "starting" | "scanning";

const SCAN_INTERVAL_MS = 250;

const READER_FAILURE = "QRコードの読み取りを開始できません。";

const MANUAL_GUIDE = "QRコードの内容を下の欄に手入力するか、外付けリーダーで読み取ってください。";

interface CameraHandle {
  session: number;
  stream: MediaStream | null;
  timer: ReturnType<typeof setTimeout> | null;
}

export function QrScanner({ onDetect }: { onDetect: (value: string) => void }) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const cameraRef = useRef<CameraHandle>({ session: 0, stream: null, timer: null });
  const [status, setStatus] = useState<ScannerStatus>("idle");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const camera = cameraRef.current;
    return () => releaseCamera(camera);
  }, []);

  function release() {
    releaseCamera(cameraRef.current);
    if (videoRef.current) videoRef.current.srcObject = null;
  }

  function stop() {
    release();
    setStatus("idle");
  }

  async function start() {
    release();
    const camera = cameraRef.current;
    const session = camera.session;
    setError(null);
    setStatus("starting");

    const stream = await openCamera();
    if (session !== camera.session) return;
    if (Result.isFailure(stream)) {
      fail(stream.error.message);
      return;
    }
    camera.stream = stream.value;
    const video = videoRef.current;
    if (!video) {
      fail("カメラを起動できません。");
      return;
    }
    video.srcObject = stream.value;
    await Result.try({ try: async () => video.play(), catch: () => undefined });

    const reader = await Result.try({
      try: createFrameReader,
      catch: (cause) => (cause instanceof Error ? cause : new Error(READER_FAILURE, { cause })),
    });
    if (session !== camera.session) return;
    if (Result.isFailure(reader)) {
      fail(READER_FAILURE);
      return;
    }
    setStatus("scanning");
    scan(session, video, reader.value);
  }

  function fail(message: string) {
    release();
    setError(`${message}${MANUAL_GUIDE}`);
    setStatus("idle");
  }

  function scan(session: number, video: HTMLVideoElement, reader: FrameReader) {
    const camera = cameraRef.current;
    camera.timer = setTimeout(async () => {
      const value = await readFrame(reader, video);
      if (session !== camera.session) return;
      if (value) {
        stop();
        onDetect(value);
        return;
      }
      scan(session, video, reader);
    }, SCAN_INTERVAL_MS);
  }

  const active = status !== "idle";
  return (
    <div className="space-y-3">
      <video
        ref={videoRef}
        muted
        playsInline
        aria-label="カメラ映像"
        className={active ? "aspect-video w-full max-w-md rounded-lg bg-black" : "hidden"}
      />
      {status === "starting" && <p aria-live="polite">カメラを起動しています。</p>}
      {status === "scanning" && <p aria-live="polite">QRコードをカメラに向けてください。</p>}
      {error && <Alert variant="destructive">{error}</Alert>}
      {active ? (
        <Button variant="outline" size="lg" className="h-11" onClick={stop}>
          カメラを止める
        </Button>
      ) : (
        <Button size="lg" className="h-11" onClick={() => void start()}>
          カメラで読み取る
        </Button>
      )}
    </div>
  );
}

function releaseCamera(camera: CameraHandle) {
  camera.session += 1;
  if (camera.timer !== null) clearTimeout(camera.timer);
  camera.timer = null;
  camera.stream?.getTracks().forEach((track) => track.stop());
  camera.stream = null;
}

async function openCamera() {
  const mediaDevices = navigator.mediaDevices;
  if (!mediaDevices?.getUserMedia)
    return Result.fail(new Error("このブラウザではカメラを使えません。"));
  return Result.try({
    try: async () =>
      mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false }),
    catch: (error) =>
      new Error(cameraErrorMessage(error instanceof DOMException ? error.name : ""), {
        cause: error,
      }),
  });
}

function cameraErrorMessage(name: string) {
  if (name === "NotAllowedError" || name === "SecurityError")
    return "カメラの使用が許可されていません。";
  if (name === "NotFoundError" || name === "OverconstrainedError")
    return "使えるカメラが見つかりません。";
  return "カメラを起動できません。";
}

async function createFrameReader(): Promise<FrameReader> {
  const Detector = window.BarcodeDetector;
  if (Detector && (await supportsQrCode(Detector))) {
    const detector = new Detector({ formats: ["qr_code"] });
    return async (video) => {
      const codes = await detector.detect(video);
      return codes[0]?.rawValue ?? null;
    };
  }

  const { default: jsQR } = await import("jsqr");
  const canvas = document.createElement("canvas");
  return async (video) => {
    const { videoWidth: width, videoHeight: height } = video;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    if (!width || !height || !context) return null;
    canvas.width = width;
    canvas.height = height;
    context.drawImage(video, 0, 0, width, height);
    return jsQR(context.getImageData(0, 0, width, height).data, width, height)?.data ?? null;
  };
}

async function supportsQrCode(Detector: BarcodeDetectorConstructor) {
  if (!Detector.getSupportedFormats) return true;
  const formats = await Detector.getSupportedFormats();
  return formats.includes("qr_code");
}

async function readFrame(reader: FrameReader, video: HTMLVideoElement) {
  const result = await Result.try({ try: async () => reader(video), catch: () => null });
  return Result.isSuccess(result) ? result.value : null;
}
