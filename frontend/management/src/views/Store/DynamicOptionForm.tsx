/**
 * 动态参数表单
 *
 * 依据仓库中 app.toml 声明的 options 自动渲染控件：
 * 前端无需为每个应用单独适配，新增应用只需提供 TOML 描述。
 */
import {
  Checkbox,
  Form,
  Input,
  InputNumber,
  Select,
  Switch,
  Tooltip,
} from "antd";
import { QuestionCircleOutlined } from "@ant-design/icons";
import type { StoreOption } from "@/types/store/options";
import PasswordField from "@/components/PasswordField";

/** 表单值类型（动态参数统一以字符串提交给后端） */
export type StoreFormValue = string | number | boolean | undefined;

/** 单选项的默认值（无默认值时按类型给出兜底） */
export function optionInitialValue(opt: StoreOption): StoreFormValue {
  if (opt.default !== "") {
    switch (opt.type) {
      case "boolean":
        return opt.default === "true";
      case "number":
      case "port":
        return Number(opt.default);
      default:
        return opt.default;
    }
  }
  switch (opt.type) {
    case "boolean":
      return false;
    case "number":
    case "port":
      return Number(opt.recommended) || undefined;
    default:
      return undefined;
  }
}

/** 构建表单初始值与校验规则表 */
export function buildInitialValues(options: StoreOption[]) {
  const values: Record<string, unknown> = {};
  for (const opt of options) {
    const init = optionInitialValue(opt);
    if (init !== undefined && init !== "") {
      values[opt.key] = init;
    }
  }
  return values;
}

/** 把表单值规范化为字符串（后端统一按字符串接收） */
export function normalizeSubmitValues(
  values: Record<string, unknown>,
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(values)) {
    if (value === undefined || value === null) {
      continue;
    }
    out[key] = typeof value === "boolean" ? String(value) : String(value);
  }
  return out;
}

function renderControl(
  opt: StoreOption,
  customKeys?: string[],
  onToggleCustom?: (key: string, enabled: boolean) => void,
) {
  // select 支持勾选「自定义」后自由输入（如枚举里没有的版本标签 5.7）
  const isCustomSelect =
    opt.type === "select" && !!customKeys?.includes(opt.key);
  switch (opt.type) {
    case "password":
      return (
        <PasswordField
          placeholder={opt.placeholder || "请输入，可点右侧按钮生成"}
        />
      );
    case "text":
      return (
        <Input.TextArea
          rows={3}
          placeholder={opt.placeholder || "请输入"}
          showCount
        />
      );
    case "number":
    case "port":
      return (
        <InputNumber
          style={{ width: "100%" }}
          min={opt.min ?? (opt.type === "port" ? 1 : undefined)}
          max={opt.max ?? (opt.type === "port" ? 65535 : undefined)}
          placeholder={opt.placeholder || "请输入数字"}
        />
      );
    case "boolean":
      return <Switch checkedChildren="开启" unCheckedChildren="关闭" />;
    case "select":
      return (
        <>
          {isCustomSelect ? (
            <Input placeholder="输入自定义值，例如 5.7" />
          ) : (
            <Select
              placeholder="请选择"
              options={(opt.options || []).map((c) => ({
                value: c.value,
                label: c.label,
              }))}
            />
          )}
          <Checkbox
            checked={isCustomSelect}
            onChange={(e) => onToggleCustom?.(opt.key, e.target.checked)}
            style={{ marginTop: 4, display: "flex", alignItems: "center" }}
          >
            <span style={{ fontSize: 12 }}>
              自定义（列表没有需要的值时勾选后手动输入）
            </span>
          </Checkbox>
        </>
      );
    default:
      return <Input placeholder={opt.placeholder || "请输入"} />;
  }
}

/** 参数分组（默认归入「基础参数」）。
 * port 类型参数不在此渲染：端口统一在「端口与防火墙」区编辑（值写回同一
 * form 键，编排模板中 ${VAR} 引用保持联动），避免同一端口出现两处输入。 */
export function groupOptions(options: StoreOption[], advanced: boolean) {
  const groups = new Map<string, StoreOption[]>();
  for (const opt of options) {
    if (opt.type === "port" || !!opt.advanced !== advanced) {
      continue;
    }
    const name = opt.group || (advanced ? "高级参数" : "基础参数");
    const list = groups.get(name) || [];
    list.push(opt);
    groups.set(name, list);
  }
  return [...groups.entries()];
}

export default function DynamicOptionForm({
  options,
  form,
  customKeys,
  onToggleCustom,
}: {
  options: StoreOption[]; /** 动态参数选项列表（必填） */
  form: ReturnType<typeof Form.useForm>[0]; /** 父组件传入的表单实例（必填） */
  customKeys?: string[]; /** 勾选了「自定义」的 select 参数键 */
  onToggleCustom?: (
    key: string,
    enabled: boolean,
  ) => void; /** 切换自定义取值 */
}) {
  const groups = groupOptions(options, false);
  return (
    <Form form={form} layout="vertical" size="middle">
      {groups.map(([groupName, list]) => (
        <div key={groupName}>
          <div className="store-form-group">{groupName}</div>
          {list.map((opt) => (
            <Form.Item
              key={opt.key}
              name={opt.key}
              label={
                <span>
                  {opt.label}
                  {opt.description ? (
                    <Tooltip title={opt.description}>
                      <QuestionCircleOutlined className="store-form-help" />
                    </Tooltip>
                  ) : null}
                </span>
              }
              rules={[
                { required: opt.required, message: `${opt.label}不能为空` },
              ]}
            >
              {renderControl(opt, customKeys, onToggleCustom)}
            </Form.Item>
          ))}
        </div>
      ))}
    </Form>
  );
}
