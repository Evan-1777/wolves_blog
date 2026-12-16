import "./public.css";

function applyTheme(dark: boolean): void {
  document.documentElement.classList.add("theme-switching");
  document.documentElement.classList.toggle("dark", dark);
  document.documentElement.style.colorScheme = dark ? "dark" : "light";
  requestAnimationFrame(() => document.documentElement.classList.remove("theme-switching"));
  const btn = document.querySelector<HTMLButtonElement>("[data-theme-toggle]");
  if (btn) {
    btn.setAttribute("aria-label", dark ? "切换浅色主题" : "切换深色主题");
    btn.setAttribute("aria-pressed", String(dark));
    const sun = btn.querySelector<HTMLElement>("[data-icon='sun']");
    const moon = btn.querySelector<HTMLElement>("[data-icon='moon']");
    if (sun && moon) {
      sun.hidden = !dark;
      moon.hidden = dark;
    }
  }
}

function initTOC(): void {
  const tocNav = document.querySelector<HTMLElement>("[data-toc-nav]");
  const tocBtn = document.querySelector<HTMLButtonElement>("[data-toc-toggle]");
  if (!tocNav) return;

  tocBtn?.addEventListener("click", () => {
    const open = tocNav.classList.toggle("open");
    tocBtn.setAttribute("aria-expanded", String(open));
  });

  const links = [...tocNav.querySelectorAll<HTMLAnchorElement>("a[data-toc-id]")];
  const headings = links
    .map((a) => ({ link: a, el: document.getElementById(a.dataset.tocId ?? "") }))
    .filter((item): item is { link: HTMLAnchorElement; el: HTMLElement } => item.el !== null);

  tocNav.addEventListener("click", (e) => {
    const anchor = (e.target as HTMLElement).closest("a");
    if (anchor && tocNav.classList.contains("open")) {
      tocNav.classList.remove("open");
      tocBtn?.setAttribute("aria-expanded", "false");
    }
  });

  if (headings.length === 0) return;

  const updateActive = () => {
    let current = headings[0].link.dataset.tocId ?? "";
    const atBottom =
      window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2;
    if (atBottom) {
      current = headings[headings.length - 1].link.dataset.tocId ?? current;
    } else {
      for (const h of headings) {
        if (h.el.getBoundingClientRect().top <= 130) {
          current = h.link.dataset.tocId ?? "";
        }
      }
    }
    for (const h of headings) {
      h.link.classList.toggle("active", h.link.dataset.tocId === current);
    }
  };
  updateActive();
  window.addEventListener("scroll", updateActive, { passive: true });
}

function trackPostView(): void {
  const article = document.querySelector<HTMLElement>("article[data-post-view-id]");
  if (!article) return;
  const rawID = Number(article.dataset.postViewId);
  if (!Number.isInteger(rawID) || rawID <= 0) return;

  void fetch("/api/views", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "same-origin",
    body: JSON.stringify({ postId: rawID }),
  })
    .then((res) => (res.ok ? res.json() : null))
    .then((data: { counted?: boolean; viewCount?: number } | null) => {
      if (data && typeof data.viewCount === "number") {
        const el = article.querySelector<HTMLElement>("[data-view-count]");
        if (el) el.textContent = String(data.viewCount);
      }
    })
    .catch(() => {});
}

const copyIcon = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>';
const checkIcon = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>';

