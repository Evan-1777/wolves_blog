import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MAX_UPLOAD_BYTES, prepareUploadFile } from "../imageUpload";
import { uploadMediaFile } from "../pages/MediaPage";

const WEBP_HEADER = new Uint8Array([0x52, 0x49, 0x46, 0x46, 0, 0, 0, 0, 0x57, 0x45, 0x42, 0x50]);
const PNG_SIGNATURE = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

function webpBlob(size: number, type = "image/webp") {
  const head = type === "image/webp" ? WEBP_HEADER : new Uint8Array(12);
  return new Blob([head, new Uint8Array(Math.max(0, size - 12))], { type });
}

function inputFile(name: string, type: string, size: number) {
  return new File([new Uint8Array(size)], name, { type, lastModified: 1700000000000 });
}

function pngChunk(type: string, dataLength: number) {
  const out = new Uint8Array(12 + dataLength);
  const view = new DataView(out.buffer);
  view.setUint32(0, dataLength);
  for (let i = 0; i < 4; i++) out[4 + i] = type.charCodeAt(i);
  return out;
}

function concatBytes(...parts: Uint8Array[]) {
  const out = new Uint8Array(parts.reduce((n, part) => n + part.length, 0));
  let offset = 0;
  for (const part of parts) {
    out.set(part, offset);
    offset += part.length;
  }
  return out;
}

interface EncoderMock {
  bitmapCalls: unknown[][];
  close: ReturnType<typeof vi.fn>;
  drawCalls: unknown[][];
  toBlobCalls: { type?: string; quality?: number }[];
}

function mockEncoder(opts: {
  width?: number;
  height?: number;
  blob?: Blob | null;
  quality?: number;
} = {}): EncoderMock {
  const mock: EncoderMock = {
    bitmapCalls: [],
    close: vi.fn(),
    drawCalls: [],
    toBlobCalls: [],
  };
  const bitmap = { width: opts.width ?? 4000, height: opts.height ?? 3000, close: mock.close } as unknown as ImageBitmap;
  vi.stubGlobal(
    "createImageBitmap",
    vi.fn((...args: unknown[]) => {
      mock.bitmapCalls.push(args);
      return Promise.resolve(bitmap);
    })
  );
  const ctx = {
    imageSmoothingEnabled: false,
    imageSmoothingQuality: "low",
    clearRect: vi.fn(),
    drawImage: vi.fn((...args: unknown[]) => {
      mock.drawCalls.push(args);
    }),
  };
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(
    (() => ctx as unknown as CanvasRenderingContext2D) as unknown as HTMLCanvasElement["getContext"]
  );
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation(
    ((callback: BlobCallback, type?: string, quality?: number) => {
      mock.toBlobCalls.push({ type, quality });
      callback(opts.blob === undefined ? webpBlob(200000) : opts.blob);
    }) as HTMLCanvasElement["toBlob"]
  );
  return mock;
}

class FailingImage {
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  complete = false;
  naturalWidth = 0;
  naturalHeight = 0;
  decoding = "auto";
  set src(_value: string) {}
  decode() {
    return Promise.reject(new Error("decode failed"));
  }
}

