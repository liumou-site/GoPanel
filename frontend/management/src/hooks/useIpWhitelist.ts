/** IP 白名单数据逻辑：列表加载 / 新增 / 删除 / 当前客户端 IP */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  addIpWhitelist,
  deleteIpWhitelist,
  getCurrentIp,
  getIpWhitelist,
} from "@/api/ip_whitelist";
import type { IpWhitelistItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";

export function useIpWhitelist() {
  const [data, setData] = useState<IpWhitelistItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [currentIp, setCurrentIp] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getIpWhitelist();
      setData(res.items || []);
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    getCurrentIp()
      .then((res) => setCurrentIp(res.ip || ""))
      .catch((e) => {
        reportError(e, "获取当前 IP");
        return undefined;
      });
  }, [load]);

  const add = useCallback(
    async (ip: string, remark: string) => {
      setSubmitting(true);
      try {
        await addIpWhitelist({ ip, remark });
        message.success("添加成功");
        await load();
        return true;
      } catch (err) {
        message.error(reportError(err, "添加失败"));
        return false;
      } finally {
        setSubmitting(false);
      }
    },
    [load],
  );

  const remove = useCallback(
    async (record: IpWhitelistItem) => {
      try {
        await deleteIpWhitelist(record.ip);
        message.success("删除成功");
        load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  return { data, loading, currentIp, submitting, add, remove };
}
