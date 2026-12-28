@echo off
echo This script requires administative rights!
echo Please execute it as administrator.

if not "%1"=="am_admin" (powershell start -verb runas '%0' am_admin & exit /b)

rem Stop protocol services

REM STOP PROTOCOL CLIENTS
net stop JSON_SCADA_demo_simul
net stop JSON_SCADA_mongofw
net stop JSON_SCADA_mongowr
net stop JSON_SCADA_iec104client
net stop JSON_SCADA_iec101client
net stop JSON_SCADA_iec103client
net stop JSON_SCADA_dnp3client
net stop JSON_SCADA_opcuaclient
net stop JSON_SCADA_opcdaclient
net stop JSON_SCADA_iec61850client
net stop JSON_SCADA_iec61850server
rem net stop JSON_SCADA_i104m
rem net stop JSON_SCADA_plctags
net stop JSON_SCADA_iccpclient
net stop JSON_SCADA_mqttsparkplugclient
rem net stop JSON_SCADA_plc4xclient
net stop JSON_SCADA_plc4jclient
net stop JSON_SCADA_cim_ems
net stop JSON_SCADA_cim_ems_demo_field
net stop JSON_SCADA_telegraf_runtime
net stop JSON_SCADA_telegraf_listener
net stop JSON_SCADA_nodered_driver
net stop JSON_SCADA_nodered_runtime
net stop JSON_SCADA_n8nclient
net stop JSON_SCADA_unspublisher
net stop JSON_SCADA_alarm_analytics
net stop JSON_SCADA_bacnetclient
net stop JSON_SCADA_s7client
net stop JSON_SCADA_mqttclient
net stop JSON_SCADA_sparkplugbclient
net stop JSON_SCADA_ftpsftpclient
net stop JSON_SCADA_onvif
ping -n 2

REM STOP PROTOCOL SERVERS
net stop JSON_SCADA_iec104server
net stop JSON_SCADA_iec101server
net stop JSON_SCADA_dnp3server
net stop JSON_SCADA_opcuaserver
net stop JSON_SCADA_iccpserver
ping -n 2

