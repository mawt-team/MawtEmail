import { useCallback, useMemo, useRef, useState } from "react";

// 弹窗拖动 + 缩放。对标网易邮箱大师原生窗口:
//   - 只有标题栏可按下拖动;正文/错误提示等区域按下只做文本划选(可正常复制)。
//   - 四角 + 四边可拖动缩放;弹窗由 flex 居中,故缩放时位移取增量的一半以固定对边。
// 用法:
//   const dlg = useDragResize();
//   <div ref={dlg.ref} className="relative ..." style={dlg.style}>
//     <div {...dlg.handleProps}>标题栏</div>
//     ...
//     {dlg.handles}
//   </div>
export interface DragResize {
  /** 挂在弹窗最外层容器上(容器需带 relative) */
  ref: React.RefObject<HTMLDivElement | null>;
  /** 挂在标题栏(拖动把手)上 */
  handleProps: { onMouseDown: (e: React.MouseEvent) => void; className: string };
  /** 挂在弹窗最外层容器上 */
  style: React.CSSProperties;
  /** 四角 + 四边缩放把手,渲染在容器内部 */
  handles: React.ReactNode;
}

const MIN_W = 320;
const MIN_H = 160;

// 缩放把手:方向 → 定位类名(含光标)
const HANDLES: [string, string][] = [
  ["n", "-top-1 left-3 right-3 h-2 cursor-ns-resize"],
  ["s", "-bottom-1 left-3 right-3 h-2 cursor-ns-resize"],
  ["w", "-left-1 top-3 bottom-3 w-2 cursor-ew-resize"],
  ["e", "-right-1 top-3 bottom-3 w-2 cursor-ew-resize"],
  ["nw", "-left-1 -top-1 size-3.5 cursor-nwse-resize"],
  ["ne", "-right-1 -top-1 size-3.5 cursor-nesw-resize"],
  ["sw", "-left-1 -bottom-1 size-3.5 cursor-nesw-resize"],
  ["se", "-right-1 -bottom-1 size-3.5 cursor-nwse-resize"],
];

// 标题栏内这些元素上按下不触发拖动(否则按钮/输入框无法正常使用)
const NO_DRAG = "button, input, select, textarea, a, label, [contenteditable]";

export function useDragResize(opts?: { minW?: number; minH?: number }): DragResize {
  const minW = opts?.minW ?? MIN_W;
  const minH = opts?.minH ?? MIN_H;
  const ref = useRef<HTMLDivElement>(null);
  const posRef = useRef({ x: 0, y: 0 });
  const [pos, setPosState] = useState({ x: 0, y: 0 });
  const [size, setSize] = useState<{ w: number; h: number } | null>(null);

  const setPos = useCallback((p: { x: number; y: number }) => {
    posRef.current = p;
    setPosState(p);
  }, []);

  // 拖动/缩放期间禁用整页文本选择,结束后恢复
  const track = useCallback((move: (ev: MouseEvent) => void) => {
    const prev = document.body.style.userSelect;
    document.body.style.userSelect = "none";
    const up = () => {
      document.body.style.userSelect = prev;
      document.removeEventListener("mousemove", move);
      document.removeEventListener("mouseup", up);
    };
    document.addEventListener("mousemove", move);
    document.addEventListener("mouseup", up);
  }, []);

  const startDrag = useCallback(
    (e: React.MouseEvent) => {
      if (e.button !== 0) return;
      if ((e.target as HTMLElement).closest(NO_DRAG)) return;
      e.preventDefault();
      const sx = e.clientX;
      const sy = e.clientY;
      const ox = posRef.current.x;
      const oy = posRef.current.y;
      track((ev) => setPos({ x: ox + ev.clientX - sx, y: oy + ev.clientY - sy }));
    },
    [setPos, track]
  );

  const startResize = useCallback(
    (dir: string) => (e: React.MouseEvent) => {
      if (e.button !== 0 || !ref.current) return;
      e.preventDefault();
      e.stopPropagation();
      const r = ref.current.getBoundingClientRect();
      const sw = r.width;
      const sh = r.height;
      const sx = e.clientX;
      const sy = e.clientY;
      const ox = posRef.current.x;
      const oy = posRef.current.y;
      track((ev) => {
        const dx = ev.clientX - sx;
        const dy = ev.clientY - sy;
        let w = sw;
        let h = sh;
        let x = ox;
        let y = oy;
        if (dir.includes("e")) {
          w = Math.min(Math.max(sw + dx, minW), window.innerWidth);
          x = ox + (w - sw) / 2;
        } else if (dir.includes("w")) {
          w = Math.min(Math.max(sw - dx, minW), window.innerWidth);
          x = ox - (w - sw) / 2;
        }
        if (dir.includes("s")) {
          h = Math.min(Math.max(sh + dy, minH), window.innerHeight);
          y = oy + (h - sh) / 2;
        } else if (dir.includes("n")) {
          h = Math.min(Math.max(sh - dy, minH), window.innerHeight);
          y = oy - (h - sh) / 2;
        }
        setSize({ w, h });
        setPos({ x, y });
      });
    },
    [minH, minW, setPos, track]
  );

  const handles = useMemo(
    () => (
      <>
        {HANDLES.map(([dir, cls]) => (
          <div key={dir} onMouseDown={startResize(dir)} className={`absolute z-50 hidden sm:block ${cls}`} />
        ))}
      </>
    ),
    [startResize]
  );

  const style: React.CSSProperties = {
    transform: pos.x || pos.y ? `translate(${pos.x}px, ${pos.y}px)` : undefined,
    ...(size ? { width: size.w, height: size.h, maxWidth: "none", maxHeight: "none" } : null),
  };

  return {
    ref,
    handleProps: { onMouseDown: startDrag, className: "cursor-move select-none" },
    style,
    handles,
  };
}
