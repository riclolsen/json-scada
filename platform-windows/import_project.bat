@ECHO OFF
set JSPATH=c:\json-scada
set TMPPATH=%JSPATH%\tmp
set MONGOBIN=%JSPATH%\platform-windows\mongodb-runtime\bin
set JAVAPATH=%JSPATH%\platform-windows\jdk-runtime\bin
set TARPATH=%JSPATH%\platform-windows
set SVGPATH=%JSPATH%\svg
set "mongoConnectionString=mongodb://127.0.0.1/json_scada?tls=false&directConnection=true"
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

if [%1]==[] ( SET "INPUTFILE=" ) ELSE ( SET "INPUTFILE=%1" )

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
cd /d %TMPPATH%

if not [%INPUTFILE%]==[] (
    
    del %TMPPATH%\*.json /Q
    del %TMPPATH%\*.js /Q
    del %TMPPATH%\*.svg /Q
    del %TMPPATH%\*.conf /Q
    del %TMPPATH%\*.xml /Q
    del %TMPPATH%\*.ini /Q

     %JAVAPATH%\jar -xf %INPUTFILE% 
) 

for %%c in (roles users processInstances protocolDriverInstances protocolConnections realtimeData) do if not exist "%%c.json" exit /b 1
set FLAGS=--mode=upsert

%MONGOBIN%\mongosh --quiet --eval "db.realtimeData.deleteMany({})" "%mongoConnectionString%" || exit /b 1
%MONGOBIN%\mongosh --quiet --eval "db.processInstances.deleteMany({})" "%mongoConnectionString%" || exit /b 1
%MONGOBIN%\mongosh --quiet --eval "db.protocolConnections.deleteMany({})" "%mongoConnectionString%" || exit /b 1
%MONGOBIN%\mongosh --quiet --eval "db.protocolDriverInstances.deleteMany({})" "%mongoConnectionString%" || exit /b 1
%MONGOBIN%\mongosh --quiet --eval "db.users.deleteMany({})" "%mongoConnectionString%" || exit /b 1
%MONGOBIN%\mongosh --quiet --eval "db.roles.deleteMany({})" "%mongoConnectionString%" || exit /b 1

%MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection roles  %FLAGS% --file roles.json || exit /b 1
%MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection users %FLAGS% --file users.json || exit /b 1
rem running processes recreate records of these two collections: see reimport.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0reimport.ps1" -MongoImport "%MONGOBIN%\mongoimport.exe" -Uri "%mongoConnectionString%" -Database "%database%" -Collection processInstances -File processInstances.json -Keys "processName,processInstanceNumber" || exit /b 1
%MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection protocolDriverInstances %FLAGS% --file protocolDriverInstances.json || exit /b 1
%MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection protocolConnections %FLAGS% --file protocolConnections.json || exit /b 1
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0reimport.ps1" -MongoImport "%MONGOBIN%\mongoimport.exe" -Uri "%mongoConnectionString%" -Database "%database%" -Collection realtimeData -File realtimeData.json -Keys tag || exit /b 1
rem optional historical data
rem %MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection hist --file hist.json %FLAGS%
rem %MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection backfillData --file backfillData.json %FLAGS%
rem %MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection soeData --file soeData.json %FLAGS%
rem %MONGOBIN%\mongoimport.exe --uri "%mongoConnectionString%" --db %database% --collection userActions --file userActions.json %FLAGS%

if exist %TMPPATH%\*.svg copy %TMPPATH%\*.svg %SVGPATH%\*.svg /Y || exit /b 1
if exist %TMPPATH%\screen_list.js copy %TMPPATH%\screen_list.js %SVGPATH%\ /Y || exit /b 1
rem optional
rem copy %TMPPATH%\ %JSPATH%\conf\*.* 

cd /d %JSPATH%\platform-windows\
