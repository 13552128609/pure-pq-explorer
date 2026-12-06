// Package chain holds the PQ-Chain specifics the explorer needs without
// importing the chain's code: epoch arithmetic, storage-slot keys of the M6
// incentive records, and decoding of system transactions (validator changes,
// double-sign evidence) and ERC-20 Transfer logs.
package chain

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"

	"golang.org/x/crypto/sha3"
)

const (
	ValidatorSysAddress = "0x000000000000000000000000000000000000fa01"
	FeePoolAddress      = "0x000000000000000000000000000000000000fa02"
	BondAddress         = "0x000000000000000000000000000000000000fa03"
	RewardsAddress      = "0x000000000000000000000000000000000000fa04"
	EvidenceAddress     = "0x000000000000000000000000000000000000fa05"

	// TransferTopic is keccak256("Transfer(address,address,uint256)").
	TransferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
)

// EpochOf returns the epoch of block h (genesis is epoch 0; blocks 1..L are epoch 0).
func EpochOf(h, length uint64) uint64 {
	if h == 0 || length == 0 {
		return 0
	}
	return (h - 1) / length
}

// IsEpochEnd reports whether block h settles its epoch.
func IsEpochEnd(h, length uint64) bool { return h > 0 && length > 0 && h%length == 0 }

func keccak(parts ...[]byte) string {
	k := sha3.NewLegacyKeccak256()
	for _, p := range parts {
		k.Write(p)
	}
	return "0x" + hex.EncodeToString(k.Sum(nil))
}

func u64b(n uint64) []byte { return binary.BigEndian.AppendUint64(nil, n) }

func addrBytes(a string) []byte {
	b, _ := hex.DecodeString(strings.TrimPrefix(strings.ToLower(a), "0x"))
	return b
}

func slot(tag string, parts ...[]byte) string {
	return keccak(append([][]byte{[]byte(tag)}, parts...)...)
}

// Storage slots of the incentive records (see pure-pq-chain core/rewards.go).
func BondSlot(a string) string { return slot("bond", addrBytes(a)) }
func JailSlot(a string) string { return slot("jailedUntil", addrBytes(a)) }
func ParticipationSlot(e uint64, a string) string {
	return slot("participation", u64b(e), addrBytes(a))
}
func BlocksSlot(e uint64) string     { return slot("blocks", u64b(e)) }
func LastRewardSlot(a string) string { return slot("lastReward", addrBytes(a)) }
func InactiveSlot(a string) string   { return slot("inactiveEpoch", addrBytes(a)) }
func BurnedSlot() string             { return slot("burnedTotal") }

// ---- system transactions --------------------------------------------------------

type ValidatorChange struct {
	Op        string // add | remove
	Validator string
	Epoch     uint64
	Approvals int
}

// DecodeValidatorChange decodes the RLP payload of a tx to 0x…fa01.
func DecodeValidatorChange(data []byte) (*ValidatorChange, error) {
	l, err := decodeList(data)
	if err != nil || len(l) < 4 {
		return nil, errors.New("not a validator change")
	}
	rec, err := l[1].list()
	if err != nil || len(rec) < 1 {
		return nil, errors.New("bad validator record")
	}
	apps, _ := l[3].list()
	c := &ValidatorChange{Validator: "0x" + hex.EncodeToString(rec[0].str), Epoch: l[2].uint(), Approvals: len(apps)}
	switch l[0].uint() {
	case 1:
		c.Op = "add"
	case 2:
		c.Op = "remove"
	default:
		return nil, errors.New("unknown valset op")
	}
	return c, nil
}

type Evidence struct {
	Validator string
	Height    uint64
	Round     uint64
}

// DecodeEvidence decodes the RLP payload of a tx to 0x…fa05 (two conflicting votes).
func DecodeEvidence(data []byte) (*Evidence, error) {
	l, err := decodeList(data)
	if err != nil || len(l) < 2 {
		return nil, errors.New("not evidence")
	}
	a, err := l[0].list()
	if err != nil || len(a) < 5 {
		return nil, errors.New("bad vote")
	}
	return &Evidence{Validator: "0x" + hex.EncodeToString(a[4].str), Height: a[1].uint(), Round: a[2].uint()}, nil
}

// ---- ERC-20 ----------------------------------------------------------------------

type Transfer struct {
	From, To string
	Amount   *big.Int
}

// ParseTransfer recognises an ERC-20 Transfer log (3 topics + 32-byte amount;
// ERC-721 transfers carry the token id as a 4th topic and are skipped).
func ParseTransfer(topics []string, data string) (*Transfer, bool) {
	if len(topics) != 3 || strings.ToLower(topics[0]) != TransferTopic {
		return nil, false
	}
	d := strings.TrimPrefix(data, "0x")
	if len(d) != 64 {
		return nil, false
	}
	amt, ok := new(big.Int).SetString(d, 16)
	if !ok {
		return nil, false
	}
	return &Transfer{From: topicAddr(topics[1]), To: topicAddr(topics[2]), Amount: amt}, true
}

func topicAddr(t string) string {
	t = strings.ToLower(strings.TrimPrefix(t, "0x"))
	if len(t) < 40 {
		return "0x" + strings.Repeat("0", 40-len(t)) + t
	}
	return "0x" + t[len(t)-40:]
}

// ABI selectors of the ERC-20 metadata getters.
const (
	SelName        = "0x06fdde03"
	SelSymbol      = "0x95d89b41"
	SelDecimals    = "0x313ce567"
	SelTotalSupply = "0x18160ddd"
	SelBalanceOf   = "0x70a08231"
)

// DecodeABIString decodes an ABI-encoded string return value (also accepts the
// legacy bytes32 form some tokens use).
func DecodeABIString(ret string) string {
	b, err := hex.DecodeString(strings.TrimPrefix(ret, "0x"))
	if err != nil || len(b) == 0 {
		return ""
	}
	if len(b) == 32 { // bytes32
		return strings.TrimRight(string(b), "\x00")
	}
	if len(b) < 64 {
		return ""
	}
	off := new(big.Int).SetBytes(b[:32]).Uint64()
	if off+32 > uint64(len(b)) {
		return ""
	}
	n := new(big.Int).SetBytes(b[off : off+32]).Uint64()
	if off+32+n > uint64(len(b)) || n > 256 {
		return ""
	}
	return string(b[off+32 : off+32+n])
}

// DecodeABIUint decodes a uint256 return value; nil when absent.
func DecodeABIUint(ret string) *big.Int {
	s := strings.TrimPrefix(ret, "0x")
	if len(s) < 64 {
		return nil
	}
	v, ok := new(big.Int).SetString(s[:64], 16)
	if !ok {
		return nil
	}
	return v
}

// BalanceOfCall builds balanceOf(addr) call data.
func BalanceOfCall(addr string) string {
	return SelBalanceOf + strings.Repeat("0", 24) + strings.TrimPrefix(strings.ToLower(addr), "0x")
}
