(* Library: types and function blocks shared by the programs *)
TYPE PumpState : (Stopped, Starting, Running, Failed); END_TYPE

FUNCTION_BLOCK Hysteresis
VAR_INPUT PV : REAL; HighSP : REAL; LowSP : REAL; END_VAR
VAR_OUTPUT Q : BOOL; END_VAR
IF PV >= HighSP THEN
  Q := TRUE;
ELSIF PV <= LowSP THEN
  Q := FALSE;
END_IF;
END_FUNCTION_BLOCK
