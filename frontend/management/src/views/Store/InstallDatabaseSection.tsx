/**
 * 安装向导第 1 步的数据库关联区块：应用声明 [database]（app.toml）时渲染。
 *
 * required=true：强制关联，「数据库管理」实例选择等字段始终展示；
 * required=false：先勾选「使用外部数据库」才展开关联字段，不勾选时
 * 应用使用自身内置存储（如 SQLite），不注入任何数据库变量。
 *
 * 复用安装表单实例（字段名 db_use_external / db_instance_id / db_name /
 * db_username / db_password），由 useInstallDrawer 统一填充默认值与收集提交。
 */
import { Alert, Checkbox, Form, Input, Select } from "antd";
import { Link } from "react-router-dom";
import type { DatabaseOption } from "@/types/database/response";
import type { StoreAppDatabase } from "@/types/store/response";
import type { FormInstance } from "antd";
import PasswordField from "@/components/PasswordField";
import { randomSecret } from "@/utils/secret";

/** 安装表单中数据库关联字段的键名（提交时从动态参数中拆出） */
export const DATABASE_FIELD_KEYS = [
  "db_use_external",
  "db_instance_id",
  "db_name",
  "db_username",
  "db_password",
] as const;

const DB_NAME_PATTERN = /^[a-zA-Z0-9_]{1,64}$/;
const DB_USER_PATTERN = /^[a-zA-Z0-9_]{1,32}$/;
const DB_PASSWORD_PATTERN = /^[A-Za-z0-9]{8,64}$/;

/** 生成随机数据库用户名：应用标识前缀（截断 8 位）+ 随机后缀，如 blog_a8f3k2 */
export function randomDBUsername(ident: string): string {
  const prefix =
    ident
      .toLowerCase()
      .replace(/[^a-z0-9]/g, "")
      .slice(0, 8) || "app";
  const suffix = randomSecret(6).toLowerCase();
  return `${prefix}_${suffix}`;
}

/** mariadb 与 mysql、valkey 与 redis 归同组兼容（与后端 NormalizeType 一致） */
export function databaseGroup(type: string): string {
  if (type === "mariadb") return "mysql";
  if (type === "valkey") return "redis";
  return type;
}

/** 按应用声明的 types 过滤可关联的实例（mariadb↔mysql、valkey↔redis 同组兼容） */
export function filterDatabaseInstances(
  types: string[],
  instances: DatabaseOption[],
): DatabaseOption[] {
  const groups = types.map(databaseGroup);
  return instances.filter((item) => groups.includes(databaseGroup(item.type)));
}

interface Props {
  /** 应用声明的数据库关联需求 */
  database: StoreAppDatabase;
  /** 由安装向导传入的表单实例（规范：窗体组件不自建 form） */
  form: FormInstance;
  /** 「数据库管理」全部实例下拉项 */
  instances: DatabaseOption[];
  /** 实例列表加载中 */
  loading: boolean;
  /** 应用 ident（默认库名回退） */
  ident: string;
}

/** 实例下拉展示名：名称（类型 · 来源 · 地址:端口） */
function instanceLabel(item: DatabaseOption): string {
  const from = item.from === "local" ? "本机容器" : "远程";
  return `${item.name}（${item.type} · ${from} · ${item.address}:${item.port}）`;
}

export default function InstallDatabaseSection({
  database,
  form,
  instances,
  loading,
  ident,
}: Props) {
  const matched = filterDatabaseInstances(database.types, instances);
  const optional = !database.required;
  // 可选关联：以「使用外部数据库」勾选为准（Form.useWatch 未就绪时视为未勾选）
  const useExternal = Form.useWatch("db_use_external", form);
  const linked = !optional || !!useExternal;
  const noInstance = !loading && matched.length === 0;
  // 所选实例是否为 Redis/valkey：没有库与账号概念，应用以实例访问密码连接，
  // 隐藏库名 / 用户名 / 密码字段（应用仅声明 redis/valkey 时恒为真；
  // 混合声明时未选定实例则先按 SQL 类处理，选定后随实例类型切换）
  const selectedId = Form.useWatch("db_instance_id", form);
  const selected = matched.find((item) => item.id === selectedId);
  const onlyRedis =
    database.types.length > 0 &&
    database.types.every((t) => databaseGroup(t) === "redis");
  const redisLike = selected
    ? databaseGroup(selected.type) === "redis"
    : onlyRedis;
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
    : `面板会在所选实例上创建数据库与专属账号（用户名 / 密码已随机生成，可修改），连接信息按应用声明的变量名（${injectedVars.join(" / ")}）写入 .env 与编排文件；卸载应用不会删除已创建的数据库与账号。`;
  return (
    <>
      <div className="store-form-group">数据库</div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message={
          optional
            ? `该应用支持关联 ${database.types.join(" / ")} 数据库（可选）`
            : `该应用需要关联 ${database.types.join(" / ")} 数据库`
        }
        description={
          optional
            ? `默认使用应用内置存储；勾选「使用外部数据库」后关联所选实例。${ensureHint}`
            : ensureHint
        }
      />
      {optional ? (
        <Form.Item
          name="db_use_external"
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
            name="db_instance_id"
            label="数据库实例"
            rules={[{ required: true, message: "请选择要关联的数据库实例" }]}
          >
            <Select
              loading={loading}
              placeholder="选择「数据库管理」中的已有实例"
              options={matched.map((item) => ({
                value: item.id,
                label: instanceLabel(item),
              }))}
            />
          </Form.Item>
          {!redisLike ? (
            <>
              <Form.Item
                name="db_name"
                label="数据库名"
                rules={[
                  {
                    pattern: DB_NAME_PATTERN,
                    message: "仅允许字母、数字、下划线，最长 64 字符",
                  },
                ]}
                initialValue={database.name || ident}
              >
                <Input placeholder="留空使用应用默认库名" />
              </Form.Item>
              <Form.Item
                name="db_username"
                label="数据库用户名"
                rules={[
                  {
                    pattern: DB_USER_PATTERN,
                    message: "仅允许字母、数字、下划线，最长 32 字符",
                  },
                ]}
                initialValue={randomDBUsername(ident)}
              >
                <Input placeholder="留空自动生成随机用户名" />
              </Form.Item>
              <Form.Item
                name="db_password"
                label="数据库密码"
                style={{ marginBottom: 8 }}
                rules={[
                  {
                    pattern: DB_PASSWORD_PATTERN,
                    message: "8-64 位，仅允许字母与数字",
                  },
                ]}
              >
                <PasswordField placeholder="留空自动生成随机密码" />
              </Form.Item>
            </>
          ) : null}
        </>
      ) : null}
    </>
  );
}
