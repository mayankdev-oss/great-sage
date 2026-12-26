package vault

import (
	"encoding/hex"
	"errors"
	"strings"
)

var ErrCatalog = errors.New("could not authenticate or update the encrypted catalog")

type catalog uintptr
type statement uintptr

var (
	openDB      func(string, *catalog, int32, uintptr) int32
	closeDB     func(catalog) int32
	keyDB       func(catalog, []byte, int32) int32
	prepare     func(catalog, string, int32, *statement, uintptr) int32
	bindText    func(statement, int32, string, int32, uintptr) int32
	step        func(statement) int32
	finalize    func(statement) int32
	columnCount func(statement) int32
	columnText  func(statement, int32) string
)
var sqlSymbols = map[string]any{
	"sqlite3_open_v2": &openDB, "sqlite3_close": &closeDB, "sqlite3_key": &keyDB,
	"sqlite3_prepare_v2": &prepare, "sqlite3_bind_text": &bindText,
	"sqlite3_step": &step, "sqlite3_finalize": &finalize,
	"sqlite3_column_count": &columnCount, "sqlite3_column_text": &columnText,
}

// All statement input is internal SQL with bound text parameters. Copy rows
// before stepping again, since SQLite owns the underlying column memory.
func (db catalog) query(sql string, args ...string) ([][]string, error) {
	if db == 0 {
		return nil, ErrLocked
	}
	var stmt statement
	if prepare(db, sql, -1, &stmt, 0) != 0 {
		return nil, ErrCatalog
	}
	defer finalize(stmt)
	for i, s := range args {
		if strings.ContainsRune(s, 0) || bindText(stmt, int32(i+1), s, -1, ^uintptr(0)) != 0 {
			return nil, ErrCatalog
		}
	}
	var rows [][]string
	for {
		switch step(stmt) {
		case 101:
			return rows, nil // SQLITE_DONE
		case 100:
			row := make([]string, columnCount(stmt))
			for i := range row {
				row[i] = columnText(stmt, int32(i))
			}
			rows = append(rows, row)
		default:
			return nil, ErrCatalog
		}
	}
}

func (db catalog) exec(sql string, args ...string) error {
	_, err := db.query(sql, args...)
	return err
}
func (db catalog) transaction(fn func() error) error {
	if err := db.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		db.exec("ROLLBACK")
		return err
	}
	if err := db.exec("COMMIT"); err != nil {
		db.exec("ROLLBACK")
		return err
	}
	return nil
}

type catalogMode int

const (
	readOnly catalogMode = iota
	readWrite
	createNew
)

func openCatalog(path string, master []byte, id string, create bool) (catalog, error) {
	mode := readWrite
	if create {
		mode = createNew
	}
	return connectCatalog(path, master, id, mode)
}

func connectCatalog(path string, master []byte, id string, mode catalogMode) (catalog, error) {
	create := mode == createNew
	key, err := subkey(master, "FVCatal1")
	if err != nil {
		return 0, err
	}
	defer clear(key)
	var db catalog
	flags := int32(2) // READWRITE, never implicitly recreate a missing catalog
	if mode == readOnly {
		flags = 1
	}
	if create {
		flags |= 4
	}
	if openDB(path, &db, flags, 0) != 0 {
		if db != 0 {
			closeDB(db)
		}
		return 0, ErrCatalog
	}
	ok := false
	defer func() {
		if !ok {
			closeDB(db)
		}
	}()
	raw := make([]byte, 67)
	defer clear(raw)
	copy(raw, "x'")
	hex.Encode(raw[2:], key)
	raw[66] = '\''
	if keyDB(db, raw, int32(len(raw))) != 0 {
		return 0, ErrCatalog
	}
	version, err := db.query("PRAGMA cipher_version")
	if err != nil || len(version) != 1 || !strings.HasPrefix(version[0][0], "4.") {
		return 0, ErrNative
	}
	options := []string{"PRAGMA temp_store=MEMORY", "PRAGMA foreign_keys=ON", "PRAGMA trusted_schema=OFF"}
	if mode != readOnly {
		options = append(options, "PRAGMA synchronous=FULL", "PRAGMA journal_mode=DELETE")
	}
	for _, q := range options {
		if db.exec(q) != nil {
			return 0, ErrCatalog
		}
	}
	if create {
		err = db.transaction(func() error {
			for _, q := range []string{
				"CREATE TABLE pending(id TEXT PRIMARY KEY, digest TEXT UNIQUE, bytes INTEGER, format TEXT, path TEXT, relative TEXT, identity TEXT)", "CREATE TABLE vault(id TEXT PRIMARY KEY)",
				"CREATE TABLE objects(id TEXT PRIMARY KEY, digest TEXT UNIQUE NOT NULL, bytes INTEGER NOT NULL, format TEXT NOT NULL)",
				"CREATE TABLE sources(path TEXT NOT NULL, relative TEXT NOT NULL, identity TEXT NOT NULL, object TEXT NOT NULL REFERENCES objects(id), PRIMARY KEY(path,object))",
			} {
				if db.exec(q) != nil {
					return ErrCatalog
				}
			}
			return db.exec("INSERT INTO vault VALUES(?)", id)
		})
		if err != nil {
			return 0, err
		}
	}
	rows, err := db.query("SELECT id FROM vault")
	if err != nil || len(rows) != 1 || rows[0][0] != id {
		return 0, ErrCatalog
	}
	if mode != readOnly {
		if err := db.initGallery(); err != nil {
			return 0, err
		}
	}
	ok = true
	return db, nil
}
