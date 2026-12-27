module alarm-analytics

go 1.26.0

require (
	github.com/jackc/pgx/v5 v5.14.0
	github.com/riclolsen/json-scada/src/go-common v0.0.0
	go.mongodb.org/mongo-driver/v2 v2.11.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/riclolsen/json-scada/src/go-common => ../go-common
