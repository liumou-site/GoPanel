/**
 * 定时任务新增 / 编辑弹窗
 *
 * 新增时可选来源类型（用户 crontab / /etc/crontab / /etc/cron.d 文件）；
 * 编辑时仅可修改调度表达式 / 命令 / 执行用户 / 启用状态。
 */
import { Form, Input, Modal, Select, Switch } from "antd";
import type { FormInstance } from "antd";
import type { CronSource } from "@/types/cron/response";

export interface JobFormValues {
  type: string;
  target: string;
  user: string;
  schedule: string;
  command: string;
  remark: string;
  enabled: boolean;
}

interface Props {
  open: boolean; /** 弹窗可见性（必填） */
  editing: boolean; /** 是否编辑态（决定可编辑字段） */
  sources: CronSource[]; /** 可管理的来源文件列表（必填） */
  form: FormInstance<JobFormValues>; /** 父组件传入的表单实例（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: () => void; /** 提交回调（必填，校验由表单完成） */
}

export default function JobFormModal({
  open,
  editing,
  sources,
  form,
  onCancel,
  onSubmit,
}: Props) {
  const type = Form.useWatch("type", form) ?? "user";

  return (
    <Modal
      open={open}
      title={editing ? "编辑定时任务" : "新增定时任务"}
      width={640}
      onCancel={onCancel}
      onOk={onSubmit}
      okText={editing ? "保存" : "创建"}
      destroyOnHidden
    >
      <Form form={form} layout="vertical">
        {!editing && (
          <>
            <Form.Item
              name="type"
              label="任务类型"
              rules={[{ required: true }]}
            >
              <Select
                options={[
                  { value: "user", label: "用户 crontab（/var/spool/cron）" },
                  { value: "system", label: "系统任务（/etc/crontab）" },
                  { value: "cron_d", label: "cron.d 独立文件（/etc/cron.d/）" },
                ]}
                onChange={() => {
                  form.setFieldsValue({ target: "", user: "" });
                }}
              />
            </Form.Item>
            {type === "user" && (
              <Form.Item
                name="target"
                label="所属用户"
                tooltip="写入该用户的 crontab 文件；用户不存在时任务不会被执行"
                rules={[{ required: true, message: "请输入用户名" }]}
              >
                <Select
                  showSearch
                  options={(sources || [])
                    .filter((s) => s.type === "user")
                    .map((s) => ({ value: s.user, label: s.user }))}
                  placeholder="选择已有用户或直接输入"
                />
              </Form.Item>
            )}
            {type === "cron_d" && (
              <Form.Item
                name="target"
                label="/etc/cron.d 文件名"
                tooltip="仅允许字母数字下划线与连字符；文件不存在时自动创建"
                rules={[{ required: true, message: "请输入文件名" }]}
              >
                <Input placeholder="例如 gopanel-backup" />
              </Form.Item>
            )}
          </>
        )}
        {type !== "user" && (
          <Form.Item
            name="user"
            label="执行用户"
            tooltip={
              editing
                ? "仅系统级任务可修改执行用户"
                : "以该系统用户身份执行命令"
            }
            rules={[{ required: type !== "user", message: "请输入执行用户" }]}
          >
            <Input placeholder="root" />
          </Form.Item>
        )}
        <Form.Item
          name="schedule"
          label="调度表达式"
          tooltip="标准 5 段 cron（分 时 日 月 周），或 @daily / @hourly / @reboot 等快捷形式"
          rules={[{ required: true, message: "请输入调度表达式" }]}
        >
          <Input placeholder="例如 0 5 * * *（每天 05:00）或 @daily" />
        </Form.Item>
        <Form.Item
          name="command"
          label="执行命令"
          rules={[{ required: true, message: "请输入执行命令" }]}
        >
          <Input.TextArea rows={3} placeholder="/usr/bin/backup --full" />
        </Form.Item>
        {!editing && (
          <Form.Item name="remark" label="备注">
            <Input placeholder="写入任务行上方注释，可选" />
          </Form.Item>
        )}
        <Form.Item name="enabled" label="是否启用" valuePropName="checked">
          <Switch checkedChildren="启用" unCheckedChildren="禁用" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
