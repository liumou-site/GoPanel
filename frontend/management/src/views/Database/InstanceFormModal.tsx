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
import { Button, Form, Input, Modal, Select, Space, message } from "antd";
import { checkDatabase, createDatabase, updateDatabase } from "@/api/database";
import type { DatabaseType, DatabaseView } from "@/types/database/response";
import ConnAddressFields from "./ConnAddressFields";
import ConnCredentialFields from "./ConnCredentialFields";
import ContainerDetect from "./ContainerDetect";
import {
  TYPE_OPTIONS,
  connectionPayload,
  isValidateFailed,
} from "./instanceFormShared";

export interface InstanceFormModalRef {
  open: (row?: DatabaseView) => void;
  focusName: () => void;
}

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
          engine: row.engine,
          engine_owner: row.engine_owner,
          engine_endpoint: "",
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
      const raw = await form.validateFields();
      const v = connectionPayload(raw, raw.type);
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
      const raw = await form.validateFields();
      const v = connectionPayload(raw, raw.type);
      setSaving(true);
      if (editing) {
        await updateDatabase({ ...v, uuid: editing.uuid });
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
        <ConnAddressFields />
        <ConnCredentialFields editing={!!editing} />
        {/* 容器引擎字段：由探测结果写入，随创建/更新提交，后端会二次校验 */}
        <Form.Item name="engine" hidden>
          <Input />
        </Form.Item>
        <Form.Item name="engine_owner" hidden>
          <Input />
        </Form.Item>
        <Form.Item name="engine_endpoint" hidden>
          <Input />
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
