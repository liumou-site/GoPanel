/**
 * IP 黑名单
 * 展示因登录失败次数过多被锁定的客户端 IP；数据仅存内存，重启即失效。
 * 无法进入后台时可执行 `./GoPanel -ul` 查看、`./GoPanel -ul <IP>` 解锁。
 */
import { Alert, Card, Table } from "antd";
import PageTitle from "@/components/PageTitle";
import type { IpBlacklistItem } from "@/types/manager/network/response";
import { policyText, useIpBlacklist } from "@/hooks/useIpBlacklist";
import { IpBlacklistColumns } from "./IpBlacklistColumns";
import IpBlacklistToolbar from "./IpBlacklistToolbar";

export default function ManagerIpBlacklist() {
  const blacklist = useIpBlacklist();

  return (
    <div>
      <PageTitle title="IP 黑名单" />
      <Card style={{ marginBottom: 16 }}>
        <Alert
          type="warning"
          showIcon
          message={policyText(blacklist.policy)}
          description="登录失败锁定数据仅保存在内存中，程序重启后自动清空；终端可用 ./GoPanel -ul 查看、./GoPanel -ul all 全部解锁。"
        />
      </Card>
      <Card>
        <IpBlacklistToolbar
          loading={blacklist.loading}
          count={blacklist.data.length}
          onReload={blacklist.load}
          onUnlockAll={() => blacklist.unlock()}
        />
        <Table<IpBlacklistItem>
          rowKey={(record) => record.ip}
          loading={blacklist.loading}
          columns={IpBlacklistColumns({ onUnlock: blacklist.unlock })}
          dataSource={blacklist.data}
          pagination={{ pageSize: 20, hideOnSinglePage: true }}
          locale={{ emptyText: "当前没有被锁定的 IP" }}
        />
      </Card>
    </div>
  );
}
