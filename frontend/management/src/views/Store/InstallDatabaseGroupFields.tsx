/**
 * 单组数据库关联字段（对应 app.toml 的一组 [database] / [[databases]] 声明）。
 *
 * 应用配置的默认库名 / 账号与面板生成的随机密码在表单里**预填且可见**：
 * 详情加载时由 installDatabaseDefaults 填充，这里再按应用配置变化同步
 * 未改动的字段，并在字段下方显示默认值来源，避免只有「留空则默认」的提示。
 */
import { useEffect, useMemo, useRef } from "react";
import { Alert, Button, Checkbox, Form, Input, Select } from "antd";
import { Link } from "react-router-dom";
import type { FormInstance } from "antd";
import PasswordField from "@/components/PasswordField";
import type { DatabaseOption } from "@/types/database/response";
import type { StoreAppDatabase } from "@/types/store/options";
import {
  databaseDefaults,
  databaseGroup,
  dbFieldKey,
  filterDatabaseInstances,
} from "./InstallDatabaseSection";

const DB_NAME_PATTERN = /^[a-zA-Z0-9_]{1,64}$/;
const DB_USER_PATTERN = /^[a-zA-Z0-9_]{1,32}$/;
const DB_PASSWORD_PATTERN = /^[A-Za-z0-9]{8,64}$/;
const DEFAULT_FIELDS = ["name", "username", "password"] as const;

/** 单组关联字段的属性 */
interface GroupProps {
  /** 声明组下标（表单字段名与提交条目都用它定位） */
  index: number;
  /** 是否多组声明（多组时提示文案带组编号） */
  multi: boolean;
  /** 该组关联声明 */
  database: StoreAppDatabase;
  form: FormInstance;
  instances: DatabaseOption[];
  loading: boolean;
  ident: string;
}

/** 实例下拉展示名：名称（类型 · 来源 · 地址:端口） */
function instanceLabel(item: DatabaseOption): string {
  const from = item.from === "local" ? "本机容器" : "远程";
  return `${item.name}（${item.type} · ${from} · ${item.address}:${item.port}）`;
}

