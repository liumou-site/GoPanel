/**
 * 私钥凭据字段：私钥来源二选一 —— 本机私钥文件 / 手动粘贴
 *
 * 「本机私钥」适配面板所在机器已对目标主机做好免密（~/.ssh 下已有私钥）的场景：
 * 选一个文件名即可，面板读取后与粘贴私钥同样加密托管，接口不回传明文。
 */
import { useEffect, useState } from "react";
import { Alert, Form, Input, Radio, Select, Tag, message } from "antd";
import { getBastionLocalKeys } from "@/api/bastion";
import type { BastionLocalKey } from "@/types/bastion/response";

interface HostFormKeyFieldsProps {
  rememberOn: boolean; /** 是否记住凭据（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
}

/** 私钥来源 */
type KeySource = "local" | "paste";

export default function HostFormKeyFields({
  rememberOn,
  isEdit,
}: HostFormKeyFieldsProps) {
  const [source, setSource] = useState<KeySource>("local");
  const [loading, setLoading] = useState(false);
  const [keys, setKeys] = useState<BastionLocalKey[]>([]);
  const [hint, setHint] = useState("");

  useEffect(() => {
    let alive = true;
    setLoading(true);
    getBastionLocalKeys()
      .then((res) => {
        if (!alive) {
          return;
        }
        setKeys(res.list || []);
        setHint(res.hint || "");
        if (!res.list?.length) {
          setSource("paste"); // 本机没有可用私钥时直接回到粘贴模式
        }
      })
      .catch((err) => {
        if (alive) {
          message.warning(String(err?.message || "读取本机私钥失败"));
          setSource("paste");
        }
      })
      .finally(() => {
        if (alive) {
          setLoading(false);
        }
      });
    return () => {
      alive = false;
    };
  }, []);

  const pasteField = (
    <Form.Item
      label="私钥内容"
      name="private_key"
      rules={
        rememberOn && !isEdit && source === "paste"
          ? [{ required: true, message: "请粘贴私钥" }]
          : undefined
      }
      tooltip={
        !rememberOn
          ? "仅用于本次检测，不会保存"
          : isEdit
            ? "留空表示沿用已保存的私钥"
            : "支持 OpenSSH / PEM 格式"
      }
    >
      <Input.TextArea
        rows={6}
        placeholder={
          !rememberOn
            ? "仅用于检测，不保存（连接时输入）"
            : isEdit
              ? "留空不修改"
              : "-----BEGIN OPENSSH PRIVATE KEY----- ..."
        }
      />
    </Form.Item>
  );

  return (
    <>
      <Form.Item label="私钥来源">
        <Radio.Group
          value={source}
          onChange={(e) => setSource(e.target.value as KeySource)}
        >
          <Radio.Button value="local" disabled={!loading && !keys.length}>
            本机私钥
          </Radio.Button>
          <Radio.Button value="paste">手动粘贴</Radio.Button>
        </Radio.Group>
      </Form.Item>
      {source === "local" ? (
        <>
          <Alert
            className="bastion-form-alert"
            type="info"
            showIcon
            message={
              loading
                ? "正在读取面板所在机器的 ~/.ssh 目录…"
                : hint ||
                  "从面板所在机器的 ~/.ssh 目录直接选用私钥（适合已做好免密的环境）。"
            }
          />
          <Form.Item
            label="本机私钥文件"
            name="local_key_name"
            rules={
              rememberOn && !isEdit
                ? [{ required: true, message: "请选择本机私钥文件" }]
                : undefined
            }
            tooltip="私钥会被加密托管到面板，接口不回传明文；编辑时留空表示不修改"
          >
            <Select
              allowClear
              showSearch
              loading={loading}
              placeholder={isEdit ? "留空不修改" : "选择 ~/.ssh 下的私钥"}
              optionFilterProp="label"
              options={keys.map((k) => ({
                value: k.name,
                label: `${k.name}${k.comment ? `（${k.comment}）` : ""}`,
                encrypted: k.encrypted,
              }))}
              optionRender={(option) => (
                <span>
                  {option.label}
                  {option.data?.encrypted ? (
                    <Tag color="orange" style={{ marginLeft: 6 }}>
                      带口令
                    </Tag>
                  ) : null}
                </span>
              )}
            />
          </Form.Item>
        </>
      ) : (
        pasteField
      )}
      <Form.Item
        label="私钥口令"
        name="passphrase"
        tooltip={
          !rememberOn
            ? "仅用于本次检测，不会保存"
            : "私钥未加密时留空；编辑时留空表示沿用原值"
        }
      >
        <Input.Password placeholder="可选，私钥加密口令" />
      </Form.Item>
    </>
  );
}
