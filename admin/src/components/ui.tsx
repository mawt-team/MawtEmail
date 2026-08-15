import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { X, ChevronLeft, ChevronRight, Eye, EyeOff } from "lucide-react";
import { useEffect, useRef, useState, forwardRef, type ButtonHTMLAttributes, type InputHTMLAttributes, type SelectHTMLAttributes, type TextareaHTMLAttributes } from "react";
import { useI18n } from "@/i18n";
import { sanitizeHtml } from "@/lib/sanitize";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// ---- Button(方案 G 三级按钮) ----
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
        variant === "ghost" && "text-ink-300 hover:bg-ink-850 hover:text-ink-100",
        variant === "outline" &&
          "border border-ink-700 bg-ink-900 text-ink-300 hover:bg-ink-850 hover:text-ink-100",
        variant === "danger" && "bg-danger/10 text-danger hover:bg-danger/20",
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

// ---- Card:DBX 式卡片 ----
export function Card({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn("rounded-[10px] border border-ink-700 bg-ink-900 p-5", className)}
      {...props}
    />
  );
}

// ---- Badge ----
export function Badge({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("inline-flex items-center rounded-full bg-accent-500 px-2 py-0.5 text-xs font-semibold text-on-accent", className)}>
      {children}
    </span>
  );
}

// ---- Switch:设置页开关(方案 G 黑白极简) ----
export function Switch({
  checked,
  onChange,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-6 w-11 shrink-0 rounded-full transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed",
        checked ? "bg-accent-500" : "bg-ink-700"
      )}
    >
      <span
        className={cn(
          "absolute top-0.5 size-5 rounded-full bg-white transition-all",
          checked ? "left-[22px]" : "left-0.5"
        )}
      />
    </button>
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

// ---- ConfirmModal:危险操作确认(模态仅用于确认类交互) ----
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
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div className="w-full max-w-sm rounded-[10px] border border-ink-700 bg-ink-900 p-5 shadow-lg" onClick={(e) => e.stopPropagation()}>
        <div className="text-sm font-semibold text-ink-100">{title}</div>
        <p className="mt-2 text-xs text-ink-300">{message}</p>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="outline" size="sm" onClick={onClose}>{cancelLabel}</Button>
          <Button variant="danger" size="sm" onClick={() => { onConfirm(); onClose(); }}>{confirmLabel}</Button>
        </div>
      </div>
    </div>
  );
}

// ---- Toast ----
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

// ---- 表格基类(13px、1px 行分隔) ----
export function Table({ head, children }: { head: string[]; children: React.ReactNode }) {
  return (
    <table className="w-full text-left text-[13px]">
      <thead>
        <tr className="text-ink-400">
          {head.map((h, i) => (
            <th key={i} className="py-1.5 pr-2 font-medium">{h}</th>
          ))}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  );
}
export function Tr({ children, className }: { children: React.ReactNode; className?: string }) {
  return <tr className={cn("border-t border-ink-700 text-ink-200", className)}>{children}</tr>;
}
export function Td({ children, className }: { children?: React.ReactNode; className?: string }) {
  return <td className={cn("py-2 pr-2", className)}>{children}</td>;
}

// ---- TableEmpty:表格空态(在 Table 内撑开提示行) ----
export function TableEmpty({ colSpan, title, hint }: { colSpan: number; title: string; hint?: string }) {
  return (
    <tr>
      <td colSpan={colSpan} className="py-10 text-center">
        <div className="text-sm font-medium text-ink-300">{title}</div>
        {hint && <div className="mt-1 text-xs text-ink-400">{hint}</div>}
      </td>
    </tr>
  );
}

// ---- Textarea(与客户端同款) ----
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

