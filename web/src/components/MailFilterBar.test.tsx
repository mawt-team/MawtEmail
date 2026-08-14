import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MailFilterBar } from "./MailFilterBar";

class ResizeObserverMock {
  constructor(private readonly callback: ResizeObserverCallback) {}

  observe() {
    this.callback([], this as unknown as ResizeObserver);
  }

  disconnect() {}
}

describe("MailFilterBar", () => {
  const originalClientWidth = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientWidth");

  beforeEach(() => {
    vi.stubGlobal("ResizeObserver", ResizeObserverMock);
    Object.defineProperty(HTMLElement.prototype, "clientWidth", {
      configurable: true,
      get: () => 300,
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    if (originalClientWidth) {
      Object.defineProperty(HTMLElement.prototype, "clientWidth", originalClientWidth);
    } else {
      delete (HTMLElement.prototype as { clientWidth?: number }).clientWidth;
    }
  });

  it("在没有普通标签的窄列中折叠快捷筛选和操作", async () => {
    render(
      <MailFilterBar
        tabs={[]}
        filterTabs={[
          { key: "unread", label: "仅未读" },
          { key: "important", label: "仅红旗" },
        ]}
        filterTabsLabel="快捷筛选"
        actions={[{ key: "read-all", label: "全部已读", icon: <span /> }]}
      />
    );

    await waitFor(() => {
      expect(screen.getByTitle("快捷筛选")).toBeInTheDocument();
      expect(screen.getByTitle("更多")).toBeInTheDocument();
    });
  });
});
