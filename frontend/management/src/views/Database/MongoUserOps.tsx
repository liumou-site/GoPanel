/** MongoDB 库级账号操作：绑定账号 / 改密 / 权限查看与修改 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import {
  forwardRef,
  useCallback,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import type { FormInstance } from "antd";
import { Form, Input, Modal, Select, Tag, message } from "antd";
import {
  bindMongoUser,
  changeMongoPassword,
  changeMongoPrivileges,
  getMongoPrivileges,
} from "@/api/database_nosql";
import type { MongodbDBView } from "@/types/database/response_engines";

export interface MongoUserOpsRef {
  open: (mode: "bind" | "password" | "privileges", db: MongodbDBView) => void;
}

const PERMISSIONS = ["dbOwner", "readWrite", "read", "userAdmin"];

const MongoUserOps = forwardRef<
  MongoUserOpsRef,
  {
    instance: string;
    onDone: () => void;
    /** 表单实例（由页面创建并传入；规范：Form 弹窗不自建 form） */
    form: FormInstance;
  }
>(function MongoUserOps({ instance, onDone, form }, ref) {
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<"bind" | "password" | "privileges">("bind");
  const [db, setDb] = useState<MongodbDBView | null>(null);
  const [saving, setSaving] = useState(false);
  const [curPerm, setCurPerm] = useState("");
  // 弹窗关闭即卸载表单：此后的异步写值（如权限加载回填）直接丢弃
  const aliveRef = useRef(false);

  const write = useCallback(
    (values: Record<string, unknown>) => {
      if (!aliveRef.current) return;
      form.setFieldsValue(values);
    },
    [form],
  );

  const close = useCallback(() => {
    aliveRef.current = false;
    setOpen(false);
  }, []);

  useImperativeHandle(ref, () => ({
    open: (m, d) => {
      setDb(d);
      setMode(m);
      form.resetFields();
      setCurPerm("");
      aliveRef.current = true;
      // 改密/权限直接定位到库当前绑定的账号；绑定模式由用户指定账号
      if (m === "password" || m === "privileges") {
        write({ user_uuid: d.user_uuid });
      }
      // 先把值写好再挂载弹窗，新挂载的 Field 直接读到目标值
      setOpen(true);
      if (m === "privileges" && d.user_uuid) {
        getMongoPrivileges(instance, d.name, d.user_uuid)
          .then((r) => {
            if (!aliveRef.current) return;
            setCurPerm(r.permission);
            write({ permission: r.permission });
          })
          .catch((err) => message.error(reportError(err, "加载权限失败")));
      }
    },
  }));

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      if (mode === "bind") {
        await bindMongoUser({
          instance_uuid: instance,
          name: db!.name,
          user_uuid: v.user_uuid,
        });
      } else if (mode === "password") {
        await changeMongoPassword({
          instance_uuid: instance,
          name: db!.name,
          user_uuid: db!.user_uuid,
          password: v.password,
        });
      } else {
        await changeMongoPrivileges({
          instance_uuid: instance,
          name: db!.name,
          user_uuid: db!.user_uuid,
          permission: v.permission,
        });
      }
      message.success("操作成功");
      close();
      onDone();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "操作失败"));
    } finally {
      setSaving(false);
    }
  };

  const title =
    mode === "bind"
      ? `绑定账号 - ${db?.name}`
      : mode === "password"
        ? `修改密码 - ${db?.name}`
        : `权限 - ${db?.name}`;

  return (
    <Modal
      title={title}
      open={open}
      onCancel={close}
      onOk={submit}
      confirmLoading={saving}
      width={440}
      forceRender={false}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        {mode === "bind" ? (
          <Form.Item
            name="user_uuid"
            label="账号 UUID"
            rules={[{ required: true, message: "请输入要绑定的账号 UUID" }]}
          >
            <Input placeholder="选择或粘贴已存在的账号 UUID" />
          </Form.Item>
        ) : (
          <Form.Item name="user_uuid" label="账号 UUID">
            <Input disabled />
          </Form.Item>
        )}
        {mode === "password" && (
          <Form.Item
            name="password"
            label="新密码"
            rules={[{ required: true, message: "请输入新密码" }]}
          >
            <PasswordField />
          </Form.Item>
        )}
        {mode === "privileges" && (
          <>
            <Form.Item
              name="permission"
              label="角色权限"
              rules={[{ required: true }]}
            >
              <Select
                options={PERMISSIONS.map((p) => ({ value: p, label: p }))}
              />
            </Form.Item>
            {curPerm && (
              <div>
                当前权限：<Tag color="blue">{curPerm}</Tag>
              </div>
            )}
          </>
        )}
      </Form>
    </Modal>
  );
});

export default MongoUserOps;
