package lsp

import (
	"net/url"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	prt "github.com/tliron/glsp/protocol_3_16"
)

// Source is an immutable text buffer with precomputed line boundaries.
// Offsets are byte offsets; protocol positions are UTF-16 based as required
// by LSP.
type Source struct {
	Text       string
	lineStarts []int // byte offset of the first byte of each line
	lineEnds   []int // byte offset just past line content, excluding CR/LF
}

func NewSource(text string) *Source {
	starts := make([]int, 1, 32)
	starts[0] = 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	ends := make([]int, len(starts))
	for i := range starts {
		var end int
		if i+1 < len(starts) {
			end = starts[i+1] - 1 // index of '\n'
		} else {
			end = len(text)
		}
		if end > starts[i] && text[end-1] == '\r' {
			end--
		}
		ends[i] = end
	}
	return &Source{Text: text, lineStarts: starts, lineEnds: ends}
}

func (s *Source) LineCount() int { return len(s.lineStarts) }

func (s *Source) lineForOffset(offset int) int {
	if offset < 0 {
		offset = 0
	}
	if offset > len(s.Text) {
		offset = len(s.Text)
	}
	// Find the last line start <= offset.
	i := sort.Search(len(s.lineStarts), func(i int) bool { return s.lineStarts[i] > offset }) - 1
	if i < 0 {
		i = 0
	}
	return i
}

func (s *Source) LineStart(line int) int {
	if line < 0 {
		line = 0
	}
	if line >= len(s.lineStarts) {
		return len(s.Text)
	}
	return s.lineStarts[line]
}

func (s *Source) LineEnd(line int) int {
	if line < 0 {
		line = 0
	}
	if line >= len(s.lineEnds) {
		return len(s.Text)
	}
	return s.lineEnds[line]
}

func (s *Source) LineText(line int) string {
	if line < 0 || line >= len(s.lineStarts) {
		return ""
	}
	return s.Text[s.lineStarts[line]:s.lineEnds[line]]
}

func (s *Source) LineOfOffset(offset int) int { return s.lineForOffset(offset) }

// OffsetToPosition converts a byte offset to an LSP position using UTF-16
// code units for the character component.
func (s *Source) OffsetToPosition(offset int) prt.Position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(s.Text) {
		offset = len(s.Text)
	}
	line := s.lineForOffset(offset)
	start := s.lineStarts[line]
	if offset < start {
		offset = start
	}
	// Clamp positions on the line terminator to the line content end.
	end := s.lineEnds[line]
	if offset > end {
		offset = end
	}
	return prt.Position{Line: uint32(line), Character: uint32(utf16Len(s.Text[start:offset]))}
}

// PositionToOffset converts an LSP position to a byte offset. Out-of-range
// lines/characters clamp to the end of the line or document.
func (s *Source) PositionToOffset(pos prt.Position) int {
	line := int(pos.Line)
	if line < 0 {
		return 0
	}
	if line >= len(s.lineStarts) {
		return len(s.Text)
	}
	start := s.lineStarts[line]
	end := s.lineEnds[line]
	remaining := int(pos.Character)
	if remaining <= 0 {
		return start
	}
	i := start
	for i < end {
		r, size := utf8.DecodeRuneInString(s.Text[i:end])
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if remaining < w {
			return i
		}
		remaining -= w
		i += size
		if remaining == 0 {
			return i
		}
	}
	return end
}

func (s *Source) RangeFromOffsets(start, end int) prt.Range {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if start > len(s.Text) {
		start = len(s.Text)
	}
	if end > len(s.Text) {
		end = len(s.Text)
	}
	return prt.Range{
		Start: s.OffsetToPosition(start),
		End:   s.OffsetToPosition(end),
	}
}

func (s *Source) OffsetRange(r prt.Range) (int, int) {
	start := s.PositionToOffset(r.Start)
	end := s.PositionToOffset(r.End)
	if end < start {
		end = start
	}
	return start, end
}

// Document is an immutable snapshot of an open editor buffer.
type Document struct {
	URI     string
	Path    string
	Version int32
	*Source
}

func NewDocument(uri, text string, version int32) *Document {
	d := &Document{
		URI:     uri,
		Version: version,
		Source:  NewSource(text),
	}
	if p, ok := uriToPath(uri); ok {
		d.Path = p
	}
	return d
}

// URI/path conversion helpers live at the bottom of this file.

type Store struct {
	mu   sync.RWMutex
	docs map[string]*Document
}

func NewStore() *Store {
	return &Store{docs: make(map[string]*Document)}
}

// Set stores a new immutable snapshot and returns it.
func (s *Store) Set(uri, text string, version int32) *Document {
	d := NewDocument(uri, text, version)
	s.mu.Lock()
	s.docs[uri] = d
	s.mu.Unlock()
	return d
}

func (s *Store) Get(uri string) (*Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.docs[uri]
	return d, ok
}

// ByPath returns the open document for a filesystem path, if any.
func (s *Store) ByPath(path string) (*Document, bool) {
	if path == "" {
		return nil, false
	}
	clean := filepath.Clean(path)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.docs {
		if d.Path != "" && filepath.Clean(d.Path) == clean {
			return d, true
		}
	}
	return nil, false
}

func (s *Store) Delete(uri string) {
	s.mu.Lock()
	delete(s.docs, uri)
	s.mu.Unlock()
}

func (s *Store) All() []*Document {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Document, 0, len(s.docs))
	for _, d := range s.docs {
		out = append(out, d)
	}
	return out
}

// uriToPath converts a file:// URI to a local filesystem path.
func uriToPath(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	p := u.Path
	if p == "" {
		return "", false
	}
	if runtime.GOOS == "windows" {
		// file:///C:/foo -> /C:/foo
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		p = filepath.FromSlash(p)
	} else {
		p = filepath.FromSlash(p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p), true
}

// pathToURI converts a local filesystem path to a file:// URI.
func pathToURI(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.ToSlash(filepath.Clean(path))
	if runtime.GOOS == "windows" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	return u.String()
}
