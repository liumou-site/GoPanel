/**
 * AI 服务配置状态：列表/启用项、增删改、官方模型清单与测试连接。
 * 所有凭据交互只经后端代理，前端仅持有用户此刻在弹窗中输入的值。
 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  activateAiConfig,
  addAiConfig,
  deleteAiConfig,
  editAiConfig,
  getAiConfigs,
  getAiModels,
  testAiConnection,
} from "@/api/ai";
import type {
  AiConfigListView,
  AiConfigView,
  AiDraft,
  AiModelsView,
  AiProviderInfo,
  AiSaveConfigRequest,
  AiTestResult,
} from "@/types/ai";
import { reportError } from "@/utils/error";

export interface AiConfigState {
  list: AiConfigView[];
  activeId: string;
  providers: AiProviderInfo[];
  active: AiConfigView | null;
  loading: boolean;
  reload: () => Promise<void>;
  save: (data: AiSaveConfigRequest) => Promise<boolean>;
  remove: (id: string) => Promise<boolean>;
  activate: (id: string) => Promise<boolean>;
  fetchModels: (draft: AiDraft) => Promise<AiModelsView>;
  test: (draft: AiDraft) => Promise<AiTestResult>;
}

export function useAiConfig(): AiConfigState {
  const [list, setList] = useState<AiConfigView[]>([]);
  const [activeId, setActiveId] = useState("");
  const [providers, setProviders] = useState<AiProviderInfo[]>([]);
  const [loading, setLoading] = useState(false);

  const apply = useCallback((view: AiConfigListView) => {
    setList(view.list || []);
    setActiveId(view.active_id || "");
    setProviders(view.providers || []);
  }, []);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      apply(await getAiConfigs());
    } catch (err) {
      message.error(reportError(err, "加载 AI 服务配置失败"));
    } finally {
      setLoading(false);
    }
  }, [apply]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const save = useCallback(
    async (data: AiSaveConfigRequest) => {
      try {
        if (data.id) await editAiConfig(data.id, data);
        else await addAiConfig(data);
        await reload();
        message.success("AI 服务配置已保存");
        return true;
      } catch (err) {
        message.error(reportError(err, "保存 AI 服务配置失败"));
        return false;
      }
    },
    [reload],
  );

  const remove = useCallback(
    async (id: string) => {
      try {
        await deleteAiConfig(id);
        await reload();
        message.success("配置已删除");
        return true;
      } catch (err) {
        message.error(reportError(err, "删除配置失败"));
        return false;
      }
    },
    [reload],
  );

  const activate = useCallback(
    async (id: string) => {
      try {
        apply(await activateAiConfig(id));
        message.success("已切换为当前使用的 AI 服务");
        return true;
      } catch (err) {
        message.error(reportError(err, "切换配置失败"));
        return false;
      }
    },
    [apply],
  );

  const fetchModels = useCallback(
    async (draft: AiDraft): Promise<AiModelsView> => {
      try {
        return await getAiModels(draft);
      } catch (err) {
        return {
          models: [],
          mode: "select",
          error: reportError(err, "获取官方模型清单失败"),
        };
      }
    },
    [],
  );

  const test = useCallback(async (draft: AiDraft): Promise<AiTestResult> => {
    try {
      return await testAiConnection(draft);
    } catch (err) {
      return {
        ok: false,
        latency_ms: 0,
        model_count: 0,
        model_available: false,
        message: reportError(err, "测试连接失败"),
      };
    }
  }, []);

  const active = list.find((item) => item.id === activeId) ?? list[0] ?? null;
  return {
    list,
    activeId,
    providers,
    active,
    loading,
    reload,
    save,
    remove,
    activate,
    fetchModels,
    test,
  };
}
