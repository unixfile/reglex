/* reglex's C runtime, as package rt does it in Go. */
#include "reglex.h"

#include <stdlib.h>
#include <string.h>

/* How often chroma's loop stays at one position before it gives the
   character there as an error and moves on. */
#define MAX_STUCK 1000

static void *grow(void *p, int32_t *cap, size_t size) {
	if (*cap > INT32_MAX / 2)
		abort();
	int32_t c = *cap ? 2 * *cap : 16;
	p = realloc(p, (size_t)c * size);
	if (!p)
		abort();
	*cap = c;
	return p;
}

void rx_grow_stack(rx_m *m) { m->stack = grow(m->stack, &m->capstack, sizeof *m->stack); }

void rx_grow_trail(rx_m *m) { m->trail = grow(m->trail, &m->captrail, sizeof *m->trail); }

/* m_init readies m for another text. m is all zero or was used before; its
   bitmaps are clear, as each match leaves them. A limit of 0 is the default
   bound on steps. */
static void m_init(rx_m *m, const int32_t *text, int32_t n, int64_t limit) {
	m->text = text, m->n = n;
	m->limit = limit ? limit : RX_MAX_STEPS + (int64_t)RX_STEPS_PER_CHAR * n;
}

static void m_free(rx_m *m) {
	for (int32_t i = 0; i < m->nseen; i++)
		free(m->seen[i]);
	free(m->seen), free(m->seenwords), free(m->noted);
	free(m->regs), free(m->stack), free(m->trail);
	free(m->wfound), free(m->wwalk), free(m->ends);
}

int32_t rx_words_ends(rx_m *m, const rx_words *w, int32_t pos) {
	int32_t nfound = 0, nwalk = 0;
	/* wwalk holds pairs of node and position, wfound pairs of word and
	   end. */
	if (m->capwwalk < 2)
		m->wwalk = grow(m->wwalk, &m->capwwalk, sizeof *m->wwalk);
	m->wwalk[nwalk++] = 0, m->wwalk[nwalk++] = pos;
	while (nwalk > 0) {
		int32_t node = m->wwalk[nwalk - 2], ap = m->wwalk[nwalk - 1];
		nwalk -= 2;
		if (w->term[node] >= 0) {
			if (nfound + 2 > m->capwfound)
				m->wfound = grow(m->wfound, &m->capwfound, sizeof *m->wfound);
			m->wfound[nfound++] = w->term[node], m->wfound[nfound++] = ap;
		}
		if (ap >= m->n)
			continue;
		int32_t c = m->text[ap];
		for (int32_t e = w->off[node]; e < w->off[node + 1]; e++)
			if (rx_has(w->sets[w->eset[e]], c)) {
				while (nwalk + 2 > m->capwwalk)
					m->wwalk = grow(m->wwalk, &m->capwwalk, sizeof *m->wwalk);
				m->wwalk[nwalk++] = w->eto[e], m->wwalk[nwalk++] = ap + 1;
			}
	}
	int32_t n = nfound / 2;
	/* In the order of the words: an insertion sort, since the list is
	   short. */
	for (int32_t i = 1; i < n; i++)
		for (int32_t j = i; j > 0 && m->wfound[2 * (j - 1)] > m->wfound[2 * j]; j--) {
			int32_t a = m->wfound[2 * j], b = m->wfound[2 * j + 1];
			m->wfound[2 * j] = m->wfound[2 * (j - 1)], m->wfound[2 * j + 1] = m->wfound[2 * (j - 1) + 1];
			m->wfound[2 * (j - 1)] = a, m->wfound[2 * (j - 1) + 1] = b;
		}
	while (n > m->capends)
		m->ends = grow(m->ends, &m->capends, sizeof *m->ends);
	for (int32_t i = 0; i < n; i++)
		m->ends[i] = m->wfound[2 * i + 1];
	return n;
}

/* m_reset readies m for a match of a rule with n registers at pos. */
static void m_reset(rx_m *m, int32_t n, int32_t pos) {
	m->start = pos, m->steps = 0, m->slow = 0;
	m->nstack = 0, m->ntrail = 0;
	if (n > m->capregs) {
		m->regs = realloc(m->regs, (size_t)n * sizeof *m->regs);
		if (!m->regs)
			abort();
		m->capregs = n;
	}
	m->nregs = n;
	for (int32_t i = 0; i < n; i++)
		m->regs[i] = -1;
}

void rx_leave(rx_m *m, int32_t mark) {
	for (int32_t i = mark; i < m->nnoted; i++) {
		uint64_t k = m->noted[i];
		uint32_t pc = (uint32_t)(k >> 32), pos = (uint32_t)k;
		m->seen[pc][pos >> 6] &= ~((uint64_t)1 << (pos & 63));
	}
	m->nnoted = mark;
}

int rx_seen_slow(rx_m *m, int32_t pc, int32_t pos) {
	if (pc >= m->nseen) {
		int32_t n = pc + 1;
		m->seen = realloc(m->seen, (size_t)n * sizeof *m->seen);
		m->seenwords = realloc(m->seenwords, (size_t)n * sizeof *m->seenwords);
		if (!m->seen || !m->seenwords)
			abort();
		for (int32_t i = m->nseen; i < n; i++)
			m->seen[i] = NULL, m->seenwords[i] = 0;
		m->nseen = n;
	}
	if ((int64_t)m->seenwords[pc] * 64 <= m->n) {
		free(m->seen[pc]);
		m->seenwords[pc] = m->n / 64 + 1;
		m->seen[pc] = calloc((size_t)m->seenwords[pc], sizeof(uint64_t));
		if (!m->seen[pc])
			abort();
	}
	uint64_t *w = &m->seen[pc][pos >> 6], bit = (uint64_t)1 << (pos & 63);
	if (*w & bit)
		return 1;
	*w |= bit;
	if (m->nnoted == m->capnoted)
		m->noted = grow(m->noted, &m->capnoted, sizeof *m->noted);
	m->noted[m->nnoted++] = (uint64_t)(uint32_t)pc << 32 | (uint32_t)pos;
	return 0;
}

int rx_in_ranges(int32_t r, const int32_t *ranges, int32_t n) {
	int32_t lo = 0, hi = n / 2;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		if (ranges[2 * mid] <= r)
			lo = mid + 1;
		else
			hi = mid;
	}
	return lo > 0 && r <= ranges[2 * lo - 1];
}

