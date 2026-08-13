import { createContext, useContext, useMemo, useState } from "react";
import { zhCN } from "@/i18n/zh-CN";
import { enUS } from "@/i18n/en-US";

export type Lang = "zh" | "en";

const dicts: Record<Lang, Record<string, string>> = { zh: zhCN, en: enUS };

const LangContext = createContext<{ lang: Lang; setLang: (l: Lang) => void }>({
  lang: "zh",
  setLang: () => {},
});

const STORAGE_KEY = "mawt.admin.lang";

function initialLang(): Lang {
  try {
    return (localStorage.getItem(STORAGE_KEY) as Lang) || "zh";
  } catch {
    return "zh";
  }
}

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [lang, setLangState] = useState<Lang>(initialLang);
  const value = useMemo(
    () => ({
      lang,
      setLang: (l: Lang) => {
        setLangState(l);
        try {
          localStorage.setItem(STORAGE_KEY, l);
        } catch {
          /* 忽略存储失败 */
        }
      },
    }),
    [lang]
  );
  return <LangContext.Provider value={value}>{children}</LangContext.Provider>;
}

export function useI18n() {
  const { lang, setLang } = useContext(LangContext);
  const dict = dicts[lang];
  const tr = useMemo(() => (key: string) => dict[key] ?? key, [dict]);
  return { lang, setLang, t: tr };
}
