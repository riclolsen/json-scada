module mqtt-go

go 1.26.0

replace github.com/riclolsen/json-scada/src/go-common => ../go-common

// the same fork as OPC-UA-Client-Go
replace github.com/gopcua/opcua => github.com/riclolsen/opcua v0.0.0-20261225010601-d47c56548ba3

require (
	github.com/dop251/goja v0.0.0-20261227223636-5aa26726fbbb
	github.com/eclipse/paho.mqtt.golang v1.5.1
	github.com/gopcua/opcua v0.9.5
	github.com/mochi-mqtt/server/v2 v2.7.9
	github.com/ohler55/ojg v1.28.10
	github.com/riclolsen/json-scada/src/go-common v0.0.0-20261227004112-c022b2039b46
	go.mongodb.org/mongo-driver/v2 v2.11.0
	software.sslmate.com/src/go-pkcs12 v0.8.0
)

require (
	github.com/dlclark/regexp2/v2 v2.11.0 // indirect
	github.com/go-sourcemap/sourcemap v2.1.3+incompatible // indirect
	github.com/google/pprof v0.0.0-20230207041349-798e818bf904 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/rs/xid v1.4.0 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
