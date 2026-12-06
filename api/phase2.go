package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/wanchain/pure-pq-explorer/chain"
	"github.com/wanchain/pure-pq-explorer/store"
)

func pageParam(r *http.Request) int {
	p, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || p < 1 {
		return 1
	}
	return p
}

func transferPage(list []*store.TokenTransfer, limit int) map[string]interface{} {
	out := map[string]interface{}{"transfers": list}
	if len(list) == limit {
		l := list[len(list)-1]
		out["next"] = store.TransferCursor{Block: l.Block, TxIndex: l.TxIndex, Log: l.LogIdx}.String()
	}
	return out
}

func (s *Server) tokens(w http.ResponseWriter, r *http.Request) {
	limit, page := limitParam(r), pageParam(r)
	list, err := s.db.Tokens(r.Context(), (page-1)*limit, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	total, _ := s.db.Counter(r.Context(), "tokens")
	writeJSON(w, http.StatusOK, cacheAddress, map[string]interface{}{"tokens": list, "total": total, "page": page})
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	addr := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	t, err := s.db.Token(ctx, addr)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, http.StatusNotFound, "not an indexed ERC-20 token")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]interface{}{"token": t}
	var ret string
	if s.node.Call(ctx, &ret, "eth_call", map[string]string{"to": addr, "data": chain.SelTotalSupply}, "latest") == nil {
		if v := chain.DecodeABIUint(ret); v != nil {
			out["totalSupply"] = v.String()
		}
	}
	writeJSON(w, http.StatusOK, cacheAddress, out)
}

func (s *Server) tokenTransfers(w http.ResponseWriter, r *http.Request) {
	token := ""
	if a := r.PathValue("addr"); a != "" {
		if !reAddr.MatchString(a) {
			s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
			return
		}
		token = a
	}
	c, ok := store.ParseTransferCursor(r.URL.Query().Get("before"))
	if !ok {
		s.fail(w, http.StatusBadRequest, "bad before cursor")
		return
	}
	list, err := s.db.TokenTransfers(r.Context(), token, c, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheShort, transferPage(list, limitParam(r)))
}

func (s *Server) tokenHolders(w http.ResponseWriter, r *http.Request) {
	a := r.PathValue("addr")
	if !reAddr.MatchString(a) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	limit, page := limitParam(r), pageParam(r)
	list, err := s.db.Holders(r.Context(), a, (page-1)*limit, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheAddress, map[string]interface{}{"holders": list, "page": page, "more": len(list) == limit})
}

func (s *Server) addressTransfers(w http.ResponseWriter, r *http.Request) {
	a := r.PathValue("addr")
	if !reAddr.MatchString(a) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	c, ok := store.ParseTransferCursor(r.URL.Query().Get("before"))
	if !ok {
		s.fail(w, http.StatusBadRequest, "bad before cursor")
		return
	}
	list, err := s.db.AddressTransfers(r.Context(), a, c, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheAddress, transferPage(list, limitParam(r)))
}

// ---- validators & epochs ------------------------------------------------------------

func (s *Server) validators(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	out := map[string]interface{}{}
	var vals map[string]interface{}
	if err := s.node.Call(ctx, &vals, "pq_getValidators"); err == nil {
		out["set"] = vals
	}
	if status, err := s.validatorStatus(ctx); err == nil {
		out["status"] = status
	}
	// Indexed history per validator of the current set.
	type hist struct {
		Proposed    uint64 `json:"blocksProposed"`
		RewardTotal string `json:"rewardTotal"`
	}
	history := map[string]hist{}
	if set, ok := vals["validators"].([]interface{}); ok {
		for _, v := range set {
			m, _ := v.(map[string]interface{})
			a, _ := m["address"].(string)
			a = strings.ToLower(a)
			p, _ := s.db.ProposedCount(ctx, a)
			sum, _ := s.db.RewardSum(ctx, a)
			history[a] = hist{Proposed: p, RewardTotal: sum}
		}
	}
	out["history"] = history
	events, err := s.db.ValidatorEvents(ctx, "", 50)
	if err != nil {
		s.internal(w, err)
		return
	}
	out["events"] = events
	epochs, err := s.db.Epochs(ctx, 1<<62, 10)
	if err != nil {
		s.internal(w, err)
		return
	}
	out["epochs"] = epochs
	writeJSON(w, http.StatusOK, cacheShort, out)
}

