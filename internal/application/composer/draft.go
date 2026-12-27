package composer

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// DraftPart is a piece of one text field, in the order it was written.
type DraftPart struct {
	Field string `json:"field"`
	Delta string `json:"delta"`
}

const (
	draftInterval = 50 * time.Millisecond
	draftTimeout  = 250 * time.Millisecond
)

// draftWriter forwards the text to the screen while the AI writes. The first failure ends the live text
// of this run: a draft with a hole would be worse than none, and the result comes from the database.
type draftWriter struct {
	drafts  Drafts
	log     *zap.Logger
	id      domain.GenerationID
	run     int
	reader  textReader
	pending []DraftPart
	flushed time.Time
	isOff   bool
}

func newDraftWriter(drafts Drafts, log *zap.Logger, id domain.GenerationID, run int) *draftWriter {
	return &draftWriter{drafts: drafts, log: log, id: id, run: run}
}

func (w *draftWriter) add(ctx context.Context, piece string) {
	w.pending = append(w.pending, w.reader.read(piece)...)
	if time.Since(w.flushed) >= draftInterval {
		w.flush(ctx)
	}
}

func (w *draftWriter) flush(ctx context.Context) {
	if w.isOff || len(w.pending) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(obs.Untraced(ctx), draftTimeout)
	defer cancel()
	if err := w.drafts.Append(ctx, w.id, w.run, joined(w.pending)); err != nil {
		w.isOff = true
		w.log.Warn("live text stopped", obs.Ctx(ctx), zap.Error(err))
	}
	w.pending, w.flushed = nil, time.Now()
}

func (w *draftWriter) complete(ctx context.Context, answer string) {
	w.flush(ctx)
	ctx, cancel := context.WithTimeout(obs.Untraced(ctx), draftTimeout)
	defer cancel()
	if err := w.drafts.Complete(ctx, w.id, w.run, answer); err != nil {
		w.log.Warn("finished draft not stored", obs.Ctx(ctx), zap.Error(err))
	}
}

func joined(parts []DraftPart) []DraftPart {
	var out []DraftPart
	for _, p := range parts {
		if last := len(out) - 1; last >= 0 && out[last].Field == p.Field {
			out[last].Delta += p.Delta
			continue
		}
		out = append(out, p)
	}
	return out
}

// textReader finds the texts inside a JSON answer that is still being written. It does not validate:
// the finished answer is parsed properly later.
type textReader struct {
	stack    []jsonLevel
	inString bool
	isKey    bool
	key      strings.Builder
	escape   []rune // the characters after a backslash
	high     rune   // the first half of a surrogate pair
}

type jsonLevel struct {
	isArray   bool
	key       string
	index     int
	wantsName bool
}

func (r *textReader) read(piece string) []DraftPart {
	var parts []DraftPart
	var text strings.Builder
	flush := func() {
		if field := r.field(); field != "" && text.Len() > 0 {
			parts = append(parts, DraftPart{Field: field, Delta: text.String()})
		}
		text.Reset()
	}
	for _, c := range piece {
		if !r.inString {
			r.structure(c)
			continue
		}
		decoded, isClosed := r.character(c)
		switch {
		case isClosed && r.isKey:
			r.stack[len(r.stack)-1].key = r.key.String()
		case isClosed:
			flush()
		case decoded != 0 && r.isKey:
			r.key.WriteRune(decoded)
		case decoded != 0:
			text.WriteRune(decoded)
		}
	}
	flush()
	return parts
}

func (r *textReader) structure(c rune) {
	top := len(r.stack) - 1
	switch c {
	case '{', '[':
		r.stack = append(r.stack, jsonLevel{isArray: c == '[', wantsName: c == '{'})
	case '}', ']':
		if top >= 0 {
			r.stack = r.stack[:top]
		}
	case ',':
		if top >= 0 {
			r.stack[top].index++
			r.stack[top].wantsName = !r.stack[top].isArray
		}
	case ':':
		if top >= 0 {
			r.stack[top].wantsName = false
		}
	case '"':
		r.inString, r.isKey = true, top >= 0 && r.stack[top].wantsName
		r.key.Reset()
	}
}

// character decodes one character inside a string. It returns 0 while an escape is incomplete.
func (r *textReader) character(c rune) (decoded rune, isClosed bool) {
	if len(r.escape) == 0 {
		switch c {
		case '"':
			r.inString = false
			return 0, true
		case '\\':
			r.escape = append(r.escape, c)
			return 0, false
		default:
			return c, false
		}
	}
	r.escape = append(r.escape, c)
	const unicodeEscape = 6 // \uXXXX
	if r.escape[1] == 'u' && len(r.escape) < unicodeEscape {
		return 0, false
	}
	escape := string(r.escape[1:])
	r.escape = r.escape[:0]
	if escape[0] != 'u' {
		if plain, ok := map[string]rune{"n": '\n', "t": '\t', "r": '\r', "b": '\b', "f": '\f'}[escape]; ok {
			return plain, false
		}
		return c, false
	}
	value, err := strconv.ParseUint(escape[1:], 16, 16)
	if err != nil {
		return 0, false
	}
	decoded = rune(value)
	if r.high != 0 {
		decoded, r.high = utf16.DecodeRune(r.high, decoded), 0
		return decoded, false
	}
	if utf16.IsSurrogate(decoded) {
		r.high = decoded
		return 0, false
	}
	return decoded, false
}

// field names the current text the way the screen does, or returns "".
func (r *textReader) field() string {
	path := make([]string, 0, len(r.stack))
	for _, level := range r.stack {
		if level.isArray {
			path = append(path, strconv.Itoa(level.index))
		} else {
			path = append(path, level.key)
		}
	}
	switch {
	case len(path) == 1 && path[0] == "sms_text":
		return "sms.text"
	case len(path) == 2 && path[0] == "email" && path[1] != "paragraphs",
		len(path) == 3 && path[0] == "email" && path[1] == "paragraphs":
		return strings.Join(path, ".")
	default:
		return ""
	}
}
