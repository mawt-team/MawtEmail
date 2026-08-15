import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { useEffect, useRef, useState, forwardRef, type ButtonHTMLAttributes, type InputHTMLAttributes, type TextareaHTMLAttributes, type SelectHTMLAttributes } from "react";
import { X, Info, Eye, EyeOff, ChevronLeft, ChevronRight } from "lucide-react";
import { useDragResize } from "@/lib/useDragResize";
import { useI18n } from "@/i18n";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// ---- Button ----
// 方案 G 三级按钮:primary 黑底白字(暗色反转) / outline 白底描边 / ghost 幽灵 / danger 语义红
type ButtonVariant = "primary" | "ghost" | "outline" | "danger";
type ButtonSize = "sm" | "md";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = "primary", size = "md", ...props }, ref) => (
    <button
      ref={ref}
      className={cn(
        "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-lg font-medium transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed",
        size === "sm" ? "px-3 py-1.5 text-xs" : "px-4 py-2 text-sm",
        variant === "primary" &&
          "bg-accent-500 text-on-accent hover:bg-accent-600 active:bg-accent-600",
        variant === "ghost" &&
          "text-ink-300 hover:bg-ink-850 hover:text-ink-100",
        variant === "outline" &&
          "border border-ink-700 bg-ink-900 text-ink-300 hover:bg-ink-850 hover:text-ink-100",
        variant === "danger" &&
          "bg-danger/10 text-danger hover:bg-danger/20",
        className
      )}
      {...props}
    />
  )
);
Button.displayName = "Button";

// ---- Input ----
export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => (
    <input
      ref={ref}
      className={cn(
        "w-full rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-ink-100 placeholder:text-ink-400 outline-none transition-colors focus:border-accent-500",
        className
      )}
      {...props}
    />
  )
);
Input.displayName = "Input";

// ---- PasswordInput:带显示/隐藏切换的密码框 ----
export const PasswordInput = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => {
    const { t } = useI18n();
    const [show, setShow] = useState(false);
    return (
      <div className={cn("relative", className)}>
        <Input ref={ref} type={show ? "text" : "password"} {...props} className="pr-9" />
        <button
          type="button"
          tabIndex={-1}
          aria-label={show ? t("common.hide_password") : t("common.show_password")}
          title={show ? t("common.hide_password") : t("common.show_password")}
          onClick={() => setShow((v) => !v)}
          className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-ink-400 transition-colors hover:text-ink-100 cursor-pointer"
        >
          {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </button>
      </div>
    );
  }
);
PasswordInput.displayName = "PasswordInput";

// ---- Textarea ----
export const Textarea = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <textarea
      ref={ref}
      className={cn(
        "w-full resize-none rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-ink-100 placeholder:text-ink-400 outline-none transition-colors focus:border-accent-500",
        className
      )}
      {...props}
    />
  )
);
Textarea.displayName = "Textarea";

// ---- Select ----
export const Select = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(
  ({ className, ...props }, ref) => (
    <select
      ref={ref}
      className={cn(
        "rounded-lg border border-ink-700 bg-ink-900 px-2.5 py-2 text-sm text-ink-100 outline-none transition-colors focus:border-accent-500 cursor-pointer",
        className
      )}
      {...props}
    />
  )
);
Select.displayName = "Select";

// ---- Switch:圆角滑块开关,on 态主色(黑白反转) ----
export function Switch({ checked, onChange, disabled }: { checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-5 w-9 shrink-0 rounded-full transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed",
        checked ? "bg-accent-500" : "bg-ink-600"
      )}
    >
      <span
        className={cn(
          "absolute left-0.5 top-0.5 size-4 rounded-full transition-transform",
          checked ? "translate-x-4 bg-on-accent" : "bg-white"
        )}
      />
    </button>
  );
}

// ---- Card:DBX 式卡片(1px 边框 + 卡片圆角令牌 + 无阴影) ----
export function Card({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn("rounded-card border border-ink-700 bg-ink-900 p-5", className)}
      {...props}
    />
  );
}

