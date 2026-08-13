// Vitest 全局设置:注入 jest-dom 匹配器,每个用例后清理 DOM 与 localStorage
import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach } from "vitest";

// jsdom 未实现 innerText(contentEditable 编辑器与断言依赖它),退回 textContent
if (!("innerText" in HTMLElement.prototype)) {
  Object.defineProperty(HTMLElement.prototype, "innerText", {
    get() {
      return this.textContent ?? "";
    },
    configurable: true,
  });
}

afterEach(() => {
  cleanup();
  localStorage.clear();
});

beforeEach(() => {
  localStorage.clear();
});
