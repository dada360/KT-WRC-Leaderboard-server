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

`https://<服务器IP>:28067/admin/rotation`、`/admin/daily-challenges`、`/admin/ip-whitelist`

默认**只允许 127.0.0.1 / ::1 访问**。确需远程直连时，在 systemd 单元里配置 `ADMIN_ALLOW`
（逗号分隔 IP/CIDR，语义同 WRC9 的 `-admin-allow`）：

```ini
Environment=ADMIN_ALLOW=144.255.99.26,10.0.0.0/8
```

改完 `systemctl daemon-reload && systemctl restart wrclushu`。只认 TCP 来源，伪造 `X-Forwarded-For` 无效；
面板无密码，放行公网 IP 请自行评估风险。

推荐仍用 SSH 隧道：

```bash
ssh -L 8443:127.0.0.1:28067 ubuntu@<服务器IP>
# 浏览器打开 https://127.0.0.1:8443/admin/rotation
```

## 日赛轮换

每天本地 0 点（需 `timedatectl set-timezone Asia/Shanghai`）自动换图，
参数和「立即换一张」都在 `/admin/rotation`。

## 防火墙

```bash
sudo ufw allow 28067/tcp     # 如启用 ufw
```

云厂商安全组同样需要放行 TCP 28067。
