package indexer

import (
	"testing"

	"github.com/wanchain/pure-pq-explorer/rpc"
)

func sp(s string) *string { return &s }

func TestConvert(t *testing.T) {
	b := &rpc.Block{Number: 7, Hash: "0xABC", Miner: "0xMINER", Timestamp: 99, ParentSigners: "0x0F",
		Transactions: []rpc.Tx{
			{Hash: "0x1", From: "0xA", To: sp("0xB"), Value: "0xde0b6b3a7640000", GasPrice: "0x3b9aca00", Input: "0x", SigAlg: "SLH-DSA-SHAKE-128s", PublicKey: "0x00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", SigSize: 7856},
			{Hash: "0x2", From: "0xA", Value: "0x0", GasPrice: "0x1", Input: "0x6080"},
			{Hash: "0x3", From: "0xA", To: sp("0xB"), Value: "0x0", GasPrice: "0x1", Input: "0xA9059CBB0000"},
			{Hash: "0x4", From: "0xA", To: sp(ValidatorSysAddress), Value: "0x0", GasPrice: "0x1", Input: "0xc0"},
		}}
	rc := []*rpc.Receipt{{Status: 1, GasUsed: 24000}, {Status: 1, ContractAddress: sp("0xC0FFEE")}, {Status: 0, Logs: []rpc.Log{{}}}, {Status: 1}}
	blk, txs := Convert(b, rc)
	if blk.Hash != "0xabc" || blk.Proposer != "0xminer" || blk.TxCount != 4 || blk.ParentSigners != "0x0f" {
		t.Fatalf("block %+v", blk)
	}
	want := []string{"transfer", "create", "call", "valset"}
	for i, tx := range txs {
		if tx.Kind != want[i] {
			t.Errorf("tx %d kind %s, want %s", i, tx.Kind, want[i])
		}
	}
	if txs[0].Value != "1000000000000000000" || txs[0].GasPrice != "1000000000" || txs[0].PubKeySize != 32 || txs[0].GasUsed != 24000 {
		t.Fatalf("tx0 %+v", txs[0])
	}
	if txs[1].ContractAddr == nil || *txs[1].ContractAddr != "0xc0ffee" {
		t.Fatal("contract address")
	}
	if txs[2].Method != "0xa9059cbb" || txs[2].Status != 0 || txs[2].LogCount != 1 {
		t.Fatalf("tx2 %+v", txs[2])
	}
}
