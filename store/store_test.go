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

func TestTokenBalances(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tok, a, b := "0xt0", "0xaa", "0xbb"
	tr := func(n uint64, from, to, amt string) *TokenTransfer {
		return &TokenTransfer{Block: n, TxHash: fmt.Sprintf("0xh%d", n), Token: tok, From: from, To: to, Amount: amt}
	}
	write := func(n uint64, d *BlockData) {
		d.Block = &Block{Number: n, Hash: fmt.Sprintf("0xb%d", n), StateRoot: "0x", TxCount: 1}
		d.Txs = []*Tx{{Hash: fmt.Sprintf("0xh%d", n), Block: n, From: a, To: strp(tok), Value: "0", GasPrice: "1", Status: 1, Kind: "call"}}
		if err := s.WriteBlockData(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	write(1, &BlockData{NewTokens: []*Token{{Addr: tok, Symbol: "T", Decimals: 18, FirstBlock: 1}},
		Transfers: []*TokenTransfer{tr(1, ZeroAddress, a, "1000000000000000000000")}}) // mint 1000
	write(2, &BlockData{Transfers: []*TokenTransfer{tr(2, a, b, "250")}})
	tk, _ := s.Token(ctx, tok)
	if tk.HolderCount != 2 || tk.TransferCount != 2 {
		t.Fatalf("token %+v", tk)
	}
	h, _ := s.Holders(ctx, tok, 0, 10)
	if len(h) != 2 || h[0].Addr != a || h[0].Balance != "999999999999999999750" || h[1].Balance != "250" {
		t.Fatalf("holders %+v %+v", h[0], h[1])
	}
	write(3, &BlockData{Transfers: []*TokenTransfer{tr(3, b, ZeroAddress, "250")}}) // b burns everything
	if tk, _ = s.Token(ctx, tok); tk.HolderCount != 1 {
		t.Fatalf("holder count after burn %d", tk.HolderCount)
	}
	// b sees the burn and the receive in its history even though it never sent a tx.
	if bt, _ := s.AddressTxs(ctx, b, Latest, 10); len(bt) != 2 {
		t.Fatalf("b history %d", len(bt))
	}
	if n, _ := s.Counter(ctx, "token_transfers"); n != 3 {
		t.Fatalf("transfer counter %d", n)
	}
	if hs, _ := s.Holdings(ctx, a); len(hs) != 1 || hs[0].Symbol != "T" {
		t.Fatalf("holdings %+v", hs)
	}
	// A sender with no recorded balance (minted without a Transfer event) must
	// not stop indexing; its balance stays at zero.
	c := "0xcc"
	write(4, &BlockData{Transfers: []*TokenTransfer{tr(4, c, a, "5")}})
	if hs, _ := s.Holdings(ctx, c); len(hs) != 0 {
		t.Fatalf("holdings of unfunded sender %+v", hs)
	}
	if tk, _ = s.Token(ctx, tok); tk.HolderCount != 1 {
		t.Fatalf("holder count after unfunded send %d", tk.HolderCount)
	}
}

func TestChartsAndBackfill(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/c.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for n := uint64(0); n < 6; n++ { // 3 blocks in hour 0, 3 in hour 1 (10 s apart)
		tm := []uint64{3570, 3580, 3590, 3600, 3610, 3620}[n]
		b := &Block{Number: n, Hash: fmt.Sprintf("0x%d", n), Time: tm, StateRoot: "0x", TxCount: int(n % 2), GasUsed: 10}
		var txs []*Tx
		if n%2 == 1 {
			txs = []*Tx{{Hash: fmt.Sprintf("0xt%d", n), Block: n, From: fmt.Sprintf("0xa%d", n), Value: "0", GasPrice: "1", Status: 1, Kind: "transfer"}}
		}
		if err := s.WriteBlock(ctx, b, txs); err != nil {
			t.Fatal(err)
		}
	}
	pts, _ := s.Chart(ctx, 3600, 10)
	if len(pts) != 2 || pts[0].Blocks != 3 || pts[1].Txs != 2 || pts[0].AvgBlockTime != 10 || pts[0].NewAddresses != 1 {
		t.Fatalf("hourly %+v %+v", pts[0], pts[1])
	}
	day, _ := s.Chart(ctx, 86400, 10)
	if len(day) != 1 || day[0].Blocks != 6 || day[0].Txs != 3 {
		t.Fatalf("daily %+v", day[0])
	}
	// A database from before the table existed is backfilled on open.
	s.db.Exec(`DELETE FROM hourly_stats`)
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if pts, _ := s2.Chart(ctx, 3600, 10); len(pts) != 2 || pts[0].Blocks != 3 || pts[1].Txs != 2 {
		t.Fatalf("backfill %+v", pts)
	}
}
