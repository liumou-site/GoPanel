/** 实例创建/编辑弹窗：连接配置 + 容器探测 + 连接测试 */
import { reportError } from "@/utils/error";
import {
  forwardRef,
  useCallback,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import type { FormInstance, InputRef } from "antd";
import {
  Button,
  Checkbox,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  message,
} from "antd";
import { checkDatabase, createDatabase, updateDatabase } from "@/api/database";
import type { DatabaseType, DatabaseView } from "@/types/database/response";
import ContainerDetect from "./ContainerDetect";

/** 区分「校验失败」（错误已标注在字段上）与接口异常 */
function isValidateFailed(err: unknown): boolean {
  return Boolean((err as { errorFields?: unknown })?.errorFields);
}

export interface InstanceFormModalRef {
  open: (row?: DatabaseView) => void;
  focusName: () => void;
}

const TYPE_OPTIONS = [
  { value: "mysql", label: "MySQL" },
  { value: "mariadb", label: "MariaDB" },
  { value: "postgresql", label: "PostgreSQL" },
  { value: "redis", label: "Redis" },
  { value: "mongodb", label: "MongoDB" },
];

const InstanceFormModal = forwardRef<
  InstanceFormModalRef,
  {
    onSaved: () => void;
    /** 表单实例（由页面创建并传入；规范：Form 弹窗不自建 form） */
    form: FormInstance;
  }
>(function InstanceFormModal({ onSaved, form }, ref) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<DatabaseView | null>(null);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  // 弹窗关闭即卸载表单：此时放弃残余写值，避免向已销毁的表单实例写值
  const aliveRef = useRef(false);
  const nameRef = useRef<InputRef | null>(null);

  // 打开时先把值写进表单、再挂载 Modal，保证新挂载的 Field 直接读到目标值；
  // 关闭后残余写值直接丢弃（与 destroyOnHidden 的卸载语义一致）
  const write = useCallback(
    (values: Record<string, unknown>) => {
      if (!aliveRef.current) return;
      form.setFieldsValue(values);
    },
    [form],
  );

  useImperativeHandle(ref, () => ({
    open: (row?: DatabaseView) => {
      setEditing(row ?? null);
      aliveRef.current = true;
      if (row) {
        write({
          name: row.name,
          type: row.type,
          from: row.from,
          version: row.version,
          address: row.address,
          port: row.port,
          initial_db: row.initial_db,
          username: row.username,
          service_unit: row.service_unit,
          ssl: row.ssl,
          skip_verify: row.skip_verify,
          timeout: row.timeout,
          description: row.description,
        });
      } else {
        form.resetFields();
        write({ type: "mysql", from: "remote", timeout: 10, ssl: false });
      }
      setOpen(true);
    },
    // 校验失败时聚焦第一个错误字段（关闭后不生效）
    focusName: () => {
      if (!aliveRef.current) return;
      nameRef.current?.focus?.();
    },
  }));

  const close = useCallback(() => {
    aliveRef.current = false;
    setOpen(false);
  }, []);

  const testConn = async () => {
    try {
      const v = await form.validateFields();
      setTesting(true);
      await checkDatabase({
        type: v.type,
        address: v.address,
        port: v.port,
        initial_db: v.initial_db,
        username: v.username,
        password: v.password,
        ssl: v.ssl,
        skip_verify: v.skip_verify,
        timeout: v.timeout,
      });
      message.success("连接测试通过");
    } catch (err) {
      if (isValidateFailed(err)) {
        nameRef.current?.focus?.();
        return;
      }
      message.error(reportError(err, "连接测试失败"));
    } finally {
      setTesting(false);
    }
  };

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      if (editing) {
        await updateDatabase({ ...v, id: editing.id });
      } else {
        await createDatabase(v);
      }
      message.success("保存成功");
      close();
      onSaved();
    } catch (err) {
      if (isValidateFailed(err)) {
        nameRef.current?.focus?.();
        return;
      }
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={editing ? `编辑实例 - ${editing.name}` : "新建数据库实例"}
      open={open}
      onCancel={close}
      onOk={submit}
      confirmLoading={saving}
      width={640}
      forceRender={false}
    >
      <Form
        form={form}
        layout="vertical"
        labelCol={{ span: 8 }}
        style={{ marginTop: 16 }}
      >
        <Space size={16} style={{ display: "flex" }} wrap>
          <Form.Item
            name="name"
            label="实例名称"
            rules={[{ required: true, message: "请输入实例名称" }]}
            style={{ width: 280 }}
          >
            <Input
              ref={nameRef}
              disabled={!!editing}
              placeholder="唯一名称，如 my-mysql"
            />
          </Form.Item>
          <Form.Item
            name="type"
            label="类型"
            rules={[{ required: true }]}
            style={{ width: 140 }}
          >
            <Select disabled={!!editing} options={TYPE_OPTIONS} />
          </Form.Item>
          <Form.Item
            name="from"
            label="来源"
            rules={[{ required: true }]}
            style={{ width: 140 }}
          >
            <Select
              disabled={!!editing}
              onChange={(v) => {
                // 宿主机安装默认走本机回环地址
                if (v === "host") write({ address: "127.0.0.1" });
              }}
              options={[
                { value: "local", label: "本机容器" },
                { value: "host", label: "宿主机安装" },
                { value: "remote", label: "远程" },
              ]}
            />
          </Form.Item>
        </Space>
        {/* 依赖字段以 shouldUpdate 订阅：不用 Form.useWatch 持续订阅 store */}
        <Form.Item noStyle shouldUpdate>
          {({ getFieldValue }) =>
            getFieldValue("from") === "local" && !editing ? (
              <Form.Item noStyle shouldUpdate>
                {({ getFieldValue: getType }) => (
                  <ContainerDetect
                    form={form}
                    type={getType("type") as DatabaseType}
                    aliveRef={aliveRef}
                  />
                )}
              </Form.Item>
            ) : null
          }
        </Form.Item>
        <Space size={16} style={{ display: "flex" }} wrap>
          <Form.Item
            name="address"
            label="地址 / 容器名"
            rules={[{ required: true, message: "请输入地址" }]}
            style={{ width: 300 }}
          >
            <Input placeholder="远程 IP/域名 或 本机容器名" />
          </Form.Item>
          <Form.Item
            name="port"
            label="端口"
            rules={[{ required: true }]}
            style={{ width: 120 }}
          >
            <InputNumber min={1} max={65535} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item name="version" label="版本" style={{ width: 140 }}>
            <Input placeholder="展示用，可空" />
          </Form.Item>
        </Space>
        <Space size={16} style={{ display: "flex" }} wrap>
          <Form.Item
            name="initial_db"
            label="初始库"
            style={{ width: 200 }}
            extra="PG 默认 postgres，MongoDB 默认 admin"
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="username"
            label="管理账号"
            rules={[{ required: true, message: "请输入账号" }]}
            style={{ width: 200 }}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label={editing ? "管理密码（留空沿用）" : "管理密码"}
            rules={[
              ({ getFieldValue }) => ({
                validator: (_, value) =>
                  !value && getFieldValue("from") === "remote" && !editing
                    ? Promise.reject(new Error("请输入密码"))
                    : Promise.resolve(),
              }),
            ]}
            style={{ width: 200 }}
            extra="宿主机/容器免密部署可留空"
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="timeout" label="超时(秒)" style={{ width: 120 }}>
            <InputNumber min={1} max={300} style={{ width: "100%" }} />
          </Form.Item>
        </Space>
        <Space size={16}>
          <Form.Item name="ssl" valuePropName="checked">
            <Checkbox>启用 TLS</Checkbox>
          </Form.Item>
          <Form.Item name="skip_verify" valuePropName="checked">
            <Checkbox>跳过证书校验</Checkbox>
          </Form.Item>
        </Space>
        <Form.Item noStyle shouldUpdate>
          {({ getFieldValue }) =>
            getFieldValue("from") === "host" ? (
              <Form.Item
                name="service_unit"
                label="systemd 服务"
                style={{ width: 300 }}
                extra="如 mariadb.service / redis-server.service，用于启停与重载（可空）"
              >
                <Input placeholder="自动填写常可留空" />
              </Form.Item>
            ) : null
          }
        </Form.Item>
        <Form.Item name="description" label="描述">
          <Input.TextArea rows={2} />
        </Form.Item>
        <Space>
          <Button size="small" loading={testing} onClick={testConn}>
            测试连接
          </Button>
        </Space>
      </Form>
    </Modal>
  );
});

export default InstanceFormModal;
