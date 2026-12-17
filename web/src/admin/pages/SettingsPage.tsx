import { FormEvent, useEffect, useState } from "react";
import { Download, Minus, PenLine, Plus, RotateCcw, Undo2, WrapText } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch, getAdminBase } from "../api";

export interface SiteSettings {
  isOpen: boolean;
  siteTitle: string;
  siteSubtitle: string;
  maintenanceTitle: string;
  maintenanceNote: string;
  maintenanceContact: string;
  codeWrap: boolean;
  pageScale: number;
  showMemos: boolean;
  updatedAt: string;
}

const editableFields = [
  "isOpen",
  "siteTitle",
  "siteSubtitle",
  "maintenanceTitle",
  "maintenanceNote",
  "maintenanceContact",
  "codeWrap",
  "pageScale",
  "showMemos",
] as const;

const previewCode = `sqlite3 data/blog.db "VACUUM INTO 'backup/blog.db'"
rsync -a --checksum --relative ./data/uploads/ ./backup/blog.db archive:/volumes/snapshots/wolves/weekly/`;

function changedFields(next: SiteSettings, saved: SiteSettings): Partial<SiteSettings> {
  const patch: Partial<SiteSettings> = {};
  for (const field of editableFields) {
    if (next[field] !== saved[field]) {
      Object.assign(patch, { [field]: next[field] });
    }
  }
  return patch;
}

