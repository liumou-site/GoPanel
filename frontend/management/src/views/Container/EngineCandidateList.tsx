/**
 * 容器管理 — 容器引擎候选列表
 * 展示本机探测到的 Docker / Kiri / Podman / nerdctl 引擎，支持逐个测试连通性并选用。
 */
import { Badge, Button, List, Space, Tag, Tooltip, Typography } from "antd";
import { useState } from "react";
import { probeContainerEngine } from "@/api/container_engine";
import type {
  ContainerEngineProbe,
  EngineCandidate,
} from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";

interface Props {
  candidates: EngineCandidate[];
  /** 当前表单选中的端点，高亮展示 */
  activeEndpoint?: string;
  onPick: (candidate: EngineCandidate) => void;
}

export default function EngineCandidateList({
  candidates,
  activeEndpoint,
  onPick,
}: Props) {
  const [probing, setProbing] = useState<string>("");
  const [results, setResults] = useState<Record<string, ContainerEngineProbe>>(
    {},
  );

  const test = async (candidate: EngineCandidate) => {
    setProbing(candidate.endpoint);
    try {
      const result = await probeContainerEngine({
        kind: candidate.kind,
        endpoint: candidate.endpoint,
      });
      setResults((prev) => ({ ...prev, [candidate.endpoint]: result }));
    } catch (err) {
      reportError(err, "测试连接失败");
    } finally {
      setProbing("");
    }
  };

  return (
    <List
      size="small"
      dataSource={candidates}
      rowKey={(item) => item.endpoint}
      renderItem={(item) => {
        const result = results[item.endpoint];
        return (
          <List.Item
            actions={[
              <Button
                key="probe"
                size="small"
                loading={probing === item.endpoint}
                onClick={() => void test(item)}
              >
                测连通
              </Button>,
              <Button
                key="pick"
                size="small"
                type={activeEndpoint === item.endpoint ? "primary" : "default"}
                disabled={Boolean(item.restricted_reason)}
                onClick={() => onPick(item)}
              >
                使用
              </Button>,
            ]}
          >
            <List.Item.Meta
              title={
                <Space>
                  <Tag
                    color={
                      item.kind === "docker"
                        ? "blue"
                        : item.kind === "nerdctl"
                          ? "cyan"
                          : item.kind === "lxc"
                            ? "orange"
                            : "purple"
                    }
                  >
                    {item.label}
                  </Tag>
                  {activeEndpoint === item.endpoint ? (
                    <Tag color="green">当前</Tag>
                  ) : null}
                  <Tooltip title={item.restricted_reason}>
                    <Badge
                      status={
                        !item.exists
                          ? "default"
                          : item.restricted_reason
                            ? "warning"
                            : item.accessible
                              ? "success"
                              : "warning"
                      }
                      text={
                        !item.exists
                          ? "未检测到"
                          : item.restricted_reason
                            ? "受限"
                            : item.accessible
                              ? "已安装"
                              : "无权限"
                      }
                    />
                  </Tooltip>
                </Space>
              }
              description={
                <>
                  <Typography.Text type="secondary" copyable>
                    {item.endpoint}
                  </Typography.Text>
                  {result ? (
                    <div>
                      <Typography.Text
                        type={result.reachable ? "success" : "danger"}
                      >
                        {result.reachable
                          ? `连接成功：${result.kind || "未知引擎"} ${result.version || ""} ${result.api_version ? `(API ${result.api_version})` : ""}`
                          : `连接失败：${result.message || "未知原因"}`}
                      </Typography.Text>
                    </div>
                  ) : null}
                </>
              }
            />
          </List.Item>
        );
      }}
    />
  );
}
