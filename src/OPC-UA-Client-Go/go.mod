module opcua-client

go 1.26.0

require (
	github.com/gopcua/opcua v0.9.4
	github.com/riclolsen/json-scada/src/go-common v0.0.0
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78
	go.mongodb.org/mongo-driver/v2 v2.11.0
	software.sslmate.com/src/go-pkcs12 v0.8.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/xdg-go/scram v1.4.0 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/riclolsen/json-scada/src/go-common => ../go-common

// deviation D36: the riclolsen fork adds security event reporting.
replace github.com/gopcua/opcua => github.com/riclolsen/opcua v0.0.0-20261208113246-81806f8123be
