package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// ZeroAddress is the mint / burn counterparty of ERC-20 transfers.
const ZeroAddress = "0x0000000000000000000000000000000000000000"

const schema2 = `
CREATE TABLE IF NOT EXISTS tokens (
  addr TEXT PRIMARY KEY, name TEXT NOT NULL, symbol TEXT NOT NULL, decimals INTEGER NOT NULL,
  first_block INTEGER NOT NULL, transfer_count INTEGER NOT NULL DEFAULT 0, holder_count INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS token_transfers (
  block INTEGER NOT NULL, tx_idx INTEGER NOT NULL, log_idx INTEGER NOT NULL, tx_hash TEXT NOT NULL,
  token TEXT NOT NULL, from_addr TEXT NOT NULL, to_addr TEXT NOT NULL, amount TEXT NOT NULL, time INTEGER NOT NULL,
  PRIMARY KEY (block, tx_idx, log_idx)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS tt_token ON token_transfers(token, block, tx_idx, log_idx);
CREATE INDEX IF NOT EXISTS tt_from ON token_transfers(from_addr, block, tx_idx, log_idx);
CREATE INDEX IF NOT EXISTS tt_to ON token_transfers(to_addr, block, tx_idx, log_idx);
CREATE INDEX IF NOT EXISTS tt_tx ON token_transfers(tx_hash);
CREATE TABLE IF NOT EXISTS token_balances (
  token TEXT NOT NULL, addr TEXT NOT NULL, balance TEXT NOT NULL, balance_num REAL NOT NULL,
  PRIMARY KEY (token, addr)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS tb_rank ON token_balances(token, balance_num DESC);
CREATE INDEX IF NOT EXISTS tb_addr ON token_balances(addr);
CREATE TABLE IF NOT EXISTS valsets (epoch INTEGER PRIMARY KEY, quorum INTEGER NOT NULL, validators TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS validator_events (
  block INTEGER NOT NULL, tx_idx INTEGER NOT NULL, tx_hash TEXT NOT NULL, time INTEGER NOT NULL,
  kind TEXT NOT NULL, validator TEXT NOT NULL, epoch INTEGER NOT NULL, detail TEXT NOT NULL,
  PRIMARY KEY (block, tx_idx)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ve_validator ON validator_events(validator, block);
CREATE TABLE IF NOT EXISTS epochs (
  epoch INTEGER PRIMARY KEY, end_block INTEGER NOT NULL, blocks INTEGER NOT NULL,
  reward_total TEXT NOT NULL, burned_total TEXT NOT NULL, time INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS epoch_rewards (
  epoch INTEGER NOT NULL, validator TEXT NOT NULL, idx INTEGER NOT NULL, reward TEXT NOT NULL,
  participation INTEGER NOT NULL, blocks INTEGER NOT NULL, bond TEXT NOT NULL,
  jailed INTEGER NOT NULL, inactive INTEGER NOT NULL,
  PRIMARY KEY (epoch, validator)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS er_validator ON epoch_rewards(validator, epoch);
`

// ---- rows ------------------------------------------------------------------------

type BlockData struct {
	Block     *Block
	Txs       []*Tx
	Transfers []*TokenTransfer
	NewTokens []*Token // tokens first seen in this block (metadata already fetched)
	Events    []*ValidatorEvent
	Valset    *Valset        // set when this block starts an epoch not yet recorded
	Epoch     *Epoch         // set when this block settles an epoch
	Rewards   []*EpochReward // per-validator settlement records of that epoch
}

type Token struct {
	Addr          string `json:"address"`
	Name          string `json:"name"`
	Symbol        string `json:"symbol"`
	Decimals      int    `json:"decimals"`
	FirstBlock    uint64 `json:"firstBlock"`
	TransferCount uint64 `json:"transferCount"`
	HolderCount   uint64 `json:"holderCount"`
}

type TokenTransfer struct {
	Block   uint64 `json:"block"`
	TxIndex int    `json:"txIndex"`
	LogIdx  int    `json:"logIndex"`
	TxHash  string `json:"txHash"`
	Token   string `json:"token"`
	From    string `json:"from"`
	To      string `json:"to"`
	Amount  string `json:"amount"` // raw integer (apply token decimals)
	Time    uint64 `json:"time"`
	// joined from tokens (reads only)
	Symbol   string `json:"symbol,omitempty"`
	Decimals int    `json:"decimals"`
}

type Holding struct {
	Token    string `json:"token"`
	Addr     string `json:"address"`
	Balance  string `json:"balance"`
	Symbol   string `json:"symbol,omitempty"`
	Name     string `json:"name,omitempty"`
	Decimals int    `json:"decimals"`
}

