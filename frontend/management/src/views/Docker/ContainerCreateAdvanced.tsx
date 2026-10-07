/**
 * 创建容器弹窗的高级选项区：端口映射 / 存储挂载（动态行）、环境变量与
 * 标签（每行一条 KEY=VALUE）、网络与命令（网络选择 / 额外 hosts / 命令 /
 * 入口 / 工作目录 / 用户 / 资源限制）。表单值统一存于父级的 Form 实例。
 */
import { Button, Form, Input, Select } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import type { DockerNetworkItem } from "@/types/docker/response";

const PROTOCOL_OPTIONS = [
  { value: "tcp", label: "tcp" },
  { value: "udp", label: "udp" },
];
const MODE_OPTIONS = [
  { value: "", label: "读写（默认）" },
  { value: "ro", label: "只读 ro" },
  { value: "rw", label: "读写 rw" },
];

/** 行容器：一行内横向排布各字段（与 antd Form.Item noStyle 配合） */
function Row({ children }: { children: React.ReactNode }) {
  return <div className="docker-create-port-row">{children}</div>;
}

/** 端口映射动态行（publish_all 勾选后此区不渲染） */
export function PortsRows() {
  return (
    <Form.List name="ports">
      {(fields, { add, remove }) => (
        <>
          {fields.map((field) => (
            <Row key={field.key}>
              <Form.Item name={[field.name, "host_ip"]} noStyle>
                <Input placeholder="宿主 IP（可空）" style={{ width: 130 }} />
              </Form.Item>
              <Form.Item name={[field.name, "host_port"]} noStyle>
                <Input placeholder="宿主端口（可空）" style={{ width: 130 }} />
              </Form.Item>
              <Form.Item
                name={[field.name, "container_port"]}
                noStyle
                rules={[{ required: true, message: "必填" }]}
              >
                <Input placeholder="容器端口" style={{ width: 120 }} />
              </Form.Item>
              <Form.Item name={[field.name, "protocol"]} noStyle>
                <Select options={PROTOCOL_OPTIONS} style={{ width: 88 }} />
              </Form.Item>
              <Button
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() => remove(field.name)}
              />
            </Row>
          ))}
          <Button
            icon={<PlusOutlined />}
            onClick={() => add({ protocol: "tcp" })}
          >
            添加端口映射
          </Button>
        </>
      )}
    </Form.List>
  );
}

/** 存储挂载动态行（宿主目录或命名卷 → 容器路径） */
export function MountsRows() {
  return (
    <Form.List name="mounts">
      {(fields, { add, remove }) => (
        <>
          {fields.map((field) => (
            <Row key={field.key}>
              <Form.Item
                name={[field.name, "host_path"]}
                noStyle
                rules={[{ required: true, message: "必填" }]}
              >
                <Input placeholder="宿主路径或命名卷" style={{ width: 240 }} />
              </Form.Item>
              <Form.Item
                name={[field.name, "container_path"]}
                noStyle
                rules={[{ required: true, message: "必填" }]}
              >
                <Input placeholder="容器内路径" style={{ width: 200 }} />
              </Form.Item>
              <Form.Item name={[field.name, "mode"]} noStyle>
                <Select options={MODE_OPTIONS} style={{ width: 120 }} />
              </Form.Item>
              <Button
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() => remove(field.name)}
              />
            </Row>
          ))}
          <Button icon={<PlusOutlined />} onClick={() => add({})}>
            添加挂载
          </Button>
        </>
      )}
    </Form.List>
  );
}

/** 环境变量与标签（每行一条 KEY=VALUE，忽略空行） */
export function EnvLabelsFields() {
  return (
    <>
      <Form.Item
        name="env_text"
        label="环境变量"
        extra="每行一条，格式 KEY=VALUE（例如 TZ=Asia/Shanghai）"
      >
        <Input.TextArea
          rows={5}
          placeholder={"TZ=Asia/Shanghai\nMYSQL_ROOT_PASSWORD=secret"}
          className="pm-mono"
        />
      </Form.Item>
      <Form.Item
        name="labels_text"
        label="标签（Labels）"
        extra="每行一条，格式 key=value"
      >
        <Input.TextArea
          rows={3}
          placeholder={"maintainer=ops"}
          className="pm-mono"
        />
      </Form.Item>
    </>
  );
}

interface NetworkCommandProps {
  /** 本机 Docker 网络列表（供网络选择） */
  networks: DockerNetworkItem[];
}

/** 网络与命令区：网络 / 别名 / 主机名 / 额外 hosts / 命令 / 入口 / 资源限制 */
export function NetworkCommandFields({ networks }: NetworkCommandProps) {
  return (
    <>
      <div className="docker-create-grid">
        <Form.Item name="network" label="网络">
          <Select
            allowClear
            showSearch
            placeholder="默认 bridge"
            options={networks.map((n) => ({ value: n.name, label: n.name }))}
          />
        </Form.Item>
        <Form.Item name="aliases_text" label="网络别名" extra="多个用逗号分隔">
          <Input placeholder="例如 web,api" />
        </Form.Item>
        <Form.Item name="hostname" label="主机名">
          <Input placeholder="容器内主机名" />
        </Form.Item>
        <Form.Item name="user" label="用户">
          <Input placeholder="例如 1000:1000" />
        </Form.Item>
      </div>
      <Form.Item
        name="extra_hosts_text"
        label="额外 hosts"
        extra="每行一条，格式 主机名:IP"
      >
        <Input.TextArea
          rows={2}
          placeholder={"db.local:10.0.0.9"}
          className="pm-mono"
        />
      </Form.Item>
      <div className="docker-create-grid">
        <Form.Item
          name="cmd"
          label="命令（Cmd）"
          extra="空格分隔，支持引号包参；留空用镜像默认"
        >
          <Input placeholder={'例如 nginx -g "daemon off;"'} />
        </Form.Item>
        <Form.Item
          name="entrypoint"
          label="入口（Entrypoint）"
          extra="空格分隔；留空用镜像默认"
        >
          <Input placeholder="例如 /entrypoint.sh" />
        </Form.Item>
        <Form.Item name="working_dir" label="工作目录">
          <Input placeholder="/app" />
        </Form.Item>
        <Form.Item name="cpu_shares" label="CPU 权重（默认 1024）">
          <Input type="number" placeholder="1024" />
        </Form.Item>
        <Form.Item name="nano_cpus" label="CPU 核数上限">
          <Input type="number" step="0.1" placeholder="例如 1.5（留空不限）" />
        </Form.Item>
        <Form.Item name="memory_mb" label="内存上限（MB）">
          <Input type="number" placeholder="例如 512（留空不限）" />
        </Form.Item>
      </div>
    </>
  );
}
