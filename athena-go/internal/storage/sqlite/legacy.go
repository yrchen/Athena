package sqlite

import (
	"athena-go/internal/encoding"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	LegacyI386        = "athena-freebsd-i386"
	legacyBoardSize   = 512
	legacyArticleSize = 128
	// NOZAP, NOCOUNT, NOTRAN, GOOD, NOFOWARD, POPULAR. Other flags can affect visibility.
	legacyPublicFlags = 0o1 | 0o2 | 0o4 | 0o400 | 0o4000 | 0o10000
	legacyBoardLimit  = 64 << 20
	legacyIndexLimit  = 128 << 20
	legacyBodyLimit   = 4 << 20
)

const legacySchema = `
CREATE TABLE legacy_boards (
    name TEXT PRIMARY KEY NOT NULL,
    board_id INTEGER NOT NULL UNIQUE REFERENCES boards(id),
    position INTEGER NOT NULL
);
CREATE TABLE legacy_articles (
    board_name TEXT NOT NULL REFERENCES legacy_boards(name),
    filename TEXT NOT NULL,
    article_id INTEGER NOT NULL UNIQUE REFERENCES articles(id),
    position INTEGER NOT NULL,
    source_date TEXT NOT NULL,
    digest BLOB NOT NULL,
    PRIMARY KEY (board_name, filename)
);
`

