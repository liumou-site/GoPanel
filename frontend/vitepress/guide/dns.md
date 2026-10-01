# DNS 与解析联动

## DNS 账号（云厂商凭据托管）

支持托管以下平台的 API 凭据：

- 阿里云 DNS
- DNSPod
- Cloudflare
- 华为云 DNS
- NameSilo

凭据使用 AES-GCM 加密落库，界面只显示脱敏预览，不回传明文。

### 签发渠道可指定

账号可绑定签发渠道：

| 渠道 | 说明 |
|------|------|
| ACME 标准协议 | 通用 ACME 目录地址 |
| 云厂商证书服务 | 使用云厂商自带的证书签发接口 |
| 自定义 ACME 网关 | 自建或第三方的 ACME 服务 |

绑定后，该账号可直接作为 SSL 证书 DNS-01 自动签发的验证凭据（见 [SSL 证书](/guide/certificate)）。

## 解析记录

- 记录编辑与跨域名模糊查询
- 联动 **dns-go**：面板内直接查看 / 修改 dns-go 管理的解析记录
- 反向代理配置域名时可直接从解析记录中选择，避免手输错域名

## 相关

- [SSL 证书](/guide/certificate)
- [网站与反向代理](/guide/website)
- [环境变量](/reference/env)（`GOPANEL_BASTION_KEY` 主密钥）
