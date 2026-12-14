// Package api serves the explorer's JSON API and the embedded web UI.
//
// Every response carries X-Indexed-Height. Committed blocks never change (BFT
// finality), so found blocks and transactions are served as immutable; lookups
// the node knows about but the index has not reached yet return 404 "syncing"
// with no-store so the UI retries instead of showing "not found".
package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wanchain/pure-pq-explorer/chain"
	"github.com/wanchain/pure-pq-explorer/rpc"
	"github.com/wanchain/pure-pq-explorer/store"
)

type HeadSource interface {
	NodeHead() uint64
	EpochLength() uint64
}

type Server struct {
	db       *store.Store
	node     *rpc.Client
	heads    HeadSource
	web      fs.FS     // built UI (may be nil)
	Gate     *Gate     // Turnstile session gate (nil or no secret: open API)
	Verifier *Verifier // contract source verification (nil: disabled)
	MaxLag   uint64
	log      *slog.Logger
	timeout  time.Duration
}

func New(db *store.Store, node *rpc.Client, heads HeadSource, web fs.FS) *Server {
	return &Server{db: db, node: node, heads: heads, web: web, MaxLag: 10, timeout: 10 * time.Second,
		log: slog.Default().With("module", "api")}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("POST /api/session", s.session)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/blocks", s.blocks)
	mux.HandleFunc("GET /api/blocks/{id}", s.block)
	mux.HandleFunc("GET /api/txs", s.txs)
	mux.HandleFunc("GET /api/txs/{hash}", s.tx)
	mux.HandleFunc("GET /api/addresses/{addr}", s.address)
	mux.HandleFunc("GET /api/addresses/{addr}/txs", s.addressTxs)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/addresses/{addr}/transfers", s.addressTransfers)
	mux.HandleFunc("GET /api/tokens", s.tokens)
	mux.HandleFunc("GET /api/tokens/{addr}", s.token)
	mux.HandleFunc("GET /api/tokens/{addr}/transfers", s.tokenTransfers)
	mux.HandleFunc("GET /api/tokens/{addr}/holders", s.tokenHolders)
	mux.HandleFunc("GET /api/token-transfers", s.tokenTransfers)
	mux.HandleFunc("GET /api/validators", s.validators)
	mux.HandleFunc("GET /api/validators/{addr}", s.validator)
	mux.HandleFunc("GET /api/epochs", s.epochs)
	mux.HandleFunc("GET /api/epochs/{n}", s.epoch)
	mux.HandleFunc("GET /api/contracts/{addr}", s.contract)
	mux.HandleFunc("POST /api/contracts/{addr}/verify", s.verifyContract)
	mux.HandleFunc("POST /api/contracts/{addr}/call", s.contractCall)
	mux.HandleFunc("GET /api/charts", s.charts)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { s.fail(w, http.StatusNotFound, "unknown endpoint") })
	if s.web != nil {
		mux.Handle("/", spa(s.web))
	}
	return s.withHeight(s.Gate.middleware(mux))
}

// ---- helpers -------------------------------------------------------------------

var (
	reHash = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)
	reAddr = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	reNum  = regexp.MustCompile(`^[0-9]{1,19}$`)
)

func (s *Server) withHeight(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if h, err := s.db.IndexedHeight(r.Context()); err == nil {
				w.Header().Set("X-Indexed-Height", strconv.FormatInt(h, 10))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, cache string, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if cache != "" {
		w.Header().Set("Cache-Control", cache)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

const (
	cacheImmutable = "public, max-age=31536000, immutable"
	cacheShort     = "public, max-age=2"
	cacheAddress   = "public, max-age=5"
	cacheNone      = "no-store"
)

func (s *Server) fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, cacheNone, map[string]string{"error": msg})
}

func (s *Server) syncing(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, cacheNone, map[string]interface{}{"error": "syncing", "syncing": true})
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "err", err)
	s.fail(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), s.timeout)
}

func limitParam(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return 20
	}
	if n > 100 {
		return 100
	}
	return n
}

