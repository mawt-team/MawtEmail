import { useEffect, useState } from "react";
import { FileText, Globe, Github } from "lucide-react";
import { Card } from "@/components/ui";
import { api } from "@/api/client";
import { useI18n } from "@/i18n";

// 官网与 GitHub 仓库(公开品牌资产,可入库)
const WEBSITE_URL = "https://mawt.cc";
const GITHUB_URL = "https://github.com/mawt-dev/MawtEmail";

interface Agreement {
  id: number;
  name: string;
  sort_order: number;
}

// ---- 关于:品牌/版本信息 + 服务协议列表(管理端维护,点击跳转公开 HTML 页) ----
export default function AboutPage() {
  const { t } = useI18n();
  const [version, setVersion] = useState("");
  const [agreements, setAgreements] = useState<Agreement[]>([]);

  useEffect(() => {
    api.get<{ version?: string }>("/public/version").then((v) => setVersion(v.version ?? "")).catch(() => {});
    api.get<Agreement[]>("/agreements").then((a) => setAgreements(a ?? [])).catch(() => {});
  }, []);

  return (
    <Card>
      <div className="text-sm font-semibold text-ink-100">MawtEmail</div>
      <p className="mt-2 text-[13px] text-ink-300">{t("about.desc")}</p>
      <p className="mt-2 text-xs text-ink-500">{t("about.links")}</p>
      {/* 版本信息(公开接口,无需认证) */}
      <div className="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-ink-700 bg-ink-850 px-3 py-1.5 text-xs text-ink-300">
        {t("about.version")} <span className="font-mono text-ink-100">{version || "…"}</span>
      </div>

      {/* 官网与 GitHub 仓库链接 */}
      <div className="mt-4 flex gap-2">
        <a
          href={WEBSITE_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-200 transition-colors hover:border-accent-500/40 hover:text-accent-400"
        >
          <Globe className="size-3.5 shrink-0 text-ink-400" />
          {t("about.website")}
        </a>
        <a
          href={GITHUB_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-200 transition-colors hover:border-accent-500/40 hover:text-accent-400"
        >
          <Github className="size-3.5 shrink-0 text-ink-400" />
          {t("about.github")}
        </a>
      </div>

      {/* 服务协议:管理端自定义维护,点击在新窗口打开公开协议页 */}
      <div className="mt-4 border-t border-ink-700 pt-3">
        <div className="text-sm font-semibold text-ink-100">{t("about.agreements")}</div>
        {agreements.length === 0 ? (
          <p className="mt-2 text-xs text-ink-500">{t("about.agreements_empty")}</p>
        ) : (
          <div className="mt-2 space-y-1.5">
            {agreements.map((a) => (
              <a
                key={a.id}
                href={`/agreements/${a.id}`}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-200 transition-colors hover:border-accent-500/40 hover:text-accent-400"
              >
                <FileText className="size-3.5 shrink-0 text-ink-400" />
                <span className="min-w-0 flex-1 truncate">{a.name}</span>
              </a>
            ))}
          </div>
        )}
      </div>
    </Card>
  );
}
