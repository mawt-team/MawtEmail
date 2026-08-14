import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import TrackingMails from "./TrackingMails";

const mockApi = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock("@/api/client", () => ({ api: mockApi }));

describe("TrackingMails", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("uses filtered row count for pagination while keeping summary totals", async () => {
    mockApi.get.mockResolvedValue({
      items: [],
      total: 9,
      list_total: 2,
      read_total: 6,
      unread_total: 3,
    });

    render(<TrackingMails />);
    await waitFor(() => expect(mockApi.get).toHaveBeenCalled());

    expect(screen.getByText("9")).toBeInTheDocument();
    expect(screen.getByText((_, element) => {
      const text = element?.textContent?.trim() ?? "";
      return text.includes("2") && text.length <= 6;
    })).toBeInTheDocument();
    expect(screen.getByText((_, element) => {
      return element?.className === "text-xs text-ink-400" && /^\D*1 \/ 1\D*$/.test(element.textContent?.trim() ?? "");
    })).toBeInTheDocument();
  });
});