int rx_is_word_wide(int32_t r) { return rx_in_ranges(r, rx_word_ranges, rx_nword_ranges); }

/* rx_fold gives one character for all that are r but for case. */
int32_t rx_fold(int32_t r) {
	int32_t lo = 0, hi = rx_nfolds;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		const int32_t *e = &rx_folds[3 * mid];
		if (r < e[0])
			hi = mid;
		else if (r > e[1])
			lo = mid + 1;
		else
			return r + e[2];
	}
	return r;
}

int32_t rx_same(rx_m *m, int32_t n, int back, int fold, int32_t pos) {
	int32_t from = m->regs[2 * n], to = m->regs[2 * n + 1];
	if (from < 0)
		return -1;
	int32_t k = to - from, at = pos, next = pos + k;
	if (back)
		at = pos - k, next = pos - k;
	if (at < 0 || at + k > m->n)
		return -1;
	const int32_t *t = m->text;
	for (int32_t i = 0; i < k; i++) {
		int32_t a = t[from + i], b = t[at + i];
		if (a != b && !(fold && rx_fold(a) == rx_fold(b)))
			return -1;
	}
	return next;
}

static int32_t prog_run(const rx_inst *code, rx_m *m, int32_t pc, int32_t pos) {
	int32_t base = m->nstack, mark = rx_mark(m), noted = rx_enter(m);
	const int32_t *t = m->text;
	for (;;) {
		if (rx_tick(m)) {
			rx_leave(m, noted);
			return -1;
		}
		const rx_inst *in = &code[pc];
		int ok = 0;
		switch (in->op) {
		case RX_CHAR:
			if (in->back) {
				if ((ok = pos > 0 && rx_has(in->set, t[pos - 1])))
					pos--;
			} else if ((ok = pos < m->n && rx_has(in->set, t[pos])))
				pos++;
			pc++;
			break;
		case RX_SPLIT:
			if (in->memo && rx_seen(m, pc, pos))
				break;
			rx_push(m, in->y, pos);
			pc = in->x, ok = 1;
			break;
		case RX_JMP:
			pc = in->x, ok = 1;
			break;
		case RX_MATCH:
			m->nstack = base;
			rx_leave(m, noted);
			return pos;
		case RX_SAVE:
			rx_set_reg(m, in->x, pos);
			pc++, ok = 1;
			break;
		case RX_CAP:
			rx_group(m, in->x, in->y, pos);
			pc++, ok = 1;
			break;
		case RX_MOVED:
			ok = 1;
			if (pos != m->regs[in->x])
				pc = in->y;
			else
				pc++;
			break;
		case RX_LOOK: {
			int32_t before = rx_mark(m);
			int found = prog_run(code, m, in->x, pos) >= 0;
			if (found && in->not_)
				rx_undo(m, before);
			pc = in->y, ok = found != in->not_;
			break;
		}
		case RX_CUT: {
			int32_t to = prog_run(code, m, in->x, pos);
			if (to >= 0)
				pc = in->y, pos = to, ok = 1;
			break;
		}
		case RX_SAME: {
			int32_t p = rx_same(m, in->x, in->back, in->fold, pos);
			if (p >= 0)
				pos = p, ok = 1;
			pc++;
			break;
		}
		case RX_AT:
			ok = rx_at(m, in->x, pos);
			pc++;
			break;
		}
		if (ok)
			continue;
		if (m->nstack == base || m->slow) {
			m->nstack = base;
			rx_undo(m, mark);
			rx_leave(m, noted);
			return -1;
		}
		rx_branch b = rx_pop(m);
		pc = b.pc, pos = b.pos;
	}
}

int rx_prog_match(const rx_inst *code, rx_m *m, int32_t pos) { return prog_run(code, m, 0, pos) >= 0; }

int rx_match(const rx_rule *ru, const int32_t *text, int32_t n, int32_t pos, int64_t limit, int32_t *regs, int *slow) {
	rx_m m = {0};
	m_init(&m, text, n, limit);
	m_reset(&m, ru->regs, pos);
	int ok = ru->match(&m, pos);
	memcpy(regs, m.regs, (size_t)ru->regs * sizeof *regs);
	*slow = m.slow;
	m_free(&m);
	return ok;
}

/* find_name gives the lexer rx_names has for the n bytes at name, in lower
   case when low is set, or NULL. */
static const rx_lexer *find_name(const char *name, size_t n, int low) {
	int32_t lo = 0, hi = rx_nnames;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		const char *at = rx_names[mid].name;
		int d = 0;
		/* The NUL at the end is compared too. */
		for (size_t i = 0; i <= n && d == 0; i++) {
			unsigned char c = (unsigned char)name[i];
			if (low && c >= 'A' && c <= 'Z')
				c = (unsigned char)(c + ('a' - 'A'));
			d = (int)c - (int)(unsigned char)at[i];
		}
		if (d == 0)
			return rx_names[mid].lexer;
		if (d < 0)
			hi = mid;
		else
			lo = mid + 1;
	}
	return NULL;
}

const rx_lexer *rx_find_lexer(const char *name) {
	size_t n = strlen(name);
	const rx_lexer *l = find_name(name, n, 0);
	return l ? l : find_name(name, n, 1);
}

/* rune_of gives the character that starts the n bytes at s, n > 0, and its
   length in len. A byte that is not UTF-8 is U+FFFD, as in Go. */
static int32_t rune_of(const char *s, size_t n, size_t *len) {
	const unsigned char *b = (const unsigned char *)s;
	static const int32_t least[] = {0, 0, 0x80, 0x800, 0x10000};
	size_t k = b[0] < 0x80 ? 1 : b[0] >> 5 == 6 ? 2 : b[0] >> 4 == 14 ? 3 : b[0] >> 3 == 30 ? 4 : 0;
	*len = 1;
	if (k == 1)
		return b[0];
	if (k == 0 || k > n)
		return 0xFFFD;
	int32_t r = b[0] & (0x7F >> k);
	for (size_t i = 1; i < k; i++) {
		if (b[i] >> 6 != 2)
			return 0xFFFD;
		r = r << 6 | (b[i] & 0x3F);
	}
	if (r < least[k] || r > 0x10FFFF || (r >= 0xD800 && r < 0xE000))
		return 0xFFFD;
	*len = k;
	return r;
}

