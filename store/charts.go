package store

import (
	"context"
	"database/sql"
)

// hourly_stats is maintained by WriteBlockData (one row per UTC hour); daily
// series are aggregated from it, so a year is ~8,760 rows.
const schemaCharts = `
CREATE TABLE IF NOT EXISTS hourly_stats (
  hour INTEGER PRIMARY KEY, blocks INTEGER NOT NULL, txs INTEGER NOT NULL, gas_used INTEGER NOT NULL,
  size INTEGER NOT NULL, token_transfers INTEGER NOT NULL, new_addresses INTEGER NOT NULL,
  min_time INTEGER NOT NULL, max_time INTEGER NOT NULL);
`

// backfillCharts fills hourly_stats from already indexed rows (databases
// created before the table existed).
func backfillCharts(db *sql.DB) error {
	var n, b int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM hourly_stats), (SELECT COUNT(*) FROM blocks)`).Scan(&n, &b); err != nil || n > 0 || b == 0 {
		return err
	}
	_, err := db.Exec(`INSERT INTO hourly_stats
	  SELECT b.time/3600, COUNT(*), SUM(b.tx_count), SUM(b.gas_used), SUM(b.size),
	    COALESCE((SELECT COUNT(*) FROM token_transfers t WHERE t.time/3600 = b.time/3600), 0),
	    COALESCE((SELECT COUNT(*) FROM addresses a JOIN blocks x ON x.number = a.first_block WHERE x.time/3600 = b.time/3600), 0),
	    MIN(b.time), MAX(b.time)
	  FROM blocks b GROUP BY b.time/3600`)
	return err
}

func writeHourly(ctx context.Context, tx *sql.Tx, d *BlockData, newAddrs int) error {
	b := d.Block
	_, err := tx.ExecContext(ctx, `INSERT INTO hourly_stats VALUES(?,1,?,?,?,?,?,?,?)
	  ON CONFLICT(hour) DO UPDATE SET blocks = blocks + 1, txs = txs + excluded.txs, gas_used = gas_used + excluded.gas_used,
	    size = size + excluded.size, token_transfers = token_transfers + excluded.token_transfers,
	    new_addresses = new_addresses + excluded.new_addresses,
	    min_time = MIN(min_time, excluded.min_time), max_time = MAX(max_time, excluded.max_time)`,
		b.Time/3600, len(d.Txs), b.GasUsed, b.Size, len(d.Transfers), newAddrs, b.Time, b.Time)
	return err
}

type ChartPoint struct {
	Time           uint64  `json:"t"` // start of the bucket (unix seconds)
	Blocks         uint64  `json:"blocks"`
	Txs            uint64  `json:"txs"`
	GasUsed        uint64  `json:"gasUsed"`
	Size           uint64  `json:"size"`
	TokenTransfers uint64  `json:"tokenTransfers"`
	NewAddresses   uint64  `json:"newAddresses"`
	AvgBlockTime   float64 `json:"avgBlockTime"`
}

// Chart returns the newest `limit` buckets (bucket = 3600 or 86400 seconds), oldest first.
func (s *Store) Chart(ctx context.Context, bucket uint64, limit int) ([]*ChartPoint, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT * FROM (
	  SELECT (hour*3600/?)*? AS t, SUM(blocks), SUM(txs), SUM(gas_used), SUM(size), SUM(token_transfers), SUM(new_addresses), MIN(min_time), MAX(max_time)
	  FROM hourly_stats GROUP BY hour*3600/? ORDER BY t DESC LIMIT ?) ORDER BY t`, bucket, bucket, bucket, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ChartPoint{}
	for rows.Next() {
		var p ChartPoint
		var lo, hi uint64
		if err := rows.Scan(&p.Time, &p.Blocks, &p.Txs, &p.GasUsed, &p.Size, &p.TokenTransfers, &p.NewAddresses, &lo, &hi); err != nil {
			return nil, err
		}
		if p.Blocks > 1 {
			p.AvgBlockTime = float64(hi-lo) / float64(p.Blocks-1)
		}
		out = append(out, &p)
	}
	return out, rows.Err()
}
