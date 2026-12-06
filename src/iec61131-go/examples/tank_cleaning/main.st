(* Tank cleaning: a simulated tank that fills slowly and alarms when high,
   and a Clean method (PLCopen Execute/Done/Busy/Error handshake) that
   drains it for Clean_Seconds. Started by a command to <connection>.Clean;
   valueString {"Clean_Seconds": 20, "Clean_Rinse": true} sets both arguments. *)
PROGRAM Main
VAR_EXTERNAL
    Tank : TankT;
    HighLevel : BOOL;
    Cleanings : DINT;
    Clean_Execute : BOOL;
    Clean_Seconds : DINT;
    Clean_Rinse : BOOL;
    Clean_Done : BOOL;
    Clean_Busy : BOOL;
    Clean_Error : BOOL;
    Clean_ErrorID : DINT;
END_VAR
VAR
    DrainTimer : TON;
    Started : BOOL;
END_VAR
    (* the process: fills at 0.5 %/scan, drains at 5 %/scan *)
    IF Tank.Draining THEN
        Tank.Level := MAX(Tank.Level - 5.0, 0.0);
    ELSE
        Tank.Level := MIN(Tank.Level + 0.5, 100.0);
    END_IF;
    Tank.Temperature := 20.0 + Tank.Level / 10.0;
    HighLevel := Tank.Level > 90.0;

    (* the Clean method *)
    IF Clean_Execute AND NOT Started AND NOT Clean_Done AND NOT Clean_Error THEN
        IF Clean_Seconds <= 0 OR Clean_Seconds > 3600 THEN
            Clean_Error := TRUE;
            Clean_ErrorID := 1;  (* bad duration *)
        ELSE
            Started := TRUE;
            Clean_Busy := TRUE;
            Tank.Draining := TRUE;
        END_IF;
    END_IF;
    DrainTimer(IN := Started, PT := DINT_TO_TIME(Clean_Seconds * 1000));
    IF Started AND DrainTimer.Q THEN
        Started := FALSE;
        Clean_Busy := FALSE;
        Tank.Draining := FALSE;
        Clean_Done := TRUE;
        Cleanings := Cleanings + 1;
    END_IF;
    IF NOT Clean_Execute THEN
        (* the driver reset Execute: clear the outcome for the next call *)
        Clean_Done := FALSE;
        Clean_Error := FALSE;
        Clean_ErrorID := 0;
    END_IF;
END_PROGRAM
