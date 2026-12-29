/* What the lexers need of libc, and the entry from Go. Each call has a block
   of 2^LUD_BITS bytes, aligned to its size, that holds this head, the C stack
   and the heap, so the head is found from the stack pointer and no state is
   shared between threads. */
#include "reglex.h"
#include <emmintrin.h>
#define LUD_BITS 30
#define LUD_STACK (2u << 20)

typedef struct head {
	uintptr_t next, end, last; /* free space, its end and the last block given */
	void *jump[5];
} head;

typedef struct { int32_t type, start, end; } span;
typedef struct name {
	const char *name;
	const rx_lexer *l;
	int64_t id; /* over 0 */
} name;
typedef struct call {
	const rx_lexer *l; /* found by name where NULL */
	const char *name;
	const char *text;
	int64_t size;
	span *out;
	int64_t room, n; /* n is the count of spans, also when room is too small */
	/* With names, the lexers a call names are found there and not in this
	   image. One that is not loaded is asked for in need. */
	struct name *names;
	int64_t nnames, need;
	/* Names that chroma's rules were asked about, in order: id is 0 for one
	   that no lexer has and under 0 for one that only chroma has. With ask, a
	   name that is in neither list is asked for: need is then NEW and asked the
	   name. With plain, the text for a lexer that only chroma has comes out
	   plain. */
	struct name *more;
	int64_t nmore, ask, plain;
	const char *asked;
	/* The tokens of the blocks for lexers that only chroma has, in the order of
	   the text. For the next one, need is CHROMA and block its text. */
	const struct hosted *hosted;
	int64_t nhosted, used;
	const int32_t *block;
	int64_t nblock, nested;
} call;
/* Types and lengths in turn, n of both together, that cover the block. */
typedef struct hosted { const int32_t *v; int64_t n; } hosted;
enum { CHROMA = -1, NEW = -2 };

static inline head *here(void) { return (head *)((uintptr_t)__builtin_frame_address(0) & ~(((uintptr_t)1 << LUD_BITS) - 1)); }

__attribute__((noreturn)) void abort(void) { __builtin_longjmp(here()->jump, 1); }
void *memcpy(void *restrict d, const void *restrict s, size_t n) {
	void *r = d;
	__asm__ volatile("rep movsb" : "+D"(d), "+S"(s), "+c"(n) : : "memory");
	return r;
}
void *memset(void *d, int c, size_t n) {
	void *r = d;
	__asm__ volatile("rep stosb" : "+D"(d), "+c"(n) : "a"(c) : "memory");
	return r;
}
int memcmp(const void *a, const void *b, size_t n) {
	const unsigned char *x = a, *y = b;
	for (; n; n--, x++, y++)
		if (*x != *y)
			return *x - *y;
	return 0;
}
size_t strlen(const char *s) {
	size_t n = 0;
	while (s[n])
		n++;
	return n;
}
void *malloc(size_t n) {
	head *h = here();
	uintptr_t p = h->next + 16;
	n = (n + 15) & ~(size_t)15;
	if (n > h->end - p)
		abort();
	((size_t *)p)[-1] = n;
	h->next = p + n, h->last = p;
	return (void *)p;
}
void *calloc(size_t a, size_t b) { return memset(malloc(a * b), 0, a * b); }
void free(void *p) {
	head *h = here();
	if (p && (uintptr_t)p == h->last)
		h->next = h->last - 16;
}
void *realloc(void *p, size_t n) {
	if (!p)
		return malloc(n);
	head *h = here();
	size_t old = ((size_t *)p)[-1];
	if (n <= old)
		return p;
	if ((uintptr_t)p == h->last) {
		n = (n + 15) & ~(size_t)15;
		if (n > h->end - h->last)
			abort();
		((size_t *)p)[-1] = n, h->next = h->last + n;
		return p;
	}
	return memcpy(malloc(n), p, old);
}

/* unpack writes text to t as code points and gives how many. It gives -1 for
   a text that is not plain ASCII without a carriage return. */