// ---- SlidePanel:右侧滑出面板(辅助信息/编辑表单) ----
export function SlidePanel({
  title,
  onClose,
  children,
  width = 380,
  footer,
  className,
}: {
  title: React.ReactNode;
  onClose: () => void;
  children: React.ReactNode;
  width?: number;
  footer?: React.ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "fixed inset-y-0 right-0 z-50 flex flex-col border-l border-ink-700 bg-ink-900",
        className
      )}
      style={{ width }}
    >
      <div className="flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4">
        <div className="text-sm font-semibold text-ink-100">{title}</div>
        <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
          <X className="size-4" />
        </button>
      </div>
      <div className="flex-1 overflow-y-auto p-4">{children}</div>
      {footer && <div className="shrink-0 border-t border-ink-700 px-4 py-3">{footer}</div>}
    </div>
  );
}

// ---- ActionBar:设置中心底部固定操作栏(保存按钮唯一位置) ----
export function ActionBar({ left, children }: { left?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="sticky bottom-0 z-10 flex items-center justify-between gap-3 border-t border-ink-700 bg-ink-900 px-5 py-3">
      <div>{left}</div>
      <div className="flex items-center gap-2">{children}</div>
    </div>
  );
}

// ---- Badge:未读数等 pill 徽标(主色底反色字) ----
export function Badge({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("inline-flex items-center rounded-full bg-accent-500 px-2 py-0.5 text-xs font-semibold text-on-accent", className)}>
      {children}
    </span>
  );
}

// ---- Modal:通用模态容器(表单/编辑类弹窗) ----
export function Modal({
  open,
  onClose,
  title,
  children,
  footer,
  className,
}: {
  open: boolean;
  onClose: () => void;
  title: React.ReactNode;
  children: React.ReactNode;
  footer?: React.ReactNode;
  className?: string;
}) {
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        className={cn(
          "flex w-full max-w-md flex-col overflow-hidden rounded-card border border-ink-700 bg-ink-900 shadow-lg",
          className
        )}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4">
          <div className="text-sm font-semibold text-ink-100">{title}</div>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="max-h-[70vh] overflow-y-auto p-4">{children}</div>
        {footer && <div className="shrink-0 border-t border-ink-700 px-4 py-3">{footer}</div>}
      </div>
    </div>
  );
}

// ---- ConfirmModal:危险操作确认(模态仅用于确认类交互;可拖动) ----
export function ConfirmModal({
  title,
  message,
  confirmLabel,
  cancelLabel,
  onConfirm,
  onClose,
}: {
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel: string;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const dlg = useDragResize({ minH: 140 });
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        ref={dlg.ref}
        className="relative flex w-full max-w-sm flex-col overflow-hidden rounded-card border border-ink-700 bg-ink-900 shadow-lg"
        style={dlg.style}
        onClick={(e) => e.stopPropagation()}
      >
        <div {...dlg.handleProps} className={cn(dlg.handleProps.className, "px-5 pt-5 text-sm font-semibold text-ink-100")}>
          {title}
        </div>
        <p className="flex-1 overflow-y-auto px-5 pt-2 text-xs break-words text-ink-300">{message}</p>
        <div className="flex justify-end gap-2 px-5 pt-4 pb-5">
          <Button variant="outline" size="sm" onClick={onClose}>{cancelLabel}</Button>
          <Button variant="danger" size="sm" onClick={() => { onConfirm(); onClose(); }}>{confirmLabel}</Button>
        </div>
        {dlg.handles}
      </div>
    </div>
  );
}

// ---- Kbd:快捷键提示芯片 ----
export function Kbd({ children }: { children: React.ReactNode }) {
  return (
    <kbd className="rounded border border-ink-700 bg-ink-850 px-1.5 py-0.5 text-[11px] text-ink-300">
      {children}
    </kbd>
  );
}

// ---- Hint:设置项说明气泡(悬停显示深色 tooltip,对标网易「?」说明) ----
export function Hint({ text }: { text: string }) {
  return (
    <span className="group relative inline-flex items-center">
      <Info className="size-3.5 text-ink-400 cursor-help" />
      <span className="pointer-events-none absolute bottom-full left-1/2 z-50 mb-1.5 hidden w-max max-w-56 -translate-x-1/2 rounded-lg bg-accent-500 px-2.5 py-1.5 text-[11px] leading-relaxed text-on-accent shadow-lg group-hover:block">
        {text}
      </span>
    </span>
  );
}

