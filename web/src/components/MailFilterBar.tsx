import { useEffect, useRef, useState } from "react";
import { MoreHorizontal, SlidersHorizontal } from "lucide-react";
import { cn } from "@/components/ui";

export type FilterTab = {
  key: string;
  label: string;
  count?: number;
  color?: string;
  active?: boolean;
  disabled?: boolean;
  onClick?: () => void;
};

export type FilterMenuItem = {
  key: string;
  label: string;
  checked?: boolean;
  onClick?: () => void;
  children?: FilterMenuItem[];
};

export type FilterAction = {
  key: string;
  icon: React.ReactNode;
  label: string;
  onClick?: () => void;
  menu?: FilterMenuItem[];
  disabled?: boolean;
  active?: boolean;
  danger?: boolean;
};

export type FilterConfigButton = {
  icon: React.ReactNode;
  label: string;
  menu: FilterMenuItem[];
};

export type MailFilterBarProps = {
  configButton?: FilterConfigButton;
  tabs: FilterTab[];
  filterTabs?: FilterTab[];
  filterTabsLabel?: string;
  actions: FilterAction[];
  extra?: React.ReactNode;
  className?: string;
};

const chipCls = (on: boolean) =>
  cn(
    "flex shrink-0 items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] cursor-pointer transition-colors",
    on ? "border-accent-500 text-accent-400" : "border-ink-700 text-ink-300 hover:text-ink-100"
  );

function MenuItem({
  item,
  onClose,
}: {
  item: FilterMenuItem;
  onClose: () => void;
}) {
  const [subOpen, setSubOpen] = useState(false);
  const [subAnchor, setSubAnchor] = useState<DOMRect | null>(null);
  const itemRef = useRef<HTMLButtonElement>(null);
  const hasChildren = (item.children?.length ?? 0) > 0;

  return (
    <div
      className="relative"
      onMouseEnter={() => {
        if (hasChildren && itemRef.current) {
          setSubAnchor(itemRef.current.getBoundingClientRect());
          setSubOpen(true);
        }
      }}
      onMouseLeave={() => setSubOpen(false)}
    >
      <button
        ref={itemRef}
        onClick={() => {
          item.onClick?.();
          if (!hasChildren) onClose();
        }}
        className={cn(
          "flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs cursor-pointer",
          item.checked ? "text-accent-400" : "text-ink-200 hover:bg-ink-850"
        )}
      >
        {!hasChildren && (
          <span
            className={cn(
              "block size-3 shrink-0 rounded border",
              item.checked ? "border-accent-500 bg-accent-500" : "border-ink-600"
            )}
          />
        )}
        {hasChildren && <span className="block size-3 shrink-0" />}
        <span className="truncate">{item.label}</span>
        {hasChildren && <span className="ml-auto text-ink-500">›</span>}
      </button>
      {hasChildren && subOpen && subAnchor && (
        <div
          className="fixed z-50 max-h-[70vh] min-w-[8rem] overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl"
          style={{ top: subAnchor.top, left: subAnchor.right + 4 }}
        >
          {item.children!.map((child) => (
            <MenuItem key={child.key} item={child} onClose={onClose} />
          ))}
        </div>
      )}
    </div>
  );
}

function DropdownMenu({
  items,
  onClose,
  anchor,
}: {
  items: FilterMenuItem[];
  onClose: () => void;
  anchor: DOMRect;
}) {
  return (
    <>
      <div className="fixed inset-0 z-30" onClick={onClose} />
      <div
        className="fixed z-40 max-h-[70vh] min-w-[8rem] overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl"
        style={{ top: anchor.bottom + 4, left: anchor.left }}
      >
        {items.map((item) => (
          <MenuItem key={item.key} item={item} onClose={onClose} />
        ))}
      </div>
    </>
  );
}

