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

describe("SettingsPage reading display controls", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("supports cancel, restore defaults, preview toggles and failed save retry", async () => {
    let saveAttempts = 0;
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      const method = (init?.method ?? "GET").toUpperCase();
      if (!url.endsWith("/api/settings") || method === "GET") {
        return Promise.resolve(jsonResponse(makeSettings()));
      }
      const payload = JSON.parse(String(init?.body ?? "{}")) as SiteSettings;
      if (saveAttempts++ === 0) {
        return Promise.resolve(jsonResponse({ error: "保存失败，请重试" }, 500));
      }
      return Promise.resolve(jsonResponse({ ...payload, updatedAt: "2026-12-16T01:00:00Z" }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const onToast = vi.fn();

    render(<SettingsPage onUnauthorized={vi.fn()} onToast={onToast} />);
    expect(await screen.findByText("阅读与显示")).toBeInTheDocument();
    const range = screen.getByLabelText("前台页面缩放");
    const save = screen.getByRole("button", { name: "保存设置" });
    expect(save).toBeDisabled();
    expect(screen.getByText("100%")).toBeInTheDocument();

    fireEvent.change(range, { target: { value: "105" } });
    expect(screen.getByText("105%")).toBeInTheDocument();
    expect(save).toBeEnabled();
    fireEvent.click(screen.getByRole("button", { name: /取消修改/ }));
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(save).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "放大" }));
    const wrapSwitch = screen.getByRole("switch", { name: "代码块自动换行" });
    fireEvent.click(wrapSwitch);
    expect(wrapSwitch).toHaveAttribute("aria-checked", "false");
    expect(document.querySelector(".preview-paper")).toHaveAttribute("data-wrap", "false");
    fireEvent.click(screen.getByRole("button", { name: /恢复默认/ }));
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(wrapSwitch).toHaveAttribute("aria-checked", "true");
    expect(document.querySelector(".preview-paper")).toHaveAttribute("data-wrap", "true");
    expect(save).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "放大" }));
    fireEvent.click(save);
    expect(await screen.findByRole("alert")).toHaveTextContent("保存失败，请重试");
    expect(screen.getByText("105%")).toBeInTheDocument();
    expect(save).toBeEnabled();

    fireEvent.click(save);
    await waitFor(() => expect(onToast).toHaveBeenCalledWith("设置已保存（公开中）"));
    await waitFor(() => expect(save).toBeDisabled());
  });
});
