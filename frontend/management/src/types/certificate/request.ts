export interface CertificateFormData {
  /** 上行参数：证书备注名 */
  name: string;
  /** 上行参数：域名列表，可选 */
  domains?: string[];
  /** 上行参数：密钥类型（如 RSA/EC），可选 */
  key_type?: string;
  /** 上行参数：是否自动续期，可选 */
  auto_renew?: string;
  /** 上行参数：有效期（年），可选 */
  expire_years?: number;
  /** 上行参数：备注，可选 */
  remark?: string;
  /** 上行参数：签发 CA 标识（云平台/私有 CA），可选 */
  ca?: string;
  /** 上行参数：自定义 ACME CA 目录地址，可选 */
  ca_endpoint?: string;
  /** 上行参数：DNS-01 验证所用云 DNS 账号UUID，可选 */
  dns_account_uuid?: string;
  /** 上行参数：ACME 账号邮箱，可选 */
  acme_email?: string;
}

export interface CertificateImportFormData {
  /** 上行参数：证书备注名（唯一） */
  name: string;
  /** 上行参数：证书 PEM（可含中间证书链） */
  cert_pem: string;
  /** 上行参数：私钥 PEM（PKCS8 / PKCS1 / EC 明文） */
  key_pem: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}
