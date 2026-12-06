package indexer

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/wanchain/pure-pq-explorer/chain"
	"github.com/wanchain/pure-pq-explorer/rpc"
	"github.com/wanchain/pure-pq-explorer/store"
)

// enrich derives the phase-2 records of a block: ERC-20 transfers and new
// tokens, validator events from system transactions, the epoch's validator set
// and, on an epoch's last block, the settlement read from the incentive state.
func (ix *Indexer) enrich(ctx context.Context, b *rpc.Block, receipts []*rpc.Receipt, blk *store.Block, txs []*store.Tx) (*store.BlockData, error) {
	d := &store.BlockData{Block: blk, Txs: txs}
	n := blk.Number

	// ERC-20 transfers (logs only exist for successful transactions).
	newTok := map[string]bool{}
	for i, r := range receipts {
		for _, l := range r.Logs {
			tr, ok := chain.ParseTransfer(l.Topics, l.Data)
			if !ok {
				continue
			}
			tok := strings.ToLower(l.Address)
			d.Transfers = append(d.Transfers, &store.TokenTransfer{Block: n, TxIndex: i, LogIdx: int(l.LogIndex),
				TxHash: txs[i].Hash, Token: tok, From: tr.From, To: tr.To, Amount: tr.Amount.String(), Time: blk.Time})
			if !ix.knownTokens[tok] && !newTok[tok] {
				if _, err := ix.db.Token(ctx, tok); err == nil {
					ix.knownTokens[tok] = true
				} else {
					newTok[tok] = true
				}
			}
		}
	}
	for tok := range newTok {
		t, err := ix.tokenMeta(ctx, tok, n)
		if err != nil {
			return nil, err
		}
		d.NewTokens = append(d.NewTokens, t)
	}

	// Validator changes and double-sign evidence (system transactions).
	for i, t := range txs {
		if t.Status != 1 || (t.Kind != "valset" && t.Kind != "evidence") {
			continue
		}
		data, err := hex.DecodeString(strings.TrimPrefix(b.Transactions[i].Input, "0x"))
		if err != nil {
			continue
		}
		ev := &store.ValidatorEvent{Block: n, TxIndex: i, TxHash: t.Hash, Time: blk.Time, Epoch: chain.EpochOf(n, ix.EpochLength())}
		if t.Kind == "valset" {
			c, err := chain.DecodeValidatorChange(data)
			if err != nil {
				ix.log.Warn("undecodable validator change", "tx", t.Hash, "err", err)
				continue
			}
			ev.Kind, ev.Validator = c.Op, c.Validator
			ev.Detail = fmt.Sprintf("%d approvals; takes effect from epoch %d", c.Approvals, c.Epoch+1)
		} else {
			e, err := chain.DecodeEvidence(data)
			if err != nil {
				ix.log.Warn("undecodable evidence", "tx", t.Hash, "err", err)
				continue
			}
			ev.Kind, ev.Validator = "slash", e.Validator
			ev.Detail = fmt.Sprintf("double sign at height %d round %d", e.Height, e.Round)
		}
		d.Events = append(d.Events, ev)
	}

	if ix.EpochLength() == 0 {
		return d, nil
	}
	// The validator set signing this block's epoch.
	e := chain.EpochOf(n, ix.EpochLength())
	vs, err := ix.db.Valset(ctx, e)
	if errors.Is(err, store.ErrNotFound) {
		vs, err = ix.fetchValset(ctx, e, n)
		if err != nil {
			return nil, err
		}
		d.Valset = vs
	} else if err != nil {
		return nil, err
	}

	// Settlement on the epoch's last block, read from the state after it.
	if vs != nil && chain.IsEpochEnd(n, ix.EpochLength()) {
		if err := ix.settlement(ctx, d, vs, e, n); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func (ix *Indexer) fetchValset(ctx context.Context, e, n uint64) (*store.Valset, error) {
	var v *rpc.Validators
	var err error
	if !ix.noEpochValset {
		v, err = ix.node.ValidatorsAt(ctx, e)
		var rerr *rpc.Error
		if errors.As(err, &rerr) && strings.Contains(rerr.Message, "too many arguments") {
			ix.noEpochValset = true
			ix.log.Warn("node does not support pq_getValidators(epoch); only the current epoch's validators are recorded (upgrade pqnode)")
		} else if err != nil {
			return nil, fmt.Errorf("validator set of epoch %d: %w", e, err)
		}
	}
	if ix.noEpochValset {
		cur, err := ix.node.Validators(ctx)
		if err != nil {
			return nil, err
		}
		if cur.Epoch != e && !(n == ix.NodeHead() && cur.Epoch == e+1) {
			return nil, nil // historical epoch: unknown on this node
		}
		v = cur
		v.Epoch = e
	}
	out := &store.Valset{Epoch: e, Quorum: v.Quorum}
	for _, x := range v.Validators {
		out.Validators = append(out.Validators, store.ValidatorInfo{Address: strings.ToLower(x.Address), Alg: x.Alg, NodeID: strings.ToLower(x.NodeID)})
	}
	return out, nil
}

func (ix *Indexer) storageNum(ctx context.Context, addr, slot string, n uint64) (*big.Int, error) {
	v, err := ix.node.StorageAt(ctx, addr, slot, n)
	if err != nil {
		return nil, err
	}
	x, ok := new(big.Int).SetString(strings.TrimPrefix(v, "0x"), 16)
	if !ok {
		return new(big.Int), nil
	}
	return x, nil
}

func (ix *Indexer) settlement(ctx context.Context, d *store.BlockData, vs *store.Valset, e, n uint64) error {
	blocks, err := ix.storageNum(ctx, chain.RewardsAddress, chain.BlocksSlot(e), n)
	if err != nil {
		return fmt.Errorf("epoch %d blocks: %w", e, err)
	}
	burned, err := ix.storageNum(ctx, chain.RewardsAddress, chain.BurnedSlot(), n)
	if err != nil {
		return err
	}
	total := new(big.Int)
	for i, v := range vs.Validators {
		r := &store.EpochReward{Epoch: e, Validator: v.Address, Index: i, Blocks: blocks.Uint64()}
		vals := make([]*big.Int, 5)
		for k, q := range [][2]string{
			{chain.RewardsAddress, chain.LastRewardSlot(v.Address)},
			{chain.RewardsAddress, chain.ParticipationSlot(e, v.Address)},
			{chain.BondAddress, chain.BondSlot(v.Address)},
			{chain.RewardsAddress, chain.JailSlot(v.Address)},
			{chain.RewardsAddress, chain.InactiveSlot(v.Address)},
		} {
			if vals[k], err = ix.storageNum(ctx, q[0], q[1], n); err != nil {
				return fmt.Errorf("epoch %d records of %s: %w", e, v.Address, err)
			}
		}
		r.Reward, r.Participation, r.Bond = vals[0].String(), vals[1].Uint64(), vals[2].String()
		r.Jailed = vals[3].Uint64() >= e+1 // stored as last jailed epoch + 1
		r.Inactive = vals[4].Uint64() == e+1
		total.Add(total, vals[0])
		d.Rewards = append(d.Rewards, r)
	}
	d.Epoch = &store.Epoch{Epoch: e, EndBlock: n, Blocks: blocks.Uint64(), RewardTotal: total.String(), BurnedTotal: burned.String(), Time: d.Block.Time}
	return nil
}

func (ix *Indexer) tokenMeta(ctx context.Context, tok string, n uint64) (*store.Token, error) {
	t := &store.Token{Addr: tok, FirstBlock: n}
	call := func(sel string) string {
		out, err := ix.node.CallAt(ctx, tok, sel, n)
		if err != nil {
			return ""
		}
		return out
	}
	t.Name = chain.DecodeABIString(call(chain.SelName))
	t.Symbol = chain.DecodeABIString(call(chain.SelSymbol))
	if dec := chain.DecodeABIUint(call(chain.SelDecimals)); dec != nil && dec.IsUint64() && dec.Uint64() <= 77 {
		t.Decimals = int(dec.Uint64())
	}
	return t, nil
}
