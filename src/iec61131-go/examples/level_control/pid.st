(* PID controller with derivative on the measurement, anti-windup by
   clamping the integral, and bumpless manual/auto transfer: in manual the
   output follows ManualOut and the integral tracks it; the first scan
   starts from ManualOut. (Not named PID: nautilus has a built-in PID.) Gains in the ISA
   form: OUT = Kp * (e + 1/Ti * integral(e) - Td * d(PV)/dt). *)
FUNCTION_BLOCK PID_LOOP
VAR_INPUT
    PV : REAL;          (* process value *)
    SP : REAL;          (* setpoint *)
    Kp : REAL;          (* proportional gain *)
    Ti : REAL;          (* integral time, s, 0 disables the integral *)
    Td : REAL;          (* derivative time, s *)
    DT : REAL;          (* scan period, s *)
    Auto : BOOL;        (* FALSE: manual *)
    ManualOut : REAL;   (* output in manual *)
    OutMin : REAL;
    OutMax : REAL;
END_VAR
VAR_OUTPUT
    OUT : REAL;
    Err : REAL;
END_VAR
VAR
    I : REAL;
    P : REAL;
    D : REAL;
    PrevPV : REAL;
    Started : BOOL;
END_VAR
    Err := SP - PV;
    P := Kp * Err;
    IF NOT Started THEN
        (* the first scan starts from ManualOut, without a bump *)
        PrevPV := PV;
        I := LIMIT(OutMin, ManualOut, OutMax) - P;
        Started := TRUE;
    END_IF;
    IF DT > 0.0 THEN
        D := -Kp * Td * (PV - PrevPV) / DT;
    ELSE
        D := 0.0;
    END_IF;
    PrevPV := PV;
    IF Auto THEN
        IF Ti > 0.0 THEN
            I := I + Kp * DT / Ti * Err;
        END_IF;
        OUT := P + I + D;
        (* anti-windup: the integral stops where the output saturates *)
        IF OUT > OutMax THEN
            I := I - (OUT - OutMax);
            OUT := OutMax;
        ELSIF OUT < OutMin THEN
            I := I + (OutMin - OUT);
            OUT := OutMin;
        END_IF;
    ELSE
        OUT := LIMIT(OutMin, ManualOut, OutMax);
        I := OUT - P - D;   (* bumpless return to auto *)
    END_IF;
END_FUNCTION_BLOCK