func (s *Server) validator(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	a := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(a) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	rewards, err := s.db.ValidatorRewards(ctx, a, 100)
	if err != nil {
		s.internal(w, err)
		return
	}
	events, err := s.db.ValidatorEvents(ctx, a, 100)
	if err != nil {
		s.internal(w, err)
		return
	}
	proposed, _ := s.db.ProposedCount(ctx, a)
	sum, _ := s.db.RewardSum(ctx, a)
	out := map[string]interface{}{"address": a, "rewards": rewards, "events": events, "blocksProposed": proposed, "rewardTotal": sum}
	if status, err := s.validatorStatus(ctx); err == nil {
		vals, _ := status["validators"].([]interface{})
		for _, v := range vals {
			m, _ := v.(map[string]interface{})
			if addr, _ := m["address"].(string); strings.EqualFold(addr, a) {
				out["status"] = m
			}
		}
	}
	writeJSON(w, http.StatusOK, cacheShort, out)
}

func (s *Server) epochs(w http.ResponseWriter, r *http.Request) {
	before := uint64(1 << 62)
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			s.fail(w, http.StatusBadRequest, "bad before")
			return
		}
		before = n
	}
	list, err := s.db.Epochs(r.Context(), before, limitParam(r))
	if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]interface{}{"epochs": list}
	if len(list) == limitParam(r) && list[len(list)-1].Epoch > 0 {
		out["next"] = strconv.FormatUint(list[len(list)-1].Epoch, 10)
	}
	writeJSON(w, http.StatusOK, cacheShort, out)
}

func (s *Server) epoch(w http.ResponseWriter, r *http.Request) {
	e, err := strconv.ParseUint(r.PathValue("n"), 10, 64)
	if err != nil {
		s.fail(w, http.StatusBadRequest, "bad epoch")
		return
	}
	ctx := r.Context()
	list, err := s.db.Epochs(ctx, e+1, 1)
	if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]interface{}{"epoch": e}
	cache := cacheShort
	if len(list) == 1 && list[0].Epoch == e {
		out["settlement"] = list[0]
		rw, err := s.db.EpochRewards(ctx, e)
		if err != nil {
			s.internal(w, err)
			return
		}
		out["rewards"] = rw
		cache = cacheImmutable // settled epochs never change
	}
	if vs, err := s.db.Valset(ctx, e); err == nil {
		out["valset"] = vs
	} else if !errors.Is(err, store.ErrNotFound) {
		s.internal(w, err)
		return
	}
	if out["valset"] == nil && out["settlement"] == nil {
		s.fail(w, http.StatusNotFound, "epoch not indexed")
		return
	}
	writeJSON(w, http.StatusOK, cache, out)
}

// signerList maps bitmap indexes to the addresses of the epoch's validator set.
func (s *Server) signerList(r *http.Request, idx []int, epoch uint64) []map[string]interface{} {
	vs, _ := s.db.Valset(r.Context(), epoch)
	out := make([]map[string]interface{}, 0, len(idx))
	for _, i := range idx {
		m := map[string]interface{}{"index": i}
		if vs != nil && i < len(vs.Validators) {
			m["address"] = vs.Validators[i].Address
		}
		out = append(out, m)
	}
	return out
}

func isAnchor(n, epochLength uint64) bool {
	return n%128 == 0 || chain.IsEpochEnd(n, epochLength)
}

// validatorStatus fetches pq_getValidatorStatus keeping big integers exact:
// the node encodes bonds and rewards as JSON numbers (up to 1e20+), which
// float64 and JavaScript cannot represent, so they are passed on as strings.
func (s *Server) validatorStatus(ctx context.Context) (map[string]interface{}, error) {
	var raw json.RawMessage
	if err := s.node.Call(ctx, &raw, "pq_getValidatorStatus"); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]interface{}
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return stringifyNumbers(out).(map[string]interface{}), nil
}

func stringifyNumbers(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		for k, e := range x {
			x[k] = stringifyNumbers(e)
		}
	case []interface{}:
		for i, e := range x {
			x[i] = stringifyNumbers(e)
		}
	case json.Number:
		if _, err := x.Int64(); err == nil && len(x) < 16 {
			n, _ := x.Int64()
			return n
		}
		return x.String()
	}
	return v
}

// charts serves time series for the statistics page: ?unit=hour|day&limit=N.
func (s *Server) charts(w http.ResponseWriter, r *http.Request) {
	bucket, limit := uint64(86400), 90
	if r.URL.Query().Get("unit") == "hour" {
		bucket, limit = 3600, 72
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 1000 {
		limit = n
	}
	pts, err := s.db.Chart(r.Context(), bucket, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, "public, max-age=60", map[string]any{"bucket": bucket, "points": pts})
}
