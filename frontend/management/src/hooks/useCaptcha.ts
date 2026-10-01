/** 登录验证码数据逻辑：加载验证码与刷新（含图片地址拼装） */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getCaptchaInfo } from "@/api/auth";
import type { CaptchaInfo } from "@/types/auth/response";
import { reportError } from "@/utils/error";

export function useCaptcha(
  /** 验证码ID 字段名同步给认证上下文（后端按同一键名读取） */
  onIdent: (ident: string) => void,
  /** 安全入口未就绪时跳过加载 */
  skip = false,
) {
  const [captcha, setCaptcha] = useState<CaptchaInfo | null>(null);
  const [captchaTs, setCaptchaTs] = useState(Date.now());
  // 验证码图片加载失败时的提示（验证码接口异常 / 图片地址不可达）
  const [captchaError, setCaptchaError] = useState("");

  const refresh = useCallback(async () => {
    try {
      const info = await getCaptchaInfo();
      // 后端 data 为空（异常实现）时按失败处理，避免渲染出空 src 的图片
      if (!info?.captchaID) {
        setCaptcha(null);
        setCaptchaError("验证码服务返回数据不完整");
        message.error("获取验证码失败：服务端未返回 captchaID");
        return;
      }
      // 把后端下发的验证码ID字段名（captchaIdent，本项目为 captchaId）同步给
      // 认证上下文：登录时按该键名回传验证码ID，与后端校验读取的字段名一致
      onIdent(info.captchaIdent || "captchaId");
      setCaptcha(info);
      setCaptchaError("");
      setCaptchaTs(Date.now());
    } catch (e) {
      setCaptcha(null);
      setCaptchaError("验证码加载失败，点击重试");
      message.error(reportError(e, "获取验证码"));
    }
  }, [onIdent]);

  useEffect(() => {
    if (skip) return;
    refresh();
  }, [refresh, skip]);

  return { captcha, captchaError, refresh, setCaptchaError, captchaTs };
}

/**
 * 验证码图片地址：优先取后端内嵌的 base64 图片（data.image，参考 dns-go 实现），
 * 直接渲染无需第二次请求；仅当缺失时回退到后端下发的 captchaURL（服务端即知道
 * 图片真实路径，前端不自行拼接），附带时间戳强制刷新。
 * 注意：data URL 不能追加时间戳（会破坏 base64 数据），仅 URL 形态才拼接。
 */
export function captchaImageSrc(
  captcha: CaptchaInfo | null,
  timestamp: number,
): string {
  if (!captcha) return "";
  if (captcha.image) return captcha.image;
  const url = captcha.captchaURL || `/captcha/${captcha.captchaID}.png`;
  return `${url}${url.includes("?") ? "&" : "?"}t=${timestamp}`;
}
