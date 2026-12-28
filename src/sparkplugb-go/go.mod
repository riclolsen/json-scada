module sparkplugb-go

go 1.26.0

replace github.com/riclolsen/json-scada/src/go-common => ../go-common

require (
	github.com/otfabric/go-sparkplugb v0.17.0
	github.com/riclolsen/json-scada/src/go-common v0.0.0-00010101000000-000000000000
	go.mongodb.org/mongo-driver/v2 v2.11.0
	google.golang.org/protobuf v1.36.12
	software.sslmate.com/src/go-pkcs12 v0.8.0
)

require (
	github.com/eclipse/paho.mqtt.golang v1.5.1 // indirect
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
