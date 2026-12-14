/** 节点接入申请（主节点侧）：待审批列表 + 同意 / 拒绝 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  approveHostNodeApply,
  getHostNodeApplies,
  rejectHostNodeApply,
} from "@/api/hostnode";
import type { HostNodeApplyItem } from "@/types/host/response";
import { reportError } from "@/utils/error";

/**
 * @param onChanged 审批成功后的回调（刷新节点列表与节点上下文）
 */
export function useHostApplies(onChanged?: () => void) {
  const [applies, setApplies] = useState<HostNodeApplyItem[]>([]);
  const [loading, setLoading] = useState(false);

  /** 拉取待审批申请 */
  const load = useCallback(async (): Promise<HostNodeApplyItem[]> => {
    setLoading(true);
    try {
      const res = await getHostNodeApplies({
        page: 1,
        size: 100,
        status: "pending",
      });
      const list = res.items || [];
      setApplies(list);
      return list;
    } catch (err) {
      message.error(reportError(err, "加载接入申请失败"));
      return [];
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  /** 同意接入：主节点创建节点并下发与该节点 UUID 绑定的专属 API Key */
  const approve = useCallback(
    async (record: HostNodeApplyItem) => {
      try {
        const result = await approveHostNodeApply(record.uuid);
        message.success(
          `已批准 ${record.hostname}，节点 ${result.name} 已创建`,
        );
        await load();
        onChanged?.();
      } catch (err) {
        message.error(reportError(err, "批准接入失败"));
      }
    },
    [load, onChanged],
  );

  /** 拒绝接入（原因会回传给申请方展示） */
  const reject = useCallback(
    async (record: HostNodeApplyItem, remark: string) => {
      try {
        await rejectHostNodeApply(record.uuid, { remark });
        message.success("已拒绝该接入申请");
        await load();
      } catch (err) {
        message.error(reportError(err, "拒绝接入失败"));
      }
    },
    [load],
  );

  return { applies, loading, load, approve, reject };
}
