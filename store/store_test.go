package store

import (
	"context"
	"fmt"
	"testing"
)

func strp(s string) *string { return &s }

func TestWriteAndPage(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir() + "/x.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if h, _ := s.IndexedHeight(ctx); h != -1 {
		t.Fatalf("empty height %d", h)
	}
	alice, bob, tok := "0xaa", "0xbb", "0xcc"
	for n := uint64(0); n < 10; n++ {
		b := &Block{Number: n, Hash: fmt.Sprintf("0xb%d", n), ParentHash: "0x", Time: 100 + n, Proposer: "0xv", StateRoot: "0x", ParentSigners: "0x01"}
		var txs []*Tx
		if n == 3 { // contract creation
			txs = append(txs, &Tx{Hash: "0xt3", Block: n, From: alice, ContractAddr: strp(tok), Value: "0", GasPrice: "1", Status: 1, Kind: "create"})
		}
		if n >= 5 { // two transfers per block
			for i := 0; i < 2; i++ {
				txs = append(txs, &Tx{Hash: fmt.Sprintf("0xt%d_%d", n, i), Block: n, Index: i, From: alice, To: strp(bob), Value: "5", GasPrice: "1", Status: 1, Kind: "transfer"})
			}
		}
		b.TxCount = len(txs)
		if err := s.WriteBlock(ctx, b, txs); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.WriteBlock(ctx, &Block{Number: 9, Hash: "0xdup", StateRoot: "0x"}, nil); err == nil {
		t.Fatal("duplicate block number accepted")
	}
	counts := map[string]uint64{"blocks": 10, "txs": 11, "addresses": 3}
	for k, want := range counts {
		if got, _ := s.Counter(ctx, k); got != want {
			t.Fatalf("counter %s = %d, want %d", k, got, want)
		}
	}
	a, _ := s.Address(ctx, alice)
	if a.TxCount != 11 || a.FirstBlock != 3 {
		t.Fatalf("alice %+v", a)
	}
	if c, _ := s.Address(ctx, tok); !c.IsContract || c.CreatorTx == nil || *c.CreatorTx != "0xt3" {
		t.Fatalf("token %+v", c)
	}
	// Cursor paging over 11 txs, 4 per page, must visit each once in order.
	var seen []string
	cur := Latest
	for {
		page, err := s.AddressTxs(ctx, alice, cur, 4)
		if err != nil {
			t.Fatal(err)
		}
		for _, tx := range page {
			seen = append(seen, tx.Hash)
		}
		if len(page) < 4 {
			break
		}
		cur = Cursor{Block: page[len(page)-1].Block, Index: page[len(page)-1].Index}
	}
	if len(seen) != 11 || seen[0] != "0xt9_1" || seen[10] != "0xt3" {
		t.Fatalf("paging %v", seen)
	}
	bl, _ := s.Blocks(ctx, 5, 3)
	if len(bl) != 3 || bl[0].Number != 4 || bl[2].Number != 2 {
		t.Fatalf("blocks before 5: %+v", bl)
	}
	if _, err := s.TxByHash(ctx, "0XT3"); err != nil {
		t.Fatal("lookup must be case-insensitive:", err)
	}
	if c, ok := ParseCursor("12-3"); !ok || c != (Cursor{12, 3}) {
		t.Fatal("cursor parse")
	}
}