func cursorParam(r *http.Request) (store.Cursor, bool) {
	v := r.URL.Query().Get("before")
	if v == "" {
		return store.Latest, true
	}
	return store.ParseCursor(v)
}

func indexes(bitmapHex string) []int {
	bm, err := hex.DecodeString(strings.TrimPrefix(bitmapHex, "0x"))
	if err != nil {
		return nil
	}
	out := []int{}
	for i := 0; i < len(bm)*8; i++ {
		if bm[i/8]&(1<<(uint(i)%8)) != 0 {
			out = append(out, i)
		}
	}
	return out
}

// ---- handlers --------------------------------------------------------------------

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	h, err := s.db.IndexedHeight(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	node := s.heads.NodeHead()
	var lag uint64
	if int64(node) > h {
		lag = uint64(int64(node) - h)
	}
	st := http.StatusOK
	if lag > s.MaxLag {
		st = http.StatusServiceUnavailable
	}
	writeJSON(w, st, cacheNone, map[string]interface{}{"indexedHeight": h, "nodeHeight": node, "lag": lag, "ok": st == http.StatusOK})
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	h, nb, nt, na, err := s.db.Totals(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]interface{}{"indexedHeight": h, "nodeHeight": s.heads.NodeHead(),
		"blocksTotal": nb, "txsTotal": nt, "addressesTotal": na}
	if first, last, txs, err := s.db.RecentBlockStats(ctx, 100); err == nil && first != nil && last.Time > first.Time {
		span := float64(last.Time - first.Time)
		out["avgBlockTime"] = span / float64(last.Number-first.Number)
		out["tps"] = float64(txs) / span
	}
	// Live data from the node; the page still works if these fail.
	var info, cons interface{}
	if err := s.node.Call(ctx, &info, "pq_chainInfo"); err == nil {
		out["chain"] = info
	}
	if err := s.node.Call(ctx, &cons, "pq_consensusStatus"); err == nil {
		out["consensus"] = cons
	}
	if v, err := s.node.Validators(ctx); err == nil {
		out["validators"] = v
	}
	writeJSON(w, http.StatusOK, cacheShort, out)
}

func (s *Server) blocks(w http.ResponseWriter, r *http.Request) {
	before := uint64(1 << 62)
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			s.fail(w, http.StatusBadRequest, "bad before")
			return
		}
		before = n
	}
	list, err := s.db.Blocks(r.Context(), before, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]interface{}{"blocks": list}
	if len(list) > 0 && list[len(list)-1].Number > 0 {
		out["next"] = strconv.FormatUint(list[len(list)-1].Number, 10)
	}
	writeJSON(w, http.StatusOK, cacheShort, out)
}

