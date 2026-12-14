// Package rpc is a minimal JSON-RPC 2.0 client for a PQ-Chain node.
// The explorer only reads JSON, so it does not depend on go-ethereum.
package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Client struct {
	url  string
	http *http.Client
	id   atomic.Int64
}

func New(url string) *Client {
	return &Client{url: url, http: &http.Client{Timeout: 30 * time.Second}}
}

type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message) }

// Call invokes method and decodes the result into out (which may be nil).
func (c *Client) Call(ctx context.Context, out interface{}, method string, params ...interface{}) error {
	if params == nil {
		params = []interface{}{}
	}
	body, _ := json.Marshal(map[string]interface{}{"jsonrpc": "2.0", "id": c.id.Add(1), "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r struct {
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return fmt.Errorf("%s: decode response: %w", method, err)
	}
	if r.Error != nil {
		return r.Error
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}

// ---- JSON shapes returned by the node ----------------------------------------

// Uint64 decodes a 0x-prefixed hex quantity.
type Uint64 uint64

func (u *Uint64) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		var n uint64 // tolerate plain numbers
		if err2 := json.Unmarshal(b, &n); err2 != nil {
			return err
		}
		*u = Uint64(n)
		return nil
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
	if err != nil {
		return fmt.Errorf("bad quantity %q: %w", s, err)
	}
	*u = Uint64(v)
	return nil
}

type Tx struct {
	Hash             string  `json:"hash"`
	Nonce            Uint64  `json:"nonce"`
	From             string  `json:"from"`
	To               *string `json:"to"`
	Value            string  `json:"value"` // hex big integer
	Gas              Uint64  `json:"gas"`
	GasPrice         string  `json:"gasPrice"`
	Input            string  `json:"input"`
	SigAlg           string  `json:"sigAlg"`
	PublicKey        string  `json:"publicKey"`
	Signature        string  `json:"signature"` // eth_getTransactionByHash only, newer pqnode
	SigSize          Uint64  `json:"sigSize"`
	Size             Uint64  `json:"size"`
	BlockNumber      *Uint64 `json:"blockNumber"`
	TransactionIndex *Uint64 `json:"transactionIndex"`
}

type Block struct {
	Number        Uint64 `json:"number"`
	Hash          string `json:"hash"`
	ParentHash    string `json:"parentHash"`
	Timestamp     Uint64 `json:"timestamp"`
	Miner         string `json:"miner"`
	StateRoot     string `json:"stateRoot"`
	GasLimit      Uint64 `json:"gasLimit"`
	GasUsed       Uint64 `json:"gasUsed"`
	ParentSigners string `json:"parentSigners"`
	Size          Uint64 `json:"size"`
	Transactions  []Tx   `json:"transactions"`
}

type Log struct {
	Address  string   `json:"address"`
	Topics   []string `json:"topics"`
	Data     string   `json:"data"`
	LogIndex Uint64   `json:"logIndex"`
}

type Receipt struct {
	TransactionHash string  `json:"transactionHash"`
	GasUsed         Uint64  `json:"gasUsed"`
	Status          Uint64  `json:"status"`
	ContractAddress *string `json:"contractAddress"`
	Logs            []Log   `json:"logs"`
}

type Validator struct {
	Address string `json:"address"`
	Alg     string `json:"alg"`
	NodeID  string `json:"nodeId"`
}

type Validators struct {
	Epoch       uint64      `json:"epoch"`
	EpochLength uint64      `json:"epochLength"`
	Quorum      int         `json:"quorum"`
	Validators  []Validator `json:"validators"`
}

// ---- typed helpers -------------------------------------------------------------

func (c *Client) BlockNumber(ctx context.Context) (uint64, error) {
	var n Uint64
	err := c.Call(ctx, &n, "eth_blockNumber")
	return uint64(n), err
}

// BlockByNumber returns nil (and no error) when the node does not have the block.
func (c *Client) BlockByNumber(ctx context.Context, n uint64) (*Block, error) {
	var b *Block
	err := c.Call(ctx, &b, "eth_getBlockByNumber", fmt.Sprintf("0x%x", n), true)
	return b, err
}

func (c *Client) Receipt(ctx context.Context, hash string) (*Receipt, error) {
	var r *Receipt
	err := c.Call(ctx, &r, "eth_getTransactionReceipt", hash)
	return r, err
}

func (c *Client) Validators(ctx context.Context) (*Validators, error) {
	var v Validators
	err := c.Call(ctx, &v, "pq_getValidators")
	return &v, err
}

// ValidatorsAt returns the validator set of an epoch (needs a node with the
// pq_getValidators(epoch) argument).
func (c *Client) ValidatorsAt(ctx context.Context, epoch uint64) (*Validators, error) {
	var v Validators
	err := c.Call(ctx, &v, "pq_getValidators", fmt.Sprintf("0x%x", epoch))
	return &v, err
}

// CallAt runs eth_call against the state after block n.
func (c *Client) CallAt(ctx context.Context, to, data string, n uint64) (string, error) {
	var out string
	err := c.Call(ctx, &out, "eth_call", map[string]string{"to": to, "data": data}, fmt.Sprintf("0x%x", n))
	return out, err
}

// StorageAt reads one storage slot after block n.
func (c *Client) StorageAt(ctx context.Context, addr, slot string, n uint64) (string, error) {
	var out string
	err := c.Call(ctx, &out, "eth_getStorageAt", addr, slot, fmt.Sprintf("0x%x", n))
	return out, err
}
