PROGRAM Main
(* Level control: demand the pump between StartLevel and StopLevel *)
VAR_EXTERNAL
  TankLevel : REAL;
  TankLevel_Bad : BOOL;
  StartLevel : REAL;
  StopLevel : REAL;
  AutoMode : BOOL;
  PumpDemand : BOOL;
  LevelAlarm : BOOL;
END_VAR
VAR
  hyst : Hysteresis;
END_VAR
hyst(PV := TankLevel, HighSP := StartLevel, LowSP := StopLevel);
PumpDemand := AutoMode AND hyst.Q AND NOT TankLevel_Bad;
LevelAlarm := TankLevel_Bad OR TankLevel > StartLevel + 20.0;
END_PROGRAM
