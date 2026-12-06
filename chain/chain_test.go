package chain

import (
	"encoding/hex"
	"testing"
)

// Expected values were produced with pure-pq-chain's own code (core/rewards.go
// slot(), go-ethereum rlp) so the explorer's re-implementation stays in step.
const a = "0x1111111111111111111111111111111111111111"

func TestSlots(t *testing.T) {
	for got, want := range map[string]string{
		BondSlot(a):             "0xf6964a3cd05dcf31492ff06a1c6db8998db95c1644edb9e92b981faa7bfed3d7",
		ParticipationSlot(7, a): "0xecf3d4d0a92f6a186f28de5664c77cb53a7f9159626827af8869b47fe84f4c9b",
		BlocksSlot(7):           "0x98ed080a08398bf9fa25e8ca5d5abb0dd05ad50845da93e355b2b09adf816d67",
		LastRewardSlot(a):       "0x802a5c7c4fb56e993138541ef96f286e2a2d5c278734fb3b7de9e79ef35b1efe",
		BurnedSlot():            "0xfc4ab87808ecc359c27a131618c6a18ff6a0fbcb8cd7099bdd4ec2507a9726ff",
	} {
		if got != want {
			t.Errorf("slot %s, want %s", got, want)
		}
	}
}

func TestDecodeSystemTxs(t *testing.T) {
	b, _ := hex.DecodeString("f87f01f84c94111111111111111111111111111111111111111102a0000000000000000000000000000000000000000000000000000000000000000094090000000000000000000000000000000000000003eed694010000000000000000000000000000000000000080d694020000000000000000000000000000000000000080")
	c, err := DecodeValidatorChange(b)
	if err != nil || c.Op != "add" || c.Validator != a || c.Epoch != 3 || c.Approvals != 2 {
		t.Fatalf("change %+v %v", c, err)
	}
	b, _ = hex.DecodeString("f8ccf864028204d202a00100000000000000000000000000000000000000000000000000000000000000941111111111111111111111111111111111111111a800000000000000000000000000000000000000000000000000000000000000000000000000000000f864028204d202a00200000000000000000000000000000000000000000000000000000000000000941111111111111111111111111111111111111111a800000000000000000000000000000000000000000000000000000000000000000000000000000000")
	e, err := DecodeEvidence(b)
	if err != nil || e.Validator != a || e.Height != 1234 || e.Round != 2 {
		t.Fatalf("evidence %+v %v", e, err)
	}
	if _, err := DecodeValidatorChange([]byte{0xc0}); err == nil {
		t.Fatal("empty list accepted")
	}
}

func TestEpochs(t *testing.T) {
	if EpochOf(0, 10) != 0 || EpochOf(10, 10) != 0 || EpochOf(11, 10) != 1 || !IsEpochEnd(20, 10) || IsEpochEnd(21, 10) {
		t.Fatal("epoch arithmetic")
	}
}

func TestTransferLog(t *testing.T) {
	tr, ok := ParseTransfer([]string{TransferTopic,
		"0x0000000000000000000000000000000000000000000000000000000000000000",
		"0x000000000000000000000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"0x00000000000000000000000000000000000000000000003635c9adc5dea00000")
	if !ok || tr.From != "0x0000000000000000000000000000000000000000" || tr.To != "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || tr.Amount.String() != "1000000000000000000000" {
		t.Fatalf("%+v %v", tr, ok)
	}
	if _, ok := ParseTransfer([]string{TransferTopic, "0x1", "0x2", "0x3"}, "0x"); ok {
		t.Fatal("ERC-721 transfer accepted")
	}
	// ABI string "QSD"
	s := "0x" + "0000000000000000000000000000000000000000000000000000000000000020" +
		"0000000000000000000000000000000000000000000000000000000000000003" +
		"5153440000000000000000000000000000000000000000000000000000000000"
	if DecodeABIString(s) != "QSD" {
		t.Fatal(DecodeABIString(s))
	}
}
