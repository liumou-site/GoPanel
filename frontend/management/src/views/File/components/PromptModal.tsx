/**
 * 通用输入弹窗：新建目录 / 新建文件 / 重命名 / 解压目标路径等单输入场景。
 *
 * 校验与提示文案由调用方通过 props 传入，本组件不感知业务语义。
 */
import { useEffect, useState } from "react";
import { Form, Input, Modal } from "antd";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  title: string; /** 弹窗标题（必填） */
  label: string; /** 输入框标签（必填） */
  placeholder?: string; /** 输入框占位符（可选） */
  initialValue?: string; /** 输入框初始值（可选） */
  /** 扩展名提示等辅助说明 */
  extra?: string;
  confirmLoading?: boolean; /** 确认按钮 loading 状态（可选） */
  /** 返回错误文案表示校验失败（不关闭弹窗）；返回 null 表示通过 */
  validator?: (value: string) => string | null;
  onSubmit: (value: string) => void; /** 提交回调（必填） */
  onClose: () => void; /** 关闭弹窗回调（必填） */
}

export default function PromptModal(props: Props) {
  const [value, setValue] = useState(props.initialValue ?? "");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (props.open) {
      setValue(props.initialValue ?? "");
      setError(null);
    }
  }, [props.open, props.initialValue]);

  const submit = () => {
    const trimmed = value.trim();
    const invalid = props.validator
      ? props.validator(trimmed)
      : trimmed
        ? null
        : "不能为空";
    if (invalid) {
      setError(invalid);
      return;
    }
    props.onSubmit(trimmed);
  };

  return (
    <Modal
      title={props.title}
      open={props.open}
      onCancel={props.onClose}
      onOk={submit}
      confirmLoading={props.confirmLoading}
      destroyOnHidden
      width={480}
    >
      <Form layout="vertical">
        <Form.Item
          label={props.label}
          validateStatus={error ? "error" : undefined}
          help={error}
          extra={props.extra}
        >
          <Input
            value={value}
            autoFocus
            placeholder={props.placeholder}
            onChange={(e) => {
              setValue(e.target.value);
              setError(null);
            }}
            onPressEnter={submit}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