/* class_end reads one end of a range in a class of the pattern at *g. */
static int32_t class_end(const char **g) {
	size_t len = 0;
	if (**g == '\\' && (*g)[1])
		(*g)++;
	if (!**g)
		return -1;
	int32_t r = rune_of(*g, strlen(*g), &len);
	*g += len;
	return r;
}

/* glob_one matches the first element of the pattern at *g, which is not a
   star, with the start of the n bytes at s, n > 0. It gives the bytes it
   took, 0 for no match, and moves *g past the element on a match. */
static size_t glob_one(const char **g, const char *s, size_t n) {
	const char *p = *g;
	size_t len = 1;
	if (*p == '?') {
		rune_of(s, n, &len);
		p++;
	} else if (*p == '[') {
		int32_t r = rune_of(s, n, &len);
		int in = 0, not = *++p == '^';
		if (not)
			p++;
		do {
			int32_t lo = class_end(&p), hi = lo;
			if (*p == '-') {
				p++;
				hi = class_end(&p);
			}
			if (!*p)
				return 0;
			in |= lo <= r && r <= hi;
		} while (*p != ']');
		p++;
		if (in == not)
			return 0;
	} else {
		if (*p == '\\')
			p++;
		if (!*p || *p != *s)
			return 0;
		p++;
	}
	*g = p;
	return len;
}

/* glob_match tells whether the pattern g, in the form of Go's
   filepath.Match, matches all of the n bytes at s, which hold no slash. */
static int glob_match(const char *g, const char *s, size_t n) {
	const char *star = NULL;
	size_t i = 0, from = 0;
	while (i < n) {
		size_t len = 0;
		if (*g == '*') {
			star = ++g;
			from = i;
		} else if (*g && (len = glob_one(&g, s + i, n - i)) > 0) {
			i += len;
		} else if (star) {
			g = star;
			i = ++from;
		} else {
			return 0;
		}
	}
	while (*g == '*')
		g++;
	return !*g;
}

const rx_lexer *rx_match_filename(const char *filename) {
	/* The suffixes chroma's registry passes over. */
	static const char *const passed[] = {"~", ".bak", ".old", ".orig", ".dpkg-dist", ".dpkg-old", ".ucf-dist",
		".ucf-new", ".ucf-old", ".rpmnew", ".rpmorig", ".rpmsave", ".in"};
	enum { NPASSED = sizeof passed / sizeof *passed };
	size_t n = strlen(filename), sizes[NPASSED + 1];
	int nsizes = 0;
	while (n > 0 && filename[n - 1] == '/')
		n--;
	if (n == 0) {
		if (*filename)
			return NULL;
		filename = ".";
		n = 1;
	}
	const char *s = filename + n;
	while (s > filename && s[-1] != '/')
		s--;
	n -= (size_t)(s - filename);
	sizes[nsizes++] = n;
	for (int k = 0; k < NPASSED; k++) {
		size_t cut = strlen(passed[k]);
		if (cut <= n && memcmp(s + n - cut, passed[k], cut) == 0)
			sizes[nsizes++] = n - cut;
	}
	for (int32_t i = 0; i < rx_nglobs; i++)
		for (int k = 0; k < nsizes; k++)
			if (glob_match(rx_globs[i].name, s, sizes[k]))
				return rx_globs[i].lexer;
	return NULL;
}

/* The loop of states. */

typedef struct view {
	int32_t buf, start, end;
} view;

typedef struct callee {
	const rx_lexer *l;
	int32_t host;
} callee;

/* What the loop works in at one depth of calls: a matcher's state, the
   stack of states and the groups of a match. */
typedef struct rx_frame {
	rx_m m;
	int32_t *stack;
	int32_t capstack;
	view *groups;
	int32_t capgroups;
} rx_frame;

/* The lexer that a using emitter calls. */
typedef struct rx_called {
	const rx_emitter *e;
	callee c;
} rx_called;

#define NCALLED 16 /* a power of two */

static rx_frame *frame_of(rx_run *r, int32_t depth) {
	while (r->nframes <= depth) {
		if (r->nframes == r->capframes)
			r->frames = grow(r->frames, &r->capframes, sizeof *r->frames);
		rx_frame *f = calloc(1, sizeof *f);
		if (!f)
			abort();
		r->frames[r->nframes++] = f;
	}
	return r->frames[depth];
}

static void tok(rx_toks *v, int32_t type, int32_t buf, int32_t start, int32_t end) {
	if (v->n == v->cap)
		v->t = grow(v->t, &v->cap, sizeof *v->t);
	rx_token *t = &v->t[v->n++];
	t->type = type, t->buf = buf, t->start = start, t->end = end;
}

static int32_t add_buf(rx_run *r, int32_t *text, int32_t n, int owned) {
	if (r->nbufs == r->capbufs)
		r->bufs = grow(r->bufs, &r->capbufs, sizeof *r->bufs);
	rx_buf *b = &r->bufs[r->nbufs];
	b->text = text, b->n = n, b->owned = (uint8_t)owned;
#ifdef RX_ORIGIN
	b->from = NULL;
#endif
	return r->nbufs++;
}

static int32_t *new_text(int32_t n) {
	int32_t *t = malloc((size_t)(n ? n : 1) * sizeof *t);
	if (!t)
		abort();
	return t;
}

#ifdef RX_ORIGIN
/* origin gives where in buffer 0 character i of buf lies, or -1. */
static int32_t origin(const rx_run *r, int32_t buf, int32_t i) {
	const int32_t *f = r->bufs[buf].from;
	return f ? f[i] : buf == 0 ? i : -1;
}
#endif

static const int32_t *text_of(rx_run *r, view v) { return r->bufs[v.buf].text + v.start; }

void rx_add_values(rx_run *r, rx_toks *out, int32_t ntok, const int32_t *types, const int32_t *lens, const int32_t *text) {
	int32_t total = 0;
	for (int32_t i = 0; i < ntok; i++)
		total += lens[i];
	int32_t *t = new_text(total);
	if (total > 0)
		memcpy(t, text, (size_t)total * sizeof *t);
	int32_t buf = add_buf(r, t, total, 1), at = 0;
	for (int32_t i = 0; i < ntok; i++) {
		tok(out, types[i], buf, at, at + lens[i]);
		at += lens[i];
	}
}

static int utf8_len(uint32_t c) {
	if (c < 0x80)
		return 1;
	if (c < 0x800)
		return 2;
	if (c < 0x10000)
		return 3;
	return 4;
}