export function SettingsPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [form, setForm] = useState<SiteSettings | null>(null);
  const [saved, setSaved] = useState<SiteSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");

  const load = async () => {
    setLoading(true);
    setLoadError("");
    try {
      const data = await apiFetch<SiteSettings>("/settings");
      setForm(data);
      setSaved(data);
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        onUnauthorized();
      } else {
        setLoadError(err instanceof Error ? err.message : "加载设置失败");
      }
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const dirty = Boolean(form && saved && JSON.stringify(form) !== JSON.stringify(saved));
  const defaultDisplay = Boolean(form && form.pageScale === 100 && form.codeWrap);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!form || !saved || saving || !dirty) return;
    const submitted = form;
    const patch = changedFields(submitted, saved);
    if (Object.keys(patch).length === 0) return;
    setSaving(true);
    setSaveError("");
    try {
      const updated = await apiFetch<SiteSettings>("/settings", {
        method: "PUT",
        body: JSON.stringify(patch),
      });
      setSaved(updated);
      setForm((current) => {
        if (!current) return updated;
        const next: SiteSettings = { ...updated };
        for (const field of editableFields) {
          if (current[field] !== submitted[field]) {
            Object.assign(next, { [field]: current[field] });
          }
        }
        return next;
      });
      onToast(updated.isOpen ? "设置已保存（公开中）" : "设置已保存（维护中）");
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        onUnauthorized();
      } else if (err instanceof ApiError) {
        setSaveError(err.message);
      } else {
        setSaveError("保存失败，请重试");
      }
    } finally {
      setSaving(false);
    }
  };

  const handleCancel = () => {
    if (!saved) return;
    setForm(saved);
    setSaveError("");
  };

  const handleRestoreDefaults = () => {
    if (!form) return;
    setForm({ ...form, pageScale: 100, codeWrap: true });
    setSaveError("");
  };

  const handleExport = async () => {
    if (exporting) return;
    setExporting(true);
    setExportError("");
    try {
      const res = await fetch(`${getAdminBase()}/api/export`, { credentials: "same-origin" });
      if (res.status === 401) {
        onUnauthorized();
        return;
      }
      if (!res.ok) {
        const errData = (await res.json().catch(() => null)) as { error?: string } | null;
        throw new Error(errData?.error ?? `导出失败 (${res.status})`);
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "wolves-export.zip";
      a.click();
      URL.revokeObjectURL(url);
      onToast("整站数据包已导出");
    } catch (err) {
      setExportError(err instanceof Error ? err.message : "导出失败");
    } finally {
      setExporting(false);
    }
  };

  return (
    <div className="workspace">
      <div className="row">
        <h1>站点设置</h1>
        {form && (
          <span className={form.isOpen ? "badge published" : "badge"}>
            {form.isOpen ? "公开运行" : "维护关闭"}
          </span>
        )}
      </div>

      {loading ? (
        <div className="skeleton" aria-busy="true" aria-label="正在加载设置" />
      ) : loadError || !form ? (
        <div className="stack card">
          <p role="alert">{loadError || "无法读取设置"}</p>
          <div className="actions">
            <button type="button" className="secondary" onClick={() => void load()}>
              重试
            </button>
          </div>
        </div>
      ) : (
        <form className="stack" onSubmit={(e) => void handleSubmit(e)}>
          <section className="card stack settings-section" aria-labelledby="reading-display-heading">
            <div className="row settings-heading">
              <h2 id="reading-display-heading">阅读与显示</h2>
              <output htmlFor="page-scale">{form.pageScale}%</output>
            </div>
            <div className="display-options">
              <div className="stack display-controls">
                <div className="stack visibility-control">
                  <span id="visitor-visibility-heading" className="settings-group-label">
                    访客可见性
                  </span>
                  <div className="row display-switch">
                    <span id="show-memos-label" className="inline">
                      <PenLine size={17} />
                      向访客展示短记
                    </span>
                    <button
                      type="button"
                      role="switch"
                      aria-checked={form.showMemos}
                      aria-labelledby="show-memos-label"
                      onClick={() => setForm({ ...form, showMemos: !form.showMemos })}
                    >
                      <span />
                    </button>
                  </div>
                </div>
                <div className="stack display-slider">
                  <label htmlFor="page-scale">前台页面缩放</label>
                  <div className="row slider-row">
                    <button
                      type="button"
                      className="ico"
                      aria-label="缩小"
                      disabled={form.pageScale <= 80}
                      onClick={() => setForm({ ...form, pageScale: form.pageScale - 5 })}
                    >
                      <Minus size={16} />
                    </button>
                    <input
                      id="page-scale"
                      type="range"
                      min="80"
                      max="120"
                      step="5"
                      value={form.pageScale}
                      aria-valuetext={`${form.pageScale}%`}
                      onChange={(e) => setForm({ ...form, pageScale: e.target.valueAsNumber })}
                    />
                    <button
                      type="button"
                      className="ico"
                      aria-label="放大"
                      disabled={form.pageScale >= 120}
                      onClick={() => setForm({ ...form, pageScale: form.pageScale + 5 })}
                    >
                      <Plus size={16} />
                    </button>
                  </div>
                </div>
                <div className="row display-switch">
                  <span id="code-wrap-label" className="inline">
                    <WrapText size={17} />
                    代码块自动换行
                  </span>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={form.codeWrap}
                    aria-labelledby="code-wrap-label"
                    onClick={() => setForm({ ...form, codeWrap: !form.codeWrap })}
                  >
                    <span />
                  </button>
                </div>
              </div>
              <div className="display-preview" aria-labelledby="visitor-preview-heading">
                <h3 id="visitor-preview-heading" className="preview-heading">
                  访客预览
                </h3>
                <div className="preview-paper" data-wrap={form.codeWrap ? "true" : "false"}>
                  <div className="sample-nav">
                    <strong>{form.siteTitle.trim() || "Wolves"}</strong>
                    <span>首页</span>
                    <span>博客</span>
                    {form.showMemos && <span className="active">短记</span>}
                    <span>作品</span>
                  </div>
                  <div className="prose specimen" style={{ zoom: form.pageScale / 100 }}>
                    <span className="preview-rubric">工程实践</span>
                    <h3>把博客搬回自己的服务器</h3>
                    <p>一台小主机，一个 SQLite 文件，十二年的文章。这次搬家，我从恢复备份开始。</p>
                    <pre tabIndex={0}>
                      <code>{previewCode}</code>
                    </pre>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section className="card stack" aria-labelledby="site-maintenance-heading">
            <h2 id="site-maintenance-heading">站点与维护</h2>
            <div className="row">
              <span id="site-open-label">全站公开访问</span>
              <button
                type="button"
                role="switch"
                aria-labelledby="site-open-label"
                aria-checked={form.isOpen}
                onClick={() => setForm({ ...form, isOpen: !form.isOpen })}
              >
                <span />
              </button>
            </div>

            <label>
              站点名称
              <input
                type="text"
                required
                value={form.siteTitle}
                onChange={(e) => setForm({ ...form, siteTitle: e.target.value })}
              />
            </label>

            <label>
              站点副标题
              <input
                type="text"
                value={form.siteSubtitle}
                onChange={(e) => setForm({ ...form, siteSubtitle: e.target.value })}
              />
            </label>

            <label>
              维护页标题
              <input
                type="text"
                required
                value={form.maintenanceTitle}
                onChange={(e) => setForm({ ...form, maintenanceTitle: e.target.value })}
              />
            </label>

            <label>
              维护页说明
              <textarea
                rows={3}
                value={form.maintenanceNote}
                onChange={(e) => setForm({ ...form, maintenanceNote: e.target.value })}
              />
            </label>

            <label>
              联系入口（可选 https 或 mailto）
              <input
                type="text"
                placeholder="https://example.com 或 mailto:owner@example.com"
                value={form.maintenanceContact}
                onChange={(e) => setForm({ ...form, maintenanceContact: e.target.value })}
              />
            </label>
          </section>

          {saveError && <p role="alert">{saveError}</p>}

          <div className="row settings-actions">
            <div className="inline">
              <button
                type="button"
                className="secondary"
                disabled={!dirty || saving}
                onClick={handleCancel}
              >
                <Undo2 size={15} /> 取消修改
              </button>
              <button
                type="button"
                className="secondary"
                disabled={defaultDisplay || saving}
                onClick={handleRestoreDefaults}
              >
                <RotateCcw size={15} /> 恢复默认
              </button>
            </div>
            <button type="submit" className="primary" disabled={saving || !dirty}>
              {saving ? "保存中..." : "保存设置"}
            </button>
          </div>
        </form>
      )}

      {!loading && form && (
        <div className="card stack" style={{ marginTop: 24 }}>
          <div className="row">
            <strong>数据导出与迁移备份</strong>
            <button
              type="button"
              className="secondary"
              disabled={exporting}
              onClick={() => void handleExport()}
            >
              <Download size={15} /> {exporting ? "打包中..." : "导出整站 ZIP"}
            </button>
          </div>
          {exportError && <p role="alert">{exportError}</p>}
        </div>
      )}
    </div>
  );
}
