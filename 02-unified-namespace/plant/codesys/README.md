# CODESYS project and information model

| File | Contents |
|------|----------|
| `fio-level-control-opc-ua-video-02.projectarchive` | The PLC program with two tanks |
| `TankModel.NodeSet2.xml` | The OPC UA information model with `TankType` |

Tank01 is the tank in Factory I/O. Tank02 is simulated in the PLC program, with a setpoint
of 150 cm and a discharge demand that changes every 30 seconds.

| Object | Purpose |
|--------|---------|
| `PLC_PRG` | Control of Tank01 and simulation of Tank02 |
| `FB_SimTank` | Simulated tank |
| `SetAnalogMeta` | Sets the unit and range of a variable |
| `Communication Manager > OPC_UA_Symbols` | The tank instances published over OPC UA |
| `Information Model` | `TankType`, imported from `TankModel.NodeSet2.xml` |

## 1. Open the project

1. Install [CODESYS Development System V3](https://store.codesys.com/) (64 bit). The demo
   was made with V3.5 SP22 Patch 4. The installer includes the soft PLC, **CODESYS
   Control Win V3 x64**.
2. Open `fio-level-control-opc-ua-video-02.projectarchive` with **File > Project Archive > Extract
   Archive**, and choose a folder for the project.
3. If CODESYS reports missing libraries, open **Library Manager** and click **Download
   Missing Libraries**.

## 2. Install the information model

1. Select **Tools > OPC UA Information Model Repository**.
2. Click **Install** and open `TankModel.NodeSet2.xml`.
3. Check that `urn:nats-industrial-demos:levelcontrol` appears in the list.

In the project, open **Communication Manager > OPC_UA_Symbols > Information Model** to see
the type.

![TankType in the CODESYS information model](../../docs/images/codesys-information-model.png)

## 3. Connect to the soft PLC

1. Start the soft PLC: right-click the **CODESYS Control Win** icon in the Windows
   system tray and select **Start PLC**.
2. In CODESYS, double-click **Device** in the project tree and open **Communication
   Settings**.
3. Click **Scan Network**, select your PC and click **OK**.
4. The first time, CODESYS asks you to activate user management. Click **Yes**, create
   a user and log in with it. The next section makes this login optional.

## 4. Allow anonymous OPC UA access

Factory I/O and the connector log in to the OPC UA server without a user.

1. In **Communication Settings**, select **Device > Change Runtime Security Policy**.
2. Under **Device User Management**, select **Optional user management** and check
   **Allow anonymous login**. Click **OK**.
3. Open the **Access Rights** tab and click the synchronization button.
4. Under **Runtime objects**, open **RemoteConnections** and select **OPCUAServer**.
5. For **Anonymous_OPCUAServer**, allow **View**, **Modify** and **Execute**.

> With these settings, anyone on the network can read and write the PLC variables. Use
> them only for the demo.

## 5. Download and run

1. Select **Build > Build** and check that there are no errors.
2. Select **Online > Login** and confirm the download.
3. Select **Debug > Start**.

The OPC UA server is now available at `opc.tcp://<windows-ip>:4840`. If Docker runs on
another computer, allow TCP port 4840 in Windows Firewall.

Next: [set up the Factory I/O scene](../factoryio/README.md).

## Remove and add Tank02

This changes which tanks are published over OPC UA. The simulation of Tank02 stays in
`PLC_PRG` and keeps running.

### Remove

1. Open **Communication Manager > OPC_UA_Symbols**. It lists the mapped instances, Tank01
   and Tank02.

   ![Mapped instances with two tanks](../../docs/images/codesys-mapped-instances.png)

2. Select `PLC_PRG.Tank02` and delete it from the list. Do not delete it from the code of
   `PLC_PRG`.

   ![Mapped instances with Tank01 only](../../docs/images/codesys-tank01-only.png)

3. Select **Online > Login** and confirm the download. If the program stops, select
   **Debug > Start**.

### Add

1. In **OPC_UA_Symbols**, click **Search for Mapped Instances**. CODESYS finds
   `PLC_PRG.Tank02` in the program and adds it to the list.
2. Log in again and confirm the download.

The connector looks for new and removed tanks every 15 seconds.

## Build the model in your own project

The project already includes these steps. Follow them to use `TankType` in another project:

1. Install the information model as described above.
2. Right-click **Application** and select **Add Object > Communication Manager**.
3. Right-click **Communication Manager**, add an **OPC UA Information Model** and select
   `urn:nats-industrial-demos:levelcontrol`.
4. Open **Information Model**, drag `TankType` from the left side to the right side and click
   **Generate IEC declarations**.
5. Declare one variable of the generated type for each tank in your program, and write the
   values to it.
6. Open the **OPC UA Information Model** object, click **Search for Mapped Instances**, and
   download the project.

## Troubleshooting

| Problem | What to check |
|---------|---------------|
| The information model is missing when the project opens | Install `TankModel.NodeSet2.xml` in the repository and open the project again. |
| The PLC is not found in the scan | Check that the soft PLC and the CODESYS Gateway are running in the system tray. |
| The program stops after two hours | The demo version of CODESYS Control Win stops after two hours. Start the PLC again, then log in and start the program. |
| `BadUserAccessDenied` in an OPC UA client | Repeat the anonymous access steps. |
| An OPC UA client connects to port 4840 but finds no variables | Another server may be using the port. Stop the **OPC UA Local Discovery Server** service in Windows. |
