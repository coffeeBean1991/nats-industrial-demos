# CODESYS project

`fio-level-control-opc-ua.projectarchive` contains the PLC program for the tank. It
runs on the CODESYS soft PLC and needs no extra licenses or add-ons.

| Object | Purpose |
|--------|---------|
| `FIO` | Global variables shared with Factory I/O |
| `PLC_PRG` | Start and stop logic, and the PID level control |
| `Symbol Configuration` | Publishes the `FIO` variables over OPC UA |
| `Library Manager` | Includes the library with the PID function block |

## 1. Open the project

1. Install [CODESYS Development System V3](https://store.codesys.com/) (64 bit). The demo
   was made with V3.5 SP22 Patch 4. The installer includes the soft PLC, **CODESYS
   Control Win V3 x64**.
2. Open `fio-level-control-opc-ua.projectarchive` with **File > Project Archive > Extract
   Archive**, and choose a folder for the project.
3. If CODESYS reports missing libraries, open **Library Manager** and click **Download
   Missing Libraries**.

## 2. Connect to the soft PLC

1. Start the soft PLC: right-click the **CODESYS Control Win** icon in the Windows
   system tray and select **Start PLC**.
2. In CODESYS, double-click **Device** in the project tree and open **Communication
   Settings**.
3. Click **Scan Network**, select your PC and click **OK**.
4. The first time, CODESYS asks you to activate user management. Click **Yes**, create
   a user and log in with it. The next section makes this login optional.

## 3. Allow anonymous OPC UA access

Factory I/O and the connector log in to the OPC UA server without a user.

1. In **Communication Settings**, select **Device > Change Runtime Security Policy**.
2. Under **Device User Management**, select **Optional user management** and check
   **Allow anonymous login**. Click **OK**.
3. Open the **Access Rights** tab and click the synchronization button.
4. Under **Runtime objects**, open **RemoteConnections** and select **OPCUAServer**.
5. For **Anonymous_OPCUAServer**, allow **View**, **Modify** and **Execute**.

> With these settings, anyone on the network can read and write the PLC variables. Use
> them only for the demo.

## 4. Download and run

1. Select **Build > Build** and check that there are no errors.
2. Select **Online > Login** and confirm the download.
3. Select **Debug > Start**.

The OPC UA server is now available at `opc.tcp://<windows-ip>:4840`. If Docker runs on
another computer, allow TCP port 4840 in Windows Firewall.

Next: [set up the Factory I/O scene](../factoryio/README.md).

## Variables

| Variable | Type | Description |
|----------|------|-------------|
| `iLevelMeter` | REAL, 0 to 10 | Tank level |
| `iFlowMeter` | REAL, 0 to 10 | Flow in the discharge pipe |
| `iSetpoint` | REAL, 0 to 10 | Setpoint knob |
| `iDischargeDemand` | REAL, 0 to 10 | Discharge valve knob |
| `iStart`, `iReset` | BOOL | Push buttons |
| `iStop` | BOOL | Stop button, normally closed (FALSE when pressed) |
| `oFillValve` | REAL, 0 to 10 | Fill valve, controlled by the PID |
| `oDischargeValve` | REAL, 0 to 10 | Discharge valve |
| `oSP`, `oPV` | INT, cm | Setpoint and level displays |
| `oDischargeDisplay` | INT, % | Discharge valve display |
| `oStartLight`, `oStopLight`, `oResetLight` | BOOL | Button lights |

## Troubleshooting

| Problem | What to check |
|---------|---------------|
| The PLC is not found in the scan | Check that the soft PLC and the CODESYS Gateway are running in the system tray. |
| The program stops after two hours | The demo version of CODESYS Control Win stops after two hours. Start the PLC again, then log in and start the program. |
| `BadUserAccessDenied` in an OPC UA client | Repeat the anonymous access steps. |
| An OPC UA client connects to port 4840 but finds no variables | Another server may be using the port. Stop the **OPC UA Local Discovery Server** service in Windows. |