static int64_t unpack(const unsigned char *s, int64_t n, int32_t *restrict t) {
	int64_t i = 0;
	const __m128i zero = _mm_setzero_si128(), cr = _mm_set1_epi8('\r');
	for (; n - i >= 16; i += 16) {
		__m128i x = _mm_loadu_si128((const __m128i *)(s + i));
		if (_mm_movemask_epi8(_mm_or_si128(x, _mm_cmpeq_epi8(x, cr))))
			return -1;
		__m128i a = _mm_unpacklo_epi8(x, zero), b = _mm_unpackhi_epi8(x, zero);
		_mm_storeu_si128((__m128i *)(t + i), _mm_unpacklo_epi16(a, zero));
		_mm_storeu_si128((__m128i *)(t + i + 4), _mm_unpackhi_epi16(a, zero));
		_mm_storeu_si128((__m128i *)(t + i + 8), _mm_unpacklo_epi16(b, zero));
		_mm_storeu_si128((__m128i *)(t + i + 12), _mm_unpackhi_epi16(b, zero));
	}
	for (; i < n; i++) {
		if (s[i] >= 0x80 || s[i] == '\r')
			return -1;
		t[i] = s[i];
	}
	return n;
}

/* From character k on, a character starts by bytes later than its number. */
typedef struct { int32_t k, by; } shift;

/* decode does what the runtime's does and leaves the shifts at the top of
   the heap, where there is room for one a character. */