/* put_utf8 writes c at p and gives its length. */
static size_t put_utf8(char *p, uint32_t c) {
	size_t n = (size_t)utf8_len(c);
	static const uint32_t first[] = {0, 0, 0xC0, 0xE0, 0xF0};
	for (size_t i = n; i-- > 1; c >>= 6)
		p[i] = (char)(0x80 | (c & 0x3F));
	p[0] = (char)(first[n] | c);
	return n;
}

/* utf8 writes text as a NUL-terminated string of its own. A NUL in the text
   is C0 80, bytes that no UTF-8 holds, so that it does not end the string. */
static char *utf8(const int32_t *t, int32_t n) {
	size_t size = 1;
	for (int32_t i = 0; i < n; i++)
		size += t[i] ? (size_t)utf8_len((uint32_t)t[i]) : 2;
	char *s = malloc(size), *p = s;
	if (!s)
		abort();
	for (int32_t i = 0; i < n; i++)
		if (t[i])
			p += put_utf8(p, (uint32_t)t[i]);
		else
			*p++ = (char)0xC0, *p++ = (char)0x80;
	*p = 0;
	return s;
}

static int find(rx_run *r, const char *name, callee *c) {
	c->l = NULL, c->host = -1;
	if (r->resolve)
		return r->resolve(name, r->ctx, &c->l, &c->host);
	c->l = rx_find_lexer(name);
	return c->l != NULL;
}

/* find_using gives the lexer that e, a using emitter, calls. It asks for a
   name once in a run, as long as no other emitter takes its place. */
static int find_using(rx_run *r, const rx_emitter *e, callee *c) {
	if (!r->called) {
		r->called = calloc(NCALLED, sizeof *r->called);
		if (!r->called)
			abort();
	}
	rx_called *k = &r->called[(uintptr_t)e / sizeof *e % NCALLED];
	if (k->e != e) {
		if (!find(r, e->name, c))
			return 0;
		k->e = e, k->c = *c;
	}
	*c = k->c;
	return 1;
}

static void tokens(rx_run *r, const rx_lexer *l, view text, int nested, rx_toks *out);

/* call lexes text with c, as chroma's registry gives a lexer: a text that
   is not nested has its line ends made \n. */
static void call(rx_run *r, callee c, view text, int nested, rx_toks *out) {
	int32_t n = text.end - text.start;
	if (c.l) {
		if (!nested) {
			const int32_t *t = text_of(r, text);
			int cr = 0;
			for (int32_t i = 0; i < n && !cr; i++)
				cr = t[i] == '\r';
			if (cr) {
				int32_t *u = new_text(n), k = 0;
				for (int32_t i = 0; i < n; i++) {
					if (t[i] == '\r' && i + 1 < n && t[i + 1] == '\n')
						continue;
					u[k++] = t[i] == '\r' ? '\n' : t[i];
				}
				text.buf = add_buf(r, u, k, 1), text.start = 0, text.end = k;
			}
		}
		tokens(r, c.l, text, nested, out);
		return;
	}
	if (!r->hostlex || r->hostlex(c.host, text_of(r, text), n, nested, r, out, r->ctx))
		r->trouble = r->trouble ? r->trouble : "host";
}

static void lex(rx_run *r, const rx_lexer *l, view text, int32_t first, int nested, rx_toks *out);

static void emit(rx_run *r, const rx_lexer *l, const rx_emitter *e, const view *groups, int32_t ngroups, rx_toks *out);

void rx_tok(rx_toks *out, int32_t type, int32_t buf, int32_t start, int32_t end) { tok(out, type, buf, start, end); }

void rx_emit_group(rx_run *r, const rx_lexer *l, const rx_emitter *e, int32_t buf, int32_t start, int32_t end, rx_toks *out) {
	view g = {buf, start, end};
	emit(r, l, e, &g, 1, out);
}

static void emit(rx_run *r, const rx_lexer *l, const rx_emitter *e, const view *groups, int32_t ngroups, rx_toks *out) {
	switch (e->kind) {
	case RX_TOKEN:
		if (e->type != rx_type_ignore)
			tok(out, e->type, groups[0].buf, groups[0].start, groups[0].end);
		return;
	case RX_USINGSELF:
		lex(r, l, groups[0], e->state, 1, out);
		return;
	case RX_USING: {
		callee c;
		if (!find_using(r, e, &c)) {
			r->trouble = "no such lexer";
			return;
		}
		int32_t from = out->n;
		call(r, c, groups[0], 1, out);
		/* Only a host's lexer gives tokens of Ignore. */
		if (e->nremap == 0 && c.l)
			return;
		int32_t n = from;
		for (int32_t i = from; i < out->n; i++) {
			rx_token t = out->t[i];
			for (int32_t k = 0; k < e->nremap; k++)
				if (t.type == e->remap[2 * k]) {
					t.type = e->remap[2 * k + 1];
					break;
				}
			if (t.type != rx_type_ignore)
				out->t[n++] = t;
		}
		out->n = n;
		return;
	}
	}
	if (e->nkids != ngroups - 1) {
		tok(out, rx_type_error, groups[0].buf, groups[0].start, groups[0].end);
		return;
	}
	callee sub = {0};
	int has = 0;
	if (e->kind == RX_USINGBYGROUP) {
		char *name = utf8(NULL, 0);
		if (e->lexer < ngroups) {
			free(name);
			view g = groups[e->lexer];
			name = utf8(text_of(r, g), g.end - g.start);
		}
		has = find(r, name, &sub);
		free(name);
	}
	for (int32_t i = 0; i < e->nkids && !r->trouble; i++) {
		if (has && i == e->code - 1)
			call(r, sub, groups[i + 1], 0, out);
		else
			emit(r, l, e->kids[i], &groups[i + 1], 1, out);
	}
}

static inline uint16_t dfa_class(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos) {
	return pos < n ? rx_dfa_class(d, t[pos]) : d->end;
}

/* A place in an automaton in tables or rows: the flags of its state, in the
   low byte of f, and the state. In rows s is where the row of the state
   starts, unless the state is settled. rows is a constant to the functions
   below, and INLINED has gcc compile each caller for one form. */
typedef struct place {
	uint32_t s, f;
} place;

#ifdef __GNUC__
#define INLINED static inline __attribute__((always_inline))
#else
#define INLINED static inline
#endif

INLINED place dfa_place(const rx_dfa *d, uint32_t s) { return (place){s, d->flags[s]}; }

INLINED place dfa_cell(uint32_t cell) { return (place){cell >> 8, cell}; }