// 标签筛选通用组件(对标网易邮箱大师列表顶栏):
// 左侧配置按钮 + chips 标签(自动折叠) + 右侧操作图标/下拉
export function MailFilterBar({ configButton, tabs, filterTabs, filterTabsLabel, actions, extra, className }: MailFilterBarProps) {
  const [visibleCount, setVisibleCount] = useState(tabs.length);
  const containerRef = useRef<HTMLDivElement>(null);
  const chipRefs = useRef<(HTMLButtonElement | null)[]>([]);
  const overflowBtnRef = useRef<HTMLButtonElement>(null);
  const [overflowOpen, setOverflowOpen] = useState(false);
  const [overflowPos, setOverflowPos] = useState<DOMRect | null>(null);

  const [openMenu, setOpenMenu] = useState<{ key: string; anchor: DOMRect } | null>(null);

  // 响应式折叠:顶栏过窄时把右侧操作/快捷筛选收进下拉,优先保证左侧 tabs 显示
  const rootRef = useRef<HTMLDivElement>(null);
  const [rootWidth, setRootWidth] = useState<number>(0);
  const compactFilters = rootWidth > 0 && rootWidth < 440;
  const compactActions = rootWidth > 0 && rootWidth < 520;

  useEffect(() => {
    const container = containerRef.current;
    const root = rootRef.current;
    // 左侧普通标签为空时，快捷筛选与操作仍可能在窄列中溢出，
    // 因此仍需根据根容器宽度决定是否折叠。
    if (tabs.length === 0) {
      setVisibleCount(0);
    }
    if (!root || (tabs.length > 0 && !container)) return;
    let raf = 0;
    const measure = () => {
      const width = container?.clientWidth ?? 0;
      setRootWidth(root.clientWidth);
      if (tabs.length === 0) return;
      const overflowReserve = 44;
      // 若 ref 尚未全部挂载,先用默认宽度估算,避免初次渲染时把所有 chips 折叠进「...」
      const readyRefs = chipRefs.current.filter(Boolean).length;
      if (readyRefs < tabs.length) {
        const estChipWidth = 56 + 4;
        let estUsed = 0;
        let estCount = 0;
        for (let i = 0; i < tabs.length; i++) {
          const reserve = i < tabs.length - 1 ? overflowReserve : 0;
          if (estUsed + estChipWidth + reserve <= width) {
            estUsed += estChipWidth;
            estCount++;
          } else {
            break;
          }
        }
        setVisibleCount(estCount);
        raf = requestAnimationFrame(measure);
        return;
      }
      let used = 0;
      let count = 0;
      for (let i = 0; i < chipRefs.current.length; i++) {
        const chip = chipRefs.current[i];
        const chipWidth = (chip ? chip.offsetWidth : 56) + 4;
        const reserve = i < tabs.length - 1 ? overflowReserve : 0;
        if (used + chipWidth + reserve <= width) {
          used += chipWidth;
          count++;
        } else {
          break;
        }
      }
      setVisibleCount(count);
    };
    measure();
    const ro = new ResizeObserver(measure);
    if (container) ro.observe(container);
    ro.observe(root);
    return () => {
      ro.disconnect();
      cancelAnimationFrame(raf);
    };
  }, [tabs]);

  const visible = tabs.slice(0, visibleCount);
  const hidden = tabs.slice(visibleCount);

  return (
    <div ref={rootRef} className={cn("flex items-center gap-1.5", className)}>
      {/* 左侧:配置按钮(如标签分组齿轮) */}
      {configButton && (
        <div className="relative shrink-0">
          <button
            onClick={(e) => {
              const rect = (e.currentTarget as HTMLButtonElement).getBoundingClientRect();
              setOpenMenu({ key: "config", anchor: rect });
            }}
            title={configButton.label}
            className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            {configButton.icon}
          </button>
          {openMenu?.key === "config" && (
            <DropdownMenu
              items={configButton.menu}
              anchor={openMenu.anchor}
              onClose={() => setOpenMenu(null)}
            />
          )}
        </div>
      )}

      {/* 中间:tabs chips,自动折叠到「...」;无筛选项时整块隐藏(快捷视图/草稿箱等) */}
      {tabs.length > 0 && (
        <div ref={containerRef} className="flex min-w-0 flex-1 items-center gap-1 overflow-hidden">
        {visible.map((tab, i) => (
          <button
            key={tab.key}
            ref={(el) => { chipRefs.current[i] = el; }}
            disabled={tab.disabled}
            onClick={tab.onClick}
            title={tab.label}
            className={cn(chipCls(!!tab.active), tab.disabled && "cursor-not-allowed opacity-50")}
          >
            {tab.color && <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: tab.color }} />}
            <span className="truncate">{tab.label}</span>
            {tab.count !== undefined && <span className="text-ink-500">{tab.count}</span>}
          </button>
        ))}
        {hidden.length > 0 && (
          <>
            <button
              ref={overflowBtnRef}
              onClick={() => {
                const rect = overflowBtnRef.current?.getBoundingClientRect();
                if (rect) setOverflowPos(rect);
                setOverflowOpen(true);
              }}
              className={chipCls(false)}
            >
              ...
            </button>
            {overflowOpen && overflowPos && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setOverflowOpen(false)} />
                <div
                  className="fixed z-40 w-44 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl"
                  style={{ top: overflowPos.bottom + 4, left: overflowPos.left }}
                >
                  {hidden.map((tab) => (
                    <button
                      key={tab.key}
                      onClick={() => {
                        tab.onClick?.();
                        setOverflowOpen(false);
                      }}
                      className={cn(
                        "flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs cursor-pointer",
                        tab.active ? "text-accent-400" : "text-ink-200 hover:bg-ink-850"
                      )}
                    >
                      <span
                        className={cn(
                          "block size-3 rounded border",
                          tab.active ? "border-accent-500 bg-accent-500" : "border-ink-600"
                        )}
                      />
                      {tab.color && <span className="size-2 rounded-full" style={{ backgroundColor: tab.color }} />}
                      <span className="truncate">{tab.label}</span>
                      {tab.count !== undefined && <span className="ml-auto text-ink-500">{tab.count}</span>}
                    </button>
                  ))}
                </div>
              </>
            )}
          </>
        )}
      </div>
      )}

      {/* 中右:快捷筛选 chips,与左侧分组标签视觉分区;空间不足时收为下拉 */}
      {(filterTabs?.length ?? 0) > 0 && (
        <div className="flex shrink-0 items-center gap-1 border-l border-ink-700 pl-2">
          {compactFilters ? (
            <div className="relative">
              <button
                title={filterTabsLabel || ""}
                onClick={(e) => {
                  const rect = (e.currentTarget as HTMLButtonElement).getBoundingClientRect();
                  setOpenMenu({ key: "filter-tabs", anchor: rect });
                }}
                className={cn(
                  "rounded p-0.5 transition-colors cursor-pointer",
                  filterTabs!.some((t) => t.active) ? "text-accent-400" : "text-ink-400 hover:bg-ink-850 hover:text-ink-100"
                )}
              >
                <SlidersHorizontal className="size-4" />
              </button>
              {openMenu?.key === "filter-tabs" && (
                <DropdownMenu
                  items={filterTabs!.map((tab) => ({
                    key: tab.key,
                    label: tab.label,
                    checked: !!tab.active,
                    onClick: () => {
                      tab.onClick?.();
                      setOpenMenu(null);
                    },
                  }))}
                  anchor={openMenu.anchor}
                  onClose={() => setOpenMenu(null)}
                />
              )}
            </div>
          ) : (
            <>
              {filterTabsLabel && <span className="text-[10px] text-ink-500">{filterTabsLabel}</span>}
              {filterTabs!.map((tab) => (
                <button
                  key={tab.key}
                  disabled={tab.disabled}
                  onClick={tab.onClick}
                  title={tab.label}
                  className={cn(chipCls(!!tab.active), tab.disabled && "cursor-not-allowed opacity-50")}
                >
                  {tab.color && <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: tab.color }} />}
                  <span className="truncate">{tab.label}</span>
                  {tab.count !== undefined && <span className="text-ink-500">{tab.count}</span>}
                </button>
              ))}
            </>
          )}
        </div>
      )}

      {/* 右侧:操作按钮与额外内容;空间不足时收为「更多」下拉 */}
      <div className="flex shrink-0 items-center gap-1 border-l border-ink-700 pl-2">
        {compactActions ? (
          <>
            <div className="relative">
              <button
                title="更多"
                onClick={(e) => {
                  const rect = (e.currentTarget as HTMLButtonElement).getBoundingClientRect();
                  setOpenMenu({ key: "more-actions", anchor: rect });
                }}
                className="rounded p-0.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
              >
                <MoreHorizontal className="size-4" />
              </button>
              {openMenu?.key === "more-actions" && (
                <DropdownMenu
                  items={actions.map((action) => ({
                    key: action.key,
                    label: action.label,
                    checked: action.active,
                    disabled: action.disabled,
                    onClick: () => {
                      if (!action.disabled) {
                        action.onClick?.();
                        setOpenMenu(null);
                      }
                    },
                    children: action.menu,
                  }))}
                  anchor={openMenu.anchor}
                  onClose={() => setOpenMenu(null)}
                />
              )}
            </div>
            {extra}
          </>
        ) : (
          <>
            {actions.map((action) => (
              <div key={action.key} className="relative">
                <button
                  disabled={action.disabled}
                  title={action.label}
                  onClick={(e) => {
                    if (action.menu) {
                      const rect = (e.currentTarget as HTMLButtonElement).getBoundingClientRect();
                      setOpenMenu({ key: action.key, anchor: rect });
                    } else {
                      action.onClick?.();
                    }
                  }}
                  className={cn(
                    "rounded p-0.5 transition-colors cursor-pointer",
                    action.disabled && "cursor-not-allowed text-ink-600",
                    !action.disabled && action.danger && "text-danger hover:bg-ink-850 hover:text-danger",
                    !action.disabled && !action.danger && (action.active ? "text-accent-400" : "text-ink-400 hover:bg-ink-850 hover:text-ink-100")
                  )}
                >
                  {action.icon}
                </button>
                {action.menu && openMenu?.key === action.key && (
                  <DropdownMenu items={action.menu} anchor={openMenu.anchor} onClose={() => setOpenMenu(null)} />
                )}
              </div>
            ))}
            {extra}
          </>
        )}
      </div>
    </div>
  );
}
