import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Button, Card } from "./ui";

describe("admin ui", () => {
  it("Button 渲染文本", () => {
    render(<Button>添加</Button>);
    expect(screen.getByRole("button", { name: "添加" })).toBeTruthy();
  });

  it("Card 渲染子节点", () => {
    render(<Card>内容</Card>);
    expect(screen.getByText("内容")).toBeTruthy();
  });
});