function initCodeBlocks(): void {
  const blocks = document.querySelectorAll<HTMLPreElement>(".prose pre");
  for (const pre of blocks) {
    if (pre.closest(".snippet")) continue;
    const code = pre.querySelector("code");
    const language = code?.className.match(/language-([\w-]+)/i)?.[1]?.toLowerCase();
    const labelText = language
      ? ["bash", "sh", "shell", "zsh"].includes(language)
        ? "Shell"
        : language
      : "代码";
    const snippet = document.createElement("div");
    snippet.className = "snippet";
    const bar = document.createElement("div");
    bar.className = "snippet-bar";
    const label = document.createElement("span");
    label.textContent = labelText;
    const status = document.createElement("span");
    status.className = "snippet-status";
    status.setAttribute("role", "status");
    const button = document.createElement("button");
    button.type = "button";
    button.className = "ico";
    button.title = "复制代码";
    button.setAttribute("aria-label", "复制代码");
    button.innerHTML = copyIcon;
    let timer: number | undefined;
    button.addEventListener("click", () => {
      const finish = (ok: boolean) => {
        status.textContent = ok ? "已复制" : "复制失败";
        button.innerHTML = ok ? checkIcon : copyIcon;
        button.disabled = true;
        if (timer) window.clearTimeout(timer);
        timer = window.setTimeout(() => {
          status.textContent = "";
          button.innerHTML = copyIcon;
          button.disabled = false;
        }, 2000);
      };
      if (!navigator.clipboard?.writeText) {
        finish(false);
        return;
      }
      void navigator.clipboard
        .writeText(pre.textContent ?? "")
        .then(() => finish(true))
        .catch(() => finish(false));
    });
    bar.append(label, status, button);
    pre.tabIndex = 0;
    pre.replaceWith(snippet);
    snippet.append(bar, pre);
  }
}

function initSearch(): void {
  const app = document.querySelector<HTMLElement>("[data-search-app]");
  if (!app) return;
  const form = app.querySelector<HTMLFormElement>("[data-search-form]");
  const input = app.querySelector<HTMLInputElement>("[data-search-input]");
  const statusEl = app.querySelector<HTMLElement>("[data-search-status]");
  const resultsEl = app.querySelector<HTMLElement>("[data-search-results]");
  if (!form || !input || !statusEl || !resultsEl) return;

  let reqSeq = 0;
  let controller: AbortController | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;

  const renderHits = (query: string, items: Array<{ url: string; title: string; snippet: string; taxonomy?: string; date?: string; sourceType: string }>) => {
    resultsEl.textContent = "";
    if (!query) return;
    if (items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "empty";
      const p = document.createElement("p");
      p.textContent = `未找到与「${query}」匹配的公开内容。`;
      empty.appendChild(p);
      resultsEl.appendChild(empty);
      return;
    }
    const panel = document.createElement("div");
    panel.className = "panel";
    for (const hit of items) {
      const a = document.createElement("a");
      a.className = "articleRow";
      a.href = hit.url;

      const wrap = document.createElement("div");
      wrap.style.minWidth = "0";
      wrap.style.flex = "1";

      const h3 = document.createElement("h3");
      h3.textContent = hit.title;
      wrap.appendChild(h3);

      if (hit.snippet) {
        const sn = document.createElement("p");
        sn.style.margin = "0 0 8px";
        sn.style.color = "var(--color-ink-muted)";
        sn.style.fontSize = "15px";
        sn.textContent = hit.snippet;
        wrap.appendChild(sn);
      }

      const meta = document.createElement("div");
      meta.className = "meta";
      if (hit.date) {
        const tm = document.createElement("time");
        tm.textContent = hit.date;
        meta.appendChild(tm);
      }
      if (hit.taxonomy) {
        const dot = document.createElement("i");
        const tx = document.createElement("span");
        tx.textContent = hit.taxonomy;
        meta.appendChild(dot);
        meta.appendChild(tx);
      }
      const dot2 = document.createElement("i");
      const st = document.createElement("span");
      st.textContent = hit.sourceType;
      meta.appendChild(dot2);
      meta.appendChild(st);
      wrap.appendChild(meta);

      a.appendChild(wrap);
      panel.appendChild(a);
    }
    resultsEl.appendChild(panel);
  };

  const runSearch = async (raw: string) => {
    const q = raw.trim();
    const mySeq = ++reqSeq;
    controller?.abort();
    if (!q) {
      statusEl.textContent = "";
      renderHits("", []);
      return;
    }
    controller = new AbortController();
    statusEl.textContent = "检索中...";
    try {
      const res = await fetch(`/api/search?q=${encodeURIComponent(q)}`, {
        signal: controller.signal,
        credentials: "same-origin",
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = (await res.json()) as { items?: Array<{ url: string; title: string; snippet: string; taxonomy?: string; date?: string; sourceType: string }> };
      if (mySeq !== reqSeq) return;
      statusEl.textContent = "";
      renderHits(q, data.items ?? []);
      const url = `/search?q=${encodeURIComponent(q)}`;
      window.history.replaceState(null, "", url);
    } catch (err) {
      if ((err as Error).name === "AbortError" || mySeq !== reqSeq) return;
      statusEl.textContent = "";
      resultsEl.textContent = "";
      const p = document.createElement("p");
      p.setAttribute("role", "alert");
      p.textContent = "搜索请求失败，请重试";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "secondary";
      btn.textContent = "重试";
      btn.addEventListener("click", () => void runSearch(input.value));
      resultsEl.appendChild(p);
      resultsEl.appendChild(btn);
    }
  };

  input.addEventListener("input", () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => void runSearch(input.value), 180);
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      if (input.value) {
        input.value = "";
        void runSearch("");
      } else {
        input.blur();
      }
    }
  });
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (timer) clearTimeout(timer);
    void runSearch(input.value);
  });
}