describe("prepareUploadFile", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("passes through small files, non-JPEG/PNG assets and animated PNGs", async () => {
    const bitmap = vi.fn();
    vi.stubGlobal("createImageBitmap", bitmap);

    const small = inputFile("small.jpg", "image/jpeg", 100 * 1024);
    expect(await prepareUploadFile(small)).toBe(small);

    for (const [name, type] of [
      ["motion.gif", "image/gif"],
      ["already.webp", "image/webp"],
      ["manual.pdf", "application/pdf"],
    ]) {
      const file = inputFile(name, type, 300 * 1024);
      expect(await prepareUploadFile(file)).toBe(file);
    }

    const apng = new File(
      [concatBytes(PNG_SIGNATURE, pngChunk("IHDR", 13), pngChunk("acTL", 8), pngChunk("IDAT", 300 * 1024))],
      "screen.png",
      { type: "image/png" }
    );
    expect(await prepareUploadFile(apng)).toBe(apng);
    const truncated = new File([concatBytes(PNG_SIGNATURE, pngChunk("IHDR", 13), new Uint8Array(300 * 1024))], "broken.png", {
      type: "image/png",
    });
    expect(await prepareUploadFile(truncated)).toBe(truncated);
    expect(bitmap).not.toHaveBeenCalled();
  });

  it("resizes landscape and portrait JPEG photos with EXIF orientation at photo quality", async () => {
    const photo = inputFile("photo.final.JPG", "image/jpeg", 400 * 1024);
    const mock = mockEncoder({ width: 4000, height: 3000, blob: webpBlob(200 * 1024) });
    const out = await prepareUploadFile(photo);
    expect(out).not.toBe(photo);
    expect(out.name).toBe("photo.final.webp");
    expect(out.type).toBe("image/webp");
    expect(out.size).toBe(200 * 1024);
    expect(mock.bitmapCalls[0]?.[1]).toEqual({ imageOrientation: "from-image" });
    expect(mock.drawCalls[0]?.slice(1)).toEqual([0, 0, 2560, 1920]);
    expect(mock.toBlobCalls[0]).toEqual({ type: "image/webp", quality: 0.85 });
    expect(mock.close).toHaveBeenCalledTimes(1);

    vi.restoreAllMocks();
    const portrait = inputFile("portrait.jpeg", "image/jpeg", 400 * 1024);
    const portraitMock = mockEncoder({ width: 2000, height: 4000, blob: webpBlob(200 * 1024) });
    const portraitOut = await prepareUploadFile(portrait);
    expect(portraitOut.name).toBe("portrait.webp");
    expect(portraitMock.drawCalls[0]?.slice(1)).toEqual([0, 0, 1280, 2560]);
  });

  it("keeps PNG screenshots at their size with higher quality and never upscales", async () => {
    const pngBytes = concatBytes(PNG_SIGNATURE, pngChunk("IHDR", 13), pngChunk("IDAT", 300 * 1024 - 8 - 25 - 12));
    const screenshot = new File([pngBytes], "screen", { type: "image/png" });
    expect(screenshot.size).toBeGreaterThan(256 * 1024);
    const mock = mockEncoder({ width: 1200, height: 800, blob: webpBlob(120 * 1024) });
    const out = await prepareUploadFile(screenshot);
    expect(out.name).toBe("screen.webp");
    expect(mock.drawCalls[0]?.slice(1)).toEqual([0, 0, 1200, 800]);
    expect(mock.toBlobCalls[0]).toEqual({ type: "image/webp", quality: 0.92 });
  });

  it("adopts output only when it saves at least 10% or makes an oversize original compliant", async () => {
    const original = inputFile("edge.jpg", "image/jpeg", 300000);
    mockEncoder({ width: 1000, height: 1000, blob: webpBlob(270000) });
    const adopted = await prepareUploadFile(original);
    expect(adopted).not.toBe(original);
    expect(adopted.type).toBe("image/webp");

    vi.restoreAllMocks();
    mockEncoder({ width: 1000, height: 1000, blob: webpBlob(270001) });
    expect(await prepareUploadFile(original)).toBe(original);

    vi.restoreAllMocks();
    const oversize = inputFile("huge.jpg", "image/jpeg", 21 * 1024 * 1024);
    const withinLimit = Math.floor(19.5 * 1024 * 1024);
    mockEncoder({ width: 3000, height: 2000, blob: webpBlob(withinLimit) });
    const compressed = await prepareUploadFile(oversize);
    expect(compressed).not.toBe(oversize);
    expect(compressed.type).toBe("image/webp");
    expect(compressed.size).toBe(withinLimit);
    expect(compressed.size).toBeLessThanOrEqual(MAX_UPLOAD_BYTES);

    vi.restoreAllMocks();
    mockEncoder({ width: 3000, height: 2000, blob: webpBlob(MAX_UPLOAD_BYTES + 1) });
    expect(await prepareUploadFile(oversize)).toBe(oversize);
  });

  it("returns the original file when encoding is unsupported, empty, non-WebP or decode fails", async () => {
    const file = inputFile("photo.jpg", "image/jpeg", 400 * 1024);

    mockEncoder({ blob: null });
    expect(await prepareUploadFile(file)).toBe(file);

    vi.restoreAllMocks();
    mockEncoder({ blob: new Blob([new Uint8Array(100000)], { type: "image/png" }) });
    expect(await prepareUploadFile(file)).toBe(file);

    vi.restoreAllMocks();
    const fakeHeader = new Blob([new Uint8Array(100000)], { type: "image/webp" });
    mockEncoder({ blob: fakeHeader });
    expect(await prepareUploadFile(file)).toBe(file);

    vi.restoreAllMocks();
    const bitmap = vi.fn().mockRejectedValue(new Error("bad image"));
    vi.stubGlobal("createImageBitmap", bitmap);
    vi.stubGlobal("Image", FailingImage);
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL: vi.fn(() => "blob:fake"),
      revokeObjectURL: vi.fn(),
    });
    expect(await prepareUploadFile(file)).toBe(file);

    vi.restoreAllMocks();
    class FailingImageWithErrorEvent {
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      complete = false;
      naturalWidth = 0;
      naturalHeight = 0;
      decoding = "auto";
      set src(_value: string) {
        queueMicrotask(() => this.onerror?.());
      }
      decode() {
        return Promise.reject(new Error("decode failed"));
      }
    }
    const rejections: unknown[] = [];
    const onUnhandled = (reason: unknown) => {
      rejections.push(reason);
    };
    const nodeProc = (globalThis as unknown as {
      process?: {
        on: (event: string, listener: (reason: unknown) => void) => void;
        off: (event: string, listener: (reason: unknown) => void) => void;
      };
    }).process;
    nodeProc?.on("unhandledRejection", onUnhandled);
    try {
      vi.stubGlobal("createImageBitmap", vi.fn().mockRejectedValue(new Error("bad image")));
      vi.stubGlobal("Image", FailingImageWithErrorEvent);
      vi.stubGlobal("URL", {
        ...URL,
        createObjectURL: vi.fn(() => "blob:fake"),
        revokeObjectURL: vi.fn(),
      });
      expect(await prepareUploadFile(file)).toBe(file);
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(rejections).toHaveLength(0);
    } finally {
      nodeProc?.off("unhandledRejection", onUnhandled);
    }
  });

  it("uploads the processed file once through the single FormData file field and retries cleanly", async () => {
    document.head.innerHTML = '<meta name="csrf-token" content="csrf-test">';
    const original = inputFile("photo.jpg", "image/jpeg", 400 * 1024);
    const mock = mockEncoder({ width: 1600, height: 1200, blob: webpBlob(200 * 1024) });
    const requests: RequestInit[] = [];
    const fetchMock = vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
      requests.push(init ?? {});
      if (requests.length === 1) {
        return Promise.resolve(
          new Response(JSON.stringify({ error: "上传保存失败" }), {
            status: 500,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      return Promise.resolve(
        new Response(
          JSON.stringify({
            id: 7,
            originalName: "photo.webp",
            mimeType: "image/webp",
            kind: "image",
            sizeBytes: 200 * 1024,
            sha256: "hash",
            createdAt: "2026-12-17T00:00:00Z",
            url: "/media/7",
            refs: [],
          }),
          { status: 201, headers: { "Content-Type": "application/json" } }
        )
      );
    });
    vi.stubGlobal("fetch", fetchMock);

    await expect(uploadMediaFile(original)).rejects.toThrow("上传保存失败");
    const created = await uploadMediaFile(original);
    expect(created.url).toBe("/media/7");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    for (const init of requests) {
      expect(init.method).toBe("POST");
      expect(init.body).toBeInstanceOf(FormData);
      const fd = init.body as FormData;
      expect([...fd.keys()]).toEqual(["file"]);
      const sent = fd.get("file") as File;
      expect(sent.name).toBe("photo.webp");
      expect(sent.type).toBe("image/webp");
      expect(sent.size).toBe(200 * 1024);
    }
    expect(mock.toBlobCalls).toHaveLength(2);
  });
});
