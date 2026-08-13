import { beforeEach, describe, expect, it } from "vitest";
import { applyAppearance, resolveTheme, useThemeStore } from "./theme";

describe("theme store", () => {
  beforeEach(() => {
    useThemeStore.setState({ mode: "light", theme: "light", accent: "snow", font: "mawt", fontSize: "medium", radius: "small", customAccent: "#4f46e5", customBg: "" });
  });

  it("默认亮色,快捷切换在亮暗间反转", () => {
    expect(useThemeStore.getState().theme).toBe("light");
    useThemeStore.getState().toggle();
    expect(useThemeStore.getState().theme).toBe("dark");
    expect(useThemeStore.getState().mode).toBe("dark");
    useThemeStore.getState().toggle();
    expect(useThemeStore.getState().theme).toBe("light");
  });

  it("跟随系统模式解析为亮色(测试环境无暗色偏好)", () => {
    useThemeStore.getState().setMode("system");
    expect(resolveTheme("system")).toBe("light");
    expect(useThemeStore.getState().theme).toBe("light");
  });

  it("配色/字体/字号/圆角可设置", () => {
    useThemeStore.getState().setAccent("cobalt");
    useThemeStore.getState().setFont("serif");
    useThemeStore.getState().setFontSize("large");
    useThemeStore.getState().setRadius("large");
    const s = useThemeStore.getState();
    expect(s.accent).toBe("cobalt");
    expect(s.font).toBe("serif");
    expect(s.fontSize).toBe("large");
    expect(s.radius).toBe("large");
  });

  it("applyAppearance 写入 <html data-*>", () => {
    applyAppearance({ mode: "dark", theme: "dark", accent: "teal", font: "system", fontSize: "small", radius: "none", customAccent: "#4f46e5", customBg: "" });
    const d = document.documentElement.dataset;
    expect(d.theme).toBe("dark");
    expect(d.accent).toBe("teal");
    expect(d.font).toBe("system");
    expect(d.fontSize).toBe("small");
    expect(d.radius).toBe("none");
  });
});
