# Go implmenetation example for x402 server and client.


### Running the server
```
go run server/main.go
```
Documentation: [x402-server](https://github.com/gurufinresearch/x402/blob/main/go/SERVER.md)


### Running the client
```
go run client-cmd/main.go 
```
Documentation: [x402-client](https://github.com/gurufinresearch/x402/blob/main/go/CLIENT.md)

### Running the web example
```
go run client-web/main.go
```

The browser demo supports **MetaMask** (extension) and **WalletConnect** (mobile / other wallets). For WalletConnect, set `WALLETCONNECT_PROJECT_ID` in `client-web/.env` (create a project at [cloud.reown.com](https://cloud.reown.com)).

**Wauth Testnet (local)** uses `http://127.0.0.1:8545` by default — that works with MetaMask on the same machine as your node, but **not** with WalletConnect on a phone (mobile wallets require HTTPS RPC URLs and cannot reach your laptop's localhost). To use WalletConnect with Wauth, expose your node via a tunnel and set `WAUTH_EVM_RPC_URL=https://your-tunnel.example/...` in `client-web/.env`.
