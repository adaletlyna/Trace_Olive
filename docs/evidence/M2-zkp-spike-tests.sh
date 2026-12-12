A=$HOME/TraceOlive/zkp-spike/artifacts
source ~/trace-olive/m1-helpers.sh
b64() { base64 -w0 "$1"; }
zinv() {
  source ~/trace-olive/env-org1.sh
  peer chaincode invoke -o localhost:7050 --ordererTLSHostnameOverride orderer.example.com --tls --cafile $ORDERER_CA \
    -C traceolive -n zkpverifier \
    --peerAddresses localhost:7051 --tlsRootCertFiles $ORG1_TLS \
    --peerAddresses localhost:9051 --tlsRootCertFiles $ORG2_TLS \
    -c "$1" 2>&1
  echo "exit=$?"
}
VK=$(b64 $A/vk.bin); PG=$(b64 $A/proof_good.bin); PT=$(b64 $A/proof_tampered.bin)
UG=$(b64 $A/public_good.bin); UB=$(b64 $A/public_bad.bin)

echo "##### heights at start"; heights
echo "##### R: register key cubic-v1 (expect success)"
zinv '{"function":"RegisterVK","Args":["cubic-v1","'$VK'"]}'; sleep 8; heights
echo "##### T1: valid proof (expect success, height +1)"
zinv '{"function":"VerifyProof","Args":["cubic-v1","'$PG'","'$UG'"]}'; sleep 8; heights
echo "##### T2: changed public input (expect REJECT, no new block)"
zinv '{"function":"VerifyProof","Args":["cubic-v1","'$PG'","'$UB'"]}'; sleep 3; heights
echo "##### T3: tampered proof (expect REJECT, no new block)"
zinv '{"function":"VerifyProof","Args":["cubic-v1","'$PT'","'$UG'"]}'; sleep 3; heights
echo "##### T4: unknown rule (expect REJECT, no new block)"
zinv '{"function":"VerifyProof","Args":["nope-v9","'$PG'","'$UG'"]}'; sleep 3; heights
