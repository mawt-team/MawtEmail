import { useCallback, useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { api } from "@/api/client";
import { Input } from "@/components/ui";
import { useI18n } from "@/i18n";

// CaptchaField:人机验证(登录/注册机器人防护)= 验证码图 + 输入框 + 刷新。
export default function CaptchaField({
  captchaId,
  captchaCode,
  onChange,
  required = true,
}: {
  captchaId: string;
  captchaCode: string;
  onChange: (id: string, code: string) => void;
  required?: boolean;
}) {
  const { t } = useI18n();
  const [image, setImage] = useState("");

  const refresh = useCallback(() => {
    api
      .get<{ id: string; image: string }>("/auth/captcha")
      .then((c) => {
        setImage(c.image);
        onChange(c.id, "");
      })
      .catch(() => setImage(""));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  return (
    <div>
      <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("captcha.label")}</label>
      <div className="flex items-center gap-2">
        <Input
          required={required}
          inputMode="numeric"
          maxLength={4}
          placeholder={t("captcha.ph")}
          value={captchaCode}
          onChange={(e) => onChange(captchaId, e.target.value.replace(/\D/g, ""))}
          className="flex-1"
        />
        <button
          type="button"
          onClick={refresh}
          title={t("captcha.refresh")}
          className="shrink-0 overflow-hidden rounded-lg border border-ink-700 bg-ink-950 cursor-pointer"
        >
          {image ? (
            <img src={image} alt="captcha" className="h-9 w-[99px]" />
          ) : (
            <span className="flex h-9 w-[99px] items-center justify-center text-ink-500">
              <RefreshCw className="size-4" />
            </span>
          )}
        </button>
      </div>
    </div>
  );
}
