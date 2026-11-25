package legacy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"athena-go/internal/encoding"
)

const (
	FormatI386        = "athena-freebsd-i386"
	legacyBoardSize   = 512
	legacyArticleSize = 128
	// NOZAP, NOCOUNT, NOTRAN, GOOD, NOFOWARD, POPULAR. Other flags can affect visibility.
	legacyPublicFlags = 0o1 | 0o2 | 0o4 | 0o400 | 0o4000 | 0o10000
	legacyBoardLimit  = 64 << 20
	legacyIndexLimit  = 128 << 20
	legacyBodyLimit   = 4 << 20
)

var legacyArticleName = regexp.MustCompile(`^M\.([0-9]{1,14})\.[A-Za-z0-9]$`)
var legacyBoardName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,11}$`)

type Diagnostic struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

type Report struct {
	Readable        int          `json:"readable"`
	Missing         int          `json:"missing"`
	DecodingErrors  int          `json:"decoding_errors"`
	Skipped         int          `json:"skipped"`
	Imported        int          `json:"imported"`
	Existing        int          `json:"existing"`
	ArchiveFolders  int          `json:"archive_folders"`
	ArchiveReadable int          `json:"archive_readable"`
	ArchiveImported int          `json:"archive_imported"`
	ArchiveExisting int          `json:"archive_existing"`
	Diagnostics     []Diagnostic `json:"diagnostics,omitempty"`
}

type Board struct {
	Name                            string
	Title                           string
	RawTitle, Category, Description string
	Flags, MaxPosts, MaxAge         uint32
	Position                        int
}

type Article struct {
	Filename string
	Title    string
	Author   string
	Date     string
	Body     string
	Position int
	Created  *int64
	Digest   [32]byte
}

func (r *Report) Note(source, message string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{source, message})
}

func (r *Report) decode(source string, raw []byte, offset int) string {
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
		r.Note(source, fmt.Sprintf("Big5 解碼例外 %d 個，第一個位元組位置 %d", errorsInField, first))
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

func Scan(directory, format string, selected []string, onBoard func(Board) error, onArticle func(string, Article, *Report) error) (Report, error) {
	return ScanWithArchive(directory, format, selected, onBoard, onArticle, nil, nil)
}

func ScanWithArchive(directory, format string, selected []string, onBoard func(Board) error, onArticle func(string, Article, *Report) error, onFolder func(string, ArchiveFolder, *Report) error, onArchiveArticle func(string, ArchiveArticle, *Report) error) (Report, error) {
	var r Report
	if format != FormatI386 || len(selected) == 0 {
		return r, fmt.Errorf("請指定 -legacy-format %s 與至少一個已確認公開的看板名稱", FormatI386)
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
			r.Note(".BOARDS", fmt.Sprintf("第 %d 筆看板含存取限制或未確認旗標", offset/legacyBoardSize))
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
			r.Note(index, "文章索引長度不符合指定格式")
			continue
		}
		metadata := boardMetadata(&r, record, name, boardTitle, offset)
		if onBoard != nil {
			if err := onBoard(metadata); err != nil {
				return r, err
			}
		}
		for entry := 0; entry < len(records); entry += legacyArticleSize {
			header := records[entry : entry+legacyArticleSize]
			filename := string(legacyCString(header[:32]))
			match := legacyArticleName.FindStringSubmatch(filename)
			if len(match) == 0 || header[33] == 'D' || header[127]&0x60 != 0 {
				r.Skipped++
				r.Note(index, fmt.Sprintf("第 %d 筆非一般公開文章", entry/legacyArticleSize))
				continue
			}
			bodyPath := path.Join("boards", name, filename)
			body, err := readLegacyFile(root, bodyPath, legacyBodyLimit)
			if err != nil {
				r.sourceError(bodyPath, err)
				continue
			}
			timestamp, _ := strconv.ParseInt(match[1], 10, 64)
			article := Article{
				Filename: filename, Position: entry / legacyArticleSize,
				Title:   r.decode(index, legacyCString(header[54:127]), entry+54),
				Author:  r.decode(index, legacyCString(header[34:48]), entry+34),
				Date:    string(legacyCString(header[48:54])),
				Body:    r.decode(bodyPath, body, 0),
				Created: validTimestamp(timestamp),
				Digest:  sha256.Sum256(body),
			}
			r.Readable++
			if onArticle != nil {
				if err := onArticle(name, article, &r); err != nil {
					return r, err
				}
			}
		}
		if err := scanArchive(root, name, &r, onFolder, onArchiveArticle); err != nil {
			return r, err
		}
	}
	for _, name := range selected {
		if pending[name] {
			r.Missing++
			r.Note(".BOARDS", "未找到指定看板 "+name)
			delete(pending, name)
		}
	}
	return r, nil
}

func (r *Report) sourceError(source string, err error) {
	if errors.Is(err, os.ErrNotExist) {
		r.Missing++
	} else {
		r.Skipped++
	}
	r.Note(source, err.Error())
}

func validTimestamp(timestamp int64) *int64 {
	if timestamp > 0 && timestamp <= 2147483647 {
		return &timestamp
	}
	return nil
}

type Importer interface {
	ImportLegacy(context.Context, string, string, []string) (Report, error)
}
