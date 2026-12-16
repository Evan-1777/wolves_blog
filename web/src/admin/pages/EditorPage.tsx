import { ChangeEvent, Suspense, lazy, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Eye, Image as ImageIcon, Paperclip, Save, Settings2, Trash2 } from "lucide-react";
import { ApiError, ConflictError, UnauthorizedError, apiFetch } from "../api";
import { Modal } from "../components/Modal";
import type { MarkdownEditorHandle } from "../components/MarkdownCodeEditor";
import { MediaItem, uploadMediaFile } from "./MediaPage";
import { PostItem } from "./PostsPage";

const MarkdownCodeEditor = lazy(() => import("../components/MarkdownCodeEditor"));

interface FailedUpload {
  id: string;
  file: File;
  pos: number;
  message: string;
}

interface PreviewResp {
  html: string;
}

function defaultSlug(): string {
  const now = new Date();
  return `post-${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, "0")}${String(now.getDate()).padStart(2, "0")}-${Math.floor(Math.random() * 900 + 100)}`;
}

export function EditorPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: (resume?: () => void) => void;
  onToast: (msg: string) => void;
}) {
  const { id } = useParams<{ id: string }>();
  const isNew = !id || id === "new";
  const navigate = useNavigate();
  const editorRef = useRef<MarkdownEditorHandle>(null);

  const [postId, setPostId] = useState<number | null>(isNew ? null : Number(id));
  const [slug, setSlug] = useState(isNew ? defaultSlug() : "");
  const [title, setTitle] = useState("");
  const [summary, setSummary] = useState("");
  const [bodyMd, setBodyMd] = useState("");
  const [categoryName, setCategoryName] = useState("");
  const [tagsInput, setTagsInput] = useState("");
  const [coverMediaId, setCoverMediaId] = useState<number | null>(null);
  const [coverUrl, setCoverUrl] = useState("");
  const [visibility, setVisibility] = useState<"draft" | "private" | "password" | "public">("draft");
  const [initialVisibility, setInitialVisibility] = useState<"draft" | "private" | "password" | "public">("draft");
  const [password, setPassword] = useState("");
  const [revision, setRevision] = useState(0);

  const [loading, setLoading] = useState(!isNew);
  const [loadErr, setLoadErr] = useState("");
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState("");
  const [narrowPreview, setNarrowPreview] = useState(false);
  const [previewHTML, setPreviewHTML] = useState("");
  const [codeWrap, setCodeWrap] = useState(true);

  const [inFlightUploads, setInFlightUploads] = useState(0);
  const [failedUploads, setFailedUploads] = useState<FailedUpload[]>([]);

  const [metaOpen, setMetaOpen] = useState(false);
  const [mediaPickerMode, setMediaPickerMode] = useState<"insert" | "cover" | null>(null);
  const [mediaList, setMediaList] = useState<MediaItem[]>([]);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [conflictLatest, setConflictLatest] = useState<PostItem | null>(null);

  const loadPost = async (targetId: number) => {
    setLoading(true);
    setLoadErr("");
    try {
      const p = await apiFetch<PostItem>(`/posts/${targetId}`);
      setPostId(p.id);
      setSlug(p.slug);
      setTitle(p.title);
      setSummary(p.summary ?? "");
      setBodyMd(p.bodyMd);
      editorRef.current?.setDocument(p.bodyMd);
      setCategoryName(p.categoryName ?? "");
      setTagsInput((p.tags ?? []).map((t) => t.name).join(", "));
      setCoverMediaId(p.coverMediaId);
      setCoverUrl(p.coverUrl ?? "");
      setVisibility(p.visibility);
      setInitialVisibility(p.visibility);
      setPassword("");
      setRevision(p.revision);
      setDirty(false);
    } catch (err) {
      if (err instanceof UnauthorizedError) onUnauthorized();
      else setLoadErr(err instanceof Error ? err.message : "加载文章失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!isNew && id) {
      void loadPost(Number(id));
    }
  }, [id, isNew]);

  useEffect(() => {
    let active = true;
    void apiFetch<{ codeWrap?: boolean }>("/settings")
      .then((settings) => {
        if (active && typeof settings.codeWrap === "boolean") setCodeWrap(settings.codeWrap);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    const timer = setTimeout(() => {
      if (!bodyMd.trim()) {
        setPreviewHTML("");
        return;
      }
      void apiFetch<PreviewResp>("/preview", {
        method: "POST",
        body: JSON.stringify({ bodyMd }),
      })
        .then((res) => setPreviewHTML(res.html))
        .catch(() => {});
    }, 220);
    return () => clearTimeout(timer);
  }, [bodyMd]);

  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (dirty) {
        e.preventDefault();
        e.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  const runUploadAt = async (file: File, pos: number, failId?: string) => {
    setInFlightUploads((n) => n + 1);
    if (failId) {
      setFailedUploads((prev) => prev.filter((x) => x.id !== failId));
    }
    try {
      const item = await uploadMediaFile(file);
      const snippet = item.kind === "image" ? `\n![${item.originalName}](${item.url})\n` : `\n[${item.originalName}](${item.url})\n`;
      editorRef.current?.insertAt(pos, snippet);
      setDirty(true);
      onToast(`已插入 ${item.originalName}`);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setFailedUploads((prev) => [
          ...prev,
          { id: `${Date.now()}-${Math.random()}`, file, pos, message: "登录过期，重验后可重试上传" },
        ]);
        onUnauthorized();
      } else {
        setFailedUploads((prev) => [
          ...prev,
          { id: `${Date.now()}-${Math.random()}`, file, pos, message: err instanceof Error ? err.message : "上传失败" },
        ]);
      }
    } finally {
      setInFlightUploads((n) => n - 1);
    }
  };

  const handlePasteFiles = (files: File[], pos: number) => {
    // Upload serially to preserve insertion order when multiple images are pasted.
    void (async () => {
      let cursor = pos;
      for (const file of files) {
        await runUploadAt(file, cursor);
        cursor = editorRef.current?.getSelectionHead() ?? cursor;
      }
    })();
  };

  const handleFileAttach = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    const pos = editorRef.current?.getSelectionHead() ?? bodyMd.length;
    void runUploadAt(file, pos);
  };

  const openMediaPicker = async (mode: "insert" | "cover") => {
    setMediaPickerMode(mode);
    try {
      const res = await apiFetch<{ items: MediaItem[] }>("/media");
      setMediaList(res.items ?? []);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setMediaPickerMode(null);
        onUnauthorized();
      }
    }
  };

  const buildPayload = (overrideRev?: number) => ({
    slug: slug.trim(),
    title: title.trim(),
    summary: summary.trim(),
    coverMediaId,
    bodyMd,
    categoryName: categoryName.trim(),
    tags: tagsInput
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean),
    visibility,
    password,
    revision: overrideRev ?? revision,
  });

  const handleSave = async (overrideRev?: number, allowReauthPrompt = true) => {
    if (saving) return;
    setSaveErr("");
    if (inFlightUploads > 0) {
      setSaveErr("仍有媒体正在上传，请等待上传完成后保存");
      return;
    }
    if (failedUploads.length > 0 && visibility === "public") {
      setSaveErr("存在失败的附件上传，请先重试或移除后再公开");
      return;
    }
    if (visibility === "password" && initialVisibility !== "password" && !password) {
      setMetaOpen(true);
      setSaveErr("首次设为密码保护时必须填写访问口令");
      return;
    }

    setSaving(true);
    try {
      const payload = buildPayload(overrideRev);
      let saved: PostItem;
      if (postId === null) {
        saved = await apiFetch<PostItem>("/posts", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setPostId(saved.id);
        navigate(`/editor/${saved.id}`, { replace: true });
      } else {
        saved = await apiFetch<PostItem>(`/posts/${postId}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
      }
      setRevision(saved.revision);
      setInitialVisibility(saved.visibility);
      setPassword("");
      setDirty(false);
      setConflictLatest(null);
      onToast("文章已保存");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setSaveErr("会话已过期，重新验证后可继续保存当前草稿");
        if (allowReauthPrompt) {
          // Single retry callback after explicit user re-auth; never loops automatically.
          onUnauthorized(() => void handleSave(overrideRev, false));
        }
      } else if (err instanceof ConflictError) {
        const latest =
          err.data && typeof err.data === "object" && "latest" in err.data
            ? ((err.data as { latest?: PostItem }).latest ?? null)
            : null;
        setConflictLatest(latest);
        setSaveErr("检测到版本冲突（409），已保留本地正文");
      } else {
        setSaveErr(err instanceof ApiError ? err.message : "保存失败，请重试");
      }
    } finally {
      setSaving(false);
    }
  };

  const handleDeletePost = async () => {
    if (postId === null) return;
    try {
      await apiFetch(`/posts/${postId}`, { method: "DELETE" });
      setDirty(false);
      onToast("文章已删除");
      navigate("/posts");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        setDeleteOpen(false);
        onUnauthorized();
      } else {
        setSaveErr(err instanceof Error ? err.message : "删除失败");
        setDeleteOpen(false);
      }
    }
  };

  if (loading) {
    return (
      <div className="workspace">
        <div className="skeleton" aria-busy="true" />
      </div>
    );
  }

  if (loadErr) {
    return (
      <div className="workspace">
        <p role="alert">{loadErr}</p>
        <button type="button" className="secondary" onClick={() => postId && void loadPost(postId)}>
          重试
        </button>
      </div>
    );
  }

  return (
    <div className={`editor ${narrowPreview ? "preview" : "both"}`}>
      <div className="editorHead row">
        <div className="inline">
          <Link to="/posts" className="ico" aria-label="返回文章列表">
            <ArrowLeft size={18} />
          </Link>
          <small>{dirty ? "未保存更改" : "已同步"}</small>
        </div>

        <div className="inline">
          <button
            type="button"
            className="secondary narrow-toggle"
            onClick={() => setNarrowPreview((v) => !v)}
          >
            <Eye size={15} /> {narrowPreview ? "继续编辑" : "预览"}
          </button>
          <button type="button" className="secondary" onClick={() => setMetaOpen(true)}>
            <Settings2 size={15} /> 发布与属性
          </button>
          {postId !== null && (
            <button
              type="button"
              className="ico"
              aria-label="删除文章"
              title="删除文章"
              onClick={() => setDeleteOpen(true)}
            >
              <Trash2 size={16} />
            </button>
          )}
          <button
            type="button"
            className="primary"
            disabled={saving}
            onClick={() => void handleSave()}
          >
            <Save size={15} /> {saving ? "保存中..." : "保存"}
          </button>
        </div>
      </div>

      <input
        type="text"
        className="headline"
        placeholder="输入文章标题..."
        aria-label="文章标题"
        value={title}
        onChange={(e) => {
          setTitle(e.target.value);
          setDirty(true);
        }}
      />

      <div className="tools row">
        <div className="inline">
          <label className="secondary" style={{ display: "inline-flex", flexDirection: "row", cursor: "pointer", padding: "7px 12px" }}>
            <Paperclip size={15} />
            <span>{inFlightUploads > 0 ? `上传中 (${inFlightUploads})` : "插入附件/图片"}</span>
            <input type="file" hidden onChange={handleFileAttach} />
          </label>
          <button type="button" className="secondary" onClick={() => void openMediaPicker("insert")}>
            <ImageIcon size={15} /> 从媒体库插入
          </button>
        </div>
        <small>支持粘贴图片 · Ctrl/Cmd+S 保存</small>
      </div>

      {saveErr && (
        <div className="row" style={{ marginBottom: 10 }}>
          <p role="alert">{saveErr}</p>
          <button type="button" className="secondary" onClick={() => void handleSave()}>
            重试保存
          </button>
        </div>
      )}

      {failedUploads.length > 0 && (
        <div className="stack" style={{ marginBottom: 10 }}>
          {failedUploads.map((f) => (
            <div key={f.id} className="row card" style={{ padding: "10px 14px" }}>
              <span role="alert">
                {f.file.name}：{f.message}
              </span>
              <div className="inline">
                <button
                  type="button"
                  className="secondary"
                  onClick={() => void runUploadAt(f.file, f.pos, f.id)}
                >
                  重试
                </button>
                <button
                  type="button"
                  className="secondary"
                  onClick={() => setFailedUploads((prev) => prev.filter((x) => x.id !== f.id))}
                >
                  忽略
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="panes">
        <div className="pane-editor">
          <Suspense fallback={<div className="skeleton" aria-busy="true" />}>
            <MarkdownCodeEditor
              ref={editorRef}
              value={bodyMd}
              onChange={(next) => {
                setBodyMd(next);
                setDirty(true);
              }}
              onPasteFiles={handlePasteFiles}
              onSaveShortcut={() => void handleSave()}
            />
          </Suspense>
        </div>
        <section
          className="pane-preview"
          data-wrap={codeWrap ? "true" : "false"}
          aria-label="Markdown 预览"
        >
          <div
            className="prose"
            dangerouslySetInnerHTML={{ __html: previewHTML }}
          />
        </section>
      </div>

      <Modal open={metaOpen} onOpenChange={setMetaOpen} title="文章属性与可见性">
        <div className="stack">
          <label>
            Slug 路径
            <input
              type="text"
              value={slug}
              onChange={(e) => {
                setSlug(e.target.value);
                setDirty(true);
              }}
            />
          </label>
          <label>
            可见状态
            <select
              value={visibility}
              onChange={(e) => {
                setVisibility(e.target.value as PostItem["visibility"]);
                setDirty(true);
              }}
            >
              <option value="draft">草稿（仅后台可见）</option>
              <option value="private">私密（仅登录站长可见）</option>
              <option value="password">密码保护</option>
              <option value="public">公开</option>
            </select>
          </label>
          {visibility === "password" && (
            <label>
              访问口令{initialVisibility === "password" ? "（留空保持原口令）" : "（必填）"}
              <input
                type="password"
                autoComplete="new-password"
                required={initialVisibility !== "password"}
                placeholder={initialVisibility === "password" ? "留空则保留现有口令" : "输入访问口令"}
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value);
                  setDirty(true);
                }}
              />
            </label>
          )}
          <label>
            分类
            <input
              type="text"
              placeholder="例如：系统设计"
              value={categoryName}
              onChange={(e) => {
                setCategoryName(e.target.value);
                setDirty(true);
              }}
            />
          </label>
          <label>
            标签（逗号分隔）
            <input
              type="text"
              placeholder="Go, SQLite, Docker"
              value={tagsInput}
              onChange={(e) => {
                setTagsInput(e.target.value);
                setDirty(true);
              }}
            />
          </label>
          <label>
            自定义摘要（留空自动从正文提取）
            <textarea
              rows={2}
              value={summary}
              onChange={(e) => {
                setSummary(e.target.value);
                setDirty(true);
              }}
            />
          </label>
          <div className="row">
            <span>封面图：{coverUrl || "未设置"}</span>
            <div className="inline">
              <button type="button" className="secondary" onClick={() => void openMediaPicker("cover")}>
                选择封面
              </button>
              {coverMediaId !== null && (
                <button
                  type="button"
                  className="secondary"
                  onClick={() => {
                    setCoverMediaId(null);
                    setCoverUrl("");
                    setDirty(true);
                  }}
                >
                  清除
                </button>
              )}
            </div>
          </div>
          <div className="actions">
            <button
              type="button"
              className="primary"
              onClick={() => {
                setMetaOpen(false);
                void handleSave();
              }}
            >
              保存设置并提交
            </button>
          </div>
        </div>
      </Modal>

      <Modal open={mediaPickerMode !== null} onOpenChange={(o) => !o && setMediaPickerMode(null)} title={mediaPickerMode === "cover" ? "选择文章封面" : "从媒体库插入"}>
        <div className="stack">
          {mediaList.length === 0 ? (
            <p className="muted-sm">媒体库暂无文件。</p>
          ) : (
            mediaList
              .filter((m) => mediaPickerMode === "insert" || m.kind === "image")
              .map((m) => (
                <div key={m.id} className="entry row">
                  <div className="inline">
                    {m.kind === "image" && <img src={m.url} alt={m.originalName} />}
                    <span>{m.originalName}</span>
                  </div>
                  <button
                    type="button"
                    className="secondary"
                    onClick={() => {
                      if (mediaPickerMode === "cover") {
                        setCoverMediaId(m.id);
                        setCoverUrl(m.url);
                      } else {
                        const snippet = m.kind === "image" ? `![${m.originalName}](${m.url})` : `[${m.originalName}](${m.url})`;
                        editorRef.current?.insertAtCursor(snippet);
                      }
                      setDirty(true);
                      setMediaPickerMode(null);
                    }}
                  >
                    选择
                  </button>
                </div>
              ))
          )}
        </div>
      </Modal>

      <Modal open={deleteOpen} onOpenChange={setDeleteOpen} title="确认删除文章">
        <div className="stack">
          <p>确认删除「{title || slug}」？此操作不可撤销。</p>
          <div className="actions">
            <button type="button" className="danger" onClick={() => void handleDeletePost()}>
              确认删除
            </button>
            <button type="button" className="secondary" onClick={() => setDeleteOpen(false)}>
              取消
            </button>
          </div>
        </div>
      </Modal>

      <Modal open={conflictLatest !== null} onOpenChange={(o) => !o && setConflictLatest(null)} title="发现编辑版本冲突 (409)">
        <div className="stack">
          <p>文章已在其他会话更新至版本 r{conflictLatest?.revision}。您的本地正文保留如下，不会静默覆盖。</p>
          <label>
            本地保留正文
            <textarea rows={5} readOnly value={bodyMd} />
          </label>
          <div className="actions">
            <button
              type="button"
              className="secondary"
              onClick={() => {
                void navigator.clipboard?.writeText(bodyMd).catch(() => {});
                onToast("已复制本地正文");
              }}
            >
              复制本地正文
            </button>
            {conflictLatest && (
              <>
                <button
                  type="button"
                  className="secondary"
                  onClick={() => {
                    setRevision(conflictLatest.revision);
                    setTitle(conflictLatest.title);
                    setBodyMd(conflictLatest.bodyMd);
                    editorRef.current?.setDocument(conflictLatest.bodyMd);
                    setConflictLatest(null);
                    setDirty(false);
                  }}
                >
                  改用服务器版本
                </button>
                <button
                  type="button"
                  className="primary"
                  onClick={() => {
                    const nextRev = conflictLatest.revision;
                    setRevision(nextRev);
                    setConflictLatest(null);
                    void handleSave(nextRev);
                  }}
                >
                  用本地草稿覆盖提交
                </button>
              </>
            )}
          </div>
        </div>
      </Modal>
    </div>
  );
}