// ---- Avatar:首字母圆形头像;提供 src 时显示自定义图片(个人中心上传) ----
// 一组克制的扁平实色(无渐变),按名称稳定取色(方案 G 唯一彩色例外)
// 导出供群头像 9 宫格合成(Contacts.tsx)复用,保证单人头像与群格子取色一致
export const AVATAR_COLORS = [
  "#2563eb", "#0e7490", "#4d7c0f", "#b45309", "#be123c",
  "#6d28d9", "#0f766e", "#9d174d", "#1d4ed8", "#a16207",
];
export function Avatar({ name, size = 36, src }: { name: string; size?: number; src?: string }) {
  const initial = (name || "?").charAt(0).toUpperCase();
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) % AVATAR_COLORS.length;
  if (src) {
    return (
      <img
        src={src}
        alt={name}
        className="shrink-0 rounded-full object-cover"
        style={{ width: size, height: size }}
      />
    );
  }
  return (
    <div
      className="flex shrink-0 items-center justify-center rounded-full font-semibold text-white"
      style={{ width: size, height: size, fontSize: size * 0.42, background: AVATAR_COLORS[h] }}
    >
      {initial}
    </div>
  );
}

// ---- Spinner ----
export function Spinner({ className }: { className?: string }) {
  return (
    <div
      className={cn(
        "size-5 animate-spin rounded-full border-2 border-ink-600 border-t-ink-100",
        className
      )}
    />
  );
}

// ---- EmptyState ----
export function EmptyState({ icon, title, hint }: { icon: React.ReactNode; title: string; hint?: string }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 text-center">
      <div className="text-ink-600">{icon}</div>
      <div className="text-sm font-medium text-ink-300">{title}</div>
      {hint && <div className="max-w-xs text-xs text-ink-400">{hint}</div>}
    </div>
  );
}

// ---- Pagination:列表翻页(prev/next + 页码信息) ----
export function Pagination({ page, total, pageSize, onChange }: {
  page: number; total: number; pageSize: number; onChange: (page: number) => void;
}) {
  const { t } = useI18n();
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  if (total <= pageSize) return null;
  const pageInfo = t("common.page_info").replace("{page}", String(page)).replace("{total}", String(totalPages));
  return (
    <div className="mt-3 flex items-center justify-center gap-3 text-xs text-ink-400">
      <button
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className="inline-flex items-center gap-1 rounded-lg border border-ink-700 px-2.5 py-1 text-ink-300 hover:bg-ink-850 disabled:cursor-not-allowed disabled:opacity-40 cursor-pointer"
      >
        <ChevronLeft className="size-3.5" /> {t("common.prev")}
      </button>
      <span>{pageInfo}</span>
      <button
        disabled={page >= totalPages}
        onClick={() => onChange(page + 1)}
        className="inline-flex items-center gap-1 rounded-lg border border-ink-700 px-2.5 py-1 text-ink-300 hover:bg-ink-850 disabled:cursor-not-allowed disabled:opacity-40 cursor-pointer"
      >
        {t("common.next")} <ChevronRight className="size-3.5" />
      </button>
    </div>
  );
}

// ---- Toast:轻量操作反馈(顶部居中,黑底白字) ----
let toastListener: ((msg: string) => void) | null = null;
export function toast(msg: string) {
  toastListener?.(msg);
}
export function ToastHost() {
  const [msg, setMsg] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    toastListener = (m) => {
      setMsg(m);
      if (timer.current) clearTimeout(timer.current);
      timer.current = setTimeout(() => setMsg(null), 2200);
    };
    return () => {
      toastListener = null;
      if (timer.current) clearTimeout(timer.current);
    };
  }, []);
  if (!msg) return null;
  return (
    <div className="fixed left-1/2 top-4 z-[100] -translate-x-1/2 rounded-lg bg-accent-500 px-4 py-2 text-xs font-medium text-on-accent shadow-lg">
      {msg}
    </div>
  );
}
