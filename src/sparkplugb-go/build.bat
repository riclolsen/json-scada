set JSPATH=\json-scada
set SRCPATH=%JSPATH%\src
set BINPATH=%JSPATH%\bin

go mod tidy
go build -ldflags="-s -w" -o %BINPATH%\sparkplugb-client.exe .\cmd\sparkplugbclient
