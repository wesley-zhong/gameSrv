# GameSrv

A distributed online game server framework written in Go. It consists of 4 types of server: **Gateway**, **Game**, **Router** and **Login**. TCP networking is powered by [gnet](https://github.com/panjf2000/gnet), service discovery by [etcd](https://etcd.io/), storage by MongoDB + Redis.

## Architecture

```
client <--tcp--> gateway <--inner tcp--> game / router / login
                                       |
                                     etcd (service discovery)
```

- **gateway**: holds client connections, forwards messages to game/router.
- **game**: per-player logic (modules, quests, activities, battle), serialized per player id.
- **router**: routes inner messages between servers.
- **login**: account authentication.

All servers share `pkg/` (network, discover, orm, scene, actors, timer, gopool, ...).

## Layout

```
game/        game server: cmd, controller, player, modules, quest, active, battle, network
gateway/     gateway server
router/      router server
login/       login server
pkg/         shared foundation packages (tcp, client, discover, orm, gopool, timer, scene, ...)
proto/       protobuf definitions (InnerProtoCode / MsgId / messages)
protoGen/    generated protobuf code (do not edit)
cnfGen/      generated config-table code (do not edit)
conf-data/   excel config source + export tools
game-data-gen/ exported json config data loaded at runtime
build/       Makefile + Dockerfiles for building/deploying all servers
```

## Build

Requirements: Go 1.26+, protoc 5.27+ (only when proto changes).

```bash
go build ./...
```

Build all binaries with Makefile (Linux):

```bash
cd build
make build      # outputs to build/{game,gateway,router,login,client}/
```

Regenerate protobuf after editing `proto/*.proto`:

```bash
cd proto
./gen.sh        # protoc --go_out=.. ./*.proto
```

## Run

Each server reads `configs/config.yml` in its working directory (see `game/configs/config.yml` for all options):

| key | description |
|---|---|
| `port` | tcp listen port |
| `service.name` | service name registered to etcd |
| `mongo.*` | MongoDB address/credentials |
| `redis.*` | Redis address/password |
| `discover.url` / `discover.watchServ` | etcd endpoints / service prefixes to watch |
| `executor.net.*` / `executor.db.*` | worker pool sizes |
| `inner.token` | shared secret for inner-server handshake auth (must match across servers) |
| `pprof.addr` | pprof listen address, defaults to `localhost:6060` |
| `http.port` | inner HTTP RPC port |

Start dependencies (etcd/mongo/redis) first, then:

```bash
cd build/game && ./game
cd build/router && ./router
cd build/gateway && ./gateway
cd build/login && ./login
```

The game server shuts down gracefully on SIGINT/SIGTERM: it stops accepting connections, flushes all online players' dirty data to MongoDB, and deregisters from etcd.

## Write a message handler

Register handlers in `game/controller/controller.go` via `init()`:

```go
// handler keyed by connection (handshake / heartbeat)
tcp.RegisterMethod(int16(protoGen.InnerProtoCode_INNER_SERVER_HAND_SHAKE_REQ),
    &protoGen.InnerServerHandShakeReq{}, handShakeReq)

// handler keyed by player id: same player always runs on the same worker goroutine
tcp.RegisterCallPlayerMethod(int32(protoGen.MsgId_PLAYER_ACTIVITY_RECEIVE_AWARD_PUSH),
    &protoGen.PlayerActivityReceiveAwardPush{}, activityReceiveAwardHandler)
```

Implement the handler:

```go
func activityReceiveAwardHandler(pid int64, req proto.Message) {
    receiveAwardPush := req.(*protoGen.PlayerActivityReceiveAwardPush)
    gp := player.RoleOnlineMgr.GetPlayerById(pid)
    if gp == nil {
        log.Errorf("player not found, pid = %d", pid)
        return
    }
    active.PlayerActivityServiceInstance.ActivityReceiveAward(gp, receiveAwardPush)
}
```

Send a message to the client through the gateway:

```go
gp.SendMsg(protoGen.MsgId_PLAYER_ACTIVITY_RECEIVE_AWARD_NTF, ntf)
```

## Concurrency model

- Each network message is hashed by **player id** onto a fixed worker in `executor.AsyncNetMsgExecutor` (config: `executor.net.workCount`).
- Dirty-data saves, activity timers and events are posted onto the **same worker** via `IGamePlayer.PostToPlayer`, so all logic for one player is single-threaded.
- Handlers are wrapped with `recover`; a panic in one task never kills the worker.

## Player data modules

Player persistent state is split into modules (`game/modules/`). Each module embeds `GameModule[DO]`:

```go
type ItemModule struct {
    GameModule[ItemDO]
}

func (m *ItemModule) ModuleId() modules.ModuleTypeId { return modules.ITEM_MODULE }
func (m *ItemModule) OnDataLoaded() error            { return nil }
func (m *ItemModule) OnLogin() { /* init DataDO if nil, then MarkDirty() */ }
```

Modules are registered in `player.NewGamePlayer`. Call `MarkDirty()` after mutating `DataDO`; the framework saves dirty modules 180s later, on disconnect, and on shutdown.

## Quality checks

```bash
go build ./...
go vet ./...
go test ./game/... ./pkg/...
golangci-lint run --config .golangci.yml ./game/... ./pkg/...
```

CI (`.github/workflows/ci.yml`) runs build + vet + test + golangci-lint on every push/PR.

## Deploy

Docker images are built from `build/`:

```bash
cd build
make docker_build
make docker_run
```
