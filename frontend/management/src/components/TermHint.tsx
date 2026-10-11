/**
 * 术语说明条
 *
 * 用在「同名不同义」「两个页签容易混」的场景：内容顶部给一句话说清
 * 「这是什么、用来干什么、和旁边的有什么区别」，避免用户靠猜。
 *
 * 结构：summary 一句话主旨 + terms 逐条术语释义 + distinction 区隔说明。
 * 视觉上浅底小字、不抢主体内容注意力。
 */
import type { ReactNode } from "react";
import { Typography } from "antd";

/** 一条术语：名称 + 一句话释义（名词在前，解释在后） */
export interface TermHintTerm {
  /** 术语名称（必填），如「公钥」「authorized_keys」 */
  name: string;
  /** 术语释义（必填），一句话说清它是什么、有什么用 */
  desc: ReactNode;
}

interface TermHintProps {
  /** 页签主题一句话说明（必填） */
  summary: ReactNode;
  /** 术语释义列表（可选，逐条解释本页涉及的关键词） */
  terms?: TermHintTerm[];
  /** 与相邻页签的区隔说明（可选，仅写「有什么不同」） */
  distinction?: ReactNode;
}

export default function TermHint({
  summary,
  terms,
  distinction,
}: TermHintProps) {
  return (
    <div className="gpt-term-hint">
      <Typography.Paragraph
        type="secondary"
        style={{
          marginBottom: terms?.length || distinction ? 6 : 0,
          fontSize: 13,
        }}
      >
        {summary}
      </Typography.Paragraph>
      {terms && terms.length > 0 && (
        <ul className="gpt-term-hint-list">
          {terms.map((t) => (
            <li key={t.name}>
              <Typography.Text strong style={{ fontSize: 13 }}>
                {t.name}
              </Typography.Text>
              <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                {" — "}
                {t.desc}
              </Typography.Text>
            </li>
          ))}
        </ul>
      )}
      {distinction && (
        <Typography.Paragraph
          type="secondary"
          className="gpt-term-hint-distinction"
        >
          {distinction}
        </Typography.Paragraph>
      )}
    </div>
  );
}
