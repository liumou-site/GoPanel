/** 跨域(CORS)配置数据逻辑：加载 / 保存 / 重置为启动配置 */

import { useCallback, useEffect, useMemo, useState } from "react";
import { message } from "antd";
import type { FormInstance } from "antd";
import { getCorsConfig, resetCorsConfig, saveCorsConfig } from "@/api/cors";
import type { CorsResult } from "@/types/manager/settings/config_files";
import { reportError } from "@/utils/error";

export function useCors(form: FormInstance) {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [source, setSource] = useState("default");
  const [enabled, setEnabled] = useState(false);
  const [credentials, setCredentials] = useState(false);
  const [origins, setOrigins] = useState<string[]>(["*"]);

  const applyResult = useCallback(
    (res: CorsResult) => {
      const cfg = res.effective;
      setSource(res.source);
      setEnabled(!!cfg.enabled);
      setCredentials(!!cfg.allow_credentials);
      setOrigins(cfg.allow_origins || []);
      form.setFieldsValue({
        enabled: !!cfg.enabled,
        allow_origins: cfg.allow_origins || [],
        allow_credentials: !!cfg.allow_credentials,
        max_age: cfg.max_age || 0,
      });
    },
    [form],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      applyResult(await getCorsConfig());
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, [applyResult]);

  useEffect(() => {
    load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      applyResult(await saveCorsConfig(values));
      message.success("保存成功，已立即生效");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [applyResult, form]);

  const reset = useCallback(async () => {
    setResetting(true);
    try {
      applyResult(await resetCorsConfig());
      message.success("已重置为启动配置");
    } catch (err) {
      message.error(reportError(err, "重置失败"));
    } finally {
      setResetting(false);
    }
  }, [applyResult]);

  // AllowOrigins 含 * 且允许携带凭证：浏览器会拒绝该组合（服务端回显来源兜底），此处提示用户
  const conflict = useMemo(
    () => credentials && origins.some((origin) => origin.trim() === "*"),
    [credentials, origins],
  );

  return {
    loading,
    saving,
    resetting,
    source,
    enabled,
    conflict,
    setEnabled,
    setCredentials,
    setOrigins,
    reload: load,
    save,
    reset,
  };
}
