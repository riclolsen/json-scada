module ftp-sftp-go

go 1.26.0

replace github.com/riclolsen/json-scada/src/go-common => ../go-common

require (
	github.com/jlaffaye/ftp v0.2.4
	github.com/pkg/sftp v1.13.13
	github.com/riclolsen/json-scada/src/go-common v0.0.0-00010101000000-000000000000
	go.mongodb.org/mongo-driver/v2 v2.11.0
	golang.org/x/crypto v0.62.0
)

require (
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