func (s *Server) block(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	id := r.PathValue("id")
	var b *store.Block
	var err error
	switch {
	case reNum.MatchString(id):
		n, _ := strconv.ParseUint(id, 10, 64)
		b, err = s.db.BlockByNumber(ctx, n)
		if errors.Is(err, store.ErrNotFound) {
			if n <= s.heads.NodeHead() {
				s.syncing(w)
			} else {
				s.fail(w, http.StatusNotFound, "block not found")
			}
			return
		}
	case reHash.MatchString(id):
		b, err = s.db.BlockByHash(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			var nb map[string]interface{}
			if s.node.Call(ctx, &nb, "eth_getBlockByHash", id, false) == nil && nb != nil {
				s.syncing(w)
			} else {
				s.fail(w, http.StatusNotFound, "block not found")
			}
			return
		}
	default:
		s.fail(w, http.StatusBadRequest, "expected a block number or 32-byte hash")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	txs, err := s.db.TxsInBlock(ctx, b.Number)
	if err != nil {
		s.internal(w, err)
		return
	}

	// Who signed this block's commit certificate: recorded permanently in the
	// child's header (parentSigners). The newest block has no child yet, so ask
	// the node for the certificate it holds. Indexes refer to the validator set
	// of the block's epoch.
	L := s.heads.EpochLength()
	ep := chain.EpochOf(b.Number, L)
	cert := map[string]interface{}{"source": "pending"}
	cache := cacheImmutable
	if child, err := s.db.BlockByNumber(ctx, b.Number+1); err == nil {
		cert = map[string]interface{}{"source": "childHeader", "signers": s.signerList(r, indexes(child.ParentSigners), ep)}
	} else {
		cache = cacheShort // the certificate may still change
	}
	// Full certificates survive only for anchors (every 128 blocks, each
	// epoch's last block) and the head.
	var c struct {
		Round         uint64 `json:"round"`
		Size          uint64 `json:"size"`
		SignerIndexes []int  `json:"signerIndexes"`
	}
	var raw map[string]interface{}
	if s.node.Call(ctx, &raw, "pq_getCommitCert", "0x"+strconv.FormatUint(b.Number, 16)) == nil && raw != nil {
		if js, err := json.Marshal(raw); err == nil && json.Unmarshal(js, &c) == nil {
			cert["stored"] = true
			cert["round"], cert["size"] = c.Round, c.Size
			if cert["source"] == "pending" {
				cert["source"] = "node"
				cert["signers"] = s.signerList(r, c.SignerIndexes, ep)
			}
		}
	}
	cert["anchor"] = isAnchor(b.Number, L)
	if b.Number == 0 {
		cert = map[string]interface{}{"source": "genesis"}
	}
	var parentSigners []map[string]interface{}
	if b.Number > 0 {
		parentSigners = s.signerList(r, indexes(b.ParentSigners), chain.EpochOf(b.Number-1, L))
	}
	writeJSON(w, http.StatusOK, cache, map[string]interface{}{
		"block": b, "txs": txs, "parentSigners": parentSigners, "commit": cert, "epoch": ep,
	})
}

func (s *Server) txs(w http.ResponseWriter, r *http.Request) {
	c, ok := cursorParam(r)
	if !ok {
		s.fail(w, http.StatusBadRequest, "bad before cursor")
		return
	}
	list, err := s.db.Txs(r.Context(), c, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheShort, txPage(list, limitParam(r)))
}

func txPage(list []*store.Tx, limit int) map[string]interface{} {
	out := map[string]interface{}{"txs": list}
	if len(list) == limit {
		last := list[len(list)-1]
		out["next"] = store.Cursor{Block: last.Block, Index: last.Index}.String()
	}
	return out
}

func (s *Server) tx(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	h := r.PathValue("hash")
	if !reHash.MatchString(h) {
		s.fail(w, http.StatusBadRequest, "expected a 32-byte transaction hash")
		return
	}
	t, err := s.db.TxByHash(ctx, h)
	if errors.Is(err, store.ErrNotFound) {
		var nt map[string]interface{}
		if s.node.Call(ctx, &nt, "eth_getTransactionByHash", h) == nil && nt != nil {
			s.syncing(w) // pending in the pool or not indexed yet
		} else {
			s.fail(w, http.StatusNotFound, "transaction not found")
		}
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	// Bulky fields (input, public key, logs) are read live from the node rather
	// than stored in the index.
	// The signature comes from pqnode versions that return it; without it (or
	// without the node) the response is cached only briefly.
	out := map[string]interface{}{"tx": t}
	cache := cacheShort
	var nt rpc.Tx
	if err := s.node.Call(ctx, &nt, "eth_getTransactionByHash", h); err == nil {
		out["input"] = nt.Input
		out["publicKey"] = nt.PublicKey
		if nt.Signature != "" {
			out["signature"] = nt.Signature
			cache = cacheImmutable
		}
	}
	if rc, err := s.node.Receipt(ctx, h); err == nil && rc != nil {
		out["logs"] = rc.Logs
	}
	if tt, err := s.db.TxTransfers(ctx, h); err == nil {
		out["tokenTransfers"] = tt
	}
	writeJSON(w, http.StatusOK, cache, out)
}

func (s *Server) address(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	addr := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	out := map[string]interface{}{"address": addr}
	a, err := s.db.Address(ctx, addr)
	switch {
	case errors.Is(err, store.ErrNotFound):
		out["firstBlock"], out["txCount"], out["isContract"] = nil, 0, false
	case err != nil:
		s.internal(w, err)
		return
	default:
		out["firstBlock"], out["txCount"], out["isContract"], out["creatorTx"] = a.FirstBlock, a.TxCount, a.IsContract, a.CreatorTx
	}
	var bal, nonce, code string
	if err := s.node.Call(ctx, &bal, "eth_getBalance", addr, "latest"); err == nil {
		out["balance"] = hexToDec(bal)
	}
	if err := s.node.Call(ctx, &nonce, "eth_getTransactionCount", addr, "latest"); err == nil {
		out["nonce"] = hexToDec(nonce)
	}
	if err := s.node.Call(ctx, &code, "eth_getCode", addr, "latest"); err == nil {
		c := strings.TrimPrefix(code, "0x")
		out["codeSize"] = len(c) / 2
		if len(c) > 0 {
			out["isContract"] = true
		}
	}
	if n, err := s.db.ProposedCount(ctx, addr); err == nil && n > 0 {
		out["blocksProposed"] = n
	}
	if hs, err := s.db.Holdings(ctx, addr); err == nil {
		out["holdings"] = hs
	}
	if t, err := s.db.Token(ctx, addr); err == nil {
		out["token"] = t
	}
	if vc, err := s.Verifier.Load(addr); err == nil {
		out["verified"] = map[string]string{"name": vc.Name, "match": vc.Match, "compiler": vc.Compiler}
	}
	writeJSON(w, http.StatusOK, cacheAddress, out)
}

func (s *Server) addressTxs(w http.ResponseWriter, r *http.Request) {
	addr := r.PathValue("addr")
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	c, ok := cursorParam(r)
	if !ok {
		s.fail(w, http.StatusBadRequest, "bad before cursor")
		return
	}
	list, err := s.db.AddressTxs(r.Context(), addr, c, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheAddress, txPage(list, limitParam(r)))
}

// search classifies the query by shape: block number, 32-byte hash (transaction
// first, then block), or 20-byte address.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	q = strings.ReplaceAll(q, ",", "")
	if !strings.HasPrefix(q, "0x") && (len(q) == 40 || len(q) == 64) {
		if _, err := hex.DecodeString(q); err == nil {
			q = "0x" + q
		}
	}
	found := func(kind, id string) {
		writeJSON(w, http.StatusOK, cacheNone, map[string]string{"type": kind, "id": id})
	}
	switch {
	case reNum.MatchString(q):
		n, _ := strconv.ParseUint(q, 10, 64)
		if h, _ := s.db.IndexedHeight(ctx); int64(n) <= h || n <= s.heads.NodeHead() {
			found("block", strconv.FormatUint(n, 10))
			return
		}
	case reHash.MatchString(q):
		q = strings.ToLower(q)
		if _, err := s.db.TxByHash(ctx, q); err == nil {
			found("tx", q)
			return
		}
		if b, err := s.db.BlockByHash(ctx, q); err == nil {
			found("block", strconv.FormatUint(b.Number, 10))
			return
		}
		var nt map[string]interface{}
		if s.node.Call(ctx, &nt, "eth_getTransactionByHash", q) == nil && nt != nil {
			found("tx", q)
			return
		}
	case reAddr.MatchString(q):
		found("address", strings.ToLower(q))
		return
	}
	s.fail(w, http.StatusNotFound, "nothing matches the query")
}

func hexToDec(h string) string {
	v, ok := new(big.Int).SetString(strings.TrimPrefix(h, "0x"), 16)
	if !ok {
		return "0"
	}
	return v.String()
}

// spa serves the built UI; unknown paths get index.html so client-side routes work.
func spa(web fs.FS) http.Handler {
	files := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if f, err := web.Open(p); err == nil {
				f.Close()
				if strings.HasPrefix(p, "assets/") { // file names carry a content hash
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, web, "index.html")
	})
}