export function initPublicUI(): void {
  const saved = localStorage.getItem("wolves.theme");
  const initialDark = saved
    ? saved === "dark"
    : window.matchMedia?.("(prefers-color-scheme: dark)")?.matches ?? false;
  applyTheme(initialDark);

  const toggleBtn = document.querySelector<HTMLButtonElement>("[data-theme-toggle]");
  toggleBtn?.addEventListener("click", () => {
    const nextDark = !document.documentElement.classList.contains("dark");
    localStorage.setItem("wolves.theme", nextDark ? "dark" : "light");
    applyTheme(nextDark);
  });

  const menuBtn = document.querySelector<HTMLButtonElement>("[data-menu-toggle]");
  const nav = document.querySelector<HTMLElement>("[data-site-nav]");
  menuBtn?.addEventListener("click", () => {
    if (!nav) return;
    const open = nav.classList.toggle("open");
    menuBtn.setAttribute("aria-expanded", String(open));
  });

  window.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      if (nav?.classList.contains("open")) {
        nav.classList.remove("open");
        menuBtn?.setAttribute("aria-expanded", "false");
        menuBtn?.focus();
      }
      const tocNav = document.querySelector<HTMLElement>("[data-toc-nav]");
      const tocBtn = document.querySelector<HTMLButtonElement>("[data-toc-toggle]");
      if (tocNav?.classList.contains("open")) {
        tocNav.classList.remove("open");
        tocBtn?.setAttribute("aria-expanded", "false");
        tocBtn?.focus();
      }
    }
    const tag = (e.target as HTMLElement | null)?.tagName;
    if (
      (e.ctrlKey || e.metaKey) &&
      e.key.toLowerCase() === "k" &&
      tag !== "INPUT" &&
      tag !== "TEXTAREA" &&
      !(e.target as HTMLElement | null)?.isContentEditable
    ) {
      const searchInput = document.querySelector<HTMLInputElement>("[data-search-input]");
      if (searchInput) {
        e.preventDefault();
        searchInput.focus();
        searchInput.select();
        return;
      }
      const searchLink = document.querySelector<HTMLAnchorElement>("a[href='/search']");
      if (searchLink) {
        e.preventDefault();
        window.location.assign("/search");
      }
    }
  });

  initTOC();
  trackPostView();
  initCodeBlocks();
  initSearch();
}

if (typeof document !== "undefined") {
  initPublicUI();
}
