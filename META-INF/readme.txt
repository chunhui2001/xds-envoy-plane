# 创建数据库
CREATE DATABASE xds_envoy_db default character set utf8 collate utf8_general_ci;

# 显示当前数据库
# SELECT DATABASE();

# 备份数据库
$ mysqldump -u root -p xds_envoy_db > mydb_backup.sql

# 恢复数据库
$ mysql -u root -p xds_envoy_docker < mydb_backup.sql


# 创建用户
CREATE USER 'keesh'@'localhost' IDENTIFIED WITH mysql_native_password BY 'Cc';
update user set host='%' where user='keesh';

# 给一个用户授权(所有权限)
grant all privileges on xds_envoy_db.* to 'keesh'@'%';

# 允许远程登录
mysql -u root -pCc -e "GRANT ALL PRIVILEGES ON xds_envoy_db.* TO keesh@'%' IDENTIFIED BY 'Cc'";

# 建表
CREATE TABLE `t_listeners` (
  `f_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id',
  `f_listener_name` varchar(64) NOT NULL default '' COMMENT 'f_listener_name',
  `f_listener_port` int unsigned NOT NULL default '0' COMMENT 'f_listener_port',
  `f_protocol` varchar(64) NOT NULL default '' COMMENT '协议',
  `f_route_name` varchar(64) NOT NULL default '' COMMENT 'f_route_name',
  `f_network_rbac_allow` varchar(4096) NOT NULL default '' COMMENT 'f_network_rbac_allow',
  `f_http_rbac_allow` varchar(4096) NOT NULL default '' COMMENT 'f_http_rbac_allow',
  `f_http_rbac_block_user_ip` varchar(4096) NOT NULL default '' COMMENT 'f_http_rbac_block_user_ip',
  `f_stream_idle_timeout` int unsigned NOT NULL default '300' COMMENT 'stream 空闲超时(秒), 0=默认 300',
  `f_idle_timeout` int unsigned NOT NULL default '300' COMMENT '连接空闲超时(秒), 0=默认 300',
  `f_max_concurrent_streams` int unsigned NOT NULL default '1000' COMMENT 'h2/gRPC 单连接最大并发流, 0=默认 1000',
  `f_per_connection_buffer_limit_bytes` int unsigned NOT NULL default '4194304' COMMENT '单连接缓冲区上限(字节), 0=默认 4MB',
  `f_description` varchar(300) NOT NULL default '' COMMENT '描述信息',
  `f_created_at` bigint unsigned NOT NULL default '0' COMMENT '创建时间',
  `f_last_updated_at` bigint unsigned NOT NULL default '0' COMMENT '最后更新时间',
  PRIMARY KEY (`f_id`),
  UNIQUE KEY `uniq_listener_name` (`f_tenant_id`, `f_listener_name`)
) ENGINE=InnoDB default CHARSET=utf8mb3 COMMENT='LDS';

CREATE TABLE `t_clusters` (
  `f_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id',
  `f_cluster_name` varchar(64) NOT NULL default '' COMMENT 'f_cluster_name',
  `f_service_name` varchar(64) NOT NULL default '' COMMENT 'f_service_name',
  `f_protocol` varchar(64) NOT NULL default '' COMMENT '协议',
  `f_discover_type` varchar(64) NOT NULL default '' COMMENT 'DNS or EDS',
  `f_host_write_literal` varchar(64) NOT NULL default '' COMMENT 'f_host_write_literal',
  `f_health_check_uri` varchar(64) NOT NULL default '' COMMENT '健康检查路径',
  `f_health_check_enable` TINYINT(1) NOT NULL default '0' COMMENT '是否启用健康检查',
  `f_http_auth_uname` varchar(64) NOT NULL default '' COMMENT 'f_http_auth_uname',
  `f_http_auth_passd` varchar(64) NOT NULL default '' COMMENT 'f_http_auth_passd',
  `f_description` varchar(300) NOT NULL default '' COMMENT '描述信息',
  `f_created_at` bigint unsigned NOT NULL default '0' COMMENT '创建时间',
  `f_last_updated_at` bigint unsigned NOT NULL default '0' COMMENT '最后更新时间',
  PRIMARY KEY (`f_id`),
  UNIQUE KEY `uniq_listener_name` (`f_tenant_id`, `f_cluster_name`)
) ENGINE=InnoDB default CHARSET=utf8mb3 COMMENT='CDS';

