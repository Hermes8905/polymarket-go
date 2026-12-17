# polymarket-go

Polymarket Go SDK：包含官方 TypeScript SDK 的逐文件 Go 翻译区，以及与翻译区严格隔离的扩展区与历史迁移区。

## 分区说明

仓库按目录前缀划分为相互隔离的区域，互不侵入：

1. **官方 TS SDK 翻译区（`types/`、`bindings/`、`client/`）**
   - 逐文件对应官方 Polymarket TypeScript SDK（`packages/types`、`packages/bindings`、`packages/client`），保留源文件路径注释与回归测试向量。
   - 不包含官方 TS SDK 之外的自造接口。
2. **扩展区（`extension/`）**
   - 存放官方 TS SDK 未覆盖、但下游策略所需的轻量补充接口（当前为 `extension/clob`，封装公开免鉴权的 `GET /sampling-markets` 与 `GET /markets/{condition_id}`）。
3. **历史迁移区（`migrated/`）**
   - 从 Arbitrager 迁出的纯 Go 链上与服务端组件（`ctf`、`relayer`），与翻译区和扩展区完全隔离，后续将按阶段逐步替换为官方 SDK 翻译版本或移除。

## 目录结构

```text
polymarket-go/
├── types/                  # 翻译区：基础类型、Hex/Address 校验与错误类型
├── bindings/               # 翻译区：协议、REST 与 WebSocket 数据结构绑定
│   ├── protocol/           # 协议 ID 定义
│   ├── clob/               # CLOB 账户、订单簿、下单/撤单、tick size 等绑定
│   ├── data/               # Data API v2 持仓、活动、通用枚举与分页信封绑定
│   ├── gamma/              # Gamma market/event/wallet 绑定
│   └── subscriptions/      # CLOB WebSocket market/user 订阅事件绑定
├── client/                 # 翻译区：PublicClient / SecureClient、鉴权、HMAC、签名、分页与 WS 装配
│   ├── websockets/         # WebSocket 生命周期、心跳、订阅注册表、句柄与管理器接口
│   │   └── clob/           # CLOB /ws/market 与 /ws/user 共享连接管理器与协议编解码
│   └── actions/            # Gamma/CLOB/Data/Account/Auth/Subscriptions 高层动作
│       └── orders/         # 限价/市价单构建、EIP-712 签名、提交、撤单与一致性回归向量
├── extension/
│   └── clob/               # 扩展区：公开免鉴权 CLOB 扩展（/sampling-markets、/markets/{condition_id}）
├── migrated/               # 历史迁移区：ctf、relayer
├── scripts/
│   └── check-zone-isolation.sh
├── .github/workflows/ci.yml
├── go.mod
└── go.sum
```

## 分区隔离规则

隔离规则由 [`scripts/check-zone-isolation.sh`](scripts/check-zone-isolation.sh) 通过 `go list -json ./...` 自动检查，任何违规均会导致非零退出：

| 分区 | 目录前缀 | 禁止依赖 | 允许的外部依赖（除标准库外） |
| --- | --- | --- | --- |
| 翻译区 | `types/**`、`bindings/**`、`client/**` | `extension/**`、`migrated/**`、`evm-go`、`arbitrager` | `github.com/ethereum/go-ethereum`、`github.com/shopspring/decimal`、`github.com/gorilla/websocket` |
| 扩展区 | `extension/**` | `types/**`、`bindings/**`、`client/**`、`migrated/**`、`arbitrager` | `github.com/Hermes8905/evm-go`、`github.com/ethereum/go-ethereum`、`github.com/shopspring/decimal` |
| 迁移区 | `migrated/**` | `types/**`、`bindings/**`、`client/**`、`extension/**`、`arbitrager` | `github.com/Hermes8905/evm-go`、`github.com/ethereum/go-ethereum`、`github.com/shopspring/decimal` |

所有包必须归属于上述已声明分区，禁止落入未声明的顶层目录。

## 标签与版本

仓库处于 `v0.x` 演进阶段，包路径或公开接口的破坏性变更会递增次版本号：

- `v0.1.0-alpha.1`：官方 TS SDK 翻译区基础版与一致性回归向量
- `v0.2.0-alpha.1`：迁入 `migrated/` 6 个纯 Go 组件包
- `v0.2.0-alpha.2`：`migrated/ctf` 同步 `setApprovalForAll` 与 collateral adapter redeem 更新
- `v0.3.0-alpha.1`：顶层目录扁平化（`ts/{types,bindings,client}` 提升为 `types/`、`bindings/`、`client/`），`migrated/clobext` 迁移至 `extension/clob`（破坏性路径变更）
- `v0.4.0-alpha.1`：删除过渡包 `migrated/gammaext`（破坏性变更；下游改用官方翻译的 `client/actions` `ListMarkets`/`ListEvents` 与 `bindings/gamma`）
- `v0.5.0-alpha.1`：按官方 TS SDK 翻译 Data API v2（新增 `bindings/data` 与 `client/actions` `ListPositions`/`ListActivity`），删除手写 `migrated/data`（破坏性变更）
- `v0.6.0-alpha.1`：按官方 TS SDK 翻译 CLOB WebSocket（新增 `bindings/subscriptions`、`client/websockets`、`client/websockets/clob`、`client/actions/subscriptions.go` 及 `client/clients.go` 管理器装配），删除手写 `migrated/ws`（破坏性变更）

## CI 验证

GitHub Actions 工作流 [`.github/workflows/ci.yml`](.github/workflows/ci.yml) 在每次 `push` 和 `pull_request` 时按 `go.mod` 指定的 Go 版本执行：

1. `go build ./...` — 全包编译检查
2. `go vet ./...` — 静态分析检查
3. `go test -race ./...` — 开启竞态检测运行全部单元测试
4. `bash scripts/check-zone-isolation.sh` — 校验分区隔离与第三方依赖白名单
