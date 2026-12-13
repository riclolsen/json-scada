module iec60870-5

go 1.26.4

require (
	github.com/riclolsen/go-iecp5 v0.5.1
	github.com/riclolsen/json-scada/src/go-common v0.0.0
	go.bug.st/serial v1.8.0
	go.mongodb.org/mongo-driver/v2 v2.11.0
	software.sslmate.com/src/go-pkcs12 v0.8.0
)

require (
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/xdg-go/scram v1.4.0 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/riclolsen/json-scada/src/go-common => ../go-common
