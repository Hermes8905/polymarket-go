// 翻译自 packages/client/src/websockets/index.ts
//
// 裁剪说明：
//   - 仅保留 CLOB market/user 订阅管理器的公共接口与生命周期组件
//   - 移除 PerpsSessionManager / PerpsSubscriptionManager / RealtimeWebSocketManager /
//     RfqQuoterWebSocketManager / SportsWebSocketManager / WebSocketSession
//   - Go 零循环依赖约束下，ClobMarketWebSocketManager 与 ClobUserWebSocketManager 位于子包
//     github.com/Hermes8905/polymarket-go/client/websockets/clob
package websockets
