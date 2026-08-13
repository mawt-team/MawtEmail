import { useEffect, useRef } from "react";

// 全局后退抑制:某模态主动关闭(按钮/Esc)时 history.back() 触发 popstate,
// 会误关下层模态;back 后短时间内所有 popstate 一律忽略。
let suppressUntil = 0;

// useModalBack 模态后退集成:
// 挂载时 pushState 占位条目(与当前同 URL,浏览器后退不会离开应用),
// 用户按后退 → popstate → 关闭本模态(条目已被浏览器移除,无需回退);
// 关闭按钮/Esc 主动关闭 → 卸载时 history.back() 回退占位条目,保持历史栈干净。
export function useModalBack(onClose: () => void) {
  const ref = useRef(onClose);
  ref.current = onClose;
  const viaPop = useRef(false);

  useEffect(() => {
    viaPop.current = false;
    window.history.pushState({ mawtModal: true }, "", window.location.pathname);

    const onPop = () => {
      if (Date.now() < suppressUntil) return;
      viaPop.current = true;
      ref.current();
    };
    window.addEventListener("popstate", onPop);
    return () => {
      window.removeEventListener("popstate", onPop);
      // 主动关闭:回退本模态占位条目(抑制其他模态的 popstate 误触发)
      const st = window.history.state as { mawtModal?: boolean } | null;
      if (!viaPop.current && st?.mawtModal) {
        suppressUntil = Date.now() + 250;
        window.history.back();
      }
    };
  }, []);
}
