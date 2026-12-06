// Package indexer copies blocks from the local archive node into the store, one
// block per database transaction. BFT blocks are final when committed, so the
// indexer only appends: there are no reorgs to handle.
package indexer

import (
	"context"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wanchain/pure-pq-explorer/chain"
	"github.com/wanchain/pure-pq-explorer/rpc"
	"github.com/wanchain/pure-pq-explorer/store"
)

const (
	ValidatorSysAddress = chain.ValidatorSysAddress
	EvidenceAddress     = chain.EvidenceAddress
)

type Indexer struct {
	node     *rpc.Client
	db       *store.Store
	poll     time.Duration
	workers  int
	nodeHead atomic.Uint64
	log      *slog.Logger

	epochLength   atomic.Uint64   // from the node; 0 disables epoch records
	knownTokens   map[string]bool // token contracts already in the store
	noEpochValset bool            // node lacks pq_getValidators(epoch); warned once
}

func New(node *rpc.Client, db *store.Store, poll time.Duration) *Indexer {
	return &Indexer{node: node, db: db, poll: poll, workers: 8, knownTokens: map[string]bool{},
		log: slog.Default().With("module", "indexer")}
}

// EpochLength is the chain's epoch length in blocks (0 until known).
func (ix *Indexer) EpochLength() uint64 { return ix.epochLength.Load() }

// NodeHead is the node's latest block number as last seen by the indexer.
func (ix *Indexer) NodeHead() uint64 { return ix.nodeHead.Load() }

// CheckGenesis makes sure the database belongs to the node's chain. An empty
// database records the node's genesis hash.
func (ix *Indexer) CheckGenesis(ctx context.Context) error {
	g, err := ix.node.BlockByNumber(ctx, 0)
	if err != nil {
		return fmt.Errorf("read genesis from node: %w", err)
	}
	if g == nil {
		return fmt.Errorf("node has no genesis block")
	}
	if v, err := ix.node.Validators(ctx); err == nil {
		ix.epochLength.Store(v.EpochLength)
	} else {
		ix.log.Warn("cannot read epoch length; validator and reward records disabled", "err", err)
	}
	have, err := ix.db.Meta(ctx, "genesis")
	if err != nil {
		return err
	}
	if have == "" {
		return ix.db.SetMeta(ctx, "genesis", strings.ToLower(g.Hash))
	}
	if have != strings.ToLower(g.Hash) {
		return fmt.Errorf("database was built for genesis %s but the node's genesis is %s; use a new --db", have, g.Hash)
	}
	return nil
}

// Run indexes until ctx is cancelled. Transient node errors are logged and retried.
func (ix *Indexer) Run(ctx context.Context) error {
	if err := ix.CheckGenesis(ctx); err != nil {
		return err
	}
	for {
		err := ix.catchUp(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			ix.log.Warn("indexing paused", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(ix.poll):
		}
	}
}

// catchUp indexes every block the node has that the store does not.
func (ix *Indexer) catchUp(ctx context.Context) error {
	head, err := ix.node.BlockNumber(ctx)
	if err != nil {
		return err
	}
	ix.nodeHead.Store(head)
	h, err := ix.db.IndexedHeight(ctx)
	if err != nil {
		return err
	}
	for n := uint64(h + 1); n <= head; n++ {
		if ctx.Err() != nil {
			return nil
		}
		if err := ix.IndexBlock(ctx, n); err != nil {
			return err
		}
		if n%1000 == 0 || n == head {
			ix.log.Debug("indexed", "number", n, "nodeHead", head)
		}
	}
	return nil
}

// IndexBlock fetches block n with its receipts and writes it.
func (ix *Indexer) IndexBlock(ctx context.Context, n uint64) error {
	b, err := ix.node.BlockByNumber(ctx, n)
	if err != nil {
		return fmt.Errorf("block %d: %w", n, err)
	}
	if b == nil {
		return fmt.Errorf("node does not have block %d: the explorer needs an archive node (pqnode --mode archive)", n)
	}
	receipts := make([]*rpc.Receipt, len(b.Transactions))
	errs := make([]error, len(b.Transactions))
	var wg sync.WaitGroup
	sem := make(chan struct{}, ix.workers)
	for i := range b.Transactions {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			receipts[i], errs[i] = ix.node.Receipt(ctx, b.Transactions[i].Hash)
			if errs[i] == nil && receipts[i] == nil {
				errs[i] = fmt.Errorf("no receipt")
			}
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			return fmt.Errorf("receipt of %s: %w", b.Transactions[i].Hash, e)
		}
	}
	blk, txs := Convert(b, receipts)
	d, err := ix.enrich(ctx, b, receipts, blk, txs)
	if err != nil {
		return fmt.Errorf("block %d: %w", n, err)
	}
	return ix.db.WriteBlockData(ctx, d)
}

// Convert maps node JSON to store rows. Addresses and hashes are lower-cased.
func Convert(b *rpc.Block, receipts []*rpc.Receipt) (*store.Block, []*store.Tx) {
	blk := &store.Block{
		Number: uint64(b.Number), Hash: lc(b.Hash), ParentHash: lc(b.ParentHash), Time: uint64(b.Timestamp),
		Proposer: lc(b.Miner), TxCount: len(b.Transactions), GasUsed: uint64(b.GasUsed), GasLimit: uint64(b.GasLimit),
		Size: uint64(b.Size), StateRoot: lc(b.StateRoot), ParentSigners: lc(b.ParentSigners),
	}
	txs := make([]*store.Tx, len(b.Transactions))
	for i, t := range b.Transactions {
		r := receipts[i]
		input := strings.TrimPrefix(t.Input, "0x")
		row := &store.Tx{
			Hash: lc(t.Hash), Block: blk.Number, Index: i, Time: blk.Time, From: lc(t.From), To: lcp(t.To),
			ContractAddr: lcp(r.ContractAddress), Value: hexToDec(t.Value), Nonce: uint64(t.Nonce), Gas: uint64(t.Gas),
			GasPrice: hexToDec(t.GasPrice), GasUsed: uint64(r.GasUsed), Status: int(r.Status), SigAlg: t.SigAlg,
			SigSize: int(t.SigSize), PubKeySize: len(strings.TrimPrefix(t.PublicKey, "0x")) / 2, Size: int(t.Size),
			InputSize: len(input) / 2, LogCount: len(r.Logs),
		}
		switch {
		case t.To == nil:
			row.Kind = "create"
		case lc(*t.To) == ValidatorSysAddress:
			row.Kind = "valset"
		case lc(*t.To) == EvidenceAddress:
			row.Kind = "evidence"
		case len(input) == 0:
			row.Kind = "transfer"
		default:
			row.Kind = "call"
		}
		if row.Kind == "call" && len(input) >= 8 {
			row.Method = "0x" + strings.ToLower(input[:8])
		}
		txs[i] = row
	}
	return blk, txs
}

func lc(s string) string { return strings.ToLower(s) }

func lcp(s *string) *string {
	if s == nil {
		return nil
	}
	v := lc(*s)
	return &v
}

func hexToDec(h string) string {
	v, ok := new(big.Int).SetString(strings.TrimPrefix(h, "0x"), 16)
	if !ok {
		return "0"
	}
	return v.String()
}
