/** 宿主机服务「一键纳管」凭据字段：按数据库类型显示对应字段 */
import { Form, Input } from "antd";
import type { HostServiceView } from "@/types/database/response";
import { isCacheType } from "./instanceFormShared";

export default function HostAdoptFields({
  service,
}: {
  /** 当前纳管的服务（空表示弹窗未打开） */
  service?: HostServiceView | null;
}) {
  // 缓存类无账号与初始库概念，只保留访问密码（requirepass，可为空）
  const cache = isCacheType(service?.db_type);
  const sqlSocket =
    service?.db_type === "mysql" || service?.db_type === "mariadb";
  const passwordExtra = cache
    ? "Redis / Valkey 无账号概念，免密部署可留空；设置了 requirepass 时填访问密码"
    : sqlSocket
      ? "Debian/MariaDB 的 root 多为 unix_socket 免密：密码留空时自动改走本机 socket（如 /run/mysqld/mysqld.sock）；填了密码则走 TCP"
      : "本机免密部署可留空";
  return (
    <>
      {!cache && (
        <Form.Item name="username" label="管理账号" preserve={false}>
          <Input />
        </Form.Item>
      )}
      <Form.Item name="password" label="管理密码" extra={passwordExtra}>
        <Input.Password />
      </Form.Item>
      {!cache && (
        <Form.Item
          name="initial_db"
          label="初始库（PostgreSQL）"
          preserve={false}
        >
          <Input placeholder="postgres" />
        </Form.Item>
      )}
    </>
  );
}
