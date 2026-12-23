@ECHO OFF
set JSPATH=c:\json-scada
set TMPPATH=%JSPATH%\tmp
set MONGOBIN=%JSPATH%\platform-windows\mongodb-runtime\bin
set JAVAPATH=%JSPATH%\platform-windows\jdk-runtime\bin
set TARPATH=%JSPATH%\platform-windows
set SVGPATH=%JSPATH%\svg
set mongoConnectionString=mongodb://127.0.0.1/json_scada?tls=false&directConnection=true
set database=json_scada
set tlsCaPemFile=
set tlsClientPemFile=
set tlsClientKeyFile=
set tlsClientPfxFile=
set tlsClientKeyPassword=
set tlsAllowInvalidHostnames=true
set tlsAllowChainErrors=true
set tlsInsecure=false

cd /d %JSPATH%\platform-windows\

if [%1]==[] ( SET "OUTPUTFILE=jsproject.zip" ) ELSE ( SET "OUTPUTFILE=%1" )

for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json mongoConnectionString') do set "mongoConnectionString=%%~a"
for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json mongoDatabaseName') do set "database=%%~a"

rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsCaPemFile') do set "tlsCaPemFile=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsClientPemFile') do set "tlsClientPemFile=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsClientKeyFile') do set "tlsClientKeyFile=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsClientPfxFile') do set "tlsClientPfxFile=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsClientKeyPassword') do set "tlsClientKeyPassword=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsAllowInvalidHostnames') do set "tlsAllowInvalidHostnames=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsAllowChainErrors') do set "tlsAllowChainErrors=%%~a"
rem for /f "tokens=* delims=" %%a in ('jsonextractor.bat ..\conf\json-scada.json tlsInsecure') do set "tlsInsecure=%%~a"
rem set TLSFLAGS=--sslCAFile=%tlsCaPemFile% --sslPEMKeyFile=%tlsClientPemFile% --sslPEMKeyPassword=%tlsClientKeyPassword% --sslAllowInvalidHostnames=%tlsAllowInvalidHostnames% --sslAllowInvalidCertificates=%tlsAllowChainErrors%
rem echo "%TLSFLAGS%"

if not exist "%TMPPATH%" mkdir "%TMPPATH%"
del %TMPPATH%\*.* /Q
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection realtimeData --out %TMPPATH%\realtimeData.json || exit /b 1
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection processInstances --out %TMPPATH%\processInstances.json || exit /b 1
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection protocolDriverInstances --out %TMPPATH%\protocolDriverInstances.json || exit /b 1
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection protocolConnections --out %TMPPATH%\protocolConnections.json || exit /b 1
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection users --out %TMPPATH%\users.json || exit /b 1
%MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection roles --out %TMPPATH%\roles.json || exit /b 1
rem optional historical data
rem %MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection hist --out %TMPPATH%\hist.json
rem %MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection backfillData --out %TMPPATH%\backfillData.json
rem %MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection soeData --out %TMPPATH%\soeData.json
rem %MONGOBIN%\mongoexport.exe --uri "%mongoConnectionString%" --db %database% --collection userActions --out %TMPPATH%\userActions.json

if exist %SVGPATH%\*.svg copy %SVGPATH%\*.svg %TMPPATH%\ || exit /b 1
if exist %SVGPATH%\screen_list.js copy %SVGPATH%\screen_list.js %TMPPATH%\ || exit /b 1
rem optional
rem copy %JSPATH%\conf\*.* %TMPPATH%\

rem %TARPATH%\tar -a -c -f  %TMPPATH%\jsproject.zip -C %TMPPATH% *.json 
cd /d %TMPPATH%
%JAVAPATH%\jar -cfM %OUTPUTFILE% *.json || exit /b 1
if exist *.js %JAVAPATH%\jar -ufM %OUTPUTFILE% *.js || exit /b 1
if exist *.svg %JAVAPATH%\jar -ufM %OUTPUTFILE% *.svg || exit /b 1
cd /d %JSPATH%\platform-windows\
