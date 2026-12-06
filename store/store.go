// Package store keeps the explorer index in SQLite (WAL mode). Only the indexer
// writes; the API reads. Large tables are paged by cursor, never by OFFSET, and
// totals come from the counters table instead of COUNT(*).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS counters (name TEXT PRIMARY KEY, value INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS blocks (
  number INTEGER PRIMARY KEY, hash TEXT NOT NULL UNIQUE, parent_hash TEXT NOT NULL,
  time INTEGER NOT NULL, proposer TEXT NOT NULL, tx_count INTEGER NOT NULL,
  gas_used INTEGER NOT NULL, gas_limit INTEGER NOT NULL, size INTEGER NOT NULL,
  state_root TEXT NOT NULL, parent_signers TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS blocks_proposer ON blocks(proposer, number);
CREATE TABLE IF NOT EXISTS txs (
  hash TEXT PRIMARY KEY, block INTEGER NOT NULL, idx INTEGER NOT NULL, time INTEGER NOT NULL,
  from_addr TEXT NOT NULL, to_addr TEXT, contract_addr TEXT, value TEXT NOT NULL,
  nonce INTEGER NOT NULL, gas INTEGER NOT NULL, gas_price TEXT NOT NULL, gas_used INTEGER NOT NULL,
  status INTEGER NOT NULL, kind TEXT NOT NULL, method TEXT NOT NULL, sig_alg TEXT NOT NULL,
  sig_size INTEGER NOT NULL, pubkey_size INTEGER NOT NULL, size INTEGER NOT NULL,
  input_size INTEGER NOT NULL, log_count INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS txs_pos ON txs(block, idx);
CREATE TABLE IF NOT EXISTS address_txs (
  addr TEXT NOT NULL, block INTEGER NOT NULL, idx INTEGER NOT NULL, hash TEXT NOT NULL,
  PRIMARY KEY (addr, block, idx)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS addresses (
  addr TEXT PRIMARY KEY, first_block INTEGER NOT NULL, tx_count INTEGER NOT NULL,
  is_contract INTEGER NOT NULL DEFAULT 0, creator_tx TEXT);
`

var ErrNotFound = errors.New("not found")

type Store struct{ db *sql.DB }

// Open opens (or creates) the database at path; ":memory:" is allowed for tests.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
	if path == ":memory:" {
		dsn = "file::memory:?cache=shared"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1)
	}
	if _, err := db.Exec(schema + schema2 + schemaCharts); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := backfillCharts(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("backfill chart stats: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// ---- rows ---------------------------------------------------------------------

type Block struct {
	Number        uint64 `json:"number"`
	Hash          string `json:"hash"`
	ParentHash    string `json:"parentHash"`
	Time          uint64 `json:"time"`
	Proposer      string `json:"proposer"`
	TxCount       int    `json:"txCount"`
	GasUsed       uint64 `json:"gasUsed"`
	GasLimit      uint64 `json:"gasLimit"`
	Size          uint64 `json:"size"`
	StateRoot     string `json:"stateRoot"`
	ParentSigners string `json:"parentSigners"` // hex bitmap of who signed the parent's commit certificate
}

type Tx struct {
	Hash         string  `json:"hash"`
	Block        uint64  `json:"block"`
	Index        int     `json:"index"`
	Time         uint64  `json:"time"`
	From         string  `json:"from"`
	To           *string `json:"to"`
	ContractAddr *string `json:"contractAddress"`
	Value        string  `json:"value"` // decimal wei
	Nonce        uint64  `json:"nonce"`
	Gas          uint64  `json:"gas"`
	GasPrice     string  `json:"gasPrice"` // decimal wei
	GasUsed      uint64  `json:"gasUsed"`
	Status       int     `json:"status"`
	Kind         string  `json:"kind"`   // transfer | call | create | valset | evidence
	Method       string  `json:"method"` // first 4 input bytes (hex) for calls
	SigAlg       string  `json:"sigAlg"`
	SigSize      int     `json:"sigSize"`
	PubKeySize   int     `json:"pubKeySize"`
	Size         int     `json:"size"`
	InputSize    int     `json:"inputSize"`
	LogCount     int     `json:"logCount"`
}

type Address struct {
	Addr       string  `json:"address"`
	FirstBlock uint64  `json:"firstBlock"`
	TxCount    uint64  `json:"txCount"`
	IsContract bool    `json:"isContract"`
	CreatorTx  *string `json:"creatorTx"`
}

// ---- writes (indexer only) ----------------------------------------------------------

// IndexedHeight is the highest block fully written, or -1 when empty.
func (s *Store) IndexedHeight(ctx context.Context) (int64, error) {
	var v sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT MAX(number) FROM blocks`).Scan(&v)
	if err != nil || !v.Valid {
		return -1, err
	}
	return v.Int64, nil
}

