#!/usr/bin/env bash
# Stage 2: register and enroll every identity. Roles are written into the certificates as the
# attribute "role" (and "council=approver" for the council identities), so chaincode can read them.
set -euo pipefail
source "$(dirname "$0")/env.sh"

enroll_org() {
  local o=$1
  local d port ca tls dm role m
  d=$(orgdir "$o"); port=${CAPORT[$o]}; ca="ca-$o"; tls="$BUILD/fabric-ca/$o/ca-cert.pem"
  dm=$(dom "$o"); role=${ROLE[$o]}; m=${MSP[$o]}
  export FABRIC_CA_CLIENT_HOME="$d"
  mkdir -p "$d"

  log "$m: CA admin and org MSP"
  fabric-ca-client enroll -u "https://admin:adminpw@localhost:$port" --caname "$ca" --tls.certfiles "$tls"
  local caf; caf=$(basename "$(ls "$d"/msp/cacerts/*.pem | head -1)")
  cat > "$d/msp/config.yaml" <<EOF
NodeOUs:
  Enable: true
  ClientOUIdentifier:
    Certificate: cacerts/$caf
    OrganizationalUnitIdentifier: client
  PeerOUIdentifier:
    Certificate: cacerts/$caf
    OrganizationalUnitIdentifier: peer
  AdminOUIdentifier:
    Certificate: cacerts/$caf
    OrganizationalUnitIdentifier: admin
  OrdererOUIdentifier:
    Certificate: cacerts/$caf
    OrganizationalUnitIdentifier: orderer
EOF
  mkdir -p "$d/msp/tlscacerts" "$d/tlsca" "$d/ca"
  cp "$tls" "$d/msp/tlscacerts/ca.crt"
  cp "$tls" "$d/tlsca/tlsca.$dm-cert.pem"
  cp "$tls" "$d/ca/ca.$dm-cert.pem"

  reg() { # reg <id> <type> [attrs]
    fabric-ca-client register --caname "$ca" --id.name "$1" --id.secret "$1pw" --id.type "$2" \
      ${3:+--id.attrs "$3"} --tls.certfiles "$tls"
  }
  user() { # user <id> <dirname>
    local mdir="$d/users/$2@$dm/msp"
    fabric-ca-client enroll -u "https://$1:$1pw@localhost:$port" --caname "$ca" -M "$mdir" --tls.certfiles "$tls"
    cp "$d/msp/config.yaml" "$mdir/config.yaml"
  }
  node() { # node <peer|orderer> <id> <dir>
    local nd="$3"
    fabric-ca-client enroll -u "https://$2:$2pw@localhost:$port" --caname "$ca" -M "$nd/msp" --tls.certfiles "$tls"
    cp "$d/msp/config.yaml" "$nd/msp/config.yaml"
    fabric-ca-client enroll -u "https://$2:$2pw@localhost:$port" --caname "$ca" -M "$nd/tls" \
      --enrollment.profile tls --csr.hosts "$(basename "$nd"),localhost" --tls.certfiles "$tls"
    cp "$nd"/tls/tlscacerts/* "$nd/tls/ca.crt"
    cp "$nd"/tls/signcerts/*  "$nd/tls/server.crt"
    cp "$nd"/tls/keystore/*   "$nd/tls/server.key"
    mkdir -p "$nd/msp/tlscacerts"
    cp "$nd"/tls/tlscacerts/* "$nd/msp/tlscacerts/tlsca.pem"
  }

  # organization identities (the person/application acting for the organization)
  reg "$o-admin" admin  "role=$role:ecert"
  reg "$o-app"   client "role=$role:ecert"
  user "$o-admin" admin
  user "$o-app"   app

  if [ -n "${PEERPORT[$o]:-}" ]; then
    # simulated council seat: an authorized identity of this organization (decision: no Platform MSP)
    reg "$o-council" client "role=$role:ecert,council=approver:ecert"
    user "$o-council" council
    reg "$o-peer0" peer
    reg "$o-orderer" orderer
    node peer    "$o-peer0"   "$d/peers/peer0.$dm"
    node orderer "$o-orderer" "$d/orderers/orderer.$dm"
  fi

  if [ "$o" = authority ]; then
    # read-only identity for Flask / the indexer / the public QR page. It can read, never write.
    reg "$o-reader" client "role=reader:ecert"
    user "$o-reader" reader
  fi
}

for o in "${ALL_ORGS[@]}"; do enroll_org "$o"; done

log "TLS root bundle for orderers and clients"
: > "$BUILD/tls-bundle.pem"
for o in "${ALL_ORGS[@]}"; do cat "$BUILD/fabric-ca/$o/ca-cert.pem" >> "$BUILD/tls-bundle.pem"; done
grep -c 'BEGIN CERTIFICATE' "$BUILD/tls-bundle.pem"

ok "identities enrolled"
