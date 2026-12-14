package core

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// BuildMinimalSQLiteSingleTableDB builds a valid 2-page (8192-byte) SQLite3 database file
// containing a single user table on page 2 with TEXT columns, for zero-dependency unit tests.
func BuildMinimalSQLiteSingleTableDB(tableName string, colNames []string, rows [][]string) []byte {
	const pageSize = 4096
	db := make([]byte, pageSize*2)

	// 100-byte SQLite3 file header on page 1
	copy(db[0:16], "SQLite format 3\x00")
	binary.BigEndian.PutUint16(db[16:18], pageSize)
	db[18] = 1 // write version
	db[19] = 1 // read version
	db[20] = 0 // reserved space
	db[21] = 64
	db[22] = 32
	db[23] = 32
	binary.BigEndian.PutUint32(db[28:32], 2) // 2 pages
	binary.BigEndian.PutUint32(db[40:44], 1) // schema cookie
	binary.BigEndian.PutUint32(db[44:48], 4) // schema format 4
	binary.BigEndian.PutUint32(db[56:60], 1) // UTF-8

	encodeVarint := func(v uint64) []byte {
		if v <= 0x7f {
			return []byte{byte(v)}
		}
		var tmp [9]byte
		n := 0
		for x := v; x > 0; x >>= 7 {
			tmp[n] = byte(x & 0x7f)
			n++
		}
		out := make([]byte, n)
		for i := 0; i < n; i++ {
			b := tmp[n-1-i]
			if i < n-1 {
				b |= 0x80
			}
			out[i] = b
		}
		return out
	}

	encodeRecord := func(types []uint64, bodies [][]byte) []byte {
		var hdr []byte
		for _, t := range types {
			hdr = append(hdr, encodeVarint(t)...)
		}
		totalHdrLen := uint64(len(hdr) + 1)
		if totalHdrLen > 127 {
			totalHdrLen = uint64(len(hdr) + 2)
		}
		rec := append(encodeVarint(totalHdrLen), hdr...)
		for _, b := range bodies {
			rec = append(rec, b...)
		}
		return rec
	}

	writeLeafCells := func(page []byte, hdrOff int, records [][]byte) {
		page[hdrOff] = 0x0d // leaf table b-tree
		binary.BigEndian.PutUint16(page[hdrOff+3:hdrOff+5], uint16(len(records)))
		cellEnd := pageSize
		for i, rec := range records {
			var cell []byte
			cell = append(cell, encodeVarint(uint64(len(rec)))...)
			cell = append(cell, encodeVarint(uint64(i+1))...)
			cell = append(cell, rec...)
			cellEnd -= len(cell)
			copy(page[cellEnd:], cell)
			ptrOff := hdrOff + 8 + i*2
			binary.BigEndian.PutUint16(page[ptrOff:ptrOff+2], uint16(cellEnd))
		}
		binary.BigEndian.PutUint16(page[hdrOff+5:hdrOff+7], uint16(cellEnd))
	}

	// Page 1: sqlite_schema row for tableName at rootpage=2
	colDefs := make([]string, len(colNames))
	for i, c := range colNames {
		colDefs[i] = c + " TEXT"
	}
	createSQL := "CREATE TABLE " + tableName + " (" + strings.Join(colDefs, ", ") + ")"
	schemaRec := encodeRecord(
		[]uint64{
			uint64(len("table")*2 + 13),
			uint64(len(tableName)*2 + 13),
			uint64(len(tableName)*2 + 13),
			1, // int8 rootpage = 2
			uint64(len(createSQL)*2 + 13),
		},
		[][]byte{
			[]byte("table"),
			[]byte(tableName),
			[]byte(tableName),
			{2},
			[]byte(createSQL),
		},
	)
	writeLeafCells(db[0:pageSize], 100, [][]byte{schemaRec})

	// Page 2: table rows
	rowRecs := make([][]byte, 0, len(rows))
	for _, r := range rows {
		ts := make([]uint64, len(colNames))
		bs := make([][]byte, len(colNames))
		for i := range colNames {
			var val string
			if i < len(r) {
				val = r[i]
			}
			ts[i] = uint64(len(val)*2 + 13)
			bs[i] = []byte(val)
		}
		rowRecs = append(rowRecs, encodeRecord(ts, bs))
	}
	writeLeafCells(db[pageSize:pageSize*2], 0, rowRecs)
	return db
}

