import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { SettingsPage, type SiteSettings } from "../pages/SettingsPage";

function makeSettings(overrides: Partial<SiteSettings> = {}): SiteSettings {
  return {
    isOpen: true,
    siteTitle: "Wolves",
    siteSubtitle: "记录系统设计与日常思考",
    maintenanceTitle: "站点维护中",
    maintenanceNote: "稍后恢复",
    maintenanceContact: "",
    codeWrap: true,
    pageScale: 100,
    showMemos: true,
    updatedAt: "2026-12-16T00:00:00Z",
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("SettingsPage visitor visibility and display controls", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("toggles the visitor preview, restores only reading defaults, and submits changed fields once per save", async () => {
    const initial = makeSettings();
    const putBodies: Record<string, unknown>[] = [];
    const controls: { releaseFirstSave?: (res: Response) => void } = {};
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      const method = (init?.method ?? "GET").toUpperCase();
      if (!url.endsWith("/api/settings") || method === "GET") {
        return Promise.resolve(jsonResponse(initial));
      }
      const payload = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      putBodies.push(payload);
      if (putBodies.length === 1) {
        return new Promise<Response>((resolve) => {
          controls.releaseFirstSave = resolve;
        });
      }
      return Promise.resolve(
        jsonResponse({ ...initial, ...payload, updatedAt: "2026-12-16T01:00:00Z" })
      );
    });
    vi.stubGlobal("fetch", fetchMock);
    const onToast = vi.fn();

    render(<SettingsPage onUnauthorized={vi.fn()} onToast={onToast} />);
    expect(await screen.findByText("阅读与显示")).toBeInTheDocument();
    const sampleNav = () => document.querySelector(".sample-nav") as HTMLElement;
    const memosSwitch = screen.getByRole("switch", { name: "向访客展示短记" });
    const wrapSwitch = screen.getByRole("switch", { name: "代码块自动换行" });
    const save = screen.getByRole("button", { name: "保存设置" });
    const restore = screen.getByRole("button", { name: /恢复默认/ });

    expect(memosSwitch.tagName).toBe("BUTTON");
    expect(memosSwitch).toHaveAttribute("type", "button");
    expect(memosSwitch).toHaveAttribute("aria-checked", "true");
    expect(sampleNav()).toHaveTextContent("短记");
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(save).toBeDisabled();
    expect(restore).toBeDisabled();

    // Toggle off updates the draft preview, cancel restores the whole form.
    fireEvent.click(memosSwitch);
    expect(memosSwitch).toHaveAttribute("aria-checked", "false");
    expect(sampleNav()).not.toHaveTextContent("短记");
    expect(restore).toBeDisabled();
    expect(save).toBeEnabled();
    fireEvent.click(screen.getByRole("button", { name: /取消修改/ }));
    expect(memosSwitch).toHaveAttribute("aria-checked", "true");
    expect(sampleNav()).toHaveTextContent("短记");
    expect(save).toBeDisabled();

    // Restore defaults resets only scale and wrap, preserving the visibility draft.
    fireEvent.change(screen.getByLabelText("前台页面缩放"), { target: { value: "105" } });
    expect(screen.getByText("105%")).toBeInTheDocument();
    fireEvent.click(wrapSwitch);
    expect(wrapSwitch).toHaveAttribute("aria-checked", "false");
    expect(document.querySelector(".preview-paper")).toHaveAttribute("data-wrap", "false");
    fireEvent.click(memosSwitch);
    fireEvent.click(restore);
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(wrapSwitch).toHaveAttribute("aria-checked", "true");
    expect(document.querySelector(".preview-paper")).toHaveAttribute("data-wrap", "true");
    expect(memosSwitch).toHaveAttribute("aria-checked", "false");
    expect(sampleNav()).not.toHaveTextContent("短记");
    expect(save).toBeEnabled();

    fireEvent.click(screen.getByRole("button", { name: "放大" }));
    expect(screen.getByText("105%")).toBeInTheDocument();
    fireEvent.click(save);
    await waitFor(() => expect(save).toHaveTextContent("保存中..."));
    expect(save).toBeDisabled();
    fireEvent.click(save);
    expect(putBodies).toHaveLength(1);
    expect(putBodies[0]).toEqual({ pageScale: 105, showMemos: false });

    controls.releaseFirstSave?.(jsonResponse({ error: "保存失败，请重试" }, 500));
    expect(await screen.findByRole("alert")).toHaveTextContent("保存失败，请重试");
    expect(screen.getByText("105%")).toBeInTheDocument();
    expect(memosSwitch).toHaveAttribute("aria-checked", "false");
    expect(sampleNav()).not.toHaveTextContent("短记");
    expect(save).toBeEnabled();

    fireEvent.click(save);
    await waitFor(() => expect(onToast).toHaveBeenCalledWith("设置已保存（公开中）"));
    await waitFor(() => expect(save).toBeDisabled());
    expect(putBodies).toHaveLength(2);
    expect(putBodies[1]).toEqual({ pageScale: 105, showMemos: false });
    expect(memosSwitch).toHaveAttribute("aria-checked", "false");
    expect(screen.getByText("105%")).toBeInTheDocument();
  });

  it("shows loading state, reloads after a load failure, and does not overwrite another tab's memo setting", async () => {
    const initial = makeSettings();
    let getAttempts = 0;
    const controls: {
      releaseFirstGet?: (res: Response) => void;
      releaseSecondGet?: (res: Response) => void;
      releaseSave?: (res: Response) => void;
    } = {};
    const putBodies: Record<string, unknown>[] = [];
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.endsWith("/api/settings") && method === "GET") {
        getAttempts += 1;
        return new Promise<Response>((resolve) => {
          if (getAttempts === 1) controls.releaseFirstGet = resolve;
          else controls.releaseSecondGet = resolve;
        });
      }
      putBodies.push(JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>);
      return new Promise<Response>((resolve) => {
        controls.releaseSave = resolve;
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const onToast = vi.fn();

    render(<SettingsPage onUnauthorized={vi.fn()} onToast={onToast} />);
    expect(screen.getByLabelText("正在加载设置")).toBeInTheDocument();
    controls.releaseFirstGet?.(jsonResponse({ error: "加载设置失败" }, 500));
    expect(await screen.findByRole("alert")).toHaveTextContent("加载设置失败");

    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    expect(screen.getByLabelText("正在加载设置")).toBeInTheDocument();
    controls.releaseSecondGet?.(jsonResponse(initial));
    expect(await screen.findByText("阅读与显示")).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("前台页面缩放"), { target: { value: "110" } });
    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));
    await waitFor(() => expect(putBodies).toHaveLength(1));
    // Only the field changed in this tab is submitted, so another tab's showMemos=false survives.
    expect(putBodies[0]).toEqual({ pageScale: 110 });
    controls.releaseSave?.(
      jsonResponse({ ...initial, pageScale: 110, showMemos: false, updatedAt: "2026-12-17T02:00:00Z" })
    );
    await waitFor(() =>
      expect(screen.getByRole("switch", { name: "向访客展示短记" })).toHaveAttribute("aria-checked", "false")
    );
    expect(document.querySelector(".sample-nav")).not.toHaveTextContent("短记");
    expect(screen.getByText("110%")).toBeInTheDocument();
    await waitFor(() => expect(onToast).toHaveBeenCalledWith("设置已保存（公开中）"));
    await waitFor(() => expect(screen.getByRole("button", { name: "保存设置" })).toBeDisabled());
  });

  it("preserves in-flight user edits when a save response returns", async () => {
    const initial = makeSettings();
    let releaseSave: ((res: Response) => void) | undefined;
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.endsWith("/api/settings") && method === "GET") {
        return Promise.resolve(jsonResponse(initial));
      }
      return new Promise<Response>((resolve) => {
        releaseSave = resolve;
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const onToast = vi.fn();

    render(<SettingsPage onUnauthorized={vi.fn()} onToast={onToast} />);
    const titleInput = (await screen.findByLabelText("站点名称")) as HTMLInputElement;
    const subtitleInput = screen.getByLabelText("站点副标题") as HTMLInputElement;

    fireEvent.change(titleInput, { target: { value: "Wolves V1" } });
    fireEvent.click(screen.getByRole("button", { name: "保存设置" }));
    await waitFor(() => expect(releaseSave).toBeDefined());

    // Edit another field and also refine title while the first PUT is still in flight.
    fireEvent.change(subtitleInput, { target: { value: "保存期间新副标题" } });
    fireEvent.change(titleInput, { target: { value: "Wolves V2" } });

    releaseSave?.(
      jsonResponse({
        ...initial,
        siteTitle: "Wolves V1",
        showMemos: false,
        updatedAt: "2026-12-17T03:00:00Z",
      })
    );

    await waitFor(() => expect(onToast).toHaveBeenCalledWith("设置已保存（公开中）"));
    expect(titleInput.value).toBe("Wolves V2");
    expect(subtitleInput.value).toBe("保存期间新副标题");
    // Unedited fields adopt the latest server state, and save remains enabled for pending edits.
    expect(screen.getByRole("switch", { name: "向访客展示短记" })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByRole("button", { name: "保存设置" })).toBeEnabled();
  });
});
