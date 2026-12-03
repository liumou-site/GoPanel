export interface CertificateDomainRow {
  /** 云平台账号下的域名（zone），如 example.com */
  zone: string;
  /** 解析值：* 泛域名、@ 根域名，或 www / api 等主机记录 */
  record: string;
}

export interface CertificateFormData {
  /** 上行参数：证书备注名 */
  name: string;
  /** 上行参数：域名列表，可选 */
  domains?: string[];
  /** 表单中间态：域名 + 解析值行，提交时拼成 domains，不上传后端 */
  domain_rows?: CertificateDomainRow[];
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
