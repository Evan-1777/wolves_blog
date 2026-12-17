const MAX_EDGE = 2560;
const SMALL_FILE_BYTES = 256 * 1024;
export const MAX_UPLOAD_BYTES = 20 * 1024 * 1024;
const PHOTO_QUALITY = 0.85;
const SCREENSHOT_QUALITY = 0.92;
const PNG_SIGNATURE = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

type InputKind = "jpeg" | "png";

function readBlob(blob: Blob): Promise<ArrayBuffer> {
  if (typeof blob.arrayBuffer === "function") return blob.arrayBuffer();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as ArrayBuffer);
    reader.onerror = () => reject(reader.error ?? new Error("blob read failed"));
    reader.readAsArrayBuffer(blob);
  });
}

interface DecodedImage {
  source: CanvasImageSource;
  width: number;
  height: number;
  release: () => void;
}

function inputKind(file: File): InputKind | null {
  const type = file.type.toLowerCase();
  if (type === "image/jpeg" || (type === "" && /\.jpe?g$/i.test(file.name))) return "jpeg";
  if (type === "image/png" || (type === "" && /\.png$/i.test(file.name))) return "png";
  return null;
}

async function pngKind(file: File): Promise<"static" | "animated" | "unknown"> {
  try {
    const signature = new Uint8Array(await readBlob(file.slice(0, 8)));
    if (signature.length < 8 || !PNG_SIGNATURE.every((byte, i) => signature[i] === byte)) return "unknown";
    let offset = 8;
    while (offset + 8 <= file.size) {
      const head = new Uint8Array(await readBlob(file.slice(offset, offset + 8)));
      if (head.length < 8) return "unknown";
      const view = new DataView(head.buffer, head.byteOffset, head.byteLength);
      const length = view.getUint32(0);
      const type = String.fromCharCode(head[4], head[5], head[6], head[7]);
      if (type === "acTL") return "animated";
      if (type === "IDAT" || type === "IEND") return "static";
      const next = offset + 12 + length;
      if (next <= offset || next > file.size) return "unknown";
      offset = next;
    }
    return "unknown";
  } catch {
    return "unknown";
  }
}

async function decodeImage(file: File): Promise<DecodedImage> {
  if (typeof createImageBitmap === "function") {
    for (const options of [{ imageOrientation: "from-image" as ImageOrientation }, undefined]) {
      try {
        const bitmap = options ? await createImageBitmap(file, options) : await createImageBitmap(file);
        if (bitmap.width > 0 && bitmap.height > 0) {
          return {
            source: bitmap,
            width: bitmap.width,
            height: bitmap.height,
            release: () => bitmap.close?.(),
          };
        }
        bitmap.close?.();
      } catch {
        // Fall through to the next decoder.
      }
    }
  }
  if (typeof Image === "undefined" || typeof URL.createObjectURL !== "function") {
    throw new Error("image decoding unavailable");
  }
  const url = URL.createObjectURL(file);
  const img = new Image();
  try {
    img.decoding = "async";
    if (typeof img.decode === "function") {
      img.src = url;
      await img.decode();
    } else {
      img.src = url;
      if (!img.complete) {
        await new Promise<void>((resolve, reject) => {
          img.onload = () => resolve();
          img.onerror = () => reject(new Error("image decode failed"));
        });
      }
    }
    if (!img.naturalWidth || !img.naturalHeight) throw new Error("empty image");
    return {
      source: img,
      width: img.naturalWidth,
      height: img.naturalHeight,
      release: () => URL.revokeObjectURL(url),
    };
  } catch (err) {
    URL.revokeObjectURL(url);
    throw err;
  } finally {
    img.onload = null;
    img.onerror = null;
  }
}

function encodeCanvas(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => {
    try {
      canvas.toBlob((blob) => resolve(blob), "image/webp", quality);
    } catch {
      resolve(null);
    }
  });
}

async function isWebpBlob(blob: Blob): Promise<boolean> {
  if (blob.type !== "image/webp" || blob.size < 12) return false;
  const head = new Uint8Array(await readBlob(blob.slice(0, 12)));
  if (head.length < 12) return false;
  const tag = (start: number) => String.fromCharCode(head[start], head[start + 1], head[start + 2], head[start + 3]);
  return tag(0) === "RIFF" && tag(8) === "WEBP";
}

function webpFilename(name: string): string {
  const base = name.slice(Math.max(name.lastIndexOf("/"), name.lastIndexOf("\\")) + 1);
  const dot = base.lastIndexOf(".");
  const stem = dot > 0 ? base.slice(0, dot) : base;
  return `${stem || "image"}.webp`;
}

export async function prepareUploadFile(file: File): Promise<File> {
  if (file.size <= SMALL_FILE_BYTES) return file;
  const kind = inputKind(file);
  if (!kind) return file;
  if (kind === "png" && (await pngKind(file)) !== "static") return file;

  let decoded: DecodedImage | null = null;
  let canvas: HTMLCanvasElement | null = null;
  try {
    decoded = await decodeImage(file);
    const longest = Math.max(decoded.width, decoded.height);
    if (!Number.isFinite(longest) || longest <= 0) return file;
    const scale = longest > MAX_EDGE ? MAX_EDGE / longest : 1;
    const width = Math.max(1, Math.round(decoded.width * scale));
    const height = Math.max(1, Math.round(decoded.height * scale));
    if (typeof document === "undefined") return file;
    canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) return file;
    ctx.imageSmoothingEnabled = true;
    if ("imageSmoothingQuality" in ctx) ctx.imageSmoothingQuality = "high";
    ctx.clearRect(0, 0, width, height);
    ctx.drawImage(decoded.source, 0, 0, width, height);

    const blob = await encodeCanvas(canvas, kind === "png" ? SCREENSHOT_QUALITY : PHOTO_QUALITY);
    if (!blob || blob.size === 0 || !(await isWebpBlob(blob))) return file;

    if (file.size > MAX_UPLOAD_BYTES) {
      if (blob.size > MAX_UPLOAD_BYTES) return file;
    } else if (blob.size * 10 > file.size * 9) {
      return file;
    }

    return new File([blob], webpFilename(file.name), { type: "image/webp", lastModified: file.lastModified });
  } catch {
    return file;
  } finally {
    decoded?.release();
    if (canvas) {
      canvas.width = 0;
      canvas.height = 0;
    }
  }
}
