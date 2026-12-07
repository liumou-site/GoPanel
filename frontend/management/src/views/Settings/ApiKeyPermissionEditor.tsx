/** API Key 业务权限选择器：按资源勾选读/写，空选表示无权调用。 */
import { Checkbox, Space, Typography } from "antd";
import type {
  ApiKeyPermission,
  ApiKeyScopeOption,
} from "@/types/manager/settings/apikey";

interface Props {
  /** 后端返回的业务资源目录 */
  catalog: ApiKeyScopeOption[];
  /** 当前权限集合（Form.Item 注入） */
  value?: ApiKeyPermission[] | null;
  /** 权限变更回调（Form.Item 注入） */
  onChange?: (value: ApiKeyPermission[]) => void;
}

/** 把权限集合压成 `resource:action` 便于勾选判定。 */
function selectedKeys(value?: ApiKeyPermission[] | null): string[] {
  return (value || []).flatMap((item) =>
    (item.actions || []).map((action) => `${item.resource}:${action}`),
  );
}

/** 把 `resource:action` 还原为权限集合（按目录顺序组织）。 */
function buildValue(
  keys: string[],
  catalog: ApiKeyScopeOption[],
): ApiKeyPermission[] {
  const selected = new Map(keys.map((key) => [key, true]));
  return catalog
    .map((opt) => ({
      resource: opt.resource,
      actions: opt.actions.filter((action) =>
        selected.has(`${opt.resource}:${action}`),
      ),
    }))
    .filter((item) => item.actions.length > 0);
}

export default function ApiKeyPermissionEditor({
  catalog,
  value,
  onChange,
}: Props) {
  const keys = selectedKeys(value);
  return (
    <Checkbox.Group
      value={keys}
      onChange={(next) => onChange?.(buildValue(next as string[], catalog))}
      style={{ width: "100%" }}
    >
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fill, minmax(260px, 1fr))",
          gap: 8,
        }}
      >
        {catalog.map((opt) => (
          <div
            key={opt.resource}
            style={{
              border: "1px solid #f0f0f0",
              borderRadius: 6,
              padding: "6px 10px",
            }}
          >
            <Typography.Text strong>{opt.label}</Typography.Text>
            <Typography.Text
              type="secondary"
              style={{ marginLeft: 6, fontSize: 12 }}
            >
              {opt.resource}
            </Typography.Text>
            <div style={{ marginTop: 2 }}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {opt.description}
              </Typography.Text>
            </div>
            <Space style={{ marginTop: 4 }}>
              {opt.actions.map((action) => (
                <Checkbox key={action} value={`${opt.resource}:${action}`}>
                  {action === "read" ? "读取" : "写入"}
                </Checkbox>
              ))}
            </Space>
          </div>
        ))}
      </div>
    </Checkbox.Group>
  );
}
