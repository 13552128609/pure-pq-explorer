package chain

import (
	"errors"
	"math/big"
)

// item is one decoded RLP value: a byte string, or a list (raw holds the list payload).
type item struct {
	str    []byte
	raw    []byte
	isList bool
}

func (it item) list() ([]item, error) {
	if !it.isList {
		return nil, errors.New("rlp: not a list")
	}
	return decodeItems(it.raw)
}

func (it item) uint() uint64 {
	if it.isList || len(it.str) > 8 {
		return 0
	}
	return new(big.Int).SetBytes(it.str).Uint64()
}

// decodeList decodes data that must be exactly one RLP list.
func decodeList(data []byte) ([]item, error) {
	it, rest, err := decodeOne(data)
	if err != nil {
		return nil, err
	}
	if len(rest) != 0 {
		return nil, errors.New("rlp: trailing bytes")
	}
	return it.list()
}

func decodeItems(b []byte) ([]item, error) {
	var out []item
	for len(b) > 0 {
		it, rest, err := decodeOne(b)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
		b = rest
	}
	return out, nil
}

func decodeOne(b []byte) (item, []byte, error) {
	if len(b) == 0 {
		return item{}, nil, errors.New("rlp: empty input")
	}
	p := b[0]
	switch {
	case p < 0x80:
		return item{str: b[:1]}, b[1:], nil
	case p <= 0xb7:
		n := int(p - 0x80)
		if len(b) < 1+n {
			return item{}, nil, errors.New("rlp: short string")
		}
		return item{str: b[1 : 1+n]}, b[1+n:], nil
	case p < 0xc0:
		n, off, err := longLen(b, int(p-0xb7))
		if err != nil {
			return item{}, nil, err
		}
		return item{str: b[off : off+n]}, b[off+n:], nil
	case p <= 0xf7:
		n := int(p - 0xc0)
		if len(b) < 1+n {
			return item{}, nil, errors.New("rlp: short list")
		}
		return item{raw: b[1 : 1+n], isList: true}, b[1+n:], nil
	default:
		n, off, err := longLen(b, int(p-0xf7))
		if err != nil {
			return item{}, nil, err
		}
		return item{raw: b[off : off+n], isList: true}, b[off+n:], nil
	}
}

func longLen(b []byte, ll int) (n, off int, err error) {
	if ll > 4 || len(b) < 1+ll {
		return 0, 0, errors.New("rlp: bad length")
	}
	for _, c := range b[1 : 1+ll] {
		n = n<<8 | int(c)
	}
	off = 1 + ll
	if len(b) < off+n {
		return 0, 0, errors.New("rlp: short payload")
	}
	return n, off, nil
}
