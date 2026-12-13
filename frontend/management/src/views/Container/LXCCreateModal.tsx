/** 从已有缓存 / 本地镜像创建 LXC 容器：预检 → 创建 → 启动确认，全程可见。 */
import { Form, Modal, message } from "antd";
import { useEffect, useRef, useState } from "react";
import { createLXCContainer, preflightLXCContainer } from "@/api/lxc_image";
import { ensureLXCNetwork } from "@/api/lxc_network";
import type {
  LXCBindMount,
  LXCCreateContainerOptions,
  LXCCreateContainerResult,
  LXCImageEntry,
  LXCPreflightResult,
} from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";
import { LXCCreateDefaults, LXCCreateFields } from "./LXCCreateFields";
import { PreflightPanel, ResultPanel } from "./LXCCreateResult";

type FormValues = Record<string, unknown>;

/** 从镜像信息推导默认容器名 / 主机名。 */
function suggestedName(image: LXCImageEntry) {
  const base =
    image.source === "local"
      ? image.release
      : `${image.dist}-${image.release}-${image.arch}`;
  return base
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

/** 把表单值映射成接口参数（网络参数只在需要时下发）。 */
function toPayload(
  values: FormValues,
  image: LXCImageEntry,
): LXCCreateContainerOptions {
  const mode = String(values.mode ?? "dhcp");
  const name = String(values.name ?? "") || suggestedName(image);
  const binds = (Array.isArray(values.binds) ? values.binds : [])
    .map((row) => row as LXCBindMount)
    .filter((row) => row?.source?.trim() && row?.target?.trim());
  const payload: LXCCreateContainerOptions = {
    name,
    image_id: image.id,
    mirror: image.server || undefined,
    start: values.start === undefined ? true : Boolean(values.start),
    hostname: String(values.hostname ?? "") || name,
    cores: Number(values.cores ?? 0),
    memory_mb: Number(values.memory_mb ?? 0),
    swap_mb: Number(values.swap_mb ?? 0),
    onboot: Boolean(values.onboot),
    start_order: Number(values.start_order ?? 100),
    nameserver: String(values.nameserver ?? "") || undefined,
    search_domain: String(values.search_domain ?? "") || undefined,
    binds,
    network: {
      link_type: (String(values.link_type ?? "veth") || "veth") as
        "veth" | "macvlan",
      bridge: String(values.bridge ?? "") || undefined,
      mode: mode as "dhcp" | "static" | "none",
      ip: mode === "static" ? String(values.ip ?? "") : undefined,
      gateway: mode === "static" ? String(values.gateway ?? "") : undefined,
      vlan: Number(values.vlan ?? 0),
      mtu: Number(values.mtu ?? 0),
      mac: String(values.mac ?? "") || undefined,
    },
  };
  return payload;
}

/** 从已有缓存 / 本地镜像创建 LXC 容器 */
export function LXCCreateModal({
  image,
  onClose,
  onDone,
}: {
  image: LXCImageEntry | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [pre, setPre] = useState<LXCPreflightResult | null>(null);
  const [result, setResult] = useState<LXCCreateContainerResult | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!image) return;
    setPre(null);
    setResult(null);
    const suggested = suggestedName(image);
    const initTimer = setTimeout(() => {
      form.setFieldsValue({
        ...LXCCreateDefaults,
        name: suggested,
        hostname: suggested,
        bridge: "",
      });
      void refresh(form.getFieldsValue());
    }, 0);
    return () => clearTimeout(initTimer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [image]);

  /** 预检：表单变化时防抖触发，供弹窗实时显示错误。 */
  const refresh = async (values: FormValues) => {
    if (!image) return;
    try {
      setPre(await preflightLXCContainer(toPayload(values, image)));
    } catch {
      setPre(null);
    }
  };

  const onValuesChange = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => void refresh(form.getFieldsValue()), 400);
  };

  /** 预检提示网络未就绪时，一键补齐桥 / DHCP / FORWARD / NAT。 */
  const repairNetwork = async () => {
    try {
      const net = await ensureLXCNetwork({
        bridge: pre?.plan.bridge || "lxcbr0",
      });
      message.success(
        net.ready ? "网络已就绪" : "已修复部分问题，请核对自检项",
      );
    } catch (err) {
      message.error(reportError(err, "修复 LXC 网络失败"));
    } finally {
      await refresh(form.getFieldsValue());
    }
  };

  const submit = async () => {
    if (!image) return;
    const values = await form.validateFields();
    setLoading(true);
    try {
      const payload = toPayload(values, image);
      const check = await preflightLXCContainer(payload);
      setPre(check);
      if (!check.ok) {
        message.error("预检未通过，请按提示修正后再创建");
        return;
      }
      const res = await createLXCContainer(payload);
      setResult(res);
      onDone();
      if (!res.start_error) {
        message.success(`容器 ${res.name} 已创建并运行`);
      } else {
        message.warning("容器已创建，但启动未成功，详见步骤与日志");
      }
    } catch (err) {
      message.error(reportError(err, "创建 LXC 容器失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={!!image}
      width={720}
      title={`从镜像创建容器${image ? ` · ${image.name}` : ""}`}
      onCancel={onClose}
      onOk={result ? onClose : () => void submit()}
      confirmLoading={loading}
      okText={result ? "关闭" : "创建"}
      destroyOnHidden
    >
      {result ? <ResultPanel result={result} /> : null}
      {result ? null : (
        <>
          <PreflightPanel pre={pre} onRepairNetwork={repairNetwork} />
          <Form
            form={form}
            layout="vertical"
            onValuesChange={onValuesChange}
            preserve={false}
          >
            <LXCCreateFields preflight={pre} />
          </Form>
        </>
      )}
    </Modal>
  );
}