export function RichTextEditor({ value, onChange, className }: { value: string; onChange: (value: string) => void; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  // 渲染侧净化:服务端/历史数据可能含脏 HTML(事件属性、script 等),赋值前必须过滤
  useEffect(() => {
    if (ref.current) {
      const clean = sanitizeHtml(value);
      if (ref.current.innerHTML !== clean) ref.current.innerHTML = clean;
    }
  }, [value]);
  // 工具栏命令:execCommand 已废弃但仍是 contentEditable 无依赖方案的标准做法;
  // 产物同样经 sanitizeHtml 白名单净化,不引入脚本风险。
  function exec(cmd: string, arg?: string) {
    ref.current?.focus();
    document.execCommand(cmd, false, arg);
    if (ref.current) onChange(sanitizeHtml(ref.current.innerHTML));
  }
  const btn = "flex size-7 items-center justify-center rounded-md text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer text-xs";
  return (
    <div className={cn("overflow-hidden rounded-lg border border-ink-700 bg-ink-950 focus-within:border-accent-500", className)}>
      {/* 格式工具栏:加粗/斜体/下划线/删除线/标题/列表/引用/清除格式 */}
      <div className="flex flex-wrap items-center gap-0.5 border-b border-ink-700 bg-ink-900 px-1.5 py-1">
        <button type="button" title="加粗" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("bold"); }}><b>B</b></button>
        <button type="button" title="斜体" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("italic"); }}><i>I</i></button>
        <button type="button" title="下划线" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("underline"); }}><u>U</u></button>
        <button type="button" title="删除线" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("strikeThrough"); }}><s>S</s></button>
        <span className="mx-1 h-4 w-px bg-ink-700" />
        <button type="button" title="标题" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("formatBlock", "h3"); }}>H</button>
        <button type="button" title="无序列表" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("insertUnorderedList"); }}>•≡</button>
        <button type="button" title="有序列表" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("insertOrderedList"); }}>1≡</button>
        <button type="button" title="引用" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("formatBlock", "blockquote"); }}>&#10077;</button>
        <span className="mx-1 h-4 w-px bg-ink-700" />
        <button type="button" title="清除格式" className={btn} onMouseDown={(e) => { e.preventDefault(); exec("removeFormat"); }}>Tx</button>
      </div>
      <div ref={ref} contentEditable suppressContentEditableWarning onInput={(e) => onChange(sanitizeHtml(e.currentTarget.innerHTML))} className="min-h-32 p-3 text-sm text-ink-100 outline-none" />
    </div>
  );
}

// ---- Select(与客户端同款) ----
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

// ---- FieldRow:表单字段行(标签 + 控件,表单化统一模式) ----
export function FieldRow({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline gap-2">
        <span className="text-xs font-medium text-ink-300">{label}</span>
        {hint && <span className="text-[11px] text-ink-500">{hint}</span>}
      </div>
      {children}
    </div>
  );
}

// ---- PageHeader:页头(标题 + 说明 + 右侧主操作,页面统一模式) ----
export function PageHeader({ title, desc, actions }: { title: string; desc?: string; actions?: React.ReactNode }) {
  return (
    <div className="mb-5 flex items-start justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-lg font-bold text-ink-100">{title}</h1>
        {desc && <p className="mt-1 text-xs text-ink-400">{desc}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
    </div>
  );
}

// ---- SearchInput:搜索框(列表页统一) ----
export function SearchInput({ value, onChange, placeholder, className }: { value: string; onChange: (v: string) => void; placeholder?: string; className?: string }) {
  return (
    <Input
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
      className={cn("max-w-xs", className)}
    />
  );
}

// ---- ActionBar:底部固定操作栏(保存按钮唯一位置,方案 G) ----
export function ActionBar({ left, children }: { left?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="sticky bottom-0 z-10 flex items-center justify-between gap-3 border-t border-ink-700 bg-ink-900 px-5 py-3">
      <div>{left}</div>
      <div className="flex items-center gap-2">{children}</div>
    </div>
  );
}

// ---- Pagination:列表翻页(prev/next + 页码信息) ----
export function Pagination({ page, total, pageSize, onChange }: {
  page: number; total: number; pageSize: number; onChange: (p: number) => void;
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
        className="inline-flex items-center gap-1 rounded-lg border border-ink-700 px-2.5 py-1 text-ink-300 hover:bg-ink-850 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
      >
        <ChevronLeft className="size-3.5" /> {t("common.prev")}
      </button>
      <span>{pageInfo}</span>
      <button
        disabled={page >= totalPages}
        onClick={() => onChange(page + 1)}
        className="inline-flex items-center gap-1 rounded-lg border border-ink-700 px-2.5 py-1 text-ink-300 hover:bg-ink-850 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
      >
        {t("common.next")} <ChevronRight className="size-3.5" />
      </button>
    </div>
  );
}

// ---- SlidePanel:右侧滑出面板(设置/详情等辅助面板,方案 G) ----
export function SlidePanel({ open, title, onClose, children, width }: { open: boolean; title: string; onClose: () => void; children: React.ReactNode; width?: string }) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-[60] flex justify-end bg-black/30" onClick={onClose}>
      <div
        className={cn("flex h-full w-full max-w-md flex-col border-l border-ink-700 bg-ink-900", width ?? "max-w-md")}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex h-11 shrink-0 items-center gap-3 border-b border-ink-700 px-4">
          <span className="flex-1 text-sm font-semibold text-ink-100">{title}</span>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto p-4">{children}</div>
      </div>
    </div>
  );
}
