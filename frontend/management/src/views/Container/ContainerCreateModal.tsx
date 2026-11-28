/** 创建容器弹窗：基础信息 + 端口/挂载/环境/网络/命令/资源（对齐 1Panel），提交后任务化执行 */

import { useState } from "react";
import {
  AutoComplete,
  Form,
  Input,
  message,
  Modal,
  Radio,
  Switch,
  Tabs,
} from "antd";
import {
  createDockerContainer,
  type DockerCreateContainerInput,
  type DockerCreateKV,
} from "@/api/container_create";
import { getDockerImages, getDockerNetworks } from "@/api/container";
import type { DockerNetworkItem } from "@/types/container/response";
import { reportError } from "@/utils/error";
import {
  EnvLabelsFields,
  MountsRows,
  NetworkCommandFields,
  PortsRows,
} from "./ContainerCreateAdvanced";
import EngineTargetSelect from "./EngineTargetSelect";

interface ContainerCreateModalProps {
  open: boolean;
  onCancel: () => void;
  /** 提交成功：携带容器名与任务 ID（父组件打开进度弹窗并刷新列表） */
  onCreated: (name: string, taskId: string) => void;
}

interface CreateFormValues {
  endpoint?: string;
  name: string;
  image: string;
  restart: string;
  force_pull: boolean;
  auto_remove: boolean;
  publish_all: boolean;
  privileged: boolean;
  tty: boolean;
  open_stdin: boolean;
  ports: {
    host_ip?: string;
    host_port: string;
    container_port: string;
    protocol: string;
  }[];
  mounts: { host_path: string; container_path: string; mode: string }[];
  env_text?: string;
  labels_text?: string;
  extra_hosts_text?: string;
  aliases_text?: string;
  network?: string;
  static_ip?: string;
  hostname?: string;
  user?: string;
  cmd?: string;
  entrypoint?: string;
  working_dir?: string;
  cpu_shares?: number;
  nano_cpus?: number;
  memory_mb?: number;
}

/** 每行一条 K=V 文本 → 键值对列表（忽略空行） */
function parseKVText(text: string | undefined, sep: string): DockerCreateKV[] {
  return (text ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const i = line.indexOf(sep);
      return i < 0
        ? { key: line, value: "" }
        : { key: line.slice(0, i).trim(), value: line.slice(i + 1).trim() };
    });
}

/** 命令文本 → 参数列表（空格分隔，支持双引号包参） */
function splitArgs(text: string | undefined): string[] {
  const out: string[] = [];
  for (const m of (text ?? "").matchAll(/"([^"]*)"|'([^']*)'|(\S+)/g)) {
    out.push(m[1] ?? m[2] ?? m[3] ?? "");
  }
  return out;
}

const RESTART_OPTIONS = [
  { value: "no", label: "不重启" },
  { value: "always", label: "always" },
  { value: "on-failure", label: "on-failure" },
  { value: "unless-stopped", label: "unless-stopped" },
];

