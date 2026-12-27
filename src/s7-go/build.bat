set JSPATH=\json-scada
set SRCPATH=%JSPATH%\src
set BINPATH=%JSPATH%\bin

go mod tidy
go build -ldflags="-s -w" -o %BINPATH%\s7-client.exe .\cmd\s7client