CREATE TABLE `t_endpoints` (
  `f_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id',
  `f_cluster_name` varchar(64) NOT NULL default '' COMMENT 'f_cluster_name',
  `f_socket_address` varchar(64) NOT NULL default '' COMMENT 'ip 地址或域名',
  `f_socket_port_value` int unsigned NOT NULL default '0' COMMENT '端口',
  `f_lb_role` varchar(64) NOT NULL default '' COMMENT 'lb_role 用于区别对内或对外',
  `f_weight` int unsigned NOT NULL default '0' COMMENT 'f_weight',
  `f_created_at` bigint unsigned NOT NULL default '0' COMMENT '创建时间',
  `f_last_updated_at` bigint unsigned NOT NULL default '0' COMMENT '最后更新时间',
  PRIMARY KEY (`f_id`),
  UNIQUE KEY `uniq_cl_address_port` (`f_tenant_id`, `f_cluster_name`, `f_socket_address`, `f_socket_port_value`)
) ENGINE=InnoDB default CHARSET=utf8mb3 COMMENT='EDS';

CREATE TABLE `t_routes` (
  `f_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id',
  `f_route_name` varchar(64) NOT NULL default '' COMMENT 'f_route_name',
  `f_cluster_name` varchar(64) NOT NULL default '' COMMENT 'f_cluster_name',
  `f_cluster_weight` int unsigned NOT NULL default '0' COMMENT '路由权重',
  `f_service_name` varchar(64) NOT NULL default '' COMMENT 'f_service_name',
  `f_protocol` varchar(64) NOT NULL default '' COMMENT '协议',
  `f_host_write_literal` varchar(64) NOT NULL default '' COMMENT '域名转发',
  `f_route_index` int NOT NULL default 0 COMMENT 'route 排序',
  `f_route_config` json NOT NULL COMMENT 'match, rewrite',
  `f_created_at` bigint unsigned NOT NULL default '0' COMMENT '创建时间',
  `f_last_updated_at` bigint unsigned NOT NULL default '0' COMMENT '最后更新时间',
  PRIMARY KEY (`f_id`),
  UNIQUE KEY `uniq_cluster_name` (`f_tenant_id`, `f_route_name`, `f_cluster_name`)
) ENGINE=InnoDB default CHARSET=utf8mb3 COMMENT='RDS';