type ValidatorInfo struct {
	Address string `json:"address"`
	Alg     string `json:"alg"`
	NodeID  string `json:"nodeId"`
}

type Valset struct {
	Epoch      uint64          `json:"epoch"`
	Quorum     int             `json:"quorum"`
	Validators []ValidatorInfo `json:"validators"`
}

type ValidatorEvent struct {
	Block     uint64 `json:"block"`
	TxIndex   int    `json:"txIndex"`
	TxHash    string `json:"txHash"`
	Time      uint64 `json:"time"`
	Kind      string `json:"kind"` // add | remove | slash
	Validator string `json:"validator"`
	Epoch     uint64 `json:"epoch"`
	Detail    string `json:"detail"`
}

type Epoch struct {
	Epoch       uint64 `json:"epoch"`
	EndBlock    uint64 `json:"endBlock"`
	Blocks      uint64 `json:"blocks"`      // blocks whose parent signers were counted
	RewardTotal string `json:"rewardTotal"` // paid to validators
	BurnedTotal string `json:"burnedTotal"` // cumulative burned after this settlement
	Time        uint64 `json:"time"`
}

type EpochReward struct {
	Epoch         uint64 `json:"epoch"`
	Validator     string `json:"validator"`
	Index         int    `json:"index"`
	Reward        string `json:"reward"`
	Participation uint64 `json:"participation"`
	Blocks        uint64 `json:"blocks"`
	Bond          string `json:"bond"`
	Jailed        bool   `json:"jailed"`
	Inactive      bool   `json:"inactive"`
}

// ---- writes -------------------------------------------------------------------------

func writePhase2(ctx context.Context, tx *sql.Tx, d *BlockData) (newTokens int, err error) {
	for _, t := range d.NewTokens {
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO tokens(addr, name, symbol, decimals, first_block) VALUES(?,?,?,?,?)`,
			t.Addr, t.Name, t.Symbol, t.Decimals, t.FirstBlock)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			newTokens++
		}
	}
	for _, tt := range d.Transfers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO token_transfers VALUES(?,?,?,?,?,?,?,?,?)`,
			tt.Block, tt.TxIndex, tt.LogIdx, tt.TxHash, tt.Token, tt.From, tt.To, tt.Amount, tt.Time); err != nil {
			return 0, fmt.Errorf("insert token transfer: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tokens SET transfer_count = transfer_count + 1 WHERE addr=?`, tt.Token); err != nil {
			return 0, err
		}
		amt, _ := new(big.Int).SetString(tt.Amount, 10)
		if err := addBalance(ctx, tx, tt.Token, tt.From, new(big.Int).Neg(amt)); err != nil {
			return 0, err
		}
		if err := addBalance(ctx, tx, tt.Token, tt.To, amt); err != nil {
			return 0, err
		}
	}
	for _, e := range d.Events {
		if _, err := tx.ExecContext(ctx, `INSERT INTO validator_events VALUES(?,?,?,?,?,?,?,?)`,
			e.Block, e.TxIndex, e.TxHash, e.Time, e.Kind, e.Validator, e.Epoch, e.Detail); err != nil {
			return 0, err
		}
	}
	if v := d.Valset; v != nil {
		js, _ := json.Marshal(v.Validators)
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO valsets VALUES(?,?,?)`, v.Epoch, v.Quorum, string(js)); err != nil {
			return 0, err
		}
	}
	if e := d.Epoch; e != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO epochs VALUES(?,?,?,?,?,?)`,
			e.Epoch, e.EndBlock, e.Blocks, e.RewardTotal, e.BurnedTotal, e.Time); err != nil {
			return 0, err
		}
		for _, r := range d.Rewards {
			if _, err := tx.ExecContext(ctx, `INSERT INTO epoch_rewards VALUES(?,?,?,?,?,?,?,?,?)`,
				r.Epoch, r.Validator, r.Index, r.Reward, r.Participation, r.Blocks, r.Bond, r.Jailed, r.Inactive); err != nil {
				return 0, err
			}
		}
	}
	return newTokens, nil
}