static int64_t decode(const unsigned char *s, int64_t n, int32_t *restrict t, shift *v, int32_t *nv) {
	const __m128i zero = _mm_setzero_si128(), cr = _mm_set1_epi8('\r');
	int64_t k = 0;
	int32_t m = 1;
	v[0] = (shift){0, 0};
	for (int64_t i = 0; i < n;) {
		for (; n - i >= 16; i += 16, k += 16) {
			__m128i x = _mm_loadu_si128((const __m128i *)(s + i));
			__m128i a = _mm_unpacklo_epi8(x, zero), b = _mm_unpackhi_epi8(x, zero);
			_mm_storeu_si128((__m128i *)(t + k), _mm_unpacklo_epi16(a, zero));
			_mm_storeu_si128((__m128i *)(t + k + 4), _mm_unpackhi_epi16(a, zero));
			_mm_storeu_si128((__m128i *)(t + k + 8), _mm_unpacklo_epi16(b, zero));
			_mm_storeu_si128((__m128i *)(t + k + 12), _mm_unpackhi_epi16(b, zero));
			int bad = _mm_movemask_epi8(_mm_or_si128(x, _mm_cmpeq_epi8(x, cr)));
			if (bad) {
				bad = __builtin_ctz(bad), i += bad, k += bad;
				break;
			}
		}
		if (i >= n)
			break;
		int32_t c = s[i++], least = 0;
		if (c >= 0x80) {
			int more = 0, j = 0;
			if (c >= 0xC2 && c < 0xE0)
				more = 1, c &= 0x1F, least = 0x80;
			else if (c >= 0xE0 && c < 0xF0)
				more = 2, c &= 0x0F, least = 0x800;
			else if (c >= 0xF0 && c < 0xF5)
				more = 3, c &= 0x07, least = 0x10000;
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
		if (i - k != v[m - 1].by)
			v[m++] = (shift){(int32_t)k, (int32_t)(i - k)};
	}
	v[m] = (shift){INT32_MAX, 0};
	*nv = m;
	return k;
}

/* byte gives where character p starts. *j is the shift of the last one asked
   for, since most tokens come in the order of the text. */
static inline int32_t byte(const shift *v, int32_t *j, int32_t p) {
	while (v[*j].k > p)
		--*j;
	while (v[*j + 1].k <= p)
		++*j;
	return p + v[*j].by;
}

static const name *find(const name *names, int64_t n, const char *s, int low) {
	int64_t lo = 0, hi = n;
	while (lo < hi) {
		int64_t mid = (lo + hi) / 2;
		const unsigned char *a = (const unsigned char *)s, *b = (const unsigned char *)names[mid].name;
		int x, y;
		do {
			x = *a++, y = *b++;
			if (low && x >= 'A' && x <= 'Z')
				x += 'a' - 'A';
		} while (x && x == y);
		if (x == y)
			return &names[mid];
		if (x < y)
			hi = mid;
		else
			lo = mid + 1;
	}
	return NULL;
}

static int resolve(const char *s, void *ctx, const rx_lexer **l, int32_t *host) {
	call *c = ctx;
	const name *n = find(c->names, c->nnames, s, 0);
	if (!n)
		n = find(c->names, c->nnames, s, 1);
	if (!n)
		n = find(c->more, c->nmore, s, 0);
	if (!n && c->ask) {
		c->need = NEW, c->asked = s;
		__builtin_longjmp(here()->jump, 1);
	}
	if (!n || n->id == 0 || (n->id < 0 && c->plain))
		return 0;
	if (n->id < 0) {
		*l = NULL, *host = (int32_t)(n - c->more);
		return 1;
	}
	if (!(*l = n->l)) {
		c->need = n->id;
		__builtin_longjmp(here()->jump, 1);
	}
	return 1;
}

/* hostlex gives a block the tokens that chroma gave it, as places in the text
   it lies in, or asks for them. */
static int hostlex(int32_t host, const int32_t *text, int32_t n, int nested, rx_run *r, rx_toks *out, void *ctx) {
	call *c = ctx;
	if (n <= 0)
		return 0;
	if (c->used >= c->nhosted) {
		c->need = CHROMA, c->asked = c->more[host].name, c->block = text, c->nblock = n, c->nested = nested;
		__builtin_longjmp(here()->jump, 1);
	}
	const hosted *h = &c->hosted[c->used++];
	for (int32_t i = 0; i < r->nbufs; i++) {
		if (text < r->bufs[i].text || text + n > r->bufs[i].text + r->bufs[i].n)
			continue;
		int32_t at = (int32_t)(text - r->bufs[i].text);
		for (int64_t k = 0; k < h->n; k += 2)
			rx_tok(out, h->v[k], i, at, at + h->v[k + 1]), at += h->v[k + 1];
		return 0;
	}
	return 1;
}

/* lud_lex gives 0, 1 for a lexer that gave up, 2 for a full block, 3 for no
   such lexer or 4 for one that need names. */
int32_t __attribute__((visibility("default"), used)) lud_lex(call *c) {
	head *h = here();
	h->next = (uintptr_t)h + LUD_STACK, h->end = (uintptr_t)h + ((uintptr_t)1 << LUD_BITS), h->last = 0;
	if (__builtin_setjmp(h->jump))
		return c->need ? 4 : 2;
	if (!c->l && !(c->l = rx_find_lexer(c->name)))
		return 3;
	if (c->size > (1 << 28))
		return 2;
	const unsigned char *s = (const unsigned char *)c->text;
	int32_t *t = malloc(((size_t)c->size + 1) * sizeof *t), nv = 0, j = 0;
	shift *at = NULL;
	int64_t m = unpack(s, c->size, t);
	if (m < 0) {
		at = malloc(((size_t)c->size + 3) * sizeof *at);
		m = decode(s, c->size, t, at, &nv);
		free(at);
		at = malloc(((size_t)nv + 1) * sizeof *at);
	}
	rx_run r = {0};
	if (c->names)
		r.resolve = resolve, r.hostlex = hostlex, r.ctx = c;
	r.out.cap = (int32_t)(m / 4 + 64);
	r.out.t = malloc((size_t)r.out.cap * sizeof *r.out.t);
	if (rx_tokens(&r, c->l, t, (int32_t)m, 0))
		return 1;
	int64_t k = 0, room = c->room;
	int32_t added = (int32_t)(m > 0 && t[m - 1] == '\n' ? m - 1 : m);
	span *o = c->out;
	const rx_token *v = r.out.t, *last = v + r.out.n;
	if (!at && r.nbufs == 1 && r.out.n <= room) { /* the common text: the tokens are the spans */
		for (; v < last; v++)
			if (v->start < v->end)
				o[k++] = (span){v->type, v->start, v->end};
		c->n = k;
		return 0;
	}
	if (r.nbufs == 1 && r.out.n <= room) { /* the same past ASCII */
		for (; v < last; v++)
			if (v->start < v->end)
				o[k++] = (span){v->type, byte(at, &j, v->start), byte(at, &j, v->end)};
		c->n = k;
		return 0;
	}
	for (; v < last; v++) {
		const int32_t *from = r.bufs[v->buf].from;
		for (int32_t p = v->start; p < v->end;) {
			int32_t a = p, b = v->end;
			if (from) {
				/* A character with no origin is the line end that a lexer added.
				   It stands for the text's last one, or for one after the text. */
				a = from[p] < 0 ? added : from[p], b = a + 1;
				while (++p < v->end && (from[p] < 0 ? added : from[p]) == b)
					b++;
			} else
				p = v->end;
			if (k < room)
				o[k] = (span){v->type, at ? byte(at, &j, a) : a, at ? byte(at, &j, b) : b};
			k++;
		}
	}
	c->n = k;
	return 0;
}
