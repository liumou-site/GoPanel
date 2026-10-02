/** 本机容器探测：探测按钮 + 容器下拉（选中自动填充表单） */
import { reportError } from "@/utils/error";
import { useState, type RefObject } from "react";
import { Button, Select, Space, message } from "antd";
import type { FormInstance } from "antd";
import { detectDatabaseContainers } from "@/api/database";
import type { ContainerInfo, DatabaseType } from "@/types/database/response";

export default function ContainerDetect({
  form,
  type,
  aliveRef,
}: {
  form: FormInstance;
  type?: DatabaseType;
  /** 父弹窗存活标记：弹窗关闭后放弃残余写值 */
  aliveRef?: RefObject<boolean>;
}) {
  const [containers, setContainers] = useState<ContainerInfo[]>([]);
  const [detecting, setDetecting] = useState(false);

  const detect = async () => {
    const t = type ?? form.getFieldValue("type");
    if (!t) {
      message.warning("请先选择数据库类型");
      return;
    }
    setDetecting(true);
    try {
      setContainers(await detectDatabaseContainers(t));
    } catch (err) {
      message.error(reportError(err, "容器探测失败"));
    } finally {
      setDetecting(false);
    }
  };

  const pick = (containerName: string) => {
    const c = containers.find((x) => x.container_name === containerName);
    if (!c || aliveRef?.current === false) return;
    const patch: Record<string, unknown> = {
      address: c.container_name,
      port: c.port,
      version: c.image.split(":")[1] ?? c.image,
    };
    // 从容器详情解析的管理凭据（环境变量 / 启动参数 / 1Panel .env）
    if (c.username) patch.username = c.username;
    if (c.password) patch.password = c.password;
    if (c.initial_db) patch.initial_db = c.initial_db;
    form.setFieldsValue(patch);
    if (c.username && c.password) {
      message.success(`已自动填充账号密码（${c.username}）`);
    }
  };

  return (
    <Space style={{ marginBottom: 12 }}>
      <Button size="small" loading={detecting} onClick={detect}>
        探测本机容器
      </Button>
      {containers.length > 0 && (
        <Select
          size="small"
          placeholder="选择容器自动填充地址/端口/账号密码/版本"
          style={{ width: 380 }}
          onChange={pick}
          options={containers.map((c) => ({
            value: c.container_name,
            label: `${c.container_name} (${c.image}, ${c.state})`,
          }))}
        />
      )}
    </Space>
  );
}
