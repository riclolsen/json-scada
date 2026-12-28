@echo off
echo This script requires administative rights!
echo Please execute it as administrator.
echo This script is to be called from a windows service (do not use call or start or powershell)

rem RESTART JSON-SCADA services
net stop JSON_SCADA_nginx
net stop JSON_SCADA_php
rem net stop JSON_SCADA_server_realtime_auth
net stop JSON_SCADA_alarm_beep
net stop JSON_SCADA_config_server_excel

net stop JSON_SCADA_demo_simul
net stop JSON_SCADA_mongofw
net stop JSON_SCADA_mongowr
net stop JSON_SCADA_iec104client
net stop JSON_SCADA_iec101client
net stop JSON_SCADA_dnp3client
net stop JSON_SCADA_opcuaclient
net stop JSON_SCADA_opcdaclient
net stop JSON_SCADA_iec61850client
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
net stop JSON_SCADA_iec104server
net stop JSON_SCADA_iec101server
net stop JSON_SCADA_opcuaserver
net stop JSON_SCADA_iccpserver
net stop JSON_SCADA_modbusclient
net stop JSON_SCADA_sunspecclient
net stop JSON_SCADA_bacnetclient
net stop JSON_SCADA_s7client
net stop JSON_SCADA_mqttclient
net stop JSON_SCADA_sparkplugbclient
net stop JSON_SCADA_ftpsftpclient
net stop JSON_SCADA_iec61131runtime
net stop JSON_SCADA_alarm_analytics
net stop JSON_SCADA_modbusserver

REM STOP OTHER PROCESSES
net stop JSON_SCADA_log_io_file
net stop JSON_SCADA_log_io_server
net stop JSON_SCADA_calculations 
net stop JSON_SCADA_cs_data_processor
net stop JSON_SCADA_cs_custom_processor
net stop JSON_SCADA_process_rtdata
net stop JSON_SCADA_process_hist 
net stop JSON_SCADA_mcp_server
REM STOP GRAFANA/METABASE AND DATABASE SERVERS
net stop JSON_SCADA_grafana
net stop JSON_SCADA_metabase
net stop JSON_SCADA_mongodb 
net stop JSON_SCADA_postgresql 


REM ADJUST HERE THE SERVICES YOU WANT TO START

net start JSON_SCADA_log_io_server
net start JSON_SCADA_postgresql 
net start JSON_SCADA_mongodb 

ping -n 4 127.0.0.1

net start JSON_SCADA_log_io_file
net start JSON_SCADA_cs_data_processor
net start JSON_SCADA_cs_custom_processor
net start JSON_SCADA_server_realtime_auth
net start JSON_SCADA_calculations 
net start JSON_SCADA_process_rtdata
net start JSON_SCADA_process_hist 
REM net start JSON_SCADA_config_server_excel
REM net start JSON_SCADA_alarm_beep
net start JSON_SCADA_grafana
net start JSON_SCADA_metabase

REM net start JSON_SCADA_demo_simul
REM net start JSON_SCADA_mongofw
REM net start JSON_SCADA_mongowr
net start JSON_SCADA_iec104client
rem net start JSON_SCADA_iec101client
rem net start JSON_SCADA_mqttsparkplugclient
rem net start JSON_SCADA_plc4xclient
net start JSON_SCADA_plc4jclient
rem net start JSON_SCADA_cim_ems
rem net start JSON_SCADA_cim_ems_demo_field
net start JSON_SCADA_telegraf_listener
net start JSON_SCADA_telegraf_runtime
REM net start JSON_SCADA_iec104server
REM net start JSON_SCADA_iec101server
rem net start JSON_SCADA_iccpclient
REM net start JSON_SCADA_iccpserver
REM net start JSON_SCADA_iec101client
REM net start JSON_SCADA_dnp3client
net start JSON_SCADA_opcuaclient
rem net start JSON_SCADA_opcdaclient
REM net start JSON_SCADA_iec61850client
REM net start JSON_SCADA_i104m
REM net start JSON_SCADA_plctags
net start JSON_SCADA_opcuaserver
REM net start JSON_SCADA_mcp_server
rem net start JSON_SCADA_modbusclient
rem net start JSON_SCADA_sunspecclient
rem net start JSON_SCADA_bacnetclient
rem net start JSON_SCADA_s7client
rem net start JSON_SCADA_mqttclient
rem net start JSON_SCADA_sparkplugbclient
rem net start JSON_SCADA_ftpsftpclient
rem net start JSON_SCADA_iec61131runtime
rem net start JSON_SCADA_alarm_analytics
rem net start JSON_SCADA_modbusserver

net start JSON_SCADA_php
net start JSON_SCADA_nginx