func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// WriteBlock stores one block and its transactions (no phase-2 extras).
func (s *Store) WriteBlock(ctx context.Context, b *Block, txs []*Tx) error {
	return s.WriteBlockData(ctx, &BlockData{Block: b, Txs: txs})
}

// WriteBlockData stores a block with everything derived from it in a single
// database transaction, so readers never see a half-indexed block.
func (s *Store) WriteBlockData(ctx context.Context, d *BlockData) error {
	b, txs := d.Block, d.Txs
	dbtx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer dbtx.Rollback()
	if _, err := dbtx.ExecContext(ctx, `INSERT INTO blocks VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		b.Number, b.Hash, b.ParentHash, b.Time, b.Proposer, b.TxCount, b.GasUsed, b.GasLimit, b.Size, b.StateRoot, b.ParentSigners); err != nil {
		return fmt.Errorf("insert block %d: %w", b.Number, err)
	}
	// Token-transfer parties also see the transaction in their history.
	parties := map[int][]string{}
	for _, tt := range d.Transfers {
		parties[tt.TxIndex] = append(parties[tt.TxIndex], tt.From, tt.To)
	}
	newAddrs := 0
	for _, t := range txs {
		if _, err := dbtx.ExecContext(ctx, `INSERT INTO txs VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			t.Hash, t.Block, t.Index, t.Time, t.From, t.To, t.ContractAddr, t.Value, t.Nonce, t.Gas, t.GasPrice,
			t.GasUsed, t.Status, t.Kind, t.Method, t.SigAlg, t.SigSize, t.PubKeySize, t.Size, t.InputSize, t.LogCount); err != nil {
			return fmt.Errorf("insert tx %s: %w", t.Hash, err)
		}
		addrs := []string{t.From}
		for _, a := range []*string{t.To, t.ContractAddr} {
			if a != nil {
				addrs = append(addrs, *a)
			}
		}
		addrs = append(addrs, parties[t.Index]...)
		seen := map[string]bool{}
		for _, a := range addrs {
			if a == "" || a == ZeroAddress || seen[a] {
				continue
			}
			seen[a] = true
			var exists int
			_ = dbtx.QueryRowContext(ctx, `SELECT 1 FROM addresses WHERE addr=?`, a).Scan(&exists)
			if exists == 0 {
				newAddrs++
			}
			if _, err := dbtx.ExecContext(ctx, `INSERT INTO addresses(addr, first_block, tx_count) VALUES(?,?,1)
				ON CONFLICT(addr) DO UPDATE SET tx_count = tx_count + 1`, a, t.Block); err != nil {
				return err
			}
			if _, err := dbtx.ExecContext(ctx, `INSERT OR IGNORE INTO address_txs VALUES(?,?,?,?)`, a, t.Block, t.Index, t.Hash); err != nil {
				return err
			}
		}
		if t.ContractAddr != nil && t.Status == 1 {
			if _, err := dbtx.ExecContext(ctx, `UPDATE addresses SET is_contract=1, creator_tx=? WHERE addr=?`, t.Hash, *t.ContractAddr); err != nil {
				return err
			}
		}
	}
	newTokens, err := writePhase2(ctx, dbtx, d)
	if err != nil {
		return err
	}
	if err := writeHourly(ctx, dbtx, d, newAddrs); err != nil {
		return err
	}
	for name, n := range map[string]int{"blocks": 1, "txs": len(txs), "addresses": newAddrs, "tokens": newTokens, "token_transfers": len(d.Transfers)} {
		if _, err := dbtx.ExecContext(ctx, `INSERT INTO counters VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value = value + excluded.value`, name, n); err != nil {
			return err
		}
	}
	return dbtx.Commit()
}

// ---- reads (API) -------------------------------------------------------------------

func (s *Store) Counter(ctx context.Context, name string) (uint64, error) {
	var v uint64
	err := s.db.QueryRowContext(ctx, `SELECT value FROM counters WHERE name=?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

// Totals reads the indexed height and all counters in one statement, so the
// values are consistent with each other even while the indexer is writing.
func (s *Store) Totals(ctx context.Context) (height int64, blocks, txs, addrs uint64, err error) {
	var h sql.NullInt64
	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT MAX(number) FROM blocks),
		COALESCE((SELECT value FROM counters WHERE name='blocks'), 0),
		COALESCE((SELECT value FROM counters WHERE name='txs'), 0),
		COALESCE((SELECT value FROM counters WHERE name='addresses'), 0)`).Scan(&h, &blocks, &txs, &addrs)
	if !h.Valid {
		return -1, blocks, txs, addrs, err
	}
	return h.Int64, blocks, txs, addrs, err
}

const blockCols = `number, hash, parent_hash, time, proposer, tx_count, gas_used, gas_limit, size, state_root, parent_signers`

