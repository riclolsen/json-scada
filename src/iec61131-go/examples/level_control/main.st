(* LIC-101 tank level control demo.
   A simulated tank TK-101 is filled through the inlet valve FV-101 and
   emptied by the outlet pump P-102 at the operator's demand (FI-102), with
   an optional sinusoidal disturbance. The PID controller LIC-101 moves the
   valve to hold the level at its setpoint. The pump trips when the level
   falls below 5 % (reset by the ResetTrip method) and a deviation alarm is
   raised when the level stays 10 % away from the setpoint for 30 s in auto.

   Methods (PLCopen Execute/Done/Busy/Error), started by commands:
   - Ramp: ramps the setpoint to Ramp_Target in Ramp_Seconds (command value
     = target; valueString {"Ramp_Target": 70, "Ramp_Seconds": 20} sets both).
     Errors: 1 not in auto, 2 target outside 0..100, 3 time outside 1..600 s,
     4 aborted (switched to manual).
   - ResetTrip: resets the pump trip. Error 1: level still below 10 %. *)
PROGRAM Main
VAR_EXTERNAL
    (* process *)
    Level : REAL;
    ValvePos : REAL;
    InletFlow : REAL;
    OutletFlow : REAL;
    Demand : REAL;
    Disturbance : BOOL;
    PumpEnable : BOOL;
    PumpRunning : BOOL;
    PumpTripped : BOOL;
    Trips : DINT;
    (* controller *)
    SP : REAL;
    OUT : REAL;
    Deviation : REAL;
    Auto : BOOL;
    ManualOut : REAL;
    Kp : REAL;
    Ti : REAL;
    Td : REAL;
    DevAlarm : BOOL;
    (* Ramp method *)
    Ramp_Execute : BOOL;
    Ramp_Target : REAL;
    Ramp_Seconds : REAL;
    Ramp_Done : BOOL;
    Ramp_Busy : BOOL;
    Ramp_Error : BOOL;
    Ramp_ErrorID : DINT;
    (* ResetTrip method *)
    ResetTrip_Execute : BOOL;
    ResetTrip_Done : BOOL;
    ResetTrip_Error : BOOL;
    ResetTrip_ErrorID : DINT;
END_VAR
VAR CONSTANT
    DT : REAL := 0.2;             (* s, the mainTask scanMs *)
    MaxInflow : REAL := 120.0;    (* m3/h with the valve fully open *)
    PctPerM3h : REAL := 0.01389;  (* level %/s per m3/h of net inflow (2 m3 tank) *)
    ValveTau : REAL := 2.0;       (* s, valve actuator lag *)
END_VAR
VAR
    Loop : PID_LOOP;
    T : REAL;                     (* s, time base of the disturbance *)
    DevTimer : TON;
    RampStep : REAL;
    RampActive : BOOL;
END_VAR
    (* ---- process simulation ---- *)
    ValvePos := ValvePos + (OUT - ValvePos) * DT / ValveTau;
    InletFlow := ValvePos / 100.0 * MaxInflow;
    IF Level < 5.0 AND PumpRunning THEN
        PumpTripped := TRUE;   (* low-level protection of the pump *)
        Trips := Trips + 1;
    END_IF;
    PumpRunning := PumpEnable AND NOT PumpTripped;
    T := T + DT;
    IF T >= 60.0 THEN
        T := T - 60.0;
    END_IF;
    IF PumpRunning THEN
        OutletFlow := Demand;
        IF Disturbance THEN
            OutletFlow := OutletFlow + 25.0 * SIN(6.2831853 * T / 60.0);
        END_IF;
        OutletFlow := MAX(OutletFlow, 0.0);
    ELSE
        OutletFlow := 0.0;
    END_IF;
    Level := LIMIT(0.0, Level + (InletFlow - OutletFlow) * PctPerM3h * DT, 100.0);

    (* ---- Ramp method ---- *)
    IF Ramp_Execute AND NOT RampActive AND NOT Ramp_Done AND NOT Ramp_Error THEN
        IF NOT Auto THEN
            Ramp_Error := TRUE;
            Ramp_ErrorID := 1;
        ELSIF Ramp_Target < 0.0 OR Ramp_Target > 100.0 THEN
            Ramp_Error := TRUE;
            Ramp_ErrorID := 2;
        ELSIF Ramp_Seconds < 1.0 OR Ramp_Seconds > 600.0 THEN
            Ramp_Error := TRUE;
            Ramp_ErrorID := 3;
        ELSE
            RampActive := TRUE;
            Ramp_Busy := TRUE;
            RampStep := (Ramp_Target - SP) * DT / Ramp_Seconds;
        END_IF;
    END_IF;
    IF RampActive THEN
        IF NOT Auto THEN
            RampActive := FALSE;
            Ramp_Busy := FALSE;
            Ramp_Error := TRUE;
            Ramp_ErrorID := 4;
        ELSIF ABS(Ramp_Target - SP) <= ABS(RampStep) THEN
            SP := Ramp_Target;
            RampActive := FALSE;
            Ramp_Busy := FALSE;
            Ramp_Done := TRUE;
        ELSE
            SP := SP + RampStep;
        END_IF;
    END_IF;
    IF NOT Ramp_Execute THEN
        (* the driver reset Execute (outcome reported, or timeout) *)
        RampActive := FALSE;
        Ramp_Busy := FALSE;
        Ramp_Done := FALSE;
        Ramp_Error := FALSE;
        Ramp_ErrorID := 0;
    END_IF;

    (* ---- ResetTrip method ---- *)
    IF ResetTrip_Execute AND NOT ResetTrip_Done AND NOT ResetTrip_Error THEN
        IF PumpTripped AND Level < 10.0 THEN
            ResetTrip_Error := TRUE;
            ResetTrip_ErrorID := 1;
        ELSE
            PumpTripped := FALSE;
            ResetTrip_Done := TRUE;
        END_IF;
    END_IF;
    IF NOT ResetTrip_Execute THEN
        ResetTrip_Done := FALSE;
        ResetTrip_Error := FALSE;
        ResetTrip_ErrorID := 0;
    END_IF;

    (* ---- LIC-101 ---- *)
    SP := LIMIT(0.0, SP, 100.0);
    Loop(PV := Level, SP := SP, Kp := Kp, Ti := Ti, Td := Td, DT := DT,
         Auto := Auto, ManualOut := ManualOut, OutMin := 0.0, OutMax := 100.0);
    OUT := Loop.OUT;
    Deviation := Loop.Err;
    IF Auto THEN
        ManualOut := OUT;   (* bumpless switch to manual *)
    END_IF;
    DevTimer(IN := Auto AND ABS(Deviation) > 10.0, PT := T#30S);
    DevAlarm := DevTimer.Q;
END_PROGRAM