func TestQuerySQLiteTableMinimalAndRealCLI(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mini.db")
	raw := BuildMinimalSQLiteSingleTableDB(
		"mcp_servers",
		[]string{"id", "name", "server_config"},
		[][]string{
			{"s1", "jadx", `{"command":"uv","args":["run","jadx.py"]}`},
			{"s2", "ida", `{"url":"http://127.0.0.1:13337/mcp"}`},
		},
	)
	if err := os.WriteFile(dbPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var got [][]string
	err := QuerySQLiteTable(dbPath, "mcp_servers", []string{"id", "name", "server_config"}, func(vals []string) bool {
		cp := append([]string(nil), vals...)
		got = append(got, cp)
		return true
	})
	if err != nil {
		t.Fatalf("QuerySQLiteTable failed: %v", err)
	}
	if len(got) != 2 || got[0][1] != "jadx" || got[1][1] != "ida" {
		t.Fatalf("unexpected rows: %+v", got)
	}

	// If sqlite3 CLI is available on host, also test WAL mode + multi-page overflow payload!
	sqliteBin := `E:\andiod\andriod-sdk\platform-tools\sqlite3.exe`
	if _, err := os.Stat(sqliteBin); err != nil {
		if p, lerr := exec.LookPath("sqlite3"); lerr == nil {
			sqliteBin = p
		} else {
			sqliteBin = ""
		}
	}
	if sqliteBin != "" {
		walDB := filepath.Join(t.TempDir(), "wal_test.db")
		bigPayload := strings.Repeat("overflow-json-segment-", 400) // ~8.8 KB (> 4KB page)
		sqlScript := "PRAGMA journal_mode=WAL;\n" +
			"CREATE TABLE `session` (`id` INTEGER PRIMARY KEY, `title` TEXT NOT NULL, `big` TEXT, `time_updated` INTEGER NOT NULL);\n" +
			"INSERT INTO session (id, title, big, time_updated) VALUES (42, 'hello-wal', '" + bigPayload + "', 1765432100123);\n"
		cmd := exec.Command(sqliteBin, walDB, sqlScript)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sqlite3 CLI setup failed: %v (%s)", err, string(out))
		}
		var walRows [][]string
		if err := QuerySQLiteTable(walDB, "session", []string{"id", "title", "big", "time_updated"}, func(vals []string) bool {
			walRows = append(walRows, append([]string(nil), vals...))
			return true
		}); err != nil {
			t.Fatalf("QuerySQLiteTable on WAL DB failed: %v", err)
		}
		if len(walRows) != 1 || walRows[0][0] != "42" || walRows[0][1] != "hello-wal" || walRows[0][2] != bigPayload || walRows[0][3] != "1765432100123" {
			t.Fatalf("unexpected WAL row: count=%d", len(walRows))
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		if ocDB := filepath.Join(home, ".local", "share", "opencode", "opencode.db"); fileExistsForTest(ocDB) {
			count := 0
			if err := QuerySQLiteTable(ocDB, "session", []string{"id", "title", "directory", "time_updated"}, func(vals []string) bool {
				if vals[0] != "" {
					count++
				}
				return true
			}); err != nil {
				t.Fatalf("real opencode.db scan failed: %v", err)
			}
			t.Logf("opencode.db scanned %d sessions", count)
		}
		if cxDB := filepath.Join(home, ".codex", "state_5.sqlite"); fileExistsForTest(cxDB) {
			seen := map[string]struct{}{}
			count := 0
			if err := QuerySQLiteTable(cxDB, "threads", []string{"cwd"}, func(vals []string) bool {
				count++
				if vals[0] != "" {
					seen[vals[0]] = struct{}{}
				}
				return true
			}); err != nil {
				t.Fatalf("real state_5.sqlite scan failed: %v", err)
			}
			t.Logf("state_5.sqlite scanned %d threads (%d distinct cwds)", count, len(seen))
		}
	}
}

func fileExistsForTest(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

