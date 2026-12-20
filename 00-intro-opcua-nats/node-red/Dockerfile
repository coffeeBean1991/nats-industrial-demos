FROM nodered/node-red:4.1.17-18

# Newer hexy releases are ESM only and stop the OPC UA nodes from loading.
# 0.3.5 is the last CommonJS release.
RUN npm pkg set "overrides.hexy=0.3.5"
RUN npm install --no-audit --no-update-notifier --omit=dev node-red-contrib-opcua@0.2.355

# The flow that simulates the sensors
COPY data/flows.json /data/flows.json