export default function DatabaseGroupFields({
  index,
  multi,
  database,
  form,
  instances,
  loading,
  ident,
}: GroupProps) {
  const matched = filterDatabaseInstances(database.types, instances);
  const optional = !database.required;
  // 可选关联：以「使用外部数据库」勾选为准（Form.useWatch 未就绪时视为未勾选）
  const useExternal = Form.useWatch(dbFieldKey(index, "use_external"), form);
  const linked = !optional || !!useExternal;
  const noInstance = !loading && matched.length === 0;
  // 所选实例是否为 Redis/valkey：没有库与账号概念，应用以实例访问密码连接，
  // 隐藏库名 / 用户名 / 密码字段（应用仅声明 redis/valkey 时恒为真；
  // 混合声明时未选定实例则先按 SQL 类处理，选定后随实例类型切换）
  const selectedUuid = Form.useWatch(dbFieldKey(index, "instance_uuid"), form);
  const selected = matched.find((item) => item.uuid === selectedUuid);
  const onlyRedis =
    database.types.length > 0 &&
    database.types.every((t) => databaseGroup(t) === "redis");
  const redisLike = selected
    ? databaseGroup(selected.type) === "redis"
    : onlyRedis;

  // 应用配置变化（切换应用 / 重新加载详情）时重新计算默认值；同一应用内引用稳定
  const defaults = useMemo(
    () => databaseDefaults(database, ident),
    [database, ident],
  );
  /** 上次同步后的实际表单值：用于判断字段是否被用户改动 */
  const syncedRef = useRef<Record<string, string> | null>(null);

  useEffect(() => {
    const prev = syncedRef.current;
    const patch: Record<string, string> = {};
    for (const field of DEFAULT_FIELDS) {
      const key = dbFieldKey(index, field);
      const current = String(form.getFieldValue(key) ?? "");
      // 字段为空或仍是上次同步的默认值时才回填，用户手改过的值不覆盖
      if (!current || (prev && current === prev[field])) {
        patch[key] = defaults[field];
      }
    }
    if (Object.keys(patch).length > 0) {
      form.setFieldsValue(patch);
    }
    const synced: Record<string, string> = {};
    for (const field of DEFAULT_FIELDS) {
      synced[field] = String(
        form.getFieldValue(dbFieldKey(index, field)) ?? "",
      );
    }
    syncedRef.current = synced;
  }, [defaults, form, index]);

  /** 一键恢复为应用配置默认值（密码重新生成） */
  const restoreDefaults = () => {
    const next = databaseDefaults(database, ident);
    form.setFieldsValue({
      [dbFieldKey(index, "name")]: next.name,
      [dbFieldKey(index, "username")]: next.username,
      [dbFieldKey(index, "password")]: next.password,
    });
    syncedRef.current = {
      name: next.name,
      username: next.username,
      password: next.password,
    };
  };

  const injectedVars = [
    database.env?.host || "DB_HOST",
    database.env?.port || "DB_PORT",
    database.env?.name || "DB_NAME",
    database.env?.user || "DB_USER",
    database.env?.password || "DB_PASSWORD",
  ];
  // 变量名提示：Redis 关联只注入 host / port / password 三个槽位
  const redisVars = [
    database.env?.host || "DB_HOST",
    database.env?.port || "DB_PORT",
    database.env?.password || "DB_PASSWORD",
  ];
  const ensureHint = redisLike
    ? `面板会确认所选实例可连通，应用直接使用实例的访问密码连接（Redis/valkey 无独立库与账号概念），连接信息按应用声明的变量名（${redisVars.join(" / ")}）写入 .env 与编排文件；卸载应用不影响实例数据。`
    : `面板会在所选实例上创建数据库与专属账号（库名 / 账号 / 密码已按应用配置预填并显示，可修改），连接信息按应用声明的变量名（${injectedVars.join(" / ")}）写入 .env 与编排文件；卸载应用不会删除已创建的数据库与账号。`;

  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message={
          (multi ? `第 ${index + 1} 组：` : "") +
          (optional
            ? `可关联 ${database.types.join(" / ")} 数据库（可选）`
            : `需要关联 ${database.types.join(" / ")} 数据库`)
        }
        description={
          optional
            ? `默认使用应用内置存储；勾选「使用外部数据库」后关联所选实例。${ensureHint}`
            : ensureHint
        }
      />
      {optional ? (
        <Form.Item
          name={dbFieldKey(index, "use_external")}
          valuePropName="checked"
          style={{ marginBottom: 12 }}
        >
          <Checkbox>使用外部数据库（不勾选则使用应用内置存储）</Checkbox>
        </Form.Item>
      ) : null}
      {linked && noInstance ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="暂无可关联的数据库实例"
          description={
            <span>
              请先到 <Link to="/manager/database">数据库管理</Link>{" "}
              添加实例（本机容器可一键探测），或从应用商店安装 MySQL / MariaDB /
              PostgreSQL / Redis 后再回来安装本应用。
            </span>
          }
        />
      ) : null}
      {linked ? (
        <>
          <Form.Item
            name={dbFieldKey(index, "instance_uuid")}
            label="数据库实例"
            rules={[{ required: true, message: "请选择要关联的数据库实例" }]}
          >
            <Select
              loading={loading}
              placeholder="选择「数据库管理」中的已有实例"
              options={matched.map((item) => ({
                value: item.uuid,
                label: instanceLabel(item),
              }))}
            />
          </Form.Item>
          {!redisLike ? (
            <>
              <Form.Item
                name={dbFieldKey(index, "name")}
                label="数据库名"
                rules={[
                  {
                    pattern: DB_NAME_PATTERN,
                    message: "仅允许字母、数字、下划线，最长 64 字符",
                  },
                ]}
                extra={`应用默认值：${defaults.name}（${defaults.nameFromApp ? "app.toml 声明" : "按应用标识生成"}），已预填可修改`}
              >
                <Input placeholder="已预填默认库名，可修改" />
              </Form.Item>
              <Form.Item
                name={dbFieldKey(index, "username")}
                label="数据库用户名"
                rules={[
                  {
                    pattern: DB_USER_PATTERN,
                    message: "仅允许字母、数字、下划线，最长 32 字符",
                  },
                ]}
                extra={`应用默认值：${defaults.username}（${defaults.userFromApp ? "app.toml 声明" : "面板随机生成"}），已预填可修改`}
              >
                <Input placeholder="已预填默认账号，可修改" />
              </Form.Item>
              <Form.Item
                name={dbFieldKey(index, "password")}
                label="数据库密码"
                rules={[
                  {
                    pattern: DB_PASSWORD_PATTERN,
                    message: "8-64 位，仅允许字母与数字",
                  },
                ]}
                extra="已生成随机密码并预填，可修改或点右侧按钮重新生成"
              >
                <PasswordField placeholder="已预填随机密码，可修改" />
              </Form.Item>
              <Button
                type="link"
                size="small"
                style={{ paddingLeft: 0, marginBottom: 8 }}
                onClick={restoreDefaults}
              >
                恢复应用默认值
              </Button>
            </>
          ) : null}
        </>
      ) : null}
    </>
  );
}
