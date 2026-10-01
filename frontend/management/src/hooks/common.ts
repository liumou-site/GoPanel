import { useCallback, useState } from "react";
import { message } from "antd";
import { reportError } from "@/utils/error";

interface UseAsyncActionOptions {
  successMsg?: string; /** 操作成功后显示的提示文案（可选，为空则不提示） */
}

export function useAsyncAction<TArgs extends unknown[], TResult>(
  fn: (...args: TArgs) => Promise<TResult>,
  options: UseAsyncActionOptions = {},
) {
  const [loading, setLoading] = useState(false);

  const run = useCallback(
    async (...args: TArgs): Promise<TResult | null> => {
      setLoading(true);
      try {
        const result = await fn(...args);
        if (options.successMsg) message.success(options.successMsg);
        return result;
      } catch (err) {
        // 文案取自后端/原始错误，控制台输出完整详情
        message.error(reportError(err));
        return null;
      } finally {
        setLoading(false);
      }
    },
    [fn, options.successMsg],
  );

  return { loading, run };
}
