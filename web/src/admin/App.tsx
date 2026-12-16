import { HashRouter, NavLink, Navigate, Route, Routes } from "react-router-dom";
import {
  ExternalLink,
  FileText,
  Image,
  LayoutGrid,
  LogOut,
  MessageSquareText,
  Moon,
  PanelsTopLeft,
  Settings,
  Sun,
} from "lucide-react";
import { FormEvent, useEffect, useRef, useState } from "react";
import { reauthSession, logoutSession } from "./api";
import { Modal } from "./components/Modal";
import { SettingsPage } from "./pages/SettingsPage";
import { PostsPage } from "./pages/PostsPage";
import { MediaPage } from "./pages/MediaPage";
import { EditorPage } from "./pages/EditorPage";
import { MemosPage } from "./pages/MemosPage";
import { PagesPage } from "./pages/PagesPage";
import { LayoutPage } from "./pages/LayoutPage";

export function App() {
  const [dark, setDark] = useState(() => {
    const saved = localStorage.getItem("wolves.theme");
    return saved
      ? saved === "dark"
      : window.matchMedia?.("(prefers-color-scheme: dark)")?.matches ?? false;
  });
  const [toast, setToast] = useState("");
  const [reauthOpen, setReauthOpen] = useState(false);
  const [reauthUser, setReauthUser] = useState("");
  const [reauthPass, setReauthPass] = useState("");
  const [reauthErr, setReauthErr] = useState("");
  const [reauthBusy, setReauthBusy] = useState(false);
  const resumeRef = useRef<(() => void) | undefined>(undefined);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
  }, [dark]);

  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => setToast(""), 2600);
    return () => clearTimeout(t);
  }, [toast]);

  const toggleTheme = () => {
    const next = !dark;
    localStorage.setItem("wolves.theme", next ? "dark" : "light");
    setDark(next);
  };

  const triggerReauth = (resume?: () => void) => {
    resumeRef.current = resume;
    setReauthErr("");
    setReauthOpen(true);
  };

  const handleReauth = async (e: FormEvent) => {
    e.preventDefault();
    if (reauthBusy) return;
    setReauthBusy(true);
    setReauthErr("");
    try {
      await reauthSession(reauthUser, reauthPass);
      setReauthPass("");
      setReauthOpen(false);
      setToast("会话已恢复");
      const fn = resumeRef.current;
      resumeRef.current = undefined;
      fn?.();
    } catch (err) {
      setReauthErr(err instanceof Error ? err.message : "验证失败");
    } finally {
      setReauthBusy(false);
    }
  };

  return (
    <HashRouter>
      <div className="studio">
        <aside>
          <div className="row">
            <a href="/" className="brand" aria-label="Wolves 前台">
              <svg width="28" height="24" viewBox="0 0 43 34" fill="currentColor" aria-hidden="true">
                <path d="M1 5 9 3l5 17L21 2l6 1 3 17L38 2l5 3-13 26h-6l-3-16-6 16-6 1z" />
              </svg>
              <span>Wolves</span>
            </a>
            <button
              type="button"
              className="ico"
              onClick={toggleTheme}
              aria-label={dark ? "切换浅色主题" : "切换深色主题"}
            >
              {dark ? <Sun size={18} /> : <Moon size={18} />}
            </button>
          </div>

          <nav aria-label="后台导航">
            <NavLink to="/posts">
              <FileText size={17} /> 文章
            </NavLink>
            <NavLink to="/memos">
              <MessageSquareText size={17} /> 短记
            </NavLink>
            <NavLink to="/pages">
              <PanelsTopLeft size={17} /> 页面
            </NavLink>
            <NavLink to="/media">
              <Image size={17} /> 媒体
            </NavLink>
            <NavLink to="/layout">
              <LayoutGrid size={17} /> 主页与作品
            </NavLink>
            <NavLink to="/settings">
              <Settings size={17} /> 设置
            </NavLink>
          </nav>

          <div className="aside-foot">
            <a href="/" target="_blank" rel="noreferrer" className="inline">
              <ExternalLink size={15} /> 查看前台
            </a>
            <button
              type="button"
              className="ico"
              aria-label="退出登录"
              title="退出登录"
              onClick={() => void logoutSession()}
            >
              <LogOut size={16} />
            </button>
          </div>
        </aside>

        <main>
          <Routes>
            <Route path="/" element={<Navigate to="/posts" replace />} />
            <Route path="/posts" element={<PostsPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
            <Route path="/editor/:id" element={<EditorPage onUnauthorized={triggerReauth} onToast={setToast} />} />
            <Route path="/memos" element={<MemosPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
            <Route path="/pages" element={<PagesPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
            <Route path="/media" element={<MediaPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
            <Route path="/layout" element={<LayoutPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
            <Route path="/settings" element={<SettingsPage onUnauthorized={() => triggerReauth()} onToast={setToast} />} />
          </Routes>
        </main>
      </div>

      <Modal
        open={reauthOpen}
        onOpenChange={(open) => {
          setReauthOpen(open);
          if (!open) resumeRef.current = undefined;
        }}
        title="重新验证站长会话"
      >
        <form className="stack" onSubmit={(e) => void handleReauth(e)}>
          <label>
            账号
            <input
              type="text"
              required
              autoComplete="username"
              value={reauthUser}
              onChange={(e) => setReauthUser(e.target.value)}
            />
          </label>
          <label>
            口令
            <input
              type="password"
              required
              autoComplete="current-password"
              value={reauthPass}
              onChange={(e) => setReauthPass(e.target.value)}
            />
          </label>
          {reauthErr && <p role="alert">{reauthErr}</p>}
          <div className="actions">
            <button type="submit" className="primary" disabled={reauthBusy}>
              {reauthBusy ? "验证中..." : "继续"}
            </button>
            <button type="button" className="secondary" onClick={() => setReauthOpen(false)}>
              取消
            </button>
          </div>
        </form>
      </Modal>

      {toast && (
        <div role="status" className="toast">
          {toast}
        </div>
      )}
    </HashRouter>
  );
}

export default App;