func scanBlock(r interface{ Scan(...interface{}) error }) (*Block, error) {
	var b Block
	err := r.Scan(&b.Number, &b.Hash, &b.ParentHash, &b.Time, &b.Proposer, &b.TxCount, &b.GasUsed, &b.GasLimit, &b.Size, &b.StateRoot, &b.ParentSigners)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &b, err
}

func (s *Store) BlockByNumber(ctx context.Context, n uint64) (*Block, error) {
	return scanBlock(s.db.QueryRowContext(ctx, `SELECT `+blockCols+` FROM blocks WHERE number=?`, n))
}

func (s *Store) BlockByHash(ctx context.Context, h string) (*Block, error) {
	return scanBlock(s.db.QueryRowContext(ctx, `SELECT `+blockCols+` FROM blocks WHERE hash=?`, strings.ToLower(h)))
}

// Blocks returns up to limit blocks with number < before, newest first.
func (s *Store) Blocks(ctx context.Context, before uint64, limit int) ([]*Block, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+blockCols+` FROM blocks WHERE number < ? ORDER BY number DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Block{}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BlockTimes returns (number, time, txCount) of the newest n blocks, for rate stats.
func (s *Store) RecentBlockStats(ctx context.Context, n int) (first, last *Block, txs uint64, err error) {
	blocks, err := s.Blocks(ctx, ^uint64(0)>>1, n)
	if err != nil || len(blocks) == 0 {
		return nil, nil, 0, err
	}
	for _, b := range blocks[:len(blocks)-1] { // txs after the oldest block's timestamp
		txs += uint64(b.TxCount)
	}
	return blocks[len(blocks)-1], blocks[0], txs, nil
}

const txCols = `hash, block, idx, time, from_addr, to_addr, contract_addr, value, nonce, gas, gas_price, gas_used,
  status, kind, method, sig_alg, sig_size, pubkey_size, size, input_size, log_count`

func scanTx(r interface{ Scan(...interface{}) error }) (*Tx, error) {
	var t Tx
	err := r.Scan(&t.Hash, &t.Block, &t.Index, &t.Time, &t.From, &t.To, &t.ContractAddr, &t.Value, &t.Nonce, &t.Gas,
		&t.GasPrice, &t.GasUsed, &t.Status, &t.Kind, &t.Method, &t.SigAlg, &t.SigSize, &t.PubKeySize, &t.Size, &t.InputSize, &t.LogCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &t, err
}

func (s *Store) queryTxs(ctx context.Context, q string, args ...interface{}) ([]*Tx, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Tx{}
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TxByHash(ctx context.Context, h string) (*Tx, error) {
	return scanTx(s.db.QueryRowContext(ctx, `SELECT `+txCols+` FROM txs WHERE hash=?`, strings.ToLower(h)))
}

func (s *Store) TxsInBlock(ctx context.Context, n uint64) ([]*Tx, error) {
	return s.queryTxs(ctx, `SELECT `+txCols+` FROM txs WHERE block=? ORDER BY idx`, n)
}

// Cursor is a position (block, idx); listing returns entries strictly before it.
type Cursor struct {
	Block uint64
	Index int
}

func (c Cursor) String() string { return fmt.Sprintf("%d-%d", c.Block, c.Index) }

func ParseCursor(s string) (Cursor, bool) {
	var c Cursor
	if _, err := fmt.Sscanf(s, "%d-%d", &c.Block, &c.Index); err != nil {
		return c, false
	}
	return c, true
}

var Latest = Cursor{Block: 1 << 62}

func (s *Store) Txs(ctx context.Context, before Cursor, limit int) ([]*Tx, error) {
	return s.queryTxs(ctx, `SELECT `+txCols+` FROM txs WHERE (block, idx) < (?, ?) ORDER BY block DESC, idx DESC LIMIT ?`,
		before.Block, before.Index, limit)
}

func (s *Store) AddressTxs(ctx context.Context, addr string, before Cursor, limit int) ([]*Tx, error) {
	return s.queryTxs(ctx, `SELECT `+prefixed("t", txCols)+` FROM address_txs a JOIN txs t ON t.hash = a.hash
		WHERE a.addr = ? AND (a.block, a.idx) < (?, ?) ORDER BY a.block DESC, a.idx DESC LIMIT ?`,
		strings.ToLower(addr), before.Block, before.Index, limit)
}

func (s *Store) Address(ctx context.Context, addr string) (*Address, error) {
	var a Address
	err := s.db.QueryRowContext(ctx, `SELECT addr, first_block, tx_count, is_contract, creator_tx FROM addresses WHERE addr=?`,
		strings.ToLower(addr)).Scan(&a.Addr, &a.FirstBlock, &a.TxCount, &a.IsContract, &a.CreatorTx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

// BlocksByProposer counts how many indexed blocks each address proposed.
func (s *Store) ProposedCount(ctx context.Context, addr string) (uint64, error) {
	var n uint64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM blocks WHERE proposer=?`, strings.ToLower(addr)).Scan(&n)
	return n, err
}

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + "." + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}
