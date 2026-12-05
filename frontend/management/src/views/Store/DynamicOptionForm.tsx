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
import type { StoreAppItem } from "@/types/store/response";
import PasswordField from "@/components/PasswordField";
import { optionRules } from "@/views/Store/optionRules";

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

/** 隐藏由安装版本接管、界面不再单独展示的参数（如历史描述的「镜像标签」） */
export function visibleStoreOptions(detail: StoreAppItem): StoreOption[] {
  const hidden = new Set(detail.image_tag_keys || []);
  return (detail.options || []).filter((opt) => !hidden.has(opt.key));
}

/** select 参数是否已勾选「自定义」（脱离枚举自由输入） */
function isCustomSelectKey(opt: StoreOption, customKeys?: string[]) {
  return opt.type === "select" && !!customKeys?.includes(opt.key);
}

/** 渲染单个参数的输入控件。
 *
 * ⚠️ 只返回**一个**元素：Form.Item 拿到多个子元素时不会把 value/onChange
 * 注入到控件上（antd 报「must have a single child element」），控件就成了
 * 非受控状态 —— 用户改了选择，表单值却不动，`Form.useWatch` 不触发，
 * 依赖表单值的联动（如渠道镜像地址预览）就会一直停留在旧值。
 * select 的「自定义」勾选框因此不在这里渲染，见 optionExtra。 */
function renderControl(opt: StoreOption, customKeys?: string[]) {
  const isCustomSelect = isCustomSelectKey(opt, customKeys);
  switch (opt.type) {
    case "password":
      return (
        <PasswordField
          minLength={opt.min_length ?? undefined}
          maxLength={opt.max_length ?? undefined}
          charset={opt.charset ?? undefined}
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
      return isCustomSelect ? (
        <Input placeholder="输入自定义值，例如 5.7" />
      ) : (
        <Select
          placeholder="请选择"
          options={(opt.options || []).map((c) => ({
            value: c.value,
            label: c.label,
          }))}
        />
      );
    default:
      return <Input placeholder={opt.placeholder || "请输入"} />;
  }
}

/** 参数下方的附加控件（不参与 Form.Item 取值，故放在 Form.Item 之外）：
 * select 的「自定义」勾选框 —— 勾选后同一 key 切换为自由输入。 */
function optionExtra(
  opt: StoreOption,
  customKeys?: string[],
  onToggleCustom?: (key: string, enabled: boolean) => void,
) {
  if (opt.type !== "select") {
    return null;
  }
  const isCustomSelect = isCustomSelectKey(opt, customKeys);
  return (
    <Checkbox
      checked={isCustomSelect}
      onChange={(e) => onToggleCustom?.(opt.key, e.target.checked)}
      style={{ marginTop: 4, display: "flex", alignItems: "center" }}
    >
      <span style={{ fontSize: 12 }}>
        自定义（列表没有需要的值时勾选后手动输入）
      </span>
    </Checkbox>
  );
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
  showGroupHeader = true,
}: {
  options: StoreOption[]; /** 动态参数选项列表（必填） */
  form: ReturnType<typeof Form.useForm>[0]; /** 父组件传入的表单实例（必填） */
  customKeys?: string[]; /** 勾选了「自定义」的 select 参数键 */
  onToggleCustom?: (
    key: string,
    enabled: boolean,
  ) => void; /** 切换自定义取值 */
  showGroupHeader?: boolean; /** 是否展示分组标题（拆分渲染时避免重复「基础参数」） */
}) {
  const groups = groupOptions(options, false);
  return (
    <Form form={form} layout="vertical" size="middle">
      {groups.map(([groupName, list]) => (
        <div key={groupName}>
          {showGroupHeader ? (
            <div className="store-form-group">{groupName}</div>
          ) : null}
          {list.map((opt) => (
            <div key={opt.key}>
              <Form.Item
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
                rules={optionRules(opt)}
              >
                {renderControl(opt, customKeys)}
              </Form.Item>
              {optionExtra(opt, customKeys, onToggleCustom)}
            </div>
          ))}
        </div>
      ))}
    </Form>
  );
}
