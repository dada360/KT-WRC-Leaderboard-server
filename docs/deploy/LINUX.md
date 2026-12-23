# WRC11 离线服务端 · Linux 部署

静态编译（CGO_ENABLED=0），不依赖 glibc。默认 HTTPS `:28067`。

仓库内对应文件：

```
dist/wrclushu-linux-amd64   Linux amd64 静态二进制（CGO_ENABLED=0）
deploy/linux/start.sh       启动脚本（ADDR/DATA_DIR/LOG_DIR 环境变量）
deploy/linux/wrclushu.service  systemd 单元（User=wrc11，工作目录 /opt/wrclushu）
deploy/linux/ip_whitelist.txt  首次启动导入的白名单
```

## 编译与安装

```bash
# 本地编译（仓库根目录）
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/wrclushu-linux-amd64 ./cmd/wrclushu
```

上传到服务器后安装：

```bash
sudo useradd --system --home /opt/wrclushu --shell /usr/sbin/nologin wrc11
sudo mkdir -p /opt/wrclushu
sudo install -m 0755 -o wrc11 -g wrc11 wrclushu-linux-amd64 /opt/wrclushu/wrclushu
sudo install -m 0755 -o wrc11 -g wrc11 deploy/linux/start.sh /opt/wrclushu/start.sh
sudo install -m 0644 deploy/linux/wrclushu.service /etc/systemd/system/wrclushu.service
sudo cp deploy/linux/ip_whitelist.txt /opt/wrclushu/ip_whitelist.txt
sudo chown -R wrc11:wrc11 /opt/wrclushu
sudo systemctl daemon-reload
sudo systemctl enable --now wrclushu
```

## 目录与数据

`WorkingDirectory=/opt/wrclushu`，所有数据在 `/opt/wrclushu/data`：

- `data/wrc.db`：SQLite（WAL）
- `data/logs/server.log`：日志
- `data/local.crt|key`：自签证书（首次启动生成）
- `data/liveries/`、`data/stickers/`、`data/ghosts/`：上传文件与回放

> 涂装/贴纸的上传路径目前硬编码为相对 `data/`，所以**必须**保持 `WorkingDirectory=/opt/wrclushu`，
> 否则文件会落到别处（见 `docs/review/CODE_REVIEW.md` 问题 13）。

## 管理面板

`https://<服务器IP>:28067/admin/login`（进入后可访问 `/admin/rotation`、`/admin/daily-challenges`、
`/admin/ip-whitelist`、`/admin/liveries`）。

后台使用**管理密码登录 + 内存 token 鉴权**，不再限制来源 IP：

- 密码哈希保存在 `/opt/wrclushu/admin-password-hash.txt`（bcrypt，`root:root 0600`），
  systemd 通过 `LoadCredential=admin-password-hash.txt:/opt/wrclushu/admin-password-hash.txt` 注入，
  `start.sh` 读取后导出 `ADMIN_PASSWORD_HASH`
- 若临时直跑二进制，可直接设置 `ADMIN_PASSWORD_HASH='$2b$...'`（或明文 `ADMIN_PASSWORD=...`）
- 登录后 token 有效期 3 天；只存在内存中，服务重启后需要重新登录
- 浏览器自动使用 `HttpOnly; Secure; SameSite=Strict` Cookie；接口可用 `Authorization: Bearer <token>`
- 连续输错 5 次密码锁定 15 分钟；退出登录立即失效

## 日赛轮换

每天本地 0 点（需 `timedatectl set-timezone Asia/Shanghai`）自动换图，
参数和「立即换一张」都在 `/admin/rotation`。

## 防火墙

```bash
sudo ufw allow 28067/tcp     # 如启用 ufw
```

云厂商安全组同样需要放行 TCP 28067。
