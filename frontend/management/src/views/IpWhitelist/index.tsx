/**
 * IP 白名单
 * 空名单时所有 IP 可访问；配置后仅白名单内 IP 可访问管理后台
 */
import { useState } from "react";
import { Alert, Card, Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import type { IpWhitelistItem } from "@/types/manager/network/response";
import { useIpWhitelist } from "@/hooks/useIpWhitelist";
import { IpWhitelistColumns } from "./IpWhitelistColumns";
import IpWhitelistToolbar from "./IpWhitelistToolbar";

export default function ManagerIpWhitelist() {
  const whitelist = useIpWhitelist();
  const [ip, setIp] = useState("");
  const [remark, setRemark] = useState("");

  const handleAdd = async () => {
    if (!ip.trim()) {
      message.warning("请输入 IP 地址或 CIDR 段");
      return;
    }
    const ok = await whitelist.add(ip.trim(), remark.trim());
    if (ok) {
      setIp("");
      setRemark("");
    }
  };

  return (
    <div>
      <PageTitle title="IP 白名单" />
      <Card style={{ marginBottom: 16 }}>
        <Alert
          type="info"
          showIcon
          message={`当前客户端 IP：${whitelist.currentIp || "获取中..."}`}
          description="白名单为空时所有 IP 均可访问；配置后仅白名单内 IP 可访问面板（含登录页，仅健康检查除外）。支持同时添加多个 IP 与 CIDR 网段（如 10.0.0.0/8）。如面板部署在反向代理之后，请设置环境变量 GOPANEL_TRUSTED_PROXIES 指定可信代理网段，否则将按直连地址判定。"
        />
      </Card>
      <IpWhitelistToolbar
        ip={ip}
        remark={remark}
        submitting={whitelist.submitting}
        onIpChange={setIp}
        onRemarkChange={setRemark}
        onSubmit={handleAdd}
      />
      <Card>
        <Table<IpWhitelistItem>
          rowKey={(record) => String(record.id)}
          loading={whitelist.loading}
          columns={IpWhitelistColumns({ onDelete: whitelist.remove })}
          dataSource={whitelist.data}
          pagination={{ pageSize: 20, hideOnSinglePage: true }}
          locale={{ emptyText: "当前白名单为空，所有 IP 均可访问" }}
        />
      </Card>
    </div>
  );
}
