/**
 * 页面级错误边界 — 捕获渲染期异常与路由组件动态加载失败
 *
 * 背景：lazy 页面渲染抛错（或部署后旧 index.html 引用已不存在的 chunk）
 * 会导致整页空白、仅控制台有零散报错。本组件统一兜底：
 *  - 控制台输出完整错误（错误对象、堆栈、React 组件栈），便于复制排查；
 *  - 页面内渲染 antd Result 错误态 + 错误摘要，不再是"无声白屏"。
 * 按路由粒度包裹（router/index.tsx 的 lazyEl），单个页面崩溃不影响布局与导航。
 */
import { Component, type ErrorInfo, type ReactNode } from "react";
import { Button, Result } from "antd";

interface Props {
  /** 子元素（路由页面） */
  children: ReactNode;
}

interface State {
  /** 捕获到的错误（为 null 表示无异常） */
  error: Error | null;
}

export default class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    // 完整排查信息：错误对象 + 堆栈 + React 组件栈（哪个页面/组件抛的）
    console.error("[GoPanel] 页面渲染异常", error, {
      message: error.message,
      stack: error.stack,
      componentStack: info.componentStack,
    });
  }

  render() {
    const { error } = this.state;
    if (!error) return this.props.children;
    return (
      <Result
        status="error"
        title="页面加载失败"
        subTitle={
          <>
            {error.message || "页面渲染发生异常"}
            <br />
            <span style={{ fontSize: 12, color: "var(--text-2)" }}>
              详细错误已在浏览器控制台输出（F12 → Console），可复制反馈
            </span>
          </>
        }
        extra={[
          <Button
            key="reload"
            type="primary"
            onClick={() => window.location.reload()}
          >
            刷新页面
          </Button>,
          <Button key="reset" onClick={() => this.setState({ error: null })}>
            重试渲染
          </Button>,
        ]}
      />
    );
  }
}
