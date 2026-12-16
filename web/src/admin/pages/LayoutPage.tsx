import { FormEvent, useEffect, useState } from "react";
import { ArrowDown, ArrowUp, Eye, EyeOff, GripVertical, Pencil, Plus, Trash2 } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch } from "../api";
import { Modal } from "../components/Modal";

export type CardKind = "profile" | "posts" | "memos" | "projects" | "custom" | "stats";

export interface HomeCard {
  id: number;
  kind: CardKind;
  title: string;
  visible: boolean;
  sortOrder: number;
  config: Record<string, unknown>;
}

export interface ProjectItem {
  id: number;
  name: string;
  description: string;
  url: string;
  iconMediaId: number | null;
  isPublic: boolean;
  sortOrder: number;
}

const KIND_LABELS: Record<CardKind, string> = {
  profile: "个人名片",
  posts: "文章与标签",
  memos: "近期短记",
  projects: "项目外链",
  custom: "自定义图文",
  stats: "站点概览",
};

export function LayoutPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [cards, setCards] = useState<HomeCard[]>([]);
  const [projects, setProjects] = useState<ProjectItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dragId, setDragId] = useState<number | null>(null);

  const [cardModalOpen, setCardModalOpen] = useState(false);
  const [editingCard, setEditingCard] = useState<HomeCard | null>(null);
  const [cKind, setCKind] = useState<CardKind>("custom");
  const [cTitle, setCTitle] = useState("");
  const [cVisible, setCVisible] = useState(true);
  const [cMode, setCMode] = useState("latest");
  const [cLimit, setCLimit] = useState(4);
  const [cName, setCName] = useState("");
  const [cBio, setCBio] = useState("");
  const [cBody, setCBody] = useState("");
  const [cMediaId, setCMediaId] = useState("");
  const [cFeaturedPostId, setCFeaturedPostId] = useState("");
  const [cErr, setCErr] = useState("");

  const [projModalOpen, setProjModalOpen] = useState(false);
  const [editingProj, setEditingProj] = useState<ProjectItem | null>(null);
  const [pName, setPName] = useState("");
  const [pDesc, setPDesc] = useState("");
  const [pUrl, setPUrl] = useState("");
  const [pOrder, setPOrder] = useState(0);
  const [pPublic, setPPublic] = useState(true);
  const [pErr, setPErr] = useState("");

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      const [cRes, pRes] = await Promise.all([
        apiFetch<{ items: HomeCard[] }>("/cards"),
        apiFetch<{ items: ProjectItem[] }>("/projects"),
      ]);
      setCards(cRes.items ?? []);
      setProjects(pRes.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "加载布局与项目失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const commitOrder = async (prevCards: HomeCard[], nextCards: HomeCard[]) => {
    setCards(nextCards);
    setError("");
    try {
      const res = await apiFetch<{ items: HomeCard[] }>("/cards/reorder", {
        method: "PUT",
        body: JSON.stringify({ ids: nextCards.map((c) => c.id) }),
      });
      setCards(res.items ?? nextCards);
      onToast("主页排序已保存");
    } catch (err) {
      setCards(prevCards);
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof ApiError ? `排序保存失败，已恢复：${err.message}` : "排序保存失败，已恢复原序");
    }
  };

  const moveCard = (index: number, delta: -1 | 1) => {
    const target = index + delta;
    if (target < 0 || target >= cards.length) return;
    const next = [...cards];
    const [item] = next.splice(index, 1);
    next.splice(target, 0, item);
    void commitOrder(cards, next);
  };

  const handleDropOn = (targetId: number) => {
    if (dragId === null || dragId === targetId) return;
    const fromIdx = cards.findIndex((c) => c.id === dragId);
    const toIdx = cards.findIndex((c) => c.id === targetId);
    setDragId(null);
    if (fromIdx < 0 || toIdx < 0) return;
    const next = [...cards];
    const [item] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, item);
    void commitOrder(cards, next);
  };

  const toggleCardVisible = async (card: HomeCard) => {
    try {
      const updated = await apiFetch<HomeCard>(`/cards/${card.id}`, {
        method: "PUT",
        body: JSON.stringify({
          kind: card.kind,
          title: card.title,
          visible: !card.visible,
          config: card.config,
        }),
      });
      setCards((prev) => prev.map((c) => (c.id === updated.id ? updated : c)));
      onToast(updated.visible ? "卡片已显示" : "卡片已隐藏");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "切换卡片可见性失败");
    }
  };

  const deleteCard = async (id: number) => {
    try {
      await apiFetch(`/cards/${id}`, { method: "DELETE" });
      setCards((prev) => prev.filter((c) => c.id !== id));
      onToast("卡片已删除");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "删除卡片失败");
    }
  };

  const openNewCard = () => {
    setEditingCard(null);
    setCKind("custom");
    setCTitle("");
    setCVisible(true);
    setCMode("latest");
    setCLimit(4);
    setCName("");
    setCBio("");
    setCBody("");
    setCMediaId("");
    setCFeaturedPostId("");
    setCErr("");
    setCardModalOpen(true);
  };

  const openEditCard = (card: HomeCard) => {
    setEditingCard(card);
    setCKind(card.kind);
    setCTitle(card.title);
    setCVisible(card.visible);
    setCMode(String(card.config?.mode ?? "latest"));
    setCLimit(Number(card.config?.limit ?? 4));
    setCName(String(card.config?.name ?? ""));
    setCBio(String(card.config?.bio ?? ""));
    setCBody(String(card.config?.bodyMd ?? ""));
    setCMediaId(card.config?.mediaId ? String(card.config.mediaId) : card.config?.avatarMediaId ? String(card.config.avatarMediaId) : "");
    setCFeaturedPostId(card.config?.featuredPostId ? String(card.config.featuredPostId) : "");
    setCErr("");
    setCardModalOpen(true);
  };

  const saveCard = async (e: FormEvent) => {
    e.preventDefault();
    setCErr("");
    const config: Record<string, unknown> = {};
    const mid = cMediaId.trim() ? Number(cMediaId.trim()) : undefined;
    if (cKind === "profile") {
      config.name = cName;
      config.bio = cBio;
      if (mid) config.avatarMediaId = mid;
    } else if (cKind === "posts") {
      config.mode = cMode;
      if (cMode === "featured" && cFeaturedPostId.trim()) {
        config.featuredPostId = Number(cFeaturedPostId.trim());
      } else {
        config.limit = cLimit;
      }
    } else if (cKind === "memos" || cKind === "projects") {
      config.limit = cLimit;
    } else if (cKind === "custom") {
      config.bodyMd = cBody;
      if (mid) config.mediaId = mid;
    } else {
      config.showPosts = true;
      config.showMemos = true;
      config.showTags = true;
      config.showViews = true;
    }

    try {
      const payload = { kind: cKind, title: cTitle, visible: cVisible, config };
      if (editingCard) {
        const updated = await apiFetch<HomeCard>(`/cards/${editingCard.id}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setCards((prev) => prev.map((c) => (c.id === updated.id ? updated : c)));
      } else {
        const created = await apiFetch<HomeCard>("/cards", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setCards((prev) => [...prev, created]);
      }
      setCardModalOpen(false);
      onToast("卡片已保存");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setCErr(err instanceof ApiError ? err.message : "保存卡片失败");
    }
  };

  const openNewProj = () => {
    setEditingProj(null);
    setPName("");
    setPDesc("");
    setPUrl("");
    setPOrder(projects.length);
    setPPublic(true);
    setPErr("");
    setProjModalOpen(true);
  };

  const openEditProj = (p: ProjectItem) => {
    setEditingProj(p);
    setPName(p.name);
    setPDesc(p.description);
    setPUrl(p.url);
    setPOrder(p.sortOrder);
    setPPublic(p.isPublic);
    setPErr("");
    setProjModalOpen(true);
  };

  const saveProj = async (e: FormEvent) => {
    e.preventDefault();
    setPErr("");
    try {
      const payload = { name: pName, description: pDesc, url: pUrl, isPublic: pPublic, sortOrder: Number(pOrder) };
      if (editingProj) {
        const updated = await apiFetch<ProjectItem>(`/projects/${editingProj.id}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setProjects((prev) => prev.map((x) => (x.id === updated.id ? updated : x)).sort((a, b) => a.sortOrder - b.sortOrder));
      } else {
        const created = await apiFetch<ProjectItem>("/projects", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setProjects((prev) => [...prev, created].sort((a, b) => a.sortOrder - b.sortOrder));
      }
      setProjModalOpen(false);
      onToast("项目已保存");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setPErr(err instanceof ApiError ? err.message : "保存项目失败");
    }
  };

  const deleteProj = async (id: number) => {
    try {
      await apiFetch(`/projects/${id}`, { method: "DELETE" });
      setProjects((prev) => prev.filter((x) => x.id !== id));
      onToast("项目已删除");
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setError(err instanceof Error ? err.message : "删除项目失败");
    }
  };

  if (loading) {
    return (
      <div className="workspace">
        <h1>主页与作品</h1>
        <div className="skeleton" aria-busy="true" />
      </div>
    );
  }

  return (
    <div className="workspace">
      <div className="row">
        <h1>主页与作品</h1>
        <button type="button" className="primary" onClick={openNewCard}>
          <Plus size={16} /> 新增卡片
        </button>
      </div>

      {error && (
        <div className="row" style={{ marginBottom: 16 }}>
          <p role="alert">{error}</p>
          <button type="button" className="secondary" onClick={() => void load()}>
            刷新
          </button>
        </div>
      )}

      <div className="card" style={{ marginBottom: 32 }}>
        <h2 style={{ marginBottom: 14 }}>Bento 卡片编排</h2>
        {cards.map((card, idx) => (
          <div
            key={card.id}
            className="entry row"
            draggable
            onDragStart={() => setDragId(card.id)}
            onDragOver={(e) => e.preventDefault()}
            onDrop={() => handleDropOn(card.id)}
          >
            <div className="inline" style={{ minWidth: 0, flex: 1 }}>
              <GripVertical size={16} aria-hidden="true" />
              <div style={{ minWidth: 0 }}>
                <div style={{ fontWeight: 550 }}>{card.title || KIND_LABELS[card.kind]}</div>
                <div className="inline" style={{ gap: 8 }}>
                  <span className="badge">{KIND_LABELS[card.kind]}</span>
                  <span className={card.visible ? "badge published" : "badge"}>
                    {card.visible ? "显示" : "隐藏"}
                  </span>
                </div>
              </div>
            </div>
            <div className="inline">
              <button
                type="button"
                className="ico"
                aria-label={`上移 ${card.title || KIND_LABELS[card.kind]}`}
                disabled={idx === 0}
                onClick={() => moveCard(idx, -1)}
              >
                <ArrowUp size={15} />
              </button>
              <button
                type="button"
                className="ico"
                aria-label={`下移 ${card.title || KIND_LABELS[card.kind]}`}
                disabled={idx === cards.length - 1}
                onClick={() => moveCard(idx, 1)}
              >
                <ArrowDown size={15} />
              </button>
              <button
                type="button"
                className="ico"
                aria-label={card.visible ? `隐藏 ${card.title || KIND_LABELS[card.kind]}` : `显示 ${card.title || KIND_LABELS[card.kind]}`}
                onClick={() => void toggleCardVisible(card)}
              >
                {card.visible ? <Eye size={16} /> : <EyeOff size={16} />}
              </button>
              <button
                type="button"
                className="ico"
                aria-label={`编辑 ${card.title || KIND_LABELS[card.kind]}`}
                onClick={() => openEditCard(card)}
              >
                <Pencil size={15} />
              </button>
              <button
                type="button"
                className="ico"
                aria-label={`删除 ${card.title || KIND_LABELS[card.kind]}`}
                onClick={() => void deleteCard(card.id)}
              >
                <Trash2 size={15} />
              </button>
            </div>
          </div>
        ))}
      </div>

      <div className="row" style={{ marginBottom: 16 }}>
        <h2>项目与作品</h2>
        <button type="button" className="secondary" onClick={openNewProj}>
          <Plus size={15} /> 新增项目
        </button>
      </div>

      <div className="card">
        {projects.length === 0 ? (
          <p className="muted-sm">暂无项目。</p>
        ) : (
          projects.map((p) => (
            <div key={p.id} className="entry row">
              <div style={{ minWidth: 0, flex: 1 }}>
                <h3>{p.name}</h3>
                <div className="inline" style={{ gap: 8 }}>
                  <span className={p.isPublic ? "badge published" : "badge"}>
                    {p.isPublic ? "公开" : "隐藏"}
                  </span>
                  <small>排序 {p.sortOrder}</small>
                  {p.url && <small>· {p.url}</small>}
                </div>
              </div>
              <div className="inline">
                <button type="button" className="ico" aria-label={`编辑项目 ${p.name}`} onClick={() => openEditProj(p)}>
                  <Pencil size={15} />
                </button>
                <button type="button" className="ico" aria-label={`删除项目 ${p.name}`} onClick={() => void deleteProj(p.id)}>
                  <Trash2 size={15} />
                </button>
              </div>
            </div>
          ))
        )}
      </div>

      <Modal open={cardModalOpen} onOpenChange={setCardModalOpen} title={editingCard ? "编辑卡片" : "新增卡片"}>
        <form className="stack" onSubmit={(e) => void saveCard(e)}>
          <label>
            卡片类型
            <select value={cKind} disabled={editingCard !== null} onChange={(e) => setCKind(e.target.value as CardKind)}>
              {(Object.keys(KIND_LABELS) as CardKind[]).map((k) => (
                <option key={k} value={k}>{KIND_LABELS[k]}</option>
              ))}
            </select>
          </label>
          <label>
            标题
            <input type="text" required value={cTitle} onChange={(e) => setCTitle(e.target.value)} />
          </label>
          {cKind === "profile" && (
            <>
              <label>名称<input type="text" value={cName} onChange={(e) => setCName(e.target.value)} /></label>
              <label>简介<textarea rows={2} value={cBio} onChange={(e) => setCBio(e.target.value)} /></label>
              <label>头像媒体 ID（可选）<input type="number" value={cMediaId} onChange={(e) => setCMediaId(e.target.value)} /></label>
            </>
          )}
          {cKind === "posts" && (
            <>
              <label>
                展示模式
                <select value={cMode} onChange={(e) => setCMode(e.target.value)}>
                  <option value="featured">精选大图卡</option>
                  <option value="latest">最新列表与标签</option>
                </select>
              </label>
              {cMode === "featured" ? (
                <label>指定文章 ID（留空自动取最新公开）<input type="number" value={cFeaturedPostId} onChange={(e) => setCFeaturedPostId(e.target.value)} /></label>
              ) : (
                <label>条数上限<input type="number" min={1} max={20} value={cLimit} onChange={(e) => setCLimit(Number(e.target.value))} /></label>
              )}
            </>
          )}
          {(cKind === "memos" || cKind === "projects") && (
            <label>条数上限<input type="number" min={1} max={20} value={cLimit} onChange={(e) => setCLimit(Number(e.target.value))} /></label>
          )}
          {cKind === "custom" && (
            <>
              <label>正文（Markdown）<textarea rows={4} value={cBody} onChange={(e) => setCBody(e.target.value)} /></label>
              <label>背景媒体 ID（可选）<input type="number" value={cMediaId} onChange={(e) => setCMediaId(e.target.value)} /></label>
            </>
          )}
          <div className="row">
            <span>前台显示</span>
            <button type="button" role="switch" aria-checked={cVisible} onClick={() => setCVisible((v) => !v)}><span /></button>
          </div>
          {cErr && <p role="alert">{cErr}</p>}
          <div className="actions">
            <button type="submit" className="primary">保存卡片</button>
          </div>
        </form>
      </Modal>

      <Modal open={projModalOpen} onOpenChange={setProjModalOpen} title={editingProj ? "编辑项目" : "新增项目"}>
        <form className="stack" onSubmit={(e) => void saveProj(e)}>
          <label>项目名称<input type="text" required value={pName} onChange={(e) => setPName(e.target.value)} /></label>
          <label>描述<input type="text" value={pDesc} onChange={(e) => setPDesc(e.target.value)} /></label>
          <label>外链（http/https）<input type="url" value={pUrl} onChange={(e) => setPUrl(e.target.value)} /></label>
          <label>排序<input type="number" value={pOrder} onChange={(e) => setPOrder(Number(e.target.value))} /></label>
          <div className="row">
            <span>公开展示</span>
            <button type="button" role="switch" aria-checked={pPublic} onClick={() => setPPublic((v) => !v)}><span /></button>
          </div>
          {pErr && <p role="alert">{pErr}</p>}
          <div className="actions">
            <button type="submit" className="primary">保存项目</button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
