package storage

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
)

type DB struct {
	conn        *sql.DB
	filePath    string
	saveTicker  *time.Ticker
	tickerDone  chan struct{}
	tickerMutex sync.Mutex
	saveMutex   sync.Mutex // protect concurrent saves
}

// ---------------- Exposed database/sql methods ----------------

// Exec runs a query
func (db *DB) Exec(query string, args ...interface{}) (sql.Result, error) {
	return db.conn.Exec(query, args...)
}

// Query runs a query and returns rows
func (db *DB) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return db.conn.Query(query, args...)
}

// QueryRow runs a query and returns a single row
func (db *DB) QueryRow(query string, args ...interface{}) *sql.Row {
	return db.conn.QueryRow(query, args...)
}

// Prepare prepares a statement
func (db *DB) Prepare(query string) (*sql.Stmt, error) {
	return db.conn.Prepare(query)
}

// Begin starts a transaction
func (db *DB) Begin() (*sql.Tx, error) {
	return db.conn.Begin()
}

// Close stops ticker and closes DB, saving JSON one last time
func (db *DB) Close() error {
	db.stopBackgroundSave()
	if err := db.saveJSON(); err != nil {
		return err
	}
	return db.conn.Close()
}

// NewDB creates an in-memory SQLite DB and loads JSON if it exists.
// `filePath` is where JSON snapshots are saved/loaded.
func NewDB(filePath string, saveInterval time.Duration) (*DB, error) {
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return nil, err
	}

	db := &DB{
		conn:       conn,
		filePath:   filePath,
		tickerDone: make(chan struct{}),
	}

	// Load JSON into memory and populate DB
	if err := db.loadJSON(); err != nil {
		return nil, err
	}

	// Start background saver
	db.startBackgroundSave(saveInterval)

	return db, nil
}

// ---------------- JSON persistence ----------------

// loadJSON reads JSON from file and populates SQLite tables.
// Expects the JSON to be map[string][]map[string]interface{}
func (db *DB) loadJSON() error {
	data, err := os.ReadFile(db.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // first run, file doesn't exist
		}
		return err
	}

	var snapshot map[string][]map[string]interface{}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return err
	}

	for table, rows := range snapshot {
		if len(rows) == 0 {
			continue
		}

		// Execute schema first
		if schema, ok := rows[0]["__schema__"].(string); ok && schema != "" {
			if _, err := db.conn.Exec(schema); err != nil {
				fmt.Println("[loadJSON] failed to create table:", err)
			}
			rows = rows[1:] // skip schema row
		}

		// Insert rows
		for _, row := range rows {
			columns := []string{}
			values := []interface{}{}
			placeholders := []string{}
			for col, val := range row {
				columns = append(columns, col)
				if s, ok := val.(string); ok && isBase64(s) {
					if b, err := base64.StdEncoding.DecodeString(s); err == nil {
						values = append(values, b)
					} else {
						values = append(values, val)
					}
				} else {
					values = append(values, val)
				}
				placeholders = append(placeholders, "?")
			}

			insertQuery := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);",
				table, join(columns, ","), join(placeholders, ","))
			if _, err := db.conn.Exec(insertQuery, values...); err != nil {
				fmt.Println("[loadJSON] insert failed:", err)
			}
		}
	}

	return nil
}

// saveJSON reads all tables from SQLite and writes JSON to disk
func (db *DB) saveJSON() error {
	db.saveMutex.Lock()
	defer db.saveMutex.Unlock()

	tables, err := db.getTables()
	if err != nil {
		return err
	}

	snapshot := map[string][]map[string]interface{}{}

	for _, table := range tables {
		// Save schema first
		row := db.conn.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name=?;", table)
		var createSQL string
		if err := row.Scan(&createSQL); err == nil {
			snapshot[table] = []map[string]interface{}{{"__schema__": createSQL}}
		}

		// Save table rows
		rows, err := db.conn.Query(fmt.Sprintf("SELECT * FROM %s;", table))
		if err != nil {
			continue
		}

		cols, _ := rows.Columns()
		colTypes, _ := rows.ColumnTypes()
		for rows.Next() {
			columns := make([]interface{}, len(cols))
			columnPointers := make([]interface{}, len(cols))
			for i := range columns {
				columnPointers[i] = &columns[i]
			}

			if err := rows.Scan(columnPointers...); err != nil {
				continue
			}

			rowMap := map[string]interface{}{}
			for i, colName := range cols {
				val := columnPointers[i].(*interface{})
				switch colTypes[i].DatabaseTypeName() {
				case "BLOB":
					if *val != nil {
						rowMap[colName] = base64.StdEncoding.EncodeToString((*val).([]byte))
					} else {
						rowMap[colName] = nil
					}
				default:
					rowMap[colName] = *val
				}
			}
			snapshot[table] = append(snapshot[table], rowMap)
		}
		rows.Close()
	}

	b, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}

	tmp := db.filePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, db.filePath)
}

// getTables returns all table names in SQLite
func (db *DB) getTables() ([]string, error) {
	rows, err := db.conn.Query("SELECT name FROM sqlite_master WHERE type='table';")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tables := []string{}
	for rows.Next() {
		var name string
		_ = rows.Scan(&name)
		tables = append(tables, name)
	}
	return tables, nil
}

// ---------------- Background saving ----------------
func (db *DB) startBackgroundSave(interval time.Duration) {
	if interval <= 0 {
		return
	}
	db.tickerMutex.Lock()
	defer db.tickerMutex.Unlock()
	db.saveTicker = time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-db.saveTicker.C:
				_ = db.saveJSON()
			case <-db.tickerDone:
				return
			}
		}
	}()
}

func (db *DB) stopBackgroundSave() {
	db.tickerMutex.Lock()
	defer db.tickerMutex.Unlock()
	if db.saveTicker != nil {
		db.saveTicker.Stop()
		close(db.tickerDone)
		db.saveTicker = nil
	}
}

// ---------------- Helpers ----------------
func join(items []string, sep string) string {
	res := ""
	for i, s := range items {
		if i != 0 {
			res += sep
		}
		res += s
	}
	return res
}

// detect base64 string (simple heuristic)
func isBase64(s string) bool {
	if len(s) == 0 {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(s)
	return err == nil
}
