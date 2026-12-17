import { ChangeEvent, useEffect, useState } from "react";
import { Copy, Trash2, Upload } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch } from "../api";
import { prepareUploadFile } from "../imageUpload";
import { Modal } from "../components/Modal";

export interface MediaRef {
  sourceType: string;
  sourceId: number;
  label: string;
  status: string;
}

export interface MediaItem {
  id: number;
  originalName: string;
  mimeType: string;
  kind: "image" | "file";
  sizeBytes: number;
  sha256: string;
  createdAt: string;
  url: string;
  refs: MediaRef[];
}

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export async function uploadMediaFile(file: File): Promise<MediaItem> {
  const prepared = await prepareUploadFile(file);
  const fd = new FormData();
  fd.append("file", prepared);
  return apiFetch<MediaItem>("/media", { method: "POST", body: fd });
}

export function MediaPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [items, setItems] = useState<MediaItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [uploading, setUploading] = useState(false);
  const [deleting, setDeleting] = useState<MediaItem | null>(null);
  const [deleteErr, setDeleteErr] = useState("");

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const res = await apiFetch<{ items: MediaItem[] }>("/media");
      setItems(res.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "加载媒体库失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleUpload = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file || uploading) return;
    setUploading(true);
    setError("");
    try {
      const created = await uploadMediaFile(file);
      setItems((prev) => [created, ...prev]);
      onToast(`已上传 ${created.originalName}`);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof ApiError ? err.message : "上传失败");
    } finally {
      setUploading(false);
    }
  };

  const handleCopy = async (item: MediaItem) => {
    const snippet = item.kind === "image" ? `![${item.originalName}](${item.url})` : `[${item.originalName}](${item.url})`;
    try {
      await navigator.clipboard.writeText(snippet);
      onToast("已复制 Markdown 引用");
    } catch {
      onToast(item.url);
    }
  };

  const confirmDelete = async () => {
    if (!deleting) return;
    setDeleteErr("");
    try {
      await apiFetch(`/media/${deleting.id}`, { method: "DELETE" });
      setItems((prev) => prev.filter((x) => x.id !== deleting.id));
      setDeleting(null);
      onToast("媒体文件已删除");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setDeleting(null);
        onUnauthorized();
      } else {
        setDeleteErr(err instanceof Error ? err.message : "删除失败");
      }
    }
  };

  return (
    <div className="workspace">
      <div className="row">
        <h1>媒体库</h1>
        <label className="primary" style={{ display: "inline-flex", flexDirection: "row", cursor: "pointer" }}>
          <Upload size={16} />
          <span>{uploading ? "上传中..." : "上传文件"}</span>
          <input type="file" hidden disabled={uploading} onChange={(e) => void handleUpload(e)} />
        </label>
      </div>

      {error && (
        <div className="row" style={{ marginBottom: 16 }}>
          <p role="alert">{error}</p>
          <button type="button" className="secondary" onClick={() => void load()}>
            重试
          </button>
        </div>
      )}

      {loading ? (
        <div className="skeleton" aria-busy="true" />
      ) : items.length === 0 ? (
        <div className="card">
          <p className="muted-sm">暂无上传文件，支持图片与常用附件（最大 20MB）。</p>
        </div>
      ) : (
        <div className="card">
          {items.map((item) => (
            <div key={item.id} className="entry row">
              <div className="inline" style={{ minWidth: 0, flex: 1 }}>
                {item.kind === "image" && <img src={item.url} alt={item.originalName} />}
                <div style={{ minWidth: 0 }}>
                  <div style={{ fontWeight: 550 }}>{item.originalName}</div>
                  <div className="muted-sm">
                    {formatSize(item.sizeBytes)} · {item.mimeType} · {item.url}
                  </div>
                  {item.refs.length > 0 && (
                    <div className="tags" style={{ marginTop: 6 }}>
                      {item.refs.map((r) => (
                        <span key={`${r.sourceType}-${r.sourceId}`} className="badge">
                          引用：{r.label} ({r.status || r.sourceType})
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              </div>
              <div className="inline">
                <button
                  type="button"
                  className="ico"
                  aria-label="复制 Markdown 引用"
                  title="复制 Markdown 引用"
                  onClick={() => void handleCopy(item)}
                >
                  <Copy size={16} />
                </button>
                <button
                  type="button"
                  className="ico"
                  aria-label="删除媒体"
                  title="删除媒体"
                  onClick={() => {
                    setDeleteErr("");
                    setDeleting(item);
                  }}
                >
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal open={deleting !== null} onOpenChange={(o) => !o && setDeleting(null)} title="确认删除媒体">
        <div className="stack">
          <p>确认删除「{deleting?.originalName}」？删除后不可恢复。</p>
          {deleteErr && <p role="alert">{deleteErr}</p>}
          <div className="actions">
            <button type="button" className="danger" onClick={() => void confirmDelete()}>
              确认删除
            </button>
            <button type="button" className="secondary" onClick={() => setDeleting(null)}>
              取消
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