INLINED place dfa_first(const rx_dfa *d, const int32_t *t, int32_t pos, int rows) {
	int32_t i = pos == 0 ? d->nstart - 1 : rx_dfa_class(d, t[pos - 1]);
	return rows ? dfa_cell(d->rowed[i]) : dfa_place(d, d->start[i]);
}

INLINED place dfa_next(const rx_dfa *d, uint32_t s, uint16_t c, int rows) {
	if (rows)
		return dfa_cell(d->rows[s + c]);
	uint16_t to = d->dense[d->tmpl[s] + c];
	if (to != RX_LISTED)
		return dfa_place(d, to);
	uint32_t i = d->off[s];
	while (d->keys[i] != c)
		i++;
	return dfa_place(d, d->next[i]);
}

INLINED uint32_t dfa_state(const rx_dfa *d, place p, int rows) {
	return rows && !(p.f & RX_SETTLED) ? d->rows[p.s + d->nclasses] : p.s;
}

uint16_t rx_dfa_wide(const rx_dfa *d, int32_t c) {
	int32_t lo = 0, hi = d->nranges / 2;
	if (d->blocks && (uint32_t)c < 0x10000)
		lo = d->blocks[c >> 7], hi = d->blocks[(c >> 7) + 1];
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		if (d->ranges[2 * mid] <= c)
			lo = mid + 1;
		else
			hi = mid;
	}
	if (lo > 0 && c <= d->ranges[2 * lo - 1])
		return d->rclass[lo - 1];
	return d->other;
}

INLINED int32_t run(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos, int rows) {
	place p = dfa_first(d, t, pos, rows);
	for (; !(p.f & RX_NAMED); pos++)
		p = dfa_next(d, p.s, dfa_class(d, t, n, pos), rows);
	return (d->named ? d->named : d->win)[dfa_state(d, p, rows)];
}

int32_t rx_dfa_run(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos) { return d->rows ? run(d, t, n, pos, 1) : run(d, t, n, pos, 0); }

/* note sets the slots of the list l to pos and gives where the next list
   is. */
static inline const uint8_t *note(const uint8_t *l, int32_t *e, int32_t pos) {
	for (int32_t k = *l++; k > 0; k--)
		e[*l++] = pos;
	return l;
}

/* run_end is rx_dfa_run_end, and with groups rx_dfa_run_groups. Most states
   on the way through a long word have no flag, so they cost one test. */
INLINED rx_hit run_end(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos, const rx_sink *g, int groups, int rows) {
	/* give reads all it needs of e before it calls a lexer, which may then
	   write there, so all calls share the slots and take no stack for them. */
	int32_t *e = groups ? g->r->slots : NULL;
	int32_t end = -1, at = pos;
	place p = dfa_first(d, t, pos, rows);
	if (groups)
		note(d->noted, e, -1);
	for (;;) {
		if (p.f & RX_SETTLED) {
			int32_t w = d->win[p.s];
			if (!(p.f & RX_EXACT))
				return rx_hit_of(w, -1, at);
			if (p.f & RX_PAST)
				end = pos;
			if (groups && p.f & RX_GIVES) {
				if (p.f & RX_NOTES) {
					const uint8_t *l = d->noted + d->notes[p.s];
					note(l + 1 + *l, e, pos);
				}
				end = d->give(g, w, at, end, e);
				if (g->r->trouble)
					return rx_hit_of(-1, -1, at);
			}
			return rx_hit_of(w, end, at);
		}
		if (p.f & RX_LOOPS) {
			/* Stay in the state over a run of its characters, as a
			   matcher's loop does. */
			int32_t from = pos;
			pos = rx_span_end(&d->loops[rows ? d->rows[p.s + d->nclasses + 1] : (uint32_t)d->loop[p.s]], t, pos, n);
			if (pos > from) {
				if (p.f & RX_ACCEPT)
					end = pos - 1;
				if (groups && p.f & RX_NOTES)
					note(d->noted + d->notes[dfa_state(d, p, rows)], e, pos - 1);
			}
		}
		int32_t from;
		do {
			uint16_t c = d->end;
			from = pos;
			if (RX_LIKELY(pos < n))
				c = rx_dfa_class(d, t[pos++]);
			p = dfa_next(d, p.s, c, rows);
		} while (!(p.f & (RX_ACCEPT | RX_EXACT | RX_PAST | RX_NOTES | RX_SETTLED | RX_LOOPS)));
		if (p.f & RX_ACCEPT)
			end = from;
		if (groups && p.f & RX_NOTES)
			note(d->noted + d->notes[dfa_state(d, p, rows)], e, from);
	}
}

rx_hit rx_dfa_run_end(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g) {
	return d->rows ? run_end(d, t, n, pos, g, 0, 1) : run_end(d, t, n, pos, g, 0, 0);
}

rx_hit rx_dfa_run_groups(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g) {
	return d->rows ? run_end(d, t, n, pos, g, 1, 1) : run_end(d, t, n, pos, g, 1, 0);
}

/* onerun gives where the run of rule i of st that starts at pos ends,
   before end: past each next character of its one where no earlier rule
   may match, by the lists of first characters or else by the automaton. */
static int32_t onerun(const rx_state *st, int32_t i, const int32_t *t, int32_t n, int32_t pos, int32_t end) {
	const rx_onerun *ru = st->runs[i];
	while (pos < end) {
		pos = rx_span_end(&ru->ascii, t, pos, end);
		if (pos >= end)
			break;
		int32_t c = t[pos];
		if ((uint32_t)c >= 128 && ru->other && rx_has(ru->one, c)) {
			pos++;
			continue;
		}
		if (!st->dfa || !rx_has(ru->one, c) || rx_dfa_run(st->dfa, t, n, pos) != i)
			break;
		pos++;
	}
	return pos;
}

/* note_slow notes that rule i of state ran out of steps at pos. */
static void note_slow(rx_run *r, const rx_lexer *l, int32_t state, int32_t i, int32_t pos, int32_t buf, int32_t base, int32_t n) {
	if (r->nslow == r->capslow)
		r->slow = grow(r->slow, &r->capslow, sizeof *r->slow);
	rx_slow *s = &r->slow[r->nslow++];
	s->lexer = l, s->state = state, s->rule = i, s->pos = pos;
	s->buf = buf, s->start = base, s->end = base + n;
}

