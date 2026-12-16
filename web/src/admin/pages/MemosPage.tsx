import { FormEvent, useEffect, useState } from "react";
import { Eye, EyeOff, Plus, Trash2 } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch } from "../api";
import { Modal } from "../components/Modal";

export interface MemoItem {
  id: number;
  bodyMd: string;
  linkUrl: string;
  isPublic: boolean;
  createdAt: string;
}

export function MemosPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [items, setItems] = useState<MemoItem[]>([]);
  const [bodyMd, setBodyMd] = useState("");
  const [linkUrl, setLinkUrl] = useState("");
  const [isPublic, setIsPublic] = useState(true);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState<MemoItem | null>(null);

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const res = await apiFetch<{ items: MemoItem[] }>("/memos");
      setItems(res.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "加载短记失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    setError("");
    try {
      const created = await apiFetch<MemoItem>("/memos", {
        method: "POST",
        body: JSON.stringify({ bodyMd, linkUrl, isPublic }),
      });
      setItems((prev) => [created, ...prev]);
      setBodyMd("");
      setLinkUrl("");
      onToast("短记已发布");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof ApiError ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const toggleVisibility = async (m: MemoItem) => {
    try {
      const updated = await apiFetch<MemoItem>(`/memos/${m.id}`, {
        method: "PUT",
        body: JSON.stringify({ bodyMd: m.bodyMd, linkUrl: m.linkUrl, isPublic: !m.isPublic }),
      });
      setItems((prev) => prev.map((x) => (x.id === m.id ? updated : x)));
      onToast(updated.isPublic ? "短记已公开" : "短记已隐藏");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "更新失败");
    }
  };

  const confirmDelete = async () => {
    if (!deleting) return;
    try {
      await apiFetch(`/memos/${deleting.id}`, { method: "DELETE" });
      setItems((prev) => prev.filter((x) => x.id !== deleting.id));
      setDeleting(null);
      onToast("短记已删除");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setDeleting(null);
        onUnauthorized();
      } else {
        setError(err instanceof Error ? err.message : "删除失败");
        setDeleting(null);
      }
    }
  };

  return (
    <div className="workspace">
      <div className="row">
        <h1>随手记</h1>
      </div>

      <form className="card stack" style={{ marginBottom: 24 }} onSubmit={(e) => void handleCreate(e)}>
        <label>
          短记内容（支持 Markdown）
          <textarea
            rows={3}
            placeholder="记录想法、碎片或摘录..."
            value={bodyMd}
            onChange={(e) => setBodyMd(e.target.value)}
          />
        </label>
        <label>
          收藏链接（可选 http/https）
          <input
            type="url"
            placeholder="https://example.com"
            value={linkUrl}
            onChange={(e) => setLinkUrl(e.target.value)}
          />
        </label>
        <div className="row">
          <div className="inline">
            <span id="memo-pub-lbl">公开展示</span>
            <button
              type="button"
              role="switch"
              aria-labelledby="memo-pub-lbl"
              aria-checked={isPublic}
              onClick={() => setIsPublic((v) => !v)}
            >
              <span />
            </button>
          </div>
          <button type="submit" className="primary" disabled={saving}>
            <Plus size={15} /> {saving ? "提交中..." : "发布短记"}
          </button>
        </div>
        {error && <p role="alert">{error}</p>}
      </form>

      {loading ? (
        <div className="skeleton" aria-busy="true" />
      ) : items.length === 0 ? (
        <div className="card">
          <p className="muted-sm">暂无短记。</p>
        </div>
      ) : (
        <div className="card">
          {items.map((m) => (
            <div key={m.id} className="entry row">
              <div style={{ minWidth: 0, flex: 1 }}>
                <div className="inline" style={{ gap: 8, marginBottom: 4 }}>
                  <span className={m.isPublic ? "badge published" : "badge"}>
                    {m.isPublic ? "公开" : "隐藏"}
                  </span>
                  <small>{m.createdAt.slice(0, 10)}</small>
                </div>
                {m.bodyMd && <p style={{ margin: "4px 0" }}>{m.bodyMd}</p>}
                {m.linkUrl && <small>{m.linkUrl}</small>}
              </div>
              <div className="inline">
                <button
                  type="button"
                  className="ico"
                  aria-label={m.isPublic ? "隐藏短记" : "公开短记"}
                  onClick={() => void toggleVisibility(m)}
                >
                  {m.isPublic ? <Eye size={16} /> : <EyeOff size={16} />}
                </button>
                <button
                  type="button"
                  className="ico"
                  aria-label="删除短记"
                  onClick={() => setDeleting(m)}
                >
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal open={deleting !== null} onOpenChange={(o) => !o && setDeleting(null)} title="确认删除短记">
        <div className="stack">
          <p>确认删除该短记？</p>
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
