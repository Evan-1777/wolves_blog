import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { ExternalLink, Pencil, Plus, Trash2 } from "lucide-react";
import { UnauthorizedError, apiFetch } from "../api";
import { Modal } from "../components/Modal";

export interface TagItem {
  id: number;
  slug: string;
  name: string;
}

export interface PostItem {
  id: number;
  slug: string;
  title: string;
  summary: string;
  autoSummary: string;
  coverMediaId: number | null;
  coverUrl?: string;
  bodyMd: string;
  categoryName?: string;
  tags: TagItem[];
  visibility: "public" | "private" | "draft" | "password";
  hasPassword: boolean;
  publishedAt: string | null;
  revision: number;
  viewCount: number;
  updatedAt: string;
}

const VIS_LABELS: Record<string, string> = {
  all: "全部",
  public: "公开",
  password: "密码保护",
  private: "私密",
  draft: "草稿",
};

export function PostsPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [items, setItems] = useState<PostItem[]>([]);
  const [filter, setFilter] = useState("all");
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState<PostItem | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);

  const load = async (vis = filter, q = query) => {
    setLoading(true);
    setError("");
    try {
      const params = new URLSearchParams();
      if (vis !== "all") params.set("visibility", vis);
      if (q.trim()) params.set("q", q.trim());
      params.set("limit", "50");
      const res = await apiFetch<{ items: PostItem[] }>(`/posts?${params.toString()}`);
      setItems(res.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "加载文章列表失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load(filter, query);
  }, [filter]);

  const confirmDelete = async () => {
    if (!deleting || deleteBusy) return;
    setDeleteBusy(true);
    try {
      await apiFetch(`/posts/${deleting.id}`, { method: "DELETE" });
      setItems((prev) => prev.filter((p) => p.id !== deleting.id));
      setDeleting(null);
      onToast("文章已删除");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setDeleting(null);
        onUnauthorized();
      } else {
        setError(err instanceof Error ? err.message : "删除失败");
        setDeleting(null);
      }
    } finally {
      setDeleteBusy(false);
    }
  };

  return (
    <div className="workspace">
      <div className="row">
        <h1>文章管理</h1>
        <Link to="/editor/new" className="primary">
          <Plus size={16} /> 写文章
        </Link>
      </div>

      <div className="row filters" style={{ gap: 12, marginBottom: 20, flexWrap: "wrap" }}>
        <div className="tags">
          {(["all", "public", "password", "private", "draft"] as const).map((k) => (
            <button
              key={k}
              type="button"
              className={filter === k ? "primary" : "secondary"}
              onClick={() => setFilter(k)}
            >
              {VIS_LABELS[k]}
            </button>
          ))}
        </div>
        <form
          className="inline"
          onSubmit={(e) => {
            e.preventDefault();
            void load(filter, query);
          }}
        >
          <input
            type="search"
            placeholder="搜索标题或 slug..."
            aria-label="搜索文章"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            style={{ width: 220 }}
          />
          <button type="submit" className="secondary">
            筛选
          </button>
        </form>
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
        <div className="card row">
          <span className="muted-sm">暂无符合条件的文章</span>
          <Link to="/editor/new" className="secondary">
            新建文章
          </Link>
        </div>
      ) : (
        <div className="card">
          {items.map((post) => (
            <div key={post.id} className="entry row">
              <div className="inline" style={{ minWidth: 0, flex: 1 }}>
                {post.coverUrl && <img src={post.coverUrl} alt={post.title} />}
                <div style={{ minWidth: 0 }}>
                  <h3>
                    <Link to={`/editor/${post.id}`}>{post.title || post.slug}</Link>
                  </h3>
                  <div className="inline" style={{ flexWrap: "wrap", gap: 8 }}>
                    <span className={post.visibility === "public" ? "badge published" : "badge"}>
                      {VIS_LABELS[post.visibility] ?? post.visibility}
                    </span>
                    <small>/{post.slug}</small>
                    {post.categoryName && <small>· {post.categoryName}</small>}
                    <small>· {post.viewCount} 阅读</small>
                  </div>
                </div>
              </div>

              <div className="inline">
                <a
                  href={`/posts/${post.slug}`}
                  target="_blank"
                  rel="noreferrer"
                  className="ico"
                  aria-label="预览文章"
                  title="预览文章"
                >
                  <ExternalLink size={16} />
                </a>
                <Link to={`/editor/${post.id}`} className="ico" aria-label="编辑文章" title="编辑文章">
                  <Pencil size={16} />
                </Link>
                <button
                  type="button"
                  className="ico"
                  aria-label="删除文章"
                  title="删除文章"
                  onClick={() => setDeleting(post)}
                >
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal open={deleting !== null} onOpenChange={(o) => !o && setDeleting(null)} title="确认删除文章">
        <div className="stack">
          <p>确认永久删除「{deleting?.title}」？相关解锁授权与目录关联将一并清理。</p>
          <div className="actions">
            <button type="button" className="danger" disabled={deleteBusy} onClick={() => void confirmDelete()}>
              {deleteBusy ? "删除中..." : "确认删除"}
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
