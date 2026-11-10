/**
 * AI 运维助手绑定状态：当前绑定账户、可选账户列表与一键切换。
 * 配置不再自管密钥，全部通过「AI 平台账户」资产按 UUID 绑定。
 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getAiAccounts, getAiBinding, setAiBinding } from "@/api/aiAssets";
import type { AiAccount, AiBindingView } from "@/types/aiAsset";
import { reportError } from "@/utils/error";

export interface AiBindingState {
  binding: AiBindingView;
  accounts: AiAccount[];
  active: AiAccount | null;
  activeId: string;
  loading: boolean;
  reload: () => Promise<void>;
  switchTo: (uuid: string) => Promise<boolean>;
}

const EMPTY: AiBindingView = { account_uuid: "" };

export function useAiBinding(): AiBindingState {
  const [binding, setBinding] = useState<AiBindingView>(EMPTY);
  const [accounts, setAccounts] = useState<AiAccount[]>([]);
  const [loading, setLoading] = useState(false);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const [view, list] = await Promise.all([getAiBinding(), getAiAccounts()]);
      setBinding(view || EMPTY);
      setAccounts(list || []);
    } catch (err) {
      message.error(reportError(err, "加载 AI 平台账户失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const switchTo = useCallback(
    async (uuid: string) => {
      try {
        await setAiBinding(uuid);
        await reload();
        message.success("运维助手已切换平台账户");
        return true;
      } catch (err) {
        message.error(reportError(err, "切换账户失败"));
        return false;
      }
    },
    [reload],
  );

  const activeId = binding.account_uuid || "";
  const active =
    binding.account || accounts.find((item) => item.uuid === activeId) || null;

  return { binding, accounts, active, activeId, loading, reload, switchTo };
}
