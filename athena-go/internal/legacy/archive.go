package legacy

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"athena-go/internal/encoding"
)

// The 7-byte prefix is written by SO/admin.c:m_newbrd and read by WD/board.c.
func boardMetadata(r *Report, record []byte, name, rawTitle string, offset int) Board {
	b := Board{Name: name, Title: rawTitle, RawTitle: rawTitle, Position: offset / legacyBoardSize, Flags: binary.LittleEndian.Uint32(record[104:108]), MaxPosts: binary.LittleEndian.Uint32(record[176:180]), MaxAge: binary.LittleEndian.Uint32(record[180:184])}
	raw := legacyCString(record[13:62])
	if len(raw) > 7 && raw[4] == ' ' {
		decodePart := func(part []byte) string { value, _ := encoding.DecodeArticle(part, "Big5", func(int) {}); return value }
		marker := decodePart(raw[5:7])
		switch marker {
		case "●", "◎", "★", "☆":
			b.Category = strings.TrimSpace(decodePart(raw[:4]))
			b.Title = strings.TrimSpace(decodePart(raw[7:]))
			if b.Title == "" {
				b.Title = name
			}
		}
	}
	var description []string
	for i := 0; i < 3; i++ {
		line := r.decode(".BOARDS", legacyCString(record[184+i*80:264+i*80]), offset+184+i*80)
		description = append(description, line)
	}
	b.Description = strings.TrimRight(strings.Join(description, "\n"), "\n")
	return b
}

type ArchiveFolder struct{ Source, Parent, Title string }
type ArchiveArticle struct {
	Folder, Source string
	Article        Article
}

var archiveDirectoryName = regexp.MustCompile(`^D[0-9A-F]{1,3}$`)

const maxArchiveDepth = 64

// The C archive uses man/boards/<board>/.DIR and stampdir's D%X directory names.
func scanArchive(root *os.Root, boardName string, r *Report, onFolder func(string, ArchiveFolder, *Report) error, onArticle func(string, ArchiveArticle, *Report) error) error {
	base := path.Join("man", "boards", boardName)
	if _, err := root.Lstat(path.Join(base, ".DIR")); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var walk func(string, string, string, int) error
	walk = func(source, parent, title string, depth int) error {
		if depth > maxArchiveDepth {
			r.Skipped++
			r.Note(source, "精華區深度超過限制")
			return nil
		}
		index := path.Join(source, ".DIR")
		records, err := readLegacyFile(root, index, legacyIndexLimit)
		if err != nil {
			r.sourceError(index, err)
			return nil
		}
		if len(records)%legacyArticleSize != 0 {
			r.Skipped++
			r.Note(index, "精華區索引長度不符合指定格式")
			return nil
		}
		r.ArchiveFolders++
		if onFolder != nil {
			if err := onFolder(boardName, ArchiveFolder{Source: source, Parent: parent, Title: title}, r); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for offset := 0; offset < len(records); offset += legacyArticleSize {
			h := records[offset : offset+legacyArticleSize]
			filename := string(legacyCString(h[:32]))
			folder := archiveDirectoryName.MatchString(filename)
			match := legacyArticleName.FindStringSubmatch(filename)
			if seen[filename] || h[33] == 'D' || h[127]&0x20 != 0 || (!folder && (len(match) == 0 || h[127]&0x40 != 0)) {
				r.Skipped++
				r.Note(index, fmt.Sprintf("第 %d 筆非支援的公開精華區項目或重複索引", offset/legacyArticleSize))
				continue
			}
			seen[filename] = true
			rawTitle := r.decode(index, legacyCString(h[54:127]), offset+54)
			itemTitle := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(rawTitle, "◆ "), "◇ "))
			if itemTitle == "" || strings.HasPrefix(itemTitle, "-") {
				r.Skipped++
				r.Note(index, fmt.Sprintf("第 %d 筆空白或分隔項目", offset/legacyArticleSize))
				continue
			}
			itemPath := path.Join(source, filename)
			if folder {
				if err := walk(itemPath, source, itemTitle, depth+1); err != nil {
					return err
				}
				continue
			}
			body, err := readLegacyFile(root, itemPath, legacyBodyLimit)
			if err != nil {
				r.sourceError(itemPath, err)
				continue
			}
			timestamp, _ := strconv.ParseInt(match[1], 10, 64)
			item := Article{Filename: filename, Title: itemTitle, Author: r.decode(index, legacyCString(h[34:48]), offset+34), Date: string(legacyCString(h[48:54])), Body: r.decode(itemPath, body, 0), Position: offset / legacyArticleSize, Created: validTimestamp(timestamp), Digest: sha256.Sum256(body)}
			r.ArchiveReadable++
			if onArticle != nil {
				if err := onArticle(boardName, ArchiveArticle{Folder: source, Source: itemPath, Article: item}, r); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(base, "", "舊站精華區", 0)
}
