// Command indexer builds a searchable PostgreSQL view from committed chaincode events.
// PostgreSQL is NOT a source of truth: every table is derived from the ledger and can be dropped and rebuilt
// from block 0 (-mode rebuild). -mode verify compares the view with the chaincode's own state.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

//go:embed schema.sql
var schema string

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func first(dir string) []byte {
	m, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil || len(m) == 0 {
		log.Fatalf("no file in %s", dir)
	}
	b, err := os.ReadFile(m[0])
	must(err)
	return b
}

// connect opens the read-only reader identity of AuthorityMSP (same as the gateway).
func connect() (*client.Gateway, *grpc.ClientConn, *client.Network, *client.Contract) {
	build := env("TRACE_BUILD", filepath.Join(os.Getenv("HOME"), "TraceOlive/network/build"))
	org := func(o string) string { return filepath.Join(build, "organizations", o+".trace.local") }
	msp := filepath.Join(org("authority"), "users", "reader@authority.trace.local", "msp")
	cert, err := identity.CertificateFromPEM(first(filepath.Join(msp, "signcerts")))
	must(err)
	id, err := identity.NewX509Identity("AuthorityMSP", cert)
	must(err)
	key, err := identity.PrivateKeyFromPEM(first(filepath.Join(msp, "keystore")))
	must(err)
	sign, err := identity.NewPrivateKeySign(key)
	must(err)
	ca, err := os.ReadFile(filepath.Join(org("coop"), "peers", "peer0.coop.trace.local", "tls", "ca.crt"))
	must(err)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca)
	conn, err := grpc.NewClient(env("TRACE_PEER_ADDR", "localhost:17051"),
		grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, "peer0.coop.trace.local")))
	must(err)
	gw, err := client.Connect(id, client.WithSign(sign), client.WithClientConnection(conn))
	must(err)
	n := gw.GetNetwork(env("TRACE_CHANNEL", "traceolive"))
	return gw, conn, n, n.GetContract(env("TRACE_CC", "traceolive"))
}

func main() {
	mode := flag.String("mode", "run", "run | rebuild | catchup | verify | digest")
	idle := flag.Duration("idle", 8*time.Second, "catchup/rebuild: stop when no event arrives for this long")
	ids := flag.String("ids", "", "verify: file with expected ids, lines 'lot:ID' or 'batch:ID'")
	listen := flag.String("listen", "127.0.0.1:8082", "HTTP listen address (mode run)")
	flag.Parse()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, env("TRACE_PG", "postgres://postgres:traceolive@127.0.0.1:5432/postgres"))
	must(err)
	defer pool.Close()
	_, err = pool.Exec(ctx, schema)
	must(err)

	switch *mode {
	case "digest":
		fmt.Println(digest(ctx, pool))
	case "verify":
		gw, conn, _, contract := connect()
		defer gw.Close()
		defer conn.Close()
		os.Exit(verify(ctx, pool, contract, *ids))
	case "rebuild":
		_, err := pool.Exec(ctx, "TRUNCATE events, batches, lots, custody, transfers, rules, checkpoint")
		must(err)
		fallthrough
	case "catchup", "run":
		gw, conn, network, _ := connect()
		defer gw.Close()
		defer conn.Close()
		d := *idle
		if *mode == "run" {
			d = 0
			go serve(pool, *listen)
		}
		n := replay(ctx, pool, network, d)
		fmt.Printf("indexed %d new events; digest %s\n", n, digest(ctx, pool))
	default:
		log.Fatalf("unknown mode %q", *mode)
	}
}

// replay streams committed events from the checkpoint. Re-delivery is harmless (txid is the primary key).
func replay(ctx context.Context, pool *pgxpool.Pool, n *client.Network, idle time.Duration) int {
	var last int64
	_ = pool.QueryRow(ctx, "SELECT last_block FROM checkpoint WHERE id=1").Scan(&last)
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch, err := n.ChaincodeEvents(cctx, env("TRACE_CC", "traceolive"), client.WithStartBlock(uint64(last)))
	must(err)
	log.Printf("streaming events from block %d", last)
	count := 0
	for {
		var timer <-chan time.Time
		if idle > 0 {
			timer = time.After(idle)
		}
		select {
		case ev, ok := <-ch:
			if !ok {
				return count
			}
			applied, err := applyEvent(ctx, pool, ev)
			must(err)
			if applied {
				count++
			}
		case <-timer:
			return count
		}
	}
}

