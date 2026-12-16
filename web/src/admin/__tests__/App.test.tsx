import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import App from "../App";
import { EditorPage } from "../pages/EditorPage";

describe("Admin App", () => {
  beforeEach(() => {
    window.location.hash = "";
    vi.restoreAllMocks();
  });

  it("renders posts management by default", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ items: [], total: 0 }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    );
    render(<App />);
    expect(screen.getByRole("heading", { name: "文章管理" })).toBeInTheDocument();
    expect(await screen.findByText("暂无符合条件的文章")).toBeInTheDocument();
  });

  it("preserves editor draft on 401 and does not open reauth on 502", async () => {
    const onUnauth = vi.fn();
    let saveAttempts = 0;
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      if (url.endsWith("/settings")) {
        return Promise.resolve(
          new Response(JSON.stringify({ codeWrap: true }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      // 1. Save fails with 502 Bad Gateway
      if (saveAttempts++ === 0) {
        return Promise.resolve(
          new Response("Bad Gateway", { status: 502, headers: { "Content-Type": "text/html" } })
        );
      }
      // 2. Save fails with 401 Unauthorized JSON
      return Promise.resolve(
        new Response(JSON.stringify({ error: "unauthorized" }), {
          status: 401,
          headers: { "Content-Type": "application/json" },
        })
      );
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <MemoryRouter initialEntries={["/editor/new"]}>
        <Routes>
          <Route
            path="/editor/:id"
            element={<EditorPage onUnauthorized={onUnauth} onToast={vi.fn()} />}
          />
        </Routes>
      </MemoryRouter>
    );

    const titleInput = screen.getByLabelText("文章标题");
    fireEvent.change(titleInput, { target: { value: "重要排障草稿" } });

    const saveBtn = screen.getByRole("button", { name: "保存" });
    fireEvent.click(saveBtn);

    expect(await screen.findByRole("alert")).toHaveTextContent("502");
    expect(onUnauth).not.toHaveBeenCalled();
    expect(titleInput).toHaveValue("重要排障草稿");

    fireEvent.click(saveBtn);
    expect(await screen.findByRole("alert")).toHaveTextContent("会话已过期");
    expect(onUnauth).toHaveBeenCalledTimes(1);
    expect(titleInput).toHaveValue("重要排障草稿");
  });
});
