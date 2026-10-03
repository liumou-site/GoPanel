/** 安装向导第二步：展示按第一步参数生成的 compose（yml），支持进入编辑模式手工调整 */
import { Alert, Button, Collapse, Input, Space, Typography } from "antd";
import { EditOutlined, ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import type { StorePlanDatabase, StorePlanMount } from "@/types/store/response";
import { COMPOSE_NOTICE, isComposeUntouched } from "./installCompose";

interface Props {
  /** 按第一步参数生成的编排文件（含首行说明） */
  generated: string;
  /** 第二步当前编辑中的编排文件内容 */
  value: string;
  editing: boolean; /** 是否处于编辑模式（必填） */
  mounts: StorePlanMount[]; /** 挂载点列表（必填） */
  warnings: string[]; /** 安装警告信息列表（必填） */
  /** 数据库关联概要（声明了关联且已选实例时返回，按组排列），可选 */
  databases?: StorePlanDatabase[] | null;
  /** 统一规范下将落盘的明文变量文件路径（.env） */
  envFile: string;
  /** 脱敏模板文件路径（.env.example） */
  envExample: string;
  /** 统一规范下 .env 的最终明文内容（含已有条目与注释） */
  envContent: string;
  saving: boolean; /** 保存中状态（必填） */
  onChange: (value: string) => void; /** 编排内容变更回调（必填） */
  onEditingChange: (editing: boolean) => void; /** 编辑模式切换回调（必填） */
  onSave: () => void; /** 保存回调（必填） */
  onRestore: () => void; /** 恢复为生成内容回调（必填） */
}

export default function InstallComposeStep({
  generated,
  value,
  editing,
  mounts,
  warnings,
  databases,
  envFile,
  envExample,
  envContent,
  saving,
  onChange,
  onEditingChange,
  onSave,
  onRestore,
}: Props) {
  const untouched = isComposeUntouched(value, generated);
  return (
    <>
      {(databases || []).map((item, index) => (
        <Alert
          key={`${item.instance_id}-${index}`}
          type="success"
          showIcon
          style={{ marginBottom: 12 }}
          message={`将关联数据库实例 ${item.instance_name}（${item.type}）`}
          description={
            item.type === "redis"
              ? `安装时会确认该实例可连通，应用直接使用实例的访问密码连接（Redis/valkey 无独立库与账号概念），连接信息（地址 ${item.host}:${item.port}）按应用声明的变量名注入下方编排文件与 .env。`
              : `安装时会在该实例上创建数据库 ${item.name} 与账号 ${item.username}（授权主机 %），连接信息以 DB_HOST=${item.host}、DB_PORT=${item.port} 等变量注入下方编排文件与 .env。`
          }
        />
      ))}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="安装时按统一规范落盘：compose.yaml + 明文 .env"
        description={`编排参数与变量都会明文写入 ${envFile || "编排文件同目录的 .env"}（编排文件同目录 = 项目根目录），并另存脱敏模板 ${
          envExample || ".env.example"
        }（仅键名，可随项目一起分发）。与手动添加的服务共用同一套 .env 规则：同名键覆盖，其余键与注释保留。`}
      />
      {envContent ? (
        <Collapse
          size="small"
          style={{ marginBottom: 12 }}
          items={[
            {
              key: "env",
              label: `${envFile || ".env"}（明文变量预览，安装后可在「容器 - 编排 - 环境变量」中编辑）`,
              children: (
                <Input.TextArea
                  value={envContent}
                  readOnly
                  rows={Math.min(14, envContent.split("\n").length + 1)}
                  style={{ fontFamily: "monospace" }}
                />
              ),
            },
          ]}
        />
      ) : null}
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="安装时将按下面的编排文件落盘（compose.yaml）"
        description={`编排文件按第一步的参数生成；如需微调，点「编辑」进入编辑模式，保存后按编辑后的内容安装。首行 ${COMPOSE_NOTICE} 仅为提示。`}
      />
      {mounts.map((item) => (
        <Alert
          key={`${item.host}-${item.uid}:${item.gid || item.uid}`}
          type="info"
          showIcon
          message={`安装前会把挂载目录 ${item.host} 属主调整为 ${item.uid}:${item.gid || item.uid}（容器内进程以该账号运行）`}
          style={{ marginBottom: 8 }}
        />
      ))}
      {warnings.map((item) => (
        <Alert
          key={item}
          type="warning"
          showIcon
          message={item}
          style={{ marginBottom: 8 }}
        />
      ))}
      <Space style={{ marginBottom: 8 }} wrap>
        <Typography.Text type="secondary">
          状态：
          {editing
            ? "编辑中"
            : untouched
              ? "按参数生成（未修改）"
              : "已手工修改"}
        </Typography.Text>
        {editing ? (
          <>
            <Button
              type="primary"
              size="small"
              icon={<SaveOutlined />}
              loading={saving}
              onClick={onSave}
            >
              保存
            </Button>
            <Button size="small" onClick={() => onEditingChange(false)}>
              取消
            </Button>
          </>
        ) : (
          <Button
            size="small"
            icon={<EditOutlined />}
            disabled={saving}
            onClick={() => onEditingChange(true)}
          >
            编辑
          </Button>
        )}
        <Button
          size="small"
          icon={<ReloadOutlined />}
          disabled={editing}
          onClick={onRestore}
        >
          恢复为参数生成的内容
        </Button>
      </Space>
      <Input.TextArea
        value={value}
        onChange={(e) => onChange(e.target.value)}
        readOnly={!editing}
        rows={18}
        spellCheck={false}
        style={{
          fontFamily: "monospace",
          // 只读预览使用玻璃表面色，随主题（data-theme）明暗切换，避免硬编码浅色
          background: editing ? undefined : "var(--glass-bg-strong)",
        }}
      />
    </>
  );
}
