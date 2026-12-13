module modbus-go

go 1.26.0

replace github.com/riclolsen/json-scada/src/go-common => ../go-common

require (
	github.com/otfabric/go-modbus v1.33.0
	github.com/otfabric/go-serial v0.7.0
	github.com/otfabric/go-sunspec v0.0.0-20261123154126-961c323ad866
	github.com/riclolsen/json-scada/src/go-common v0.0.0-00010101000000-000000000000
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78
	go.mongodb.org/mongo-driver/v2 v2.11.0
)

require (
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/xdg-go/scram v1.4.0 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/otfabric/go-modbus => github.com/riclolsen/go-modbus v1.24.2-0.20261207153541-5c3e24705713

replace github.com/otfabric/go-sunspec => github.com/riclolsen/go-sunspec v0.0.0-20261123154126-961c323ad866