static void lex(rx_run *r, const rx_lexer *l, view text, int32_t first, int nested, rx_toks *out) {
	/* Each call inside a call takes C stack, which has no way to say that
	   it is full. */
	if (r->depth >= (r->maxdepth ? r->maxdepth : RX_MAX_DEPTH)) {
		r->trouble = "calls too deep";
		return;
	}
	rx_frame *f = frame_of(r, r->depth++);
	int32_t n = text.end - text.start;
	const int32_t *t = text_of(r, text);
	int32_t end = n;
	if (!nested && l->ensure_nl && !(n > 0 && t[n - 1] == '\n')) {
		int32_t *u = new_text(n + 1);
		if (n > 0)
			memcpy(u, t, (size_t)n * sizeof *u);
		u[n] = '\n';
#ifdef RX_ORIGIN
		int32_t *from = new_text(n + 1);
		for (int32_t i = 0; i < n; i++)
			from[i] = origin(r, text.buf, text.start + i);
		from[n] = -1;
#endif
		text.buf = add_buf(r, u, n + 1, 1), text.start = 0, text.end = n + 1;
#ifdef RX_ORIGIN
		r->bufs[text.buf].from = from;
#endif
		t = u, n++;
	}
	int32_t base = text.start, buf = text.buf;
	rx_m *m = &f->m;
	m_init(m, t, n, r->limit);
	int32_t *stack = f->stack, nstack = 0, capstack = f->capstack;
	if (!stack)
		stack = grow(stack, &capstack, sizeof *stack);
	stack[nstack++] = first;
	int32_t pos = 0, last = -1, stuck = 0;
	const rx_sink sink = {out, buf, base, end, r, l};
	while (pos < end && nstack > 0 && !r->trouble) {
		if (pos != last)
			last = pos, stuck = 0;
		else if (++stuck >= MAX_STUCK) {
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++, stuck = 0;
			continue;
		}
		int32_t state = stack[nstack - 1];
		const rx_state *st = &l->states[state];
		if (st->nrules < 0) {
			r->trouble = "unknown state";
			break;
		}
		/* The automaton names the first rule that may match; the ones before
		   it cannot. Where it follows that rule's match to its end, the rule
		   needs no matcher. */
		int32_t w = -1, wend = -1;
		if (st->steps) {
			/* As long as it gives whole matches of rules that give one token
			   or none and move the stack by one state at most, the loop needs
			   nothing else, so it goes from a token straight on to the
			   next. */
			int stepped = 0;
			for (;;) {
				rx_hit h = st->follow(st->dfa, t, n, pos, &sink);
				pos = (int32_t)h.pos;
				if (pos >= end) {
					stepped = 1;
					break;
				}
				w = (int32_t)(uint32_t)h.what, wend = (int32_t)(h.what >> 32);
				if (wend <= pos)
					break;
				const rx_step *s = &st->steps[w];
				if (s->kind == RX_STEP_OTHER)
					break;
				if (s->run)
					wend = onerun(st, w, t, n, wend, end);
				if (s->token)
					tok(out, s->type, buf, base + pos, base + wend);
				else if (s->whole) {
					rx_call(&sink, st->rules[w]->emit, pos, wend);
					if (r->trouble) {
						stepped = 1;
						break;
					}
				}
				pos = wend;
				if (s->kind != RX_STEP_STAY) {
					if (s->kind == RX_STEP_POP) {
						if (--nstack == 0) {
							stepped = 1;
							break;
						}
					} else {
						if (nstack == capstack)
							stack = grow(stack, &capstack, sizeof *stack);
						stack[nstack++] = s->state;
					}
					state = stack[nstack - 1];
					st = &l->states[state];
					stepped = pos >= end || !st->steps;
				} else
					stepped = pos >= end;
				if (stepped)
					break;
			}
			if (stepped)
				continue;
			if (pos != last)
				last = pos, stuck = 0;
		} else if (st->dfa)
			w = rx_dfa_run(st->dfa, t, n, pos);
		const rx_rule *ru = NULL;
		int matched = 0;
		int32_t ri = -1;
		/* Only the rules that can start with the next character. */
		const int32_t *cands = NULL;
		int32_t ncands = st->nrules;
		if (st->at) {
			int32_t c = t[pos];
			cands = &st->lists[st->at[(uint32_t)c < 128 ? c : 128]];
			ncands = *cands++;
		}
		if (st->dfa) {
			if (w < 0)
				ncands = 0;
			else if (ru = st->rules[w], ri = w, wend >= 0 && ru->emits != RX_EMIT_OTHER) {
				matched = 1;
				m_reset(m, 2, pos);
				m->regs[0] = pos, m->regs[1] = wend;
			} else {
				m_reset(m, ru->regs, pos);
				matched = ru->match(m, pos);
				if (m->slow)
					note_slow(r, l, state, w, pos, buf, base, n);
				/* The rules before w cannot match; w did not. */
				while (!matched && ncands > 0 && (cands ? cands[0] : st->nrules - ncands) <= w) {
					if (cands)
						cands++;
					ncands--;
				}
			}
		}
		for (int32_t k = 0; !matched && k < ncands; k++) {
			int32_t i = cands ? cands[k] : st->nrules - ncands + k;
			ru = st->rules[i];
			m_reset(m, ru->regs, pos);
			matched = ru->match(m, pos);
			if (m->slow)
				note_slow(r, l, state, i, pos, buf, base, n);
			if (matched)
				ri = i;
		}
		if (!matched) {
			if (t[pos] == '\n' && state != first) {
				nstack = 0;
				stack[nstack++] = first;
				continue;
			}
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++;
			continue;
		}
		int32_t *regs = m->regs;
		if (st->runs && st->runs[ri])
			regs[1] = onerun(st, ri, t, n, regs[1], end);
		pos = regs[1];
		int32_t depth = nstack;
		for (int32_t i = 0; i < ru->nmoves; i++) {
			const rx_move *mv = &ru->moves[i];
			if (mv->check && nstack == 0) {
				r->trouble = "pop of an empty stack";
				break;
			}
			if (mv->pop > 0)
				nstack -= mv->pop < nstack ? mv->pop : nstack;
			else if (mv->check)
				;
			else {
				if (nstack == capstack)
					stack = grow(stack, &capstack, sizeof *stack);
				stack[nstack++] = mv->state < 0 ? state : mv->state;
			}
		}
		if (r->trouble)
			break;
		/* A match of nothing that leaves the state as it was would never
		   move on, so chroma takes one character as an error. */
		if (regs[1] == regs[0] && nstack == depth && stack[nstack - 1] == state) {
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++;
		}
		if (ru->emits == RX_EMIT_TOKEN)
			tok(out, ru->emit->type, buf, base + regs[0], base + regs[1]);
		else if (ru->emits == RX_EMIT_WHOLE)
			rx_call(&sink, ru->emit, regs[0], regs[1]);
		else if (ru->emits == RX_EMIT_OTHER && ru->tokens)
			ru->tokens(r, l, ru->emit, regs, buf, base, out);
		else if (ru->emits == RX_EMIT_OTHER) {
			if (ru->groups > f->capgroups) {
				f->capgroups = ru->groups;
				f->groups = realloc(f->groups, (size_t)f->capgroups * sizeof *f->groups);
				if (!f->groups)
					abort();
			}
			view *groups = f->groups;
			for (int32_t i = 0; i < ru->groups; i++) {
				groups[i].buf = buf;
				if (regs[2 * i] >= 0)
					groups[i].start = base + regs[2 * i], groups[i].end = base + regs[2 * i + 1];
				else
					groups[i].start = groups[i].end = base;
			}
			emit(r, l, ru->emit, groups, ru->groups, out);
		}
	}
	if (!r->trouble && pos < end && nstack == 0)
		tok(out, rx_type_error, buf, base + pos, base + end);
	f->stack = stack, f->capstack = capstack;
	r->depth--;
}

