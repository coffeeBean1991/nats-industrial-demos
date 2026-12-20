# Factory I/O scene

`level-control.factoryio` is the **Level Control** scene included with Factory I/O, with
two changes:

- The tags are mapped to the CODESYS variables.
- The panel has an extra knob and display for the discharge valve.

![Level Control scene](../../docs/images/factory-io-scene.png)

## 1. Open the scene

1. Install [Factory I/O](https://factoryio.com/). The OPC driver needs the Modbus & OPC
   Edition or the Ultimate Edition. The demo was made with version 2.5.10.
2. Copy `level-control.factoryio` to `Documents\Factory IO\My Scenes`.
3. In Factory I/O, select **File > Open** and open the scene from **My Scenes**.

## 2. Connect to CODESYS

The [CODESYS project](../codesys/README.md) must be running.

1. Select **File > Drivers** (F4) and choose **OPC Client DA/UA**.
2. Click **Configuration** and check that **OPC Server** is `opc.tcp://localhost:4840`.
3. Go back and click **Connect**. A green check appears next to the driver.

![OPC UA driver with the mapped tags](../../docs/images/factory-io-driver.png)

If the tags are not mapped, type `FIO` in the **Contains** filter of the configuration,
click **Browse** and drag each variable to its tag:

| Factory I/O sensor | CODESYS variable |
|--------------------|------------------|
| Discharge demand | `iDischargeDemand` |
| Flow meter | `iFlowMeter` |
| Level meter | `iLevelMeter` |
| Reset | `iReset` |
| Setpoint | `iSetpoint` |
| Start | `iStart` |
| Stop | `iStop` |

| Factory I/O actuator | CODESYS variable |
|----------------------|------------------|
| Discharge % | `oDischargeDisplay` |
| Discharge valve | `oDischargeValve` |
| Fill valve | `oFillValve` |
| PV | `oPV` |
| SP | `oSP` |
| Reset light | `oResetLight` |
| Start light | `oStartLight` |
| Stop light | `oStopLight` |

## 3. Run

1. Press the play button (F5) to start the simulation.
2. Press **Start** on the panel.
3. Turn the setpoint knob. The PID opens the fill valve until the level (PV) reaches the
   setpoint (SP).
4. Turn the discharge knob to empty the tank faster or slower, and see how the PID reacts.

## Troubleshooting

| Problem | What to check |
|---------|---------------|
| The driver does not connect | The CODESYS program must be running, with [anonymous access](../codesys/README.md#3-allow-anonymous-opc-ua-access) allowed. |
| Browse finds no variables | Check the **Contains** filter, and build and download the CODESYS project again. |
| The tank does not fill | Press **Start** and check that the setpoint is above 0. |