CREATE TABLE `t_tls_files` (
  `f_id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',

  `f_tenant_id` varchar(64) NOT NULL default '' COMMENT '租户 ID',
  `f_listener_name` varchar(64) NOT NULL default '' COMMENT '关联 listener',
  `f_route_name` varchar(64) NOT NULL default '' COMMENT '关联 route',
  `f_domain_name` varchar(64) NOT NULL default '' COMMENT '证书覆盖域名(CA/client 无域名时填 __ca__<CN> 或 spiffe://...)',

  `f_classify_role` varchar(16) NOT NULL default '' COMMENT '证书角色: ca/server/client/unknown',
  `f_eku` varchar(256) NOT NULL default '' COMMENT '扩展密钥用途 EKU, 逗号分隔: serverAuth/clientAuth',
  `f_spiffe_ids` varchar(1024) NOT NULL default '' COMMENT 'SPIFFE 身份, 逗号分隔(client 证书)',

  `f_subject` varchar(512) NOT NULL default '' COMMENT '主体 Subject',
  `f_issuer` varchar(512) NOT NULL default '' COMMENT '颁发者 Issuer',
  `f_not_before` bigint unsigned NOT NULL default '0' COMMENT '有效期开始',
  `f_not_after` bigint unsigned NOT NULL default '0' COMMENT '有效期结束',
  `f_algorithm` varchar(64) NOT NULL default '' COMMENT '签名算法',
  `f_serial` varchar(128) NOT NULL default '' COMMENT '序列号 Serial',
  `f_sans` varchar(4096) NOT NULL default '' COMMENT '备用名 SAN, 逗号分隔(带类型前缀: DNS:/IP:/URI:)',

  `f_crt_filename` varchar(255) NOT NULL default '' COMMENT '上传时原始证书文件名, 便于回显',
  `f_key_filename` varchar(255) NOT NULL default '' COMMENT '上传时原始私钥文件名, 便于回显(CA 证书为空)',
  `f_ca_filename` varchar(255) NOT NULL default '' COMMENT '上传时原始 CA 证书文件名, 便于回显(叶子证书为空)',

  `f_crt_plain` mediumtext NOT NULL COMMENT '叶子证书(server/client)PEM 内容; CA 行留空, 内容存 f_ca_plain',
  `f_key_plain` mediumtext NOT NULL COMMENT '私钥 PEM 内容(CA 证书为空)',
  `f_ca_plain` mediumtext NOT NULL COMMENT 'mTLS 信任的 CA 证书 PEM 内容; CA 行存自身 PEM, 叶子行存信任根',

  `f_created_at` bigint unsigned NOT NULL default '0' COMMENT '创建时间',
  `f_last_updated_at` bigint unsigned NOT NULL default '0' COMMENT '最后更新时间',

  PRIMARY KEY (`f_id`),
  UNIQUE KEY `uniq_tls_domain` (`f_tenant_id`, `f_listener_name`, `f_route_name`, `f_domain_name`)
) ENGINE=InnoDB default CHARSET=utf8mb3 COMMENT='TLS 证书';


alter table t_endpoints
add column `f_lb_role` varchar(64) NOT NULL default '' COMMENT 'lb_role 用于区别对内或对外' after `f_socket_port_value`;

alter table t_listeners
add column `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id' after `f_id`;

alter table t_listeners
add column `f_protocol` varchar(64) NOT NULL default '' COMMENT 'f_protocol' after `f_listener_port`;

alter table t_listeners
add column `f_network_rbac_allow` varchar(4096) NOT NULL default '' COMMENT 'ip直连' after `f_route_name`;

alter table t_listeners
add column `f_http_rbac_allow` varchar(4096) NOT NULL default '' COMMENT 'ip直连' after `f_network_rbac_allow`;

alter table t_listeners
add column `f_http_rbac_block_user_ip` varchar(4096) NOT NULL default '' COMMENT 'f_http_rbac_block_user_ip' after `f_http_rbac_allow`;

alter table t_clusters
add column `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id' after `f_id`;

alter table t_clusters
add column `f_http_auth_uname` varchar(64) NOT NULL default '' COMMENT 'f_http_auth_uname' after `f_health_check_enable`,
add column `f_http_auth_passd` varchar(64) NOT NULL default '' COMMENT 'f_http_auth_passd' after `f_http_auth_uname`;

alter table t_endpoints
add column `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id' after `f_id`;

alter table t_routes
add column `f_tenant_id` varchar(64) NOT NULL default '' COMMENT 'f_tenant_id' after `f_id`;

alter table t_routes
add column `f_cluster_weight` int unsigned NOT NULL default '0' COMMENT '路由权重' after `f_cluster_name`;


alter table t_routes
add column `f_route_index` int NOT NULL default 0 COMMENT 'route 排序' after `f_host_write_literal`;

alter table t_listeners
add column `f_domain_names` varchar(4096) NOT NULL default '' COMMENT '域名' after `f_route_name`;

alter table t_listeners
add column `f_stream_idle_timeout` int unsigned NOT NULL default '300' COMMENT 'stream 空闲超时(秒), 0=使用代码默认值 300' after `f_http_rbac_block_user_ip`,
add column `f_idle_timeout` int unsigned NOT NULL default '300' COMMENT '连接空闲超时(秒), 0=使用代码默认值 300' after `f_stream_idle_timeout`,
add column `f_max_concurrent_streams` int unsigned NOT NULL default '1000' COMMENT 'h2/gRPC 单连接最大并发流, 0=使用代码默认值 1000' after `f_idle_timeout`,
add column `f_per_connection_buffer_limit_bytes` int unsigned NOT NULL default '4194304' COMMENT '单连接缓冲区上限(字节), 0=使用代码默认值 4MB' after `f_max_concurrent_streams`;
