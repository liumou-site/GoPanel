/** 登录页数据逻辑：SM2 公钥 / OAuth 提供商 / 登录背景 */

import { useEffect, useState } from "react";
import { message } from "antd";
import { getLoginBackground, getOAuthProviders, getSM2Key } from "@/api/auth";
import type {
  LoginBgInfo,
  OAuthProvider,
  SM2KeyInfo,
} from "@/types/auth/response";
import { reportError } from "@/utils/error";

export function useLoginOptions(skip = false) {
  const [sm2Key, setSm2Key] = useState<SM2KeyInfo | null>(null);
  const [oauthProviders, setOauthProviders] = useState<OAuthProvider[]>([]);
  const [loginBg, setLoginBg] = useState<LoginBgInfo | null>(null);

  useEffect(() => {
    // 登录背景在安全入口拦截页也要渲染（后端已把两个背景接口加入入口白名单），
    // 因此它不参与 skip；skip 只跳过登录表单需要的 SM2 公钥与 OAuth 提供商
    if (!skip) {
      getSM2Key()
        .then(setSm2Key)
        .catch((e) => {
          message.error(reportError(e, "获取加密密钥"));
        });
      getOAuthProviders()
        .then((list) => setOauthProviders(list || []))
        .catch((e) => {
          // OAuth 提供商获取失败时不显示该区域，详情输出到控制台
          reportError(e, "获取 OAuth 提供商");
          setOauthProviders([]);
        });
    }
    getLoginBackground()
      .then((info) => setLoginBg(info?.on ? info : null))
      .catch((e) => {
        // 背景获取失败时回退到默认渐变背景，详情输出到控制台
        reportError(e, "获取登录页背景");
        setLoginBg(null);
      });
  }, [skip]);

  return { sm2Key, oauthProviders, loginBg };
}

/** 后台设置了登录页背景时，叠加遮罩保证表单可读 */
export function loginBackgroundStyle(loginBg: LoginBgInfo | null) {
  if (!loginBg?.url || !loginBg.on) return undefined;
  const mask = `rgba(0,0,0,${(loginBg.mask || 0) / 100})`;
  return {
    backgroundImage: `linear-gradient(${mask}, ${mask}), url(${JSON.stringify(loginBg.url)})`,
    backgroundSize: "cover",
    backgroundPosition: "center",
    backgroundRepeat: "no-repeat",
  };
}

/**
 * 预加载背景图，失败时告知调用方回退内置背景。
 *
 * 外链地址可能跨域、内网不可达或已被删除：不处理的话 `<div>` 上会白白
 * 叠一层纯黑遮罩（图片没加载出来，蒙版还在），比内置光斑背景更难看。
 * 用 `new Image()` 探测而不是等 CSS 报错——CSS 背景加载失败不会触发任何事件。
 */
export function useLoginBackgroundAvailable(loginBg: LoginBgInfo | null) {
  const [available, setAvailable] = useState(false);

  useEffect(() => {
    if (!loginBg?.on || !loginBg.url) {
      setAvailable(false);
      return;
    }
    let cancelled = false;
    const probe = new Image();
    probe.onload = () => {
      if (!cancelled) setAvailable(true);
    };
    probe.onerror = () => {
      if (!cancelled) {
        setAvailable(false);
        reportError(new Error(`背景图加载失败: ${loginBg.url}`), "登录页背景");
      }
    };
    probe.src = loginBg.url;
    return () => {
      cancelled = true;
      probe.onload = null;
      probe.onerror = null;
    };
  }, [loginBg?.on, loginBg?.url]);

  return available;
}