var legacyArticleName = regexp.MustCompile(`^M\.([0-9]{1,14})\.[A-Za-z0-9]$`)
var legacyBoardName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,11}$`)

type legacyDiagnostic struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

type legacyReport struct {
	Readable       int                `json:"readable"`
	Missing        int                `json:"missing"`
	DecodingErrors int                `json:"decoding_errors"`
	Skipped        int                `json:"skipped"`
	Imported       int                `json:"imported"`
	Existing       int                `json:"existing"`
	Diagnostics    []legacyDiagnostic `json:"diagnostics,omitempty"`
}

type legacyBoard struct {
	name     string
	title    string
	position int
}

type legacyArticle struct {
	filename string
	title    string
	author   string
	date     string
	body     string
	position int
	created  sql.NullInt64
	digest   [32]byte
}

func (r *legacyReport) note(source, message string) {
	r.Diagnostics = append(r.Diagnostics, legacyDiagnostic{source, message})
}

func (r *legacyReport) decode(source string, raw []byte, offset int) string {
	errorsInField := 0
	first := 0
	value, _ := encoding.DecodeArticle(raw, "Big5", func(relative int) {
		if errorsInField == 0 {
			first = offset + relative
		}
		errorsInField++
	})
	if errorsInField != 0 {
		r.DecodingErrors += errorsInField
		r.note(source, fmt.Sprintf("Big5 解碼例外 %d 個，第一個位元組位置 %d", errorsInField, first))
	}
	return value
}

func legacyCString(raw []byte) []byte {
	value, _, _ := bytes.Cut(raw, []byte{0})
	return value
}

func readLegacyFile(root *os.Root, name string, limit int64) ([]byte, error) {
	parts := strings.Split(name, "/")
	for i := 1; i <= len(parts); i++ {
		current := strings.Join(parts[:i], "/")
		info, err := root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if (i < len(parts) && !info.IsDir()) || (i == len(parts) && !info.Mode().IsRegular()) {
			return nil, errors.New("來源必須是一般檔案與目錄")
		}
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("來源檔案超過匯入大小限制")
	}
	return data, err
}

func ScanLegacy(directory, format string, selected []string, onBoard func(legacyBoard) error, onArticle func(string, legacyArticle, *legacyReport) error) (legacyReport, error) {
	var r legacyReport
	if format != LegacyI386 || len(selected) == 0 {
		return r, fmt.Errorf("請指定 -legacy-format %s 與至少一個已確認公開的看板名稱", LegacyI386)
	}
	pending := make(map[string]bool, len(selected))
	for _, name := range selected {
		if !legacyBoardName.MatchString(name) {
			return r, errors.New("公開看板名稱格式無效")
		}
		pending[name] = true
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return r, err
	}
	defer root.Close()
	boards, err := readLegacyFile(root, ".BOARDS", legacyBoardLimit)
	if err != nil {
		return r, err
	}
	if len(boards)%legacyBoardSize != 0 {
		return r, errors.New(".BOARDS 長度不符合指定格式")
	}
	for offset := 0; offset < len(boards); offset += legacyBoardSize {
		record := boards[offset : offset+legacyBoardSize]
		name := string(legacyCString(record[:13]))
		if !pending[name] {
			continue
		}
		delete(pending, name)
		if binary.LittleEndian.Uint32(record[104:108]) & ^uint32(legacyPublicFlags) != 0 ||
			binary.LittleEndian.Uint32(record[120:124]) != 0 || len(legacyCString(record[156:170])) > 0 {
			r.Skipped++
			r.note(".BOARDS", fmt.Sprintf("第 %d 筆看板含存取限制或未確認旗標", offset/legacyBoardSize))
			continue
		}
		boardTitle := r.decode(".BOARDS", legacyCString(record[13:62]), offset+13)
		if strings.TrimSpace(boardTitle) == "" {
			boardTitle = name
		}
		index := path.Join("boards", name, ".LIST")
		records, err := readLegacyFile(root, index, legacyIndexLimit)
		if err != nil {
			r.sourceError(index, err)
			continue
		}
		if len(records)%legacyArticleSize != 0 {
			r.Skipped++
			r.note(index, "文章索引長度不符合指定格式")
			continue
		}
		if onBoard != nil {
			if err := onBoard(legacyBoard{name, boardTitle, offset / legacyBoardSize}); err != nil {
				return r, err
			}
		}
		for entry := 0; entry < len(records); entry += legacyArticleSize {
			header := records[entry : entry+legacyArticleSize]
			filename := string(legacyCString(header[:32]))
			match := legacyArticleName.FindStringSubmatch(filename)
			if len(match) == 0 || header[33] == 'D' || header[127]&0x60 != 0 {
				r.Skipped++
				r.note(index, fmt.Sprintf("第 %d 筆非一般公開文章", entry/legacyArticleSize))
				continue
			}
			bodyPath := path.Join("boards", name, filename)
			body, err := readLegacyFile(root, bodyPath, legacyBodyLimit)
			if err != nil {
				r.sourceError(bodyPath, err)
				continue
			}
			timestamp, _ := strconv.ParseInt(match[1], 10, 64)
			article := legacyArticle{
				filename: filename, position: entry / legacyArticleSize,
				title:   r.decode(index, legacyCString(header[54:127]), entry+54),
				author:  r.decode(index, legacyCString(header[34:48]), entry+34),
				date:    string(legacyCString(header[48:54])),
				body:    r.decode(bodyPath, body, 0),
				created: sql.NullInt64{Int64: timestamp, Valid: timestamp > 0 && timestamp <= 2147483647},
				digest:  sha256.Sum256(body),
			}
			r.Readable++
			if onArticle != nil {
				if err := onArticle(name, article, &r); err != nil {
					return r, err
				}
			}
		}
	}
	for _, name := range selected {
		if pending[name] {
			r.Missing++
			r.note(".BOARDS", "未找到指定看板 "+name)
			delete(pending, name)
		}
	}
	return r, nil
}

func (r *legacyReport) sourceError(source string, err error) {
	if errors.Is(err, os.ErrNotExist) {
		r.Missing++
	} else {
		r.Skipped++
	}
	r.note(source, err.Error())
}

func (c *Catalog) ImportLegacy(ctx context.Context, directory, format string, selected []string) (legacyReport, error) {
	var report legacyReport
	err := c.write(ctx, func(tx *sql.Tx) error {
		var boardID int64
		var scanErr error
		report, scanErr = ScanLegacy(directory, format, selected, func(board legacyBoard) error {
			err := tx.QueryRowContext(ctx, "SELECT board_id FROM legacy_boards WHERE name = ?", board.name).Scan(&boardID)
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err := tx.QueryRowContext(ctx, "INSERT INTO boards(title,public) VALUES (?,1) RETURNING id", board.title).Scan(&boardID); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO legacy_boards VALUES (?,?,?)", board.name, boardID, board.position)
			return err
		}, func(boardName string, article legacyArticle, progress *legacyReport) error {
			var prior []byte
			err := tx.QueryRowContext(ctx, "SELECT digest FROM legacy_articles WHERE board_name = ? AND filename = ?", boardName, article.filename).Scan(&prior)
			if err == nil {
				progress.Existing++
				if !bytes.Equal(prior, article.digest[:]) {
					progress.note(path.Join("boards", boardName, article.filename), "來源內文已變動，保留先前匯入的文章")
				}
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var id int64
			if err := tx.QueryRowContext(ctx, `
INSERT INTO articles (board_id,title,body,author_name,created_at) VALUES (?,?,?,?,?) RETURNING id`,
				boardID, article.title, article.body, article.author, article.created).Scan(&id); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO legacy_articles VALUES (?,?,?,?,?,?)",
				boardName, article.filename, id, article.position, article.date, article.digest[:])
			if err == nil {
				progress.Imported++
			}
			return err
		})
		return scanErr
	})
	if err != nil {
		report.Imported = 0
	}
	return report, err
}
