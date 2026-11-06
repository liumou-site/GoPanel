/**
 * 时区下拉模糊搜索（供 SystemTab 使用）
 *
 * - 归一化关键字（忽略大小写与下划线），子序列 + 子串 + 前缀三级权重排序；
 * - 候选项附带 GMT 偏移展示（如 GMT+08:00），带模块级缓存避免重复解析。
 */
import { useMemo } from "react";
import { Typography } from "antd";

/** 下拉最多展示的候选条数（全量时区约数百条，过多渲染卡顿） */
const TIMEZONE_OPTIONS_LIMIT = 50;

/** 归一化时区关键字（忽略大小写与下划线，如 "shang hai" 也能命中） */
const normTZ = (s: string) => s.toLowerCase().replace(/_/g, "");

/** 子序列匹配：关键字字符按序出现于时区名中（如 "shz" 命中 Asia/Shanghai） */
const fuzzyTZ = (tz: string, kw: string) => {
  let i = 0;
  const name = normTZ(tz);
  for (let j = 0; j < name.length && i < kw.length; j++) {
    if (name[j] === kw[i]) i++;
  }
  return i === kw.length;
};

/** 匹配权重：前缀命中 < 任意子串命中 < 子序列命中，越小越靠前 */
const tzMatchRank = (tz: string, kw: string) => {
  const name = normTZ(tz);
  if (name.startsWith(kw)) return 0;
  if (name.includes(kw)) return 1;
  return 2;
};

const tzOffsetCache = new Map<string, string>();

/** 时区 GMT 偏移展示（如 GMT+08:00），解析失败返回空串 */
const tzOffsetLabel = (tz: string) => {
  const cached = tzOffsetCache.get(tz);
  if (cached !== undefined) return cached;
  let label = "";
  try {
    const parts = new Intl.DateTimeFormat("zh-CN", {
      timeZone: tz,
      timeZoneName: "shortOffset",
    }).formatToParts(new Date());
    label = parts.find((p) => p.type === "timeZoneName")?.value || "";
  } catch {
    label = "";
  }
  tzOffsetCache.set(tz, label);
  return label;
};

/** 构建时区下拉候选：模糊匹配 + 权重排序 + 截断，并附带 GMT 偏移标签 */
export function useTimezoneOptions(tzList: string[], tzSearch: string) {
  return useMemo(() => {
    const kw = normTZ(tzSearch.trim());
    let matched = kw ? tzList.filter((tz) => fuzzyTZ(tz, kw)) : tzList;
    if (kw) {
      matched = [...matched].sort((a, b) => {
        const rank = tzMatchRank(a, kw) - tzMatchRank(b, kw);
        return rank !== 0 ? rank : a.localeCompare(b);
      });
    }
    return matched.slice(0, TIMEZONE_OPTIONS_LIMIT).map((tz) => ({
      value: tz,
      label: (
        <span>
          <span className="ssh-mono">{tz}</span>
          <Typography.Text
            type="secondary"
            style={{ marginLeft: 8, fontSize: 12 }}
          >
            {tzOffsetLabel(tz)}
          </Typography.Text>
        </span>
      ),
    }));
  }, [tzList, tzSearch]);
}
