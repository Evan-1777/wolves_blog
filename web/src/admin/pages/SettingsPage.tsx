import { FormEvent, useEffect, useState } from "react";
import { Download } from "lucide-react";
import { ApiError, UnauthorizedError, apiFetch, getAdminBase } from "../api";

export interface SiteSettings {
  isOpen: boolean;
  siteTitle: string;
  siteSubtitle: string;
  maintenanceTitle: string;
  maintenanceNote: string;
  maintenanceContact: string;
  updatedAt: string;
}

export function SettingsPage({
  onUnauthorized,
  onToast,
}: {
  onUnauthorized: () => void;
  onToast: (msg: string) => void;
}) {
  const [form, setForm] = useState<SiteSettings | null>(null);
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

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!form || saving) return;
    setSaving(true);
    setSaveError("");
    try {
      const updated = await apiFetch<SiteSettings>("/settings", {
        method: "PUT",
        body: JSON.stringify(form),
      });
      setForm(updated);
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
        <form className="stack card" onSubmit={(e) => void handleSubmit(e)}>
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

        {saveError && <p role="alert">{saveError}</p>}

        <div className="actions">
          <button type="submit" className="primary" disabled={saving}>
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