/* coalesce joins tokens of one type that follow each other in one
   buffer, as chroma does before it delegates, and drops empty ones. */
static void coalesce(rx_run *r, rx_toks *v) {
	int32_t n = 0;
	int64_t bytes = 0;
	for (int32_t i = 0; i < v->n; i++) {
		rx_token t = v->t[i];
		if (t.start == t.end)
			continue;
		int64_t tb = 0;
		const int32_t *s = r->bufs[t.buf].text;
		for (int32_t k = t.start; k < t.end; k++)
			tb += utf8_len((uint32_t)s[k]);
		if (n > 0) {
			rx_token *p = &v->t[n - 1];
			if (p->type == t.type && p->buf == t.buf && p->end == t.start && bytes < 8192) {
				p->end = t.end;
				bytes += tb;
				continue;
			}
		}
		v->t[n++] = t;
		bytes = tb;
	}
	v->n = n;
}

static int32_t root_of(const rx_lexer *l) { return l->root; }

/* tokens lexes text from the root state, through the delegate when the
   lexer names one. */
static void tokens(rx_run *r, const rx_lexer *l, view text, int nested, rx_toks *out) {
	if (!l->delegate) {
		lex(r, l, text, root_of(l), nested, out);
		return;
	}
	callee root;
	if (!find(r, l->delegate, &root)) {
		r->trouble = "no such lexer";
		return;
	}
	rx_toks lang = {0}, rest = {0};
	lex(r, l, text, root_of(l), nested, &lang);
	if (r->trouble)
		goto done;
	coalesce(r, &lang);
	int mixed = 0;
	int32_t total = 0;
	for (int32_t i = 0; i < lang.n; i++) {
		if (lang.t[i].type == rx_type_other)
			total += lang.t[i].end - lang.t[i].start;
		else
			mixed = 1;
	}
	if (!mixed) {
		call(r, root, text, nested, out);
		goto done;
	}
	int32_t *b = new_text(total), k = 0;
	for (int32_t i = 0; i < lang.n; i++)
		if (lang.t[i].type == rx_type_other) {
			const int32_t *s = r->bufs[lang.t[i].buf].text;
			for (int32_t j = lang.t[i].start; j < lang.t[i].end; j++)
				b[k++] = s[j];
		}
	view bv = {add_buf(r, b, total, 1), 0, total};
#ifdef RX_ORIGIN
	int32_t *from = new_text(total), at = 0;
	for (int32_t i = 0; i < lang.n; i++)
		if (lang.t[i].type == rx_type_other)
			for (int32_t j = lang.t[i].start; j < lang.t[i].end; j++)
				from[at++] = origin(r, lang.t[i].buf, j);
	r->bufs[bv.buf].from = from;
#endif
	call(r, root, bv, nested, &rest);
	if (r->trouble)
		goto done;
	coalesce(r, &rest);
	/* Each Other token takes its types from the root lexer's tokens of
	   the Other text, cut to its length. */
	rx_token cur = {0}, pending = {0};
	int32_t next = 0;
	for (int32_t i = 0; i < lang.n; i++) {
		rx_token t = lang.t[i];
		if (t.type != rx_type_other) {
			if (pending.end > pending.start) {
				tok(out, pending.type, pending.buf, pending.start, pending.end);
				pending.start = pending.end = 0;
			}
			tok(out, t.type, t.buf, t.start, t.end);
			continue;
		}
		for (int32_t left = t.end - t.start; left > 0;) {
			if (cur.end == cur.start) {
				if (next == rest.n)
					break;
				cur = rest.t[next++];
				continue;
			}
			int32_t n = cur.end - cur.start;
			if (left < n)
				n = left;
			if (pending.end == pending.start)
				pending = cur, pending.end = cur.start + n;
			else
				pending.end += n;
			cur.start += n;
			left -= n;
			if (cur.end == cur.start) {
				tok(out, pending.type, pending.buf, pending.start, pending.end);
				pending.start = pending.end = 0;
			}
		}
	}
	if (pending.end > pending.start)
		tok(out, pending.type, pending.buf, pending.start, pending.end);
done:
	free(lang.t);
	free(rest.t);
}

int rx_tokens(rx_run *r, const rx_lexer *l, const int32_t *text, int32_t n, int nested) {
	static const int32_t none[1];
	if (n < 0 || n > RX_MAX_TEXT) {
		r->trouble = "text too long";
		return -1;
	}
	int32_t buf = add_buf(r, (int32_t *)(text ? text : none), n, 0);
	view v = {buf, 0, n};
	tokens(r, l, v, nested, &r->out);
	return r->trouble ? -1 : 0;
}

/* decode writes the n bytes of UTF-8 at s to t, and gives how many code
   points, or RX_MAX_TEXT + 1 where there are more than RX_MAX_TEXT. As in
   Go, each byte that starts no character is U+FFFD, and as in chroma, \r\n
   and \r are \n. */
