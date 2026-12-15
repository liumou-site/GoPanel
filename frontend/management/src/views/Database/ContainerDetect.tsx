/**
 * 本机容器探测：来源=本机容器时自动探测并填充表单。
 *
 * 自动化口径：组件挂载（来源切到本机容器）或数据库类型变化时自动探测一次；
 * 探测到唯一匹配容器时直接填充地址 / 端口 / 账号 / 密码 / 初始库（凭据来自
 * 容器环境变量、启动参数与应用 .env），多个匹配时下拉手动选择。
 */
import { reportError } from "@/utils/error";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type RefObject,
} from "react";
import { Button, Select, Space, Tag, Typography, message } from "antd";
import type { FormInstance } from "antd";
import { detectDatabaseContainers } from "@/api/database";
import type { ContainerInfo, DatabaseType } from "@/types/database/response";
import { engineColor, engineLabel } from "./engineLabel";

/** 各类型容器内默认端口（容器未映射宿主机端口时回退） */
const DEFAULT_PORTS: Record<DatabaseType, number> = {
  mysql: 3306,
  mariadb: 3306,
  postgresql: 5432,
  redis: 6379,
  valkey: 6379,
  mongodb: 27017,
};

/** 下拉选项值：引擎端点 + 容器 ID，避免跨引擎同名容器互相覆盖 */
function containerKey(c: ContainerInfo): string {
  return `${c.engine_endpoint}|${c.container_id || c.container_name}`;
}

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
  const [probed, setProbed] = useState(false);
  // 已自动探测过的类型：避免类型未变时重复请求
  const probedTypeRef = useRef("");

  /** 把探测结果填充进表单（地址 / 端口 / 版本 / 凭据 / 初始库） */
  const apply = useCallback(
    (c: ContainerInfo) => {
      if (aliveRef?.current === false) return;
      const t = form.getFieldValue("type") as DatabaseType | undefined;
      const patch: Record<string, unknown> = {
        address: c.container_name,
        engine: c.engine,
        engine_owner: c.engine_owner,
        engine_endpoint: c.engine_endpoint,
        port: c.port || (t ? DEFAULT_PORTS[t] : 0),
        version: c.image.split(":")[1] ?? c.image,
      };
      // 从容器详情解析的管理凭据（环境变量 / 启动参数 / 应用 .env）
      if (c.username) patch.username = c.username;
      if (c.password) patch.password = c.password;
      if (c.initial_db) patch.initial_db = c.initial_db;
      form.setFieldsValue(patch);
      if (c.username && c.password) {
        message.success(
          `已自动填充「${c.container_name}」的账号密码（${c.username}）`,
        );
      }
    },
    [form, aliveRef],
  );

  const detect = useCallback(
    async (auto = false) => {
      const t =
        type ?? (form.getFieldValue("type") as DatabaseType | undefined);
      if (!t) {
        if (!auto) message.warning("请先选择数据库类型");
        return;
      }
      setDetecting(true);
      try {
        const list = await detectDatabaseContainers(t);
        if (aliveRef?.current === false) return;
        setContainers(list);
        setProbed(true);
        if (list.length === 1) {
          // 唯一匹配容器：自动填充，免去手动选择
          apply(list[0]);
        } else if (list.length === 0 && !auto) {
          message.info("未探测到运行中的数据库容器");
        }
      } catch (err) {
        if (!auto) message.error(reportError(err, "容器探测失败"));
      } finally {
        setDetecting(false);
      }
    },
    [type, form, aliveRef, apply],
  );

  // 挂载（来源切到本机容器）或类型变化时自动探测一次
  useEffect(() => {
    if (!type || probedTypeRef.current === type) {
      return;
    }
    probedTypeRef.current = type;
    detect(true);
  }, [type, detect]);

  const pick = (key: string) => {
    const c = containers.find((x) => containerKey(x) === key);
    if (c) {
      apply(c);
    }
  };

  return (
    <Space style={{ marginBottom: 12 }} wrap>
      <Button size="small" loading={detecting} onClick={() => detect(false)}>
        {probed ? "重新探测" : "探测本机容器"}
      </Button>
      {containers.length > 1 && (
        <Select
          size="small"
          placeholder="多个容器，选择后自动填充连接信息与凭据"
          style={{ width: 440 }}
          onChange={pick}
          options={containers.map((c) => ({
            value: containerKey(c),
            label: `${c.container_name} (${engineLabel(c.engine, c.engine_owner) || "未知引擎"} · ${c.image}, ${c.state})`,
          }))}
        />
      )}
      {containers.length === 1 && (
        <Tag color={engineColor(containers[0].engine)}>
          {engineLabel(containers[0].engine, containers[0].engine_owner)}
        </Tag>
      )}
      {containers.length === 0 && probed && !detecting && (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          未探测到运行中的{type ? type : ""}容器，可稍后重试或手动填写
        </Typography.Text>
      )}
    </Space>
  );
}
