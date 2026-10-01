/** 配置文件编辑主面板：路径展示 + 内容编辑 + 保存 / 强制保存 / 放弃修改 */
import {
  Alert,
  Button,
  Empty,
  Input,
  Popconfirm,
  Space,
  Tag,
  Typography,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import type { SyncKind } from "@/types/manager/settings/response";

interface Props {
  /** 当前打开文件的绝对路径（空 = 未打开任何文件） */
  activePath: string;
  /** 当前打开文件所属服务类型（预留：按服务展示差异化提示） */
  activeKind?: Exclude<SyncKind, ""> | "";
  /** 当前内容 */
  content: string;
  /** 是否有未保存修改 */
  dirty: boolean;
  /** 保存中 */
  saving: boolean;
  /** 配置目录是否存在（不存在时展示提示） */
  dirExists: boolean;
  /** 服务类型展示名（文案用） */
  kindLabel: string;
  onContentChange: (content: string) => void;
  onSave: (force: boolean) => void;
  /** 放弃修改（重新读取当前文件） */
  onDiscard: () => void;
}

export default function ConfigFileEditor({
  activePath,
  content,
  dirty,
  saving,
  dirExists,
  kindLabel,
  onContentChange,
  onSave,
  onDiscard,
}: Props) {
  if (!activePath) {
    return (
      <>
        {!dirExists && (
          <Alert
            type="info"
            showIcon
            message={`未检测到 ${kindLabel} 的配置目录`}
            description="可在「系统设置」中自定义该服务的配置目录，或确认服务已安装。"
          />
        )}
        <Empty description="从左侧选择要编辑的配置文件" />
      </>
    );
  }
  return (
    <>
      <Space style={{ marginBottom: 8 }} wrap>
        <Typography.Text className="ssh-mono" copyable>
          {activePath}
        </Typography.Text>
        {dirty && <Tag color="orange">未保存</Tag>}
      </Space>
      <Input.TextArea
        value={content}
        onChange={(e) => onContentChange(e.target.value)}
        rows={26}
        className="ssh-mono config-editor__textarea"
        spellCheck={false}
      />
      <Space style={{ marginTop: 12 }} wrap>
        <Button
          type="primary"
          icon={<SaveOutlined />}
          loading={saving}
          disabled={!dirty}
          onClick={() => onSave(false)}
        >
          保存（校验 + 备份）
        </Button>
        <Popconfirm
          title="跳过语法校验强制保存？"
          description="仅建议在校验命令不可用且确认内容正确时使用"
          onConfirm={() => onSave(true)}
        >
          <Button danger disabled={!dirty} loading={saving}>
            强制保存
          </Button>
        </Popconfirm>
        <Button icon={<ReloadOutlined />} onClick={onDiscard}>
          放弃修改
        </Button>
      </Space>
    </>
  );
}
