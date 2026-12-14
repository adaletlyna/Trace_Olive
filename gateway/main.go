// Command gateway is the thin Go service between Flask and the Fabric peers.
//
// It holds ONLY the read-only "reader" identity of the platform operator and exposes an allow-list of
// read functions. It never submits transactions: the backend must not author a member's transaction
// (Handoff section 8). Member writes are signed by the members' own identities.
package main

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

var idRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func firstFile(dir string) ([]byte, error) {
	m, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil || len(m) == 0 {
		return nil, fmt.Errorf("no file in %s", dir)
	}
	return os.ReadFile(m[0])
}

func main() {
	build := env("TRACE_BUILD", filepath.Join(os.Getenv("HOME"), "TraceOlive/network/build"))
	peerOrg := env("TRACE_PEER_ORG", "coop")
	peerAddr := env("TRACE_PEER_ADDR", "localhost:17051")
	idOrg, idUser, mspID := env("TRACE_ID_ORG", "authority"), env("TRACE_ID_USER", "reader"), env("TRACE_MSPID", "AuthorityMSP")
	channel, ccName := env("TRACE_CHANNEL", "traceolive"), env("TRACE_CC", "traceolive")
	listen := env("TRACE_GATEWAY_LISTEN", "127.0.0.1:8081")

	orgDir := func(o string) string { return filepath.Join(build, "organizations", o+".trace.local") }
	msp := filepath.Join(orgDir(idOrg), "users", idUser+"@"+idOrg+".trace.local", "msp")

	certPEM, err := firstFile(filepath.Join(msp, "signcerts"))
	must(err)
	cert, err := identity.CertificateFromPEM(certPEM)
	must(err)
	id, err := identity.NewX509Identity(mspID, cert)
	must(err)
	keyPEM, err := firstFile(filepath.Join(msp, "keystore"))
	must(err)
	key, err := identity.PrivateKeyFromPEM(keyPEM)
	must(err)
	sign, err := identity.NewPrivateKeySign(key)
	must(err)

	tlsCA, err := os.ReadFile(filepath.Join(orgDir(peerOrg), "peers", "peer0."+peerOrg+".trace.local", "tls", "ca.crt"))
	must(err)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(tlsCA) {
		log.Fatal("cannot parse peer TLS CA")
	}
	conn, err := grpc.NewClient(peerAddr, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, "peer0."+peerOrg+".trace.local")))
	must(err)
	defer conn.Close()

	gw, err := client.Connect(id, client.WithSign(sign), client.WithClientConnection(conn),
		client.WithEvaluateTimeout(10*time.Second))
	must(err)
	defer gw.Close()
	contract := gw.GetNetwork(channel).GetContract(ccName)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "identity": mspID + "/" + idUser})
	})
	// GET /v1/lots/{id}/public  -> chaincode GetPublicView (the only function exposed)
	mux.HandleFunc("/v1/lots/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, 405, map[string]string{"error": "read-only gateway: GET only"})
			return
		}
		parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/lots/"), "/"), "/")
		if len(parts) != 2 || parts[1] != "public" {
			writeJSON(w, 404, map[string]string{"error": "unknown route"})
			return
		}
		if !idRe.MatchString(parts[0]) {
			writeJSON(w, 400, map[string]string{"error": "invalid lot id"})
			return
		}
		out, err := contract.EvaluateTransaction("GetPublicView", parts[0])
		if err != nil {
			msg := err.Error()
			if strings.Contains(msg, "does not exist") {
				writeJSON(w, 404, map[string]string{"error": "lot not found"})
				return
			}
			log.Printf("evaluate GetPublicView(%s): %v", parts[0], errors.Unwrap(err))
			writeJSON(w, 502, map[string]string{"error": "ledger unavailable"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	})
	srv := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("gateway on http://%s as %s/%s -> %s (%s/%s)", listen, mspID, idUser, peerAddr, channel, ccName)
	log.Fatal(srv.ListenAndServe())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
