PROGRAM Interlocks
(* The pump may only be asked to run while no emergency stop is active *)
VAR_EXTERNAL
  PumpDemand : BOOL;
  EmergencyStop : BOOL;
  PumpPermissive : BOOL;
END_VAR
LD
  RUNG permissive (* demand and no ESD *)
    PumpDemand /EmergencyStop ( PumpPermissive )
END_LD
END_PROGRAM
