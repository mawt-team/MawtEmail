import { Card, Kbd } from "@/components/ui";
import { useI18n } from "@/i18n";

// ---- 快捷键 ----
export default function ShortcutsPage() {
  const { t } = useI18n();
  const rows: [string, string][] = [
    ["j / k", t("shortcuts.move")],
    ["Enter", t("shortcuts.open")],
    ["r / f", t("shortcuts.reply_forward")],
    ["s", t("shortcuts.star")],
    ["e", t("shortcuts.trash")],
    ["# / Delete", t("shortcuts.delete")],
    ["Esc", t("shortcuts.esc")],
    ["Ctrl+K", t("shortcuts.search")],
    ["?", t("shortcuts.help")],
  ];
  return (
    <Card>
      <div className="text-sm font-semibold text-ink-100">{t("settings.shortcuts")}</div>
      <div className="mt-3 space-y-2">
        {rows.map(([k, d]) => (
          <div key={k} className="flex items-center justify-between text-[13px] text-ink-300">
            <span>{d}</span>
            <Kbd>{k}</Kbd>
          </div>
        ))}
      </div>
    </Card>
  );
}
