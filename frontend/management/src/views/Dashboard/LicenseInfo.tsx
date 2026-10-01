/** 授权信息卡片（对应原模板 index.html 的 license-info-container） */
import { Alert, Descriptions } from "antd";
import type { LicenseInfo } from "@/types/dashboard/response";

interface Props {
  license?: LicenseInfo; /** 授权许可信息（可选，无 Key 则不渲染） */
}

export default function LicenseInfo({ license }: Props) {
  if (!license?.Key) return null;
  const info = license.Info || {};
  const expiration = info.Expiration;
  const isPermanent = !expiration || expiration === "0001-01-01T00:00:00Z";
  const items = [
    { key: "name", label: "授权用户", children: info.Name || "--" },
    { key: "licenseId", label: "证书编号", children: info.LicenseID || "--" },
    {
      key: "domain",
      label: info.Domain ? "授权域名" : "机器编号",
      children: info.Domain || info.MachineID || "--",
    },
    {
      key: "expiration",
      label: "过期时间",
      children: isPermanent ? "永久有效" : expiration?.slice(0, 10) || "--",
    },
  ];
  return (
    <Alert
      type="success"
      showIcon
      message="授权信息"
      description={<Descriptions size="small" column={2} items={items} />}
      style={{ marginTop: 16 }}
    />
  );
}