export default function ContainerCreateModal({
  open,
  onCancel,
  onCreated,
}: ContainerCreateModalProps) {
  const [form] = Form.useForm<CreateFormValues>();
  const [submitting, setSubmitting] = useState(false);
  const [images, setImages] = useState<string[]>([]);
  const [networks, setNetworks] = useState<DockerNetworkItem[]>([]);

  // 打开时拉取本机镜像 / 网络列表供选择（失败不阻断手动输入）
  const loadOptions = async (endpoint?: string) => {
    try {
      const [imgRes, netRes] = await Promise.all([
        getDockerImages({ endpoint }),
        getDockerNetworks(endpoint),
      ]);
      setImages(imgRes.flatMap((i) => i.tags ?? []));
      setNetworks(netRes);
    } catch (e) {
      console.error(reportError(e, "加载镜像/网络列表失败"));
    }
  };

  const submit = async () => {
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      const input: DockerCreateContainerInput = {
        endpoint: v.endpoint,
        name: v.name,
        image: v.image,
        force_pull: v.force_pull,
        auto_remove: v.auto_remove,
        publish_all: v.publish_all,
        privileged: v.privileged,
        tty: v.tty,
        open_stdin: v.open_stdin,
        restart: v.restart || "no",
        ports: v.publish_all ? [] : (v.ports ?? []),
        mounts: v.mounts ?? [],
        env: parseKVText(v.env_text, "="),
        labels: parseKVText(v.labels_text, "="),
        extra_hosts: parseKVText(v.extra_hosts_text, ":"),
        network: v.network,
        static_ip: v.static_ip,
        aliases: (v.aliases_text ?? "")
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        hostname: v.hostname,
        user: v.user,
        cmd: splitArgs(v.cmd),
        entrypoint: splitArgs(v.entrypoint),
        working_dir: v.working_dir,
        cpu_shares: v.cpu_shares || undefined,
        nano_cpus: v.nano_cpus || undefined,
        memory_mb: v.memory_mb || undefined,
      };
      const res = await createDockerContainer(input);
      message.success("容器创建任务已提交");
      onCreated(res.name, res.task_id);
    } catch (e) {
      message.error(reportError(e, "创建容器失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="创建容器"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="创建并启动"
      confirmLoading={submitting}
      width={720}
      destroyOnHidden
      mask={{ closable: false }}
      afterOpenChange={(visible) => {
        if (visible) {
          form.resetFields();
          loadOptions();
        }
      }}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{
          restart: "no",
          force_pull: false,
          auto_remove: false,
          publish_all: false,
          privileged: false,
          tty: false,
          open_stdin: false,
          ports: [],
          mounts: [],
        }}
        preserve={false}
        onValuesChange={(changed) => {
          if (Object.hasOwn(changed, "endpoint")) {
            void loadOptions(changed.endpoint);
          }
        }}
      >
        <Form.Item
          name="endpoint"
          label="目标引擎"
          extra="留空使用当前默认引擎；选择普通用户引擎时，镜像列表会同步切换到该引擎。"
        >
          <EngineTargetSelect open={open} disabled={submitting} />
        </Form.Item>
        <div className="docker-create-grid">
          <Form.Item
            name="name"
            label="容器名"
            rules={[
              { required: true, message: "请输入容器名" },
              {
                pattern: /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/,
                message: "字母数字开头，仅含字母数字 _ . -",
              },
            ]}
          >
            <Input placeholder="例如 my-web" maxLength={128} allowClear />
          </Form.Item>
          <Form.Item name="restart" label="重启策略">
            <Radio.Group
              options={RESTART_OPTIONS}
              optionType="button"
              buttonStyle="solid"
            />
          </Form.Item>
        </div>
        <Form.Item
          name="image"
          label="镜像"
          rules={[{ required: true, message: "请输入或选择镜像" }]}
          extra="可从本机镜像选择，或直接输入（如 nginx:stable-alpine）"
        >
          <AutoComplete
            options={images.map((t) => ({ value: t }))}
            placeholder="nginx:stable-alpine"
          />
        </Form.Item>
        <div className="docker-create-switches">
          <Form.Item name="force_pull" label="强制拉取" valuePropName="checked">
            <Switch size="small" />
          </Form.Item>
          <Form.Item
            name="publish_all"
            label="暴露全部端口"
            valuePropName="checked"
          >
            <Switch size="small" />
          </Form.Item>
          <Form.Item
            name="auto_remove"
            label="退出即删"
            valuePropName="checked"
          >
            <Switch size="small" />
          </Form.Item>
          <Form.Item name="privileged" label="特权模式" valuePropName="checked">
            <Switch size="small" />
          </Form.Item>
          <Form.Item name="tty" label="TTY" valuePropName="checked">
            <Switch size="small" />
          </Form.Item>
          <Form.Item
            name="open_stdin"
            label="保持 STDIN"
            valuePropName="checked"
          >
            <Switch size="small" />
          </Form.Item>
        </div>
        <Tabs
          items={[
            { key: "ports", label: "端口映射", children: <PortsRows /> },
            { key: "mounts", label: "存储挂载", children: <MountsRows /> },
            { key: "env", label: "环境与标签", children: <EnvLabelsFields /> },
            {
              key: "network",
              label: "网络与命令",
              children: <NetworkCommandFields networks={networks} />,
            },
          ]}
        />
      </Form>
    </Modal>
  );
}
