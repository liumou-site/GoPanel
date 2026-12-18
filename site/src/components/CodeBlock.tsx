import { useEffect, useRef, useState } from 'react';
import { Icon } from './Icons';
import { copyText } from '@/utils/copy';

interface CodeBlockProps {
  title: string;
  code: string;
  dots?: boolean;
  compact?: boolean;
}

/** 带复制按钮的代码块：整行注释自动弱化显示 */
export function CodeBlock({ title, code, dots = true, compact = false }: CodeBlockProps) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onCopy = async () => {
    const ok = await copyText(code);
    if (!ok) return;
    setCopied(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 2000);
  };

  const lines = code.split('\n');

  return (
    <div className="code-block">
      <div className="code-block-head">
        {dots && (
          <span className="dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
        )}
        <span>{title}</span>
        <button className={`copy-btn ${copied ? 'copied' : ''}`} onClick={onCopy} aria-label="复制代码">
          <Icon name={copied ? 'check' : 'copy'} size={13} />
          {copied ? '已复制' : '复制'}
        </button>
      </div>
      <pre className={`code-body ${compact ? 'is-compact' : ''}`}>
        <code>
          {lines.map((line, i) => {
            const trimmed = line.trimStart();
            const cls = trimmed.startsWith('#') || trimmed.startsWith('//') ? 'cm' : undefined;
            return (
              <span key={i} className={cls}>
                {line}
                {'\n'}
              </span>
            );
          })}
        </code>
      </pre>
    </div>
  );
}