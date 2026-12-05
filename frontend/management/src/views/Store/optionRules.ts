/**
 * 商店安装参数的校验规则：必填 / 正则 / 密码长度 / 密码字符集。
 *
 * 正则只在前端做即时提示；后端 ValidateStoreValues 会再校验一次。
 * 长度按字符计数（ASCII 密码与后端按字节计数一致）。
 */
import type { Rule } from "antd/es/form";
import type { StoreOption } from "@/types/store/options";
import {
  normalizeSecretCharset,
  SECRET_CHARSETS,
  secretCharsetPattern,
} from "@/utils/secret";

export function optionRules(opt: StoreOption): Rule[] {
  const rules: Rule[] = [
    { required: opt.required, message: `${opt.label}不能为空` },
  ];
  if (opt.pattern) {
    try {
      rules.push({
        pattern: new RegExp(opt.pattern),
        message: `${opt.label}格式不符合要求`,
      });
    } catch {
      // 模板正则写错时交给后端兜底，前端不因 RegExp 构造失败阻断安装
    }
  }
  if (
    opt.type !== "password" ||
    (opt.min_length == null && opt.max_length == null && !opt.charset)
  ) {
    return rules;
  }
  const minLength = opt.min_length ?? undefined;
  const maxLength = opt.max_length ?? undefined;
  const charset = normalizeSecretCharset(opt.charset ?? undefined);
  const charsetPattern = secretCharsetPattern(charset);
  rules.push({
    validator: async (_rule, value) => {
      const text = String(value ?? "");
      if (text === "") {
        return;
      }
      if (minLength !== undefined && text.length < minLength) {
        throw new Error(`${opt.label}长度不能少于 ${minLength} 位`);
      }
      if (maxLength !== undefined && text.length > maxLength) {
        throw new Error(`${opt.label}长度不能超过 ${maxLength} 位`);
      }
      if (opt.charset && !charsetPattern.test(text)) {
        throw new Error(
          `${opt.label}只能包含${SECRET_CHARSETS[charset].label}`,
        );
      }
    },
  });
  return rules;
}