// addBalance applies delta to a holder's token balance, keeping holder_count.
// The zero address (mint source / burn sink) is not tracked.
func addBalance(ctx context.Context, tx *sql.Tx, token, addr string, delta *big.Int) error {
	if addr == ZeroAddress || delta.Sign() == 0 {
		return nil
	}
	var cur string
	err := tx.QueryRowContext(ctx, `SELECT balance FROM token_balances WHERE token=? AND addr=?`, token, addr).Scan(&cur)
	old := new(big.Int)
	if err == nil {
		old.SetString(cur, 10)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	err = nil // no row yet means a zero balance, not an error
	nb := new(big.Int).Add(old, delta)
	if nb.Sign() <= 0 {
		// A sender without a recorded balance (tokens minted with no Transfer
		// event, or a non-standard token) is clamped at zero, not an error.
		if _, err := tx.ExecContext(ctx, `DELETE FROM token_balances WHERE token=? AND addr=?`, token, addr); err != nil {
			return err
		}
		if old.Sign() > 0 {
			_, err = tx.ExecContext(ctx, `UPDATE tokens SET holder_count = holder_count - 1 WHERE addr=?`, token)
		}
		return err
	}
	f, _ := new(big.Float).SetInt(nb).Float64()
	if _, err := tx.ExecContext(ctx, `INSERT INTO token_balances VALUES(?,?,?,?) ON CONFLICT(token, addr)
		DO UPDATE SET balance=excluded.balance, balance_num=excluded.balance_num`, token, addr, nb.String(), f); err != nil {
		return err
	}
	if old.Sign() <= 0 {
		_, err = tx.ExecContext(ctx, `UPDATE tokens SET holder_count = holder_count + 1 WHERE addr=?`, token)
	}
	return err
}

// ---- reads --------------------------------------------------------------------------

func (s *Store) Token(ctx context.Context, addr string) (*Token, error) {
	var t Token
	err := s.db.QueryRowContext(ctx, `SELECT addr, name, symbol, decimals, first_block, transfer_count, holder_count FROM tokens WHERE addr=?`,
		strings.ToLower(addr)).Scan(&t.Addr, &t.Name, &t.Symbol, &t.Decimals, &t.FirstBlock, &t.TransferCount, &t.HolderCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &t, err
}

// Tokens lists tokens by transfer activity (small table: offset paging is fine).
func (s *Store) Tokens(ctx context.Context, offset, limit int) ([]*Token, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT addr, name, symbol, decimals, first_block, transfer_count, holder_count
		FROM tokens ORDER BY holder_count DESC, transfer_count DESC, first_block LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Token{}
	for rows.Next() {
		var t Token
		if err := rows.Scan(&t.Addr, &t.Name, &t.Symbol, &t.Decimals, &t.FirstBlock, &t.TransferCount, &t.HolderCount); err != nil {
			return nil, err
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

// TransferCursor orders token transfers: strictly before (block, txIdx, logIdx).
type TransferCursor struct {
	Block        uint64
	TxIndex, Log int
}

func (c TransferCursor) String() string { return fmt.Sprintf("%d-%d-%d", c.Block, c.TxIndex, c.Log) }

func ParseTransferCursor(s string) (TransferCursor, bool) {
	var c TransferCursor
	if s == "" {
		return TransferCursor{Block: 1 << 62}, true
	}
	if _, err := fmt.Sscanf(s, "%d-%d-%d", &c.Block, &c.TxIndex, &c.Log); err != nil {
		return c, false
	}
	return c, true
}

const ttCols = `t.block, t.tx_idx, t.log_idx, t.tx_hash, t.token, t.from_addr, t.to_addr, t.amount, t.time, COALESCE(k.symbol,''), COALESCE(k.decimals,0)`

func (s *Store) queryTransfers(ctx context.Context, q string, args ...interface{}) ([]*TokenTransfer, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*TokenTransfer{}
	for rows.Next() {
		var t TokenTransfer
		if err := rows.Scan(&t.Block, &t.TxIndex, &t.LogIdx, &t.TxHash, &t.Token, &t.From, &t.To, &t.Amount, &t.Time, &t.Symbol, &t.Decimals); err != nil {
			return nil, err
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

// TokenTransfers lists transfers of one token (token != "") or, with token
// empty, of all tokens; newest first.
func (s *Store) TokenTransfers(ctx context.Context, token string, before TransferCursor, limit int) ([]*TokenTransfer, error) {
	where, args := `(t.block, t.tx_idx, t.log_idx) < (?,?,?)`, []interface{}{before.Block, before.TxIndex, before.Log}
	if token != "" {
		where = `t.token = ? AND ` + where
		args = append([]interface{}{strings.ToLower(token)}, args...)
	}
	args = append(args, limit)
	return s.queryTransfers(ctx, `SELECT `+ttCols+` FROM token_transfers t LEFT JOIN tokens k ON k.addr = t.token
		WHERE `+where+` ORDER BY t.block DESC, t.tx_idx DESC, t.log_idx DESC LIMIT ?`, args...)
}

// AddressTransfers lists token transfers sent or received by addr.
func (s *Store) AddressTransfers(ctx context.Context, addr string, before TransferCursor, limit int) ([]*TokenTransfer, error) {
	a := strings.ToLower(addr)
	return s.queryTransfers(ctx, `SELECT `+ttCols+` FROM token_transfers t LEFT JOIN tokens k ON k.addr = t.token
		WHERE (t.from_addr = ? OR t.to_addr = ?) AND (t.block, t.tx_idx, t.log_idx) < (?,?,?)
		ORDER BY t.block DESC, t.tx_idx DESC, t.log_idx DESC LIMIT ?`, a, a, before.Block, before.TxIndex, before.Log, limit)
}

func (s *Store) TxTransfers(ctx context.Context, hash string) ([]*TokenTransfer, error) {
	return s.queryTransfers(ctx, `SELECT `+ttCols+` FROM token_transfers t LEFT JOIN tokens k ON k.addr = t.token
		WHERE t.tx_hash = ? ORDER BY t.log_idx`, strings.ToLower(hash))
}

func (s *Store) Holders(ctx context.Context, token string, offset, limit int) ([]*Holding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT token, addr, balance FROM token_balances WHERE token=?
		ORDER BY balance_num DESC, addr LIMIT ? OFFSET ?`, strings.ToLower(token), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Holding{}
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.Token, &h.Addr, &h.Balance); err != nil {
			return nil, err
		}
		out = append(out, &h)
	}
	return out, rows.Err()
}

func (s *Store) Holdings(ctx context.Context, addr string) ([]*Holding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.token, b.addr, b.balance, k.symbol, k.name, k.decimals
		FROM token_balances b JOIN tokens k ON k.addr = b.token WHERE b.addr=? ORDER BY k.symbol`, strings.ToLower(addr))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Holding{}
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.Token, &h.Addr, &h.Balance, &h.Symbol, &h.Name, &h.Decimals); err != nil {
			return nil, err
		}
		out = append(out, &h)
	}
	return out, rows.Err()
}

func (s *Store) Valset(ctx context.Context, epoch uint64) (*Valset, error) {
	var v Valset
	var js string
	err := s.db.QueryRowContext(ctx, `SELECT epoch, quorum, validators FROM valsets WHERE epoch=?`, epoch).Scan(&v.Epoch, &v.Quorum, &js)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, json.Unmarshal([]byte(js), &v.Validators)
}

func (s *Store) ValidatorEvents(ctx context.Context, validator string, limit int) ([]*ValidatorEvent, error) {
	q, args := `SELECT block, tx_idx, tx_hash, time, kind, validator, epoch, detail FROM validator_events`, []interface{}{}
	if validator != "" {
		q += ` WHERE validator = ?`
		args = append(args, strings.ToLower(validator))
	}
	q += ` ORDER BY block DESC, tx_idx DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ValidatorEvent{}
	for rows.Next() {
		var e ValidatorEvent
		if err := rows.Scan(&e.Block, &e.TxIndex, &e.TxHash, &e.Time, &e.Kind, &e.Validator, &e.Epoch, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

func (s *Store) Epochs(ctx context.Context, before uint64, limit int) ([]*Epoch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT epoch, end_block, blocks, reward_total, burned_total, time FROM epochs
		WHERE epoch < ? ORDER BY epoch DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Epoch{}
	for rows.Next() {
		var e Epoch
		if err := rows.Scan(&e.Epoch, &e.EndBlock, &e.Blocks, &e.RewardTotal, &e.BurnedTotal, &e.Time); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

func (s *Store) queryRewards(ctx context.Context, q string, args ...interface{}) ([]*EpochReward, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*EpochReward{}
	for rows.Next() {
		var r EpochReward
		if err := rows.Scan(&r.Epoch, &r.Validator, &r.Index, &r.Reward, &r.Participation, &r.Blocks, &r.Bond, &r.Jailed, &r.Inactive); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}

const rewardCols = `epoch, validator, idx, reward, participation, blocks, bond, jailed, inactive`

func (s *Store) EpochRewards(ctx context.Context, epoch uint64) ([]*EpochReward, error) {
	return s.queryRewards(ctx, `SELECT `+rewardCols+` FROM epoch_rewards WHERE epoch=? ORDER BY idx`, epoch)
}

func (s *Store) ValidatorRewards(ctx context.Context, validator string, limit int) ([]*EpochReward, error) {
	return s.queryRewards(ctx, `SELECT `+rewardCols+` FROM epoch_rewards WHERE validator=? ORDER BY epoch DESC LIMIT ?`,
		strings.ToLower(validator), limit)
}

// RewardSum totals a validator's indexed epoch rewards.
func (s *Store) RewardSum(ctx context.Context, validator string) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT reward FROM epoch_rewards WHERE validator=?`, strings.ToLower(validator))
	if err != nil {
		return "0", err
	}
	defer rows.Close()
	sum := new(big.Int)
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return "0", err
		}
		v, _ := new(big.Int).SetString(r, 10)
		if v != nil {
			sum.Add(sum, v)
		}
	}
	return sum.String(), rows.Err()
}