func applyEvent(ctx context.Context, pool *pgxpool.Pool, ev *client.ChaincodeEvent) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var p map[string]any
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return false, fmt.Errorf("event %s payload: %w", ev.EventName, err)
	}
	s := func(k string) string { v, _ := p[k].(string); return v }
	num := func(k string) int64 { f, _ := p[k].(float64); return int64(f) }
	blk := int64(ev.BlockNumber)

	tag, err := tx.Exec(ctx, `INSERT INTO events(txid,block,name,payload) VALUES($1,$2,$3,$4::jsonb) ON CONFLICT (txid) DO NOTHING`,
		ev.TransactionID, blk, ev.EventName, string(ev.Payload))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil // already indexed
	}
	switch ev.EventName {
	case "OilBatchRegistered":
		_, err = tx.Exec(ctx, `INSERT INTO batches(id,mill,state,block) VALUES($1,$2,'PROCESSED',$3) ON CONFLICT (id) DO NOTHING`, s("oilBatchId"), s("mill"), blk)
	case "QualityCertified":
		_, err = tx.Exec(ctx, `UPDATE batches SET state='TESTED', rule_id=$2, rule_version=$3, laboratory=$4, report_id=$5 WHERE id=$1`,
			s("oilBatchId"), s("ruleId"), num("ruleVersion"), s("laboratory"), s("reportId"))
	case "LotBottled":
		if _, err = tx.Exec(ctx, `INSERT INTO lots(id,batch_id,bottler,custodian,state,block) VALUES($1,$2,$3,$3,'BOTTLED',$4) ON CONFLICT (id) DO NOTHING`, s("lotId"), s("oilBatchId"), s("bottler"), blk); err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO custody(lot_id,seq,custodian,via,block) VALUES($1,1,$2,'BOTTLING',$3) ON CONFLICT DO NOTHING`, s("lotId"), s("bottler"), blk)
		}
	case "TransferInitiated":
		_, err = tx.Exec(ctx, `INSERT INTO transfers(id,lot_id,from_org,to_org,state) VALUES($1,$2,$3,$4,'PENDING') ON CONFLICT (id) DO NOTHING`, s("transferId"), s("lotId"), s("from"), s("to"))
	case "CustodyChanged":
		state := "IN_DISTRIBUTION"
		if s("to") == "RetailerMSP" {
			state = "AT_RETAILER"
		}
		if _, err = tx.Exec(ctx, `UPDATE transfers SET state='ACCEPTED' WHERE id=$1`, s("transferId")); err == nil {
			if _, err = tx.Exec(ctx, `UPDATE lots SET custodian=$2, state=$3 WHERE id=$1`, s("lotId"), s("to"), state); err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO custody(lot_id,seq,custodian,via,block) SELECT $1, COALESCE(MAX(seq),0)+1, $2, $3, $4 FROM custody WHERE lot_id=$1`, s("lotId"), s("to"), s("transferId"), blk)
			}
		}
	case "RuleProposed":
		_, err = tx.Exec(ctx, `INSERT INTO rules(rule_id,version,status,block) VALUES($1,$2,'PROPOSED',$3) ON CONFLICT DO NOTHING`, s("ruleId"), num("version"), blk)
	case "RuleActivated":
		if _, err = tx.Exec(ctx, `UPDATE rules SET status='SUPERSEDED' WHERE rule_id=$1 AND status='ACTIVE' AND version<>$2`, s("ruleId"), num("version")); err == nil {
			_, err = tx.Exec(ctx, `UPDATE rules SET status='ACTIVE' WHERE rule_id=$1 AND version=$2`, s("ruleId"), num("version"))
		}
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO checkpoint(id,last_block) VALUES(1,$1) ON CONFLICT (id) DO UPDATE SET last_block=GREATEST(checkpoint.last_block,$1)`, blk); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

var dumps = []string{
	"SELECT * FROM batches ORDER BY id", "SELECT * FROM lots ORDER BY id",
	"SELECT * FROM custody ORDER BY lot_id, seq", "SELECT * FROM transfers ORDER BY id",
	"SELECT * FROM rules ORDER BY rule_id, version", "SELECT txid,block,name,payload FROM events ORDER BY block, txid",
}

// digest is a SHA-256 over all derived tables in a canonical order.
func digest(ctx context.Context, pool *pgxpool.Pool) string {
	h := sha256.New()
	for _, q := range dumps {
		rows, err := pool.Query(ctx, q)
		must(err)
		for rows.Next() {
			v, err := rows.Values()
			must(err)
			b, _ := json.Marshal(v)
			h.Write(b)
		}
		rows.Close()
	}
	return hex.EncodeToString(h.Sum(nil))
}

func eval(c *client.Contract, fn string, a ...string) (map[string]any, error) {
	out, err := c.EvaluateTransaction(fn, a...)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(out, &m)
}

// verify compares the view with the chaincode state. Returns the process exit code.
func verify(ctx context.Context, pool *pgxpool.Pool, c *client.Contract, idsFile string) int {
	bad, checked := 0, 0
	fail := func(f string, a ...any) { bad++; fmt.Printf("MISMATCH "+f+"\n", a...) }

	rows, err := pool.Query(ctx, `SELECT id,batch_id,bottler,custodian,state,(SELECT count(*) FROM custody WHERE lot_id=lots.id) FROM lots`)
	must(err)
	type lot struct {
		id, batch, bottler, cust, state string
		hist                            int64
	}
	var lots []lot
	for rows.Next() {
		var l lot
		must(rows.Scan(&l.id, &l.batch, &l.bottler, &l.cust, &l.state, &l.hist))
		lots = append(lots, l)
	}
	rows.Close()
	for _, l := range lots {
		m, err := eval(c, "GetLot", l.id)
		if err != nil {
			fail("lot %s in the view but not readable on the ledger: %v", l.id, err)
			continue
		}
		checked++
		hist, _ := m["history"].([]any)
		if m["custodian"] != l.cust || m["state"] != l.state || m["oilBatchId"] != l.batch || m["bottler"] != l.bottler || int64(len(hist)) != l.hist {
			fail("lot %s view=(%s,%s,hist %d) ledger=(%v,%v,hist %d)", l.id, l.cust, l.state, l.hist, m["custodian"], m["state"], len(hist))
		}
	}
	rows, err = pool.Query(ctx, `SELECT id,state,COALESCE(rule_id,''),COALESCE(rule_version,0),COALESCE(laboratory,'') FROM batches`)
	must(err)
	type batch struct {
		id, state, rule, lab string
		ver                  int64
	}
	var bs []batch
	for rows.Next() {
		var b batch
		must(rows.Scan(&b.id, &b.state, &b.rule, &b.ver, &b.lab))
		bs = append(bs, b)
	}
	rows.Close()
	for _, b := range bs {
		m, err := eval(c, "GetOilBatch", b.id)
		if err != nil {
			fail("batch %s in the view but not readable on the ledger: %v", b.id, err)
			continue
		}
		checked++
		if m["state"] != b.state {
			fail("batch %s view=%s ledger=%v", b.id, b.state, m["state"])
		}
		if cert, ok := m["certification"].(map[string]any); ok {
			if cert["ruleId"] != b.rule || int64(cert["ruleVersion"].(float64)) != b.ver || cert["laboratory"] != b.lab {
				fail("batch %s certification differs", b.id)
			}
		} else if b.state == "TESTED" {
			fail("batch %s TESTED in the view but has no certification on the ledger", b.id)
		}
	}
	// completeness: every id the test harness created must be in the view
	if idsFile != "" {
		data, err := os.ReadFile(idsFile)
		must(err)
		for _, ln := range strings.Fields(string(data)) {
			kind, id, _ := strings.Cut(ln, ":")
			tbl := map[string]string{"lot": "lots", "batch": "batches"}[kind]
			if tbl == "" {
				continue
			}
			var n int
			must(pool.QueryRow(ctx, "SELECT count(*) FROM "+tbl+" WHERE id=$1", id).Scan(&n))
			checked++
			if n == 0 {
				fail("%s %s exists on the ledger (harness) but is missing from the view", kind, id)
			}
		}
	}
	fmt.Printf("verified %d objects, %d mismatches\n", checked, bad)
	if bad > 0 || checked == 0 {
		return 1
	}
	return 0
}

func serve(pool *pgxpool.Pool, addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("/v1/stats", func(w http.ResponseWriter, r *http.Request) {
		var ev, lots, bs, blk int64
		_ = pool.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM events),(SELECT count(*) FROM lots),(SELECT count(*) FROM batches),COALESCE((SELECT last_block FROM checkpoint WHERE id=1),0)`).Scan(&ev, &lots, &bs, &blk)
		json.NewEncoder(w).Encode(map[string]int64{"events": ev, "lots": lots, "batches": bs, "lastBlock": blk})
	})
	// GET /v1/lots?custodian=RetailerMSP&state=AT_RETAILER  (parameterised; no string building)
	mux.HandleFunc("/v1/lots", func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `SELECT id,batch_id,custodian,state FROM lots
			WHERE ($1='' OR custodian=$1) AND ($2='' OR state=$2) ORDER BY id LIMIT 200`, r.URL.Query().Get("custodian"), r.URL.Query().Get("state"))
		if err != nil {
			http.Error(w, "query failed", 500)
			return
		}
		defer rows.Close()
		out := []map[string]string{}
		for rows.Next() {
			var a, b, c, d string
			if rows.Scan(&a, &b, &c, &d) == nil {
				out = append(out, map[string]string{"lotId": a, "oilBatchId": b, "custodian": c, "state": d})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	log.Printf("indexer search API on http://%s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}

var _ = pgx.ErrNoRows
