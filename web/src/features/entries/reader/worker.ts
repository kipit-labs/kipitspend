// Reads the text of a receipt's photo on the device: PaddleOCR's smallest models on ONNX Runtime's WebAssembly, all of it
// served by the app. The photo goes nowhere.
import * as ort from "onnxruntime-web";
import wasm from "onnxruntime-web/ort-wasm-simd-threaded.wasm?url";
import { PaddleOcrService } from "ppu-paddle-ocr/web";

import { extract, type Found } from "./extract";
import dictionary from "./models/ppocrv6_tiny_dict.txt?url";
import detection from "./models/PP-OCRv6_tiny_det.ort?url";
import recognition from "./models/PP-OCRv6_tiny_rec.ort?url";

/** A photo to read, for a currency of so many decimals; today is the last day it can be of. */
export type Ask = { photo: Blob; places: number; today: string };

const at = (path: string) => new URL(path, self.location.origin).href;
ort.env.wasm.wasmPaths = { wasm: at(wasm) };
ort.env.wasm.numThreads = 1; // more start from blob: scripts, which the app's CSP refuses: the reader would wait for them forever

async function read({ photo, places, today }: Ask): Promise<Found> {
  const reader = new PaddleOcrService({
    model: { detection: at(detection), recognition: at(recognition), charactersDictionary: at(dictionary) },
    session: { executionProviders: ["wasm"] },
    // Each text alone, cut close: by line, a tilted receipt's rows are cut together, read as noise and dropped.
    recognition: { strategy: "per-box", minimumConfidence: 0.3, charactersDictionary: [] },
    detection: { paddingVertical: 0.2, paddingHorizontal: 0.4 },
  });
  await reader.initialize();
  const img = await createImageBitmap(photo, { imageOrientation: "from-image" });
  const scale = Math.min(1, 2560 / Math.max(img.width, img.height));
  const canvas = new OffscreenCanvas(Math.round(img.width * scale), Math.round(img.height * scale));
  canvas.getContext("2d")!.drawImage(img, 0, 0, canvas.width, canvas.height);
  const { lines } = await reader.recognize(canvas);
  return extract(lines, places, today);
}

self.onmessage = async (e: MessageEvent<Ask>) => {
  try {
    self.postMessage(await read(e.data));
  } catch (err) {
    self.postMessage(String(err));
  }
};