static int32_t decode(const unsigned char *s, size_t n, int32_t *t) {
	int32_t k = 0;
	for (size_t i = 0; i < n && k <= RX_MAX_TEXT;) {
		int32_t c = s[i++], least = 0;
		size_t more = 0;
		if (c >= 0x80) {
			if (c >= 0xC2 && c < 0xE0)
				more = 1, c &= 0x1F, least = 0x80;
			else if (c >= 0xE0 && c < 0xF0)
				more = 2, c &= 0x0F, least = 0x800;
			else if (c >= 0xF0 && c < 0xF5)
				more = 3, c &= 0x07, least = 0x10000;
			size_t j = 0;
			if (more <= n - i)
				for (; j < more && (s[i + j] & 0xC0) == 0x80; j++)
					c = c << 6 | (s[i + j] & 0x3F);
			if (more == 0 || j < more || c < least || c > 0x10FFFF || (c >= 0xD800 && c < 0xE000))
				c = 0xFFFD;
			else
				i += more;
		} else if (c == '\r') {
			c = '\n';
			if (i < n && s[i] == '\n')
				i++;
		}
		t[k++] = c;
	}
	return k;
}

int rx_tokens_utf8(rx_run *r, const rx_lexer *l, const char *text, size_t size) {
	if (size / 4 > RX_MAX_TEXT || size >= SIZE_MAX / sizeof(int32_t)) {
		r->trouble = "text too long";
		return -1;
	}
	int32_t *t = malloc((size + 1) * sizeof *t);
	if (!t)
		abort();
	int32_t n = decode((const unsigned char *)text, size, t), buf = r->nbufs;
	int failed = rx_tokens(r, l, t, n, 0);
	if (r->nbufs > buf)
		r->bufs[buf].owned = 1;
	else
		free(t);
	return failed;
}

/* class_of gives the class of type, its own or its nearest parent's, "" for
   none. */
static const char *class_of(int32_t type) {
	for (;;) {
		int32_t lo = 0, hi = rx_nclasses;
		while (lo < hi) {
			int32_t mid = lo + (hi - lo) / 2;
			if (rx_classes[mid].type < type)
				lo = mid + 1;
			else
				hi = mid;
		}
		if (lo < rx_nclasses && rx_classes[lo].type == type)
			return rx_classes[lo].name;
		if (type == 0)
			return "";
		type = type % 100 ? type / 100 * 100 : type % 1000 ? type / 1000 * 1000 : 0;
	}
}

/* page is the HTML written so far. */
typedef struct page {
	char *s;
	size_t n, cap;
} page;

/* room makes room for more bytes. */
static void room(page *p, size_t more) {
	if (p->cap - p->n >= more)
		return;
	if (p->cap > SIZE_MAX / 2 - more)
		abort();
	p->cap = 2 * p->cap + more;
	p->s = realloc(p->s, p->cap);
	if (!p->s)
		abort();
}

static void put(page *p, const char *s) {
	size_t n = strlen(s);
	room(p, n);
	memcpy(p->s + p->n, s, n);
	p->n += n;
}

/* put_char writes c as HTML, at most 5 bytes, which there is room for. */
static void put_char(page *p, int32_t c) {
	char *s = p->s + p->n;
	const char *e = c == '&' ? "&amp;" : c == '<' ? "&lt;" : c == '>' ? "&gt;" : c == '"' ? "&#34;" : c == '\'' ? "&#39;" : NULL;
	if (e) {
		size_t n = strlen(e);
		memcpy(s, e, n);
		p->n += n;
	} else if (c >= 0 && c < 0x80) {
		s[0] = (char)c;
		p->n++;
	} else {
		if (c < 0 || c > 0x10FFFF || (c >= 0xD800 && c < 0xE000))
			c = 0xFFFD;
		p->n += put_utf8(s, (uint32_t)c);
	}
}

char *rx_html(const rx_run *r, int lines, size_t *size) {
	static const char line[] = "<span class=\"line\"><span class=\"cl\">", line_end[] = "</span></span>";
	page p = {0};
	/* What is open: a line, and an element for tokens of type. */
	int in_line = 0, in_type = 0, tagged = 0;
	int32_t type = 0;
	room(&p, 256);
	if (lines)
		put(&p, "<pre class=\"chroma\"><code>");
	for (int32_t i = 0; i < r->out.n; i++) {
		const rx_token *k = &r->out.t[i];
		const int32_t *t = r->bufs[k->buf].text;
		for (int32_t at = k->start; at < k->end;) {
			if (!in_type || type != k->type) {
				if (in_type && tagged)
					put(&p, "</span>");
				if (lines && !in_line)
					put(&p, line), in_line = 1;
				const char *class = class_of(k->type);
				type = k->type, in_type = 1, tagged = *class != 0;
				if (tagged)
					put(&p, "<span class=\""), put(&p, class), put(&p, "\">");
			}
			int32_t end = k->end - at > 256 ? at + 256 : k->end;
			room(&p, 5 * (size_t)(end - at));
			while (at < end && t[at] != '\n')
				put_char(&p, t[at++]);
			if (at == end)
				continue;
			/* chroma's formatter cuts a token at each line end. */
			put_char(&p, t[at++]);
			if (tagged)
				put(&p, "</span>");
			in_type = 0;
			if (lines)
				put(&p, line_end), in_line = 0;
		}
	}
	if (in_type && tagged)
		put(&p, "</span>");
	if (lines) {
		if (in_line)
			put(&p, line_end);
		put(&p, "</code></pre>");
	}
	room(&p, 1);
	p.s[p.n] = 0;
	if (size)
		*size = p.n;
	return p.s;
}

void rx_run_free(rx_run *r) {
	for (int32_t i = 0; i < r->nbufs; i++) {
#ifdef RX_ORIGIN
		free(r->bufs[i].from);
#endif
		if (r->bufs[i].owned)
			free(r->bufs[i].text);
	}
	for (int32_t i = 0; i < r->nframes; i++) {
		m_free(&r->frames[i]->m);
		free(r->frames[i]->stack), free(r->frames[i]->groups), free(r->frames[i]);
	}
	free(r->frames), free(r->called);
	r->frames = NULL, r->called = NULL;
	r->nframes = r->capframes = 0;
	free(r->bufs), free(r->slow), free(r->out.t);
	r->bufs = NULL, r->slow = NULL, r->out.t = NULL;
	r->nbufs = r->capbufs = r->nslow = r->capslow = 0;
	r->out.n = r->out.cap = 0;
	r->trouble = NULL;
}
