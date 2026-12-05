# 卡密订阅后端

这是一个独立于 alist 主程序的轻量订阅服务，负责 TVBox 前端的卡密收费订阅。alist 只作为网盘存储和直链层，不参与这里的业务逻辑。

## 功能

- 套餐管理（价格、时长、可绑设备数、可见站点分组）
- 卡密批量生成、激活、续费
- 设备绑定与封禁
- 订阅凭证（token）签发与吊销
- TVBox 订阅下发（`/sub`），按套餐过滤可见站点
- 站点配置托管（`/sites/{id}`）
- 管理 API 和 Web 后台（账号密码登录，登录后 Bearer token 鉴权）

## 运行

### Docker（推荐）

```powershell
cd subscription
# 先编辑 docker-compose.yml，把 SUB_ADMIN_USER / SUB_ADMIN_PASSWORD 改成自己的账号密码
docker compose up -d --build
```

服务默认映射到本机 `18080` 端口，数据库文件保存在 `./data/subscription.db`。管理后台地址为 `http://本机地址:18080/admin`。查看日志用 `docker compose logs -f`。

### 本地编译运行

```powershell
cd subscription
go mod tidy
go build -o subscription.exe .
.\subscription.exe -addr 127.0.0.1:18080 -db subscription.db -admin-user admin -admin-password 你的密码
```

参数：

- `-addr` 监听地址，默认 `:8080`
- `-db` SQLite 数据库文件路径，默认 `subscription.db`
- `-admin-user` 管理员账号，默认 `admin`，也可用环境变量 `SUB_ADMIN_USER`
- `-admin-password` 管理员密码，也可用环境变量 `SUB_ADMIN_PASSWORD`
- `-seed-demo` 首次运行时写入演示套餐和站点，默认开启

生产环境务必设置自己的账号密码，并把服务放在 HTTPS 反代后面。

如果订阅后端和 alist 都走 Docker，可以在同一个 compose 文件里加入 alist 官方镜像（`xhofe/alist`），两者通过同一个网络互通，站点 jar 和 json 也能直接托管在 alist 里。

## API

### 公开接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/activate` | 卡密激活，body：`{"code":"...","device_id":"..."}`，返回 token 和到期时间 |
| GET | `/api/v1/info?token=...` | 查询 token 对应的订阅信息 |
| POST | `/api/v1/admin/login` | 后台登录，body：`{"username":"...","password":"..."}`，返回登录 token |
| GET | `/sub?token=...` | 返回 TVBox 单仓订阅 JSON，按套餐过滤站点 |
| GET | `/sites/{id}` | 返回站点配置 JSON |

### 管理接口

先调用登录接口拿到登录 token，之后所有管理接口请求头带 `Authorization: Bearer 登录token`。Web 后台 `/admin` 已内置登录页。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/admin/plans` | 套餐列表 |
| POST | `/admin/plans` | 创建/更新套餐 |
| POST | `/admin/codes` | 批量生成卡密，body：`{"plan_id":"vip_month","count":100,"batch_id":"批次","prefix":"VIP-"}` |
| GET | `/admin/codes?batch_id=...` | 查询卡密 |
| GET | `/admin/devices` | 设备列表 |
| POST | `/admin/devices/{id}/ban` | 封禁设备（吊销其 token） |
| POST | `/admin/devices/{id}/unban` | 解封设备 |
| GET | `/admin/sites` | 站点列表 |
| POST | `/admin/sites` | 创建/更新站点 |
| GET | `/admin/stats` | 统计（设备数、活跃订阅、卡密用量等） |

## 套餐与站点

套餐的 `site_groups` 是一个字符串数组，例如 `["basic","premium"]`。站点有一个 `group` 字段，下发订阅时只有 `group` 命中套餐分组、且处于启用状态的站点会被返回给用户。

站点 `config` 字段存放 TVBox 站点配置 JSON，例如：

```json
{
  "sites": [
    {
      "key": "mysite",
      "name": "我的站点",
      "type": 3,
      "api": "https://example.com/api.php/provide/vod/",
      "searchable": 1,
      "quickSearch": 1,
      "filterable": 1
    }
  ]
}
```

`/sub` 返回的是 TVBox 单仓格式，每个站点指向 `/sites/{id}`：

```json
{
  "urls": [
    { "name": "我的站点", "url": "https://你的域名/sites/mysite" }
  ]
}
```

用户在 TVBox 里填的订阅地址就是 `https://你的域名/sub?token=激活后拿到的token`。二开的 TVBox 通常把设备标识 `device_id` 取 Android ID，激活后把 token 存本地并自动拼接订阅地址。

## 卡密流程

1. 管理后台（或发卡网对接）调用 `/admin/codes` 批量生成卡密。
2. 用户在 TVBox 输入卡密，App 调用 `/api/v1/activate` 传 `code` 和 `device_id`。
3. 服务端校验卡密未用、套餐未下架、设备未封禁，按套餐时长在原有到期时间上续期。
4. 服务端吊销该设备旧 token，签发新 token。
5. App 用 token 调 `/sub` 拉取订阅站点。

一个卡密只能用一次，同一设备可连续激活多张卡密叠加时长。设备封禁后其 token 立即失效。

## 发卡网对接

如果使用独角数卡等发卡网，常见做法是让发卡网在支付成功后把卡密回传到你的接口，或直接由你定期生成一批卡密导入发卡网售卖。具体对接方式以你选的发卡网为准，本服务的卡密表已按批次（`batch_id`）设计，方便对账。

