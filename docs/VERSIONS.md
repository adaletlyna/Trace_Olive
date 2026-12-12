]633;E;echo "# Trace Olive environment, recorded $(date -I)";0be84863-92ee-4417-93b4-7d78a4075ae0]633;C# Trace Olive environment, recorded 2026-12-11
Go: go version go1.26.12 linux/amd64
Docker server: 28.5.1
Compose: 2.40.3-desktop.1
Fabric peer:  Version: v3.1.5  Commit SHA: 86c1172 
Images:
hyperledger/fabric-peer:3.1 db65e6f6698e
hyperledger/fabric-peer:3.1.5 db65e6f6698e
ghcr.io/hyperledger/fabric-peer:3.1.5 db65e6f6698e
ghcr.io/hyperledger/fabric-orderer:3.1.5 9d15017ba215
hyperledger/fabric-orderer:3.1 9d15017ba215
hyperledger/fabric-orderer:3.1.5 9d15017ba215
hyperledger/fabric-ccenv:3.1 274c7d10872d
hyperledger/fabric-ccenv:3.1.5 274c7d10872d
ghcr.io/hyperledger/fabric-ccenv:3.1.5 274c7d10872d
hyperledger/fabric-baseos:3.1 9673173d2bbf
hyperledger/fabric-baseos:3.1.5 9673173d2bbf
ghcr.io/hyperledger/fabric-baseos:3.1.5 9673173d2bbf
hyperledger/fabric-ca:1.5 453a0a727e82
hyperledger/fabric-ca:1.5.17 453a0a727e82
ghcr.io/hyperledger/fabric-ca:1.5.17 453a0a727e82
Network: fabric-samples test-network, 4 SmartBFT orderers, 2 peers, channel traceolive
Finding: orderers stalled once after ~8 h idle; docker restart fixed it; cause not proven
gnark: github.com/consensys/gnark v0.16.5
gnark-crypto: github.com/consensys/gnark-crypto v0.22.1-0.20261109214502-1b28c4e97311
Gnark spike (cubic circuit, BN254, Groth16): valid proof verifies, changed public input rejected, serialization round trip OK

## M2 result (2026-12-12)
- Gnark v0.16.5 Groth16/BN254 verification inside Go chaincode (CCaaS, Go 1.26.12) on Fabric 3.1.5, channel traceolive.
- Valid proof committed on both peers; changed public input, tampered proof and unknown rule rejected at endorsement; no block added by rejections.
- Toy circuit only; timings are not KPIs. Evidence: docs/evidence/M2-*.
