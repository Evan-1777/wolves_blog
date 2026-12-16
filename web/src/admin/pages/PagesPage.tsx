import { FormEvent, useEffect, useState } from "react";
import { ExternalLink, Pencil, Plus, Trash2 } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch } from "../api";
import { Modal } from "../components/Modal";

export interface PageItem {
  id: number;
  slug: string;
  title: string;
  bodyMd: string;
  isPublic: boolean;
  showInNav: boolean;
  sortOrder: number;
}

export function PagesPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [items, setItems] = useState<PageItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<PageItem | null>(null);
  const [creating, setCreating] = useState(false);

  const [slug, setSlug] = useState("");
  const [title, setTitle] = useState("");
  const [bodyMd, setBodyMd] = useState("");
  const [isPublic, setIsPublic] = useState(true);
  const [showInNav, setShowInNav] = useState(true);
  const [sortOrder, setSortOrder] = useState(0);
  const [saveErr, setSaveErr] = useState("");
  const [deleting, setDeleting] = useState<PageItem | null>(null);

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const res = await apiFetch<{ items: PageItem[] }>("/pages");
      setItems(res.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "加载独立页面失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const openNew = () => {
    setEditing(null);
    setCreating(true);
    setSlug("");
    setTitle("");
    setBodyMd("");
    setIsPublic(true);
    setShowInNav(true);
    setSortOrder(items.length);
    setSaveErr("");
  };

  const openEdit = (p: PageItem) => {
    setCreating(false);
    setEditing(p);
    setSlug(p.slug);
    setTitle(p.title);
    setBodyMd(p.bodyMd);
    setIsPublic(p.isPublic);
    setShowInNav(p.showInNav);
    setSortOrder(p.sortOrder);
    setSaveErr("");
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSaveErr("");
    try {
      const payload = { slug, title, bodyMd, isPublic, showInNav, sortOrder: Number(sortOrder) };
      if (editing) {
        const updated = await apiFetch<PageItem>(`/pages/${editing.id}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setItems((prev) => prev.map((x) => (x.id === updated.id ? updated : x)));
        setEditing(null);
        onToast("独立页已保存");
      } else {
        const created = await apiFetch<PageItem>("/pages", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setItems((prev) => [...prev, created]);
        setCreating(false);
        onToast("独立页已创建");
      }
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setSaveErr(err instanceof ApiError ? err.message : "保存失败");
    }
  };

  const confirmDelete = async () => {
    if (!deleting) return;
    try {
      await apiFetch(`/pages/${deleting.id}`, { method: "DELETE" });
      setItems((prev) => prev.filter((x) => x.id !== deleting.id));
      setDeleting(null);
      onToast("独立页已删除");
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
        <h1>独立页面</h1>
        <button type="button" className="primary" onClick={openNew}>
          <Plus size={16} /> 新建页面
        </button>
      </div>

      {error && <p role="alert">{error}</p>}

      {loading ? (
        <div className="skeleton" aria-busy="true" />
      ) : items.length === 0 ? (
        <div className="card">
          <p className="muted-sm">暂无独立页面（如关于我、常用工具）。</p>
        </div>
      ) : (
        <div className="card">
          {items.map((p) => (
            <div key={p.id} className="entry row">
              <div style={{ minWidth: 0, flex: 1 }}>
                <h3>{p.title}</h3>
                <div className="inline" style={{ gap: 8 }}>
                  <span className={p.isPublic ? "badge published" : "badge"}>
                    {p.isPublic ? "已发布" : "已撤回"}
                  </span>
                  <span className="badge">{p.showInNav ? "显示在导航" : "移出导航"}</span>
                  <small>/pages/{p.slug} · 排序 {p.sortOrder}</small>
                </div>
              </div>
              <div className="inline">
                <a href={`/pages/${p.slug}`} target="_blank" rel="noreferrer" className="ico" aria-label="访问页面">
                  <ExternalLink size={16} />
                </a>
                <button type="button" className="ico" aria-label="编辑页面" onClick={() => openEdit(p)}>
                  <Pencil size={16} />
                </button>
                <button type="button" className="ico" aria-label="删除页面" onClick={() => setDeleting(p)}>
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal open={creating || editing !== null} onOpenChange={(o) => { if (!o) { setCreating(false); setEditing(null); } }} title={editing ? "编辑独立页" : "新建独立页"}>
        <form className="stack" onSubmit={(e) => void handleSubmit(e)}>
          <label>
            标题
            <input type="text" required value={title} onChange={(e) => setTitle(e.target.value)} />
          </label>
          <label>
            Slug 路径
            <input type="text" required placeholder="about 或 uses" value={slug} onChange={(e) => setSlug(e.target.value)} />
          </label>
          <label>
            排序权重（小靠前）
            <input type="number" value={sortOrder} onChange={(e) => setSortOrder(Number(e.target.value))} />
          </label>
          <label>
            Markdown 正文
            <textarea rows={6} value={bodyMd} onChange={(e) => setBodyMd(e.target.value)} />
          </label>
          <div className="row">
            <span>公开发布</span>
            <button type="button" role="switch" aria-checked={isPublic} onClick={() => setIsPublic((v) => !v)}><span /></button>
          </div>
          <div className="row">
            <span>显示在顶部导航</span>
            <button type="button" role="switch" aria-checked={showInNav} onClick={() => setShowInNav((v) => !v)}><span /></button>
          </div>
          {saveErr && <p role="alert">{saveErr}</p>}
          <div className="actions">
            <button type="submit" className="primary">保存页面</button>
          </div>
        </form>
      </Modal>

      <Modal open={deleting !== null} onOpenChange={(o) => !o && setDeleting(null)} title="确认删除页面">
        <div className="stack">
          <p>确认删除独立页「{deleting?.title}」？</p>
          <div className="actions">
            <button type="button" className="danger" onClick={() => void confirmDelete()}>确认删除</button>
            <button type="button" className="secondary" onClick={() => setDeleting(null)}>取消</button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
