import { createContext, useContext, useMemo, useState } from "react";
import { zhCN } from "@/i18n/zh-CN";
import { enUS } from "@/i18n/en-US";

export type Lang = "zh" | "en";

const dicts: Record<Lang, Record<string, string>> = { zh: zhCN, en: enUS };

const LangContext = createContext<{ lang: Lang; setLang: (l: Lang) => void }>({
  lang: "zh",
  setLang: () => {},
});

// 语言偏好持久化(与主题同一模式)
const STORAGE_KEY = "mawt.lang";

function initialLang(): Lang {
  try {
    return (localStorage.getItem(STORAGE_KEY) as Lang) || "zh";
  } catch {
    return "zh";
  }
}

// t 直接取词条(组件外可用)
export function t(key: string): string {
  return dicts[initialLang()][key] ?? key;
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

// useI18n 返回当前语言与取词函数
export function useI18n() {
  const { lang, setLang } = useContext(LangContext);
  const dict = dicts[lang];
  const tr = useMemo(
    () => (key: string) => dict[key] ?? key,
    [dict]
  );
  return { lang, setLang, t: tr };
}
