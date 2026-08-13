import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import Compose from "./Compose";

// mock REST 客户端,聚焦组件行为(校验/富文本判定/附件/草稿)
const mockApi = vi.hoisted(() => ({
  postForm: vi.fn(),
  del: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  get: vi.fn().mockResolvedValue([]), // 签名列表拉取:默认空
}));
vi.mock("@/api/client", () => ({ api: mockApi }));

function renderCompose(props: Partial<Parameters<typeof Compose>[0]> = {}) {
  return render(
    <Compose
      initialTo=""
      initialSubject=""
      initialBody=""
      onClose={() => {}}
      onSent={() => {}}
      onDraftSaved={() => {}}
      {...props}
    />
  );
}

// 模拟用户输入:直接设置 contentEditable 的 HTML 并触发 input 事件
async function setEditorHtml(html: string) {
  const editor = document.querySelector(".compose-editor") as HTMLElement;
  expect(editor).not.toBeNull();
  editor.innerHTML = html;
  fireEvent.input(editor);
}

async function fillRecipient(value: string) {
  // 标签化收件人:输入后回车变为标签(不再手填逗号)
  const input = screen.getByPlaceholderText("收件人地址,回车添加");
  fireEvent.change(input, { target: { value } });
  fireEvent.keyDown(input, { key: "Enter" });
}

describe("Compose 写信组件", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("渲染写信窗口标题与发送/保存按钮", () => {
    renderCompose();
    expect(screen.getByText("写邮件")).toBeInTheDocument();
    expect(screen.getByText("发送")).toBeInTheDocument();
    expect(screen.getByText("保存草稿")).toBeInTheDocument();
  });

  it("无收件人时发送被拦截并提示", async () => {
    renderCompose();
    fireEvent.click(screen.getByText("发送"));
    expect(await screen.findByText("请填写收件人地址")).toBeInTheDocument();
    expect(mockApi.postForm).not.toHaveBeenCalled();
  });
  it("富文本内容(h2/strong)走 html 通道发送", async () => {
    renderCompose();
    await setEditorHtml("<h2>会议通知</h2><p>明天<strong>上午 10 点</strong>开会</p>");
    await fillRecipient("bob@example.com");
    mockApi.postForm.mockResolvedValue({ status: "queued" });

    fireEvent.click(screen.getByText("发送"));

    await waitFor(() => expect(mockApi.postForm).toHaveBeenCalled());
    const form = mockApi.postForm.mock.calls[0][1] as FormData;
    expect(form.get("html")).toContain("<h2>会议通知</h2>");
    expect(form.get("body")).toContain("会议通知");
    expect(form.get("to")).toBe("bob@example.com");
  });

  it("纯文本(div/br 布局)不发送 html 字段", async () => {
    renderCompose();
    await setEditorHtml("<div>普通文本<br>第二行</div>");
    await fillRecipient("bob@example.com");
    mockApi.postForm.mockResolvedValue({ status: "queued" });

    fireEvent.click(screen.getByText("发送"));

    await waitFor(() => expect(mockApi.postForm).toHaveBeenCalled());
    const form = mockApi.postForm.mock.calls[0][1] as FormData;
    // 纯文本时组件不 append html 字段(空串不发送)
    expect(form.get("html")).toBeNull();
    expect(form.get("body")).toContain("普通文本");
  });

  it("附件经文件选择器添加并随发送上传", async () => {
    renderCompose();
    const file = new File(["hello"], "report.pdf", { type: "application/pdf" });
    const input = document.querySelector('input[type="file"]') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [file] } });

    expect(screen.getByText("report.pdf")).toBeInTheDocument();

    await fillRecipient("bob@example.com");
    mockApi.postForm.mockResolvedValue({ status: "queued" });
    fireEvent.click(screen.getByText("发送"));

    await waitFor(() => expect(mockApi.postForm).toHaveBeenCalled());
    const form = mockApi.postForm.mock.calls[0][1] as FormData;
    expect(form.getAll("files")).toHaveLength(1);
  });

  it("编辑已有草稿时保存走 PUT /drafts/{id}", async () => {
    renderCompose({ draftId: 18, initialSubject: "草稿标题" });
    expect(screen.getByText("编辑草稿")).toBeInTheDocument();
    mockApi.put.mockResolvedValue({ status: "saved" });

    fireEvent.click(screen.getByText("保存草稿"));

    await waitFor(() =>
      expect(mockApi.put).toHaveBeenCalledWith("/drafts/18", expect.any(Object))
    );
  });

  it("新建草稿保存走 POST /drafts", async () => {
    renderCompose();
    mockApi.post.mockResolvedValue({ status: "saved" });

    fireEvent.click(screen.getByText("保存草稿"));

    await waitFor(() =>
      expect(mockApi.post).toHaveBeenCalledWith("/drafts", expect.any(Object))
    );
  });
});
