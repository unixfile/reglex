/* What the npm package reglex-wasm calls: one lexer as a wasm module. A text
   goes in as UTF-16 units or as code points, and its spans come out as
   triples: a type, a start and an end. Every call to another lexer goes to
   the host, reglex.js. LEXER is the C symbol of the lexer, and the runtime is
   built with RX_ORIGIN. */
#include "reglex.h"

#define IMPORT(name) __attribute__((import_module("env"), import_name(name)))
#define EXPORT(name) __attribute__((export_name(name)))

/* resolve gives the number of the lexer of a name, -1 for none, or -2 for
   this module's own. call has lexer id lex n code points and gives how many
   triples it left in the memory that take gave, at *spans, or -1. */
IMPORT("resolve") int32_t host_resolve(const char *name);
IMPORT("call") int32_t host_call(int32_t id, const int32_t *text, int32_t n, int32_t nested, int32_t depth, int32_t **spans);

extern const rx_lexer LEXER;
const rx_lexer *const rx_lexers[] = {&LEXER};
const int32_t rx_nlexers = 1;
const rx_name rx_names[] = {{0, 0}};
const int32_t rx_nnames = 0;
const rx_name rx_globs[] = {{0, 0}};
const int32_t rx_nglobs = 0;

static int32_t *out;

EXPORT("take") void *take(int32_t size) {
	void *p = malloc((size_t)size + 4);
	if (!p)
		abort();
	return p;
}
EXPORT("drop") void drop(void *p) { free(p); }
EXPORT("spans") int32_t *spans(void) { return out; }

static int resolve(const char *name, void *ctx, const rx_lexer **l, int32_t *host) {
	(void)ctx;
	*host = host_resolve(name);
	*l = *host == -2 ? &LEXER : NULL;
	return *host != -1;
}

static int hostlex(int32_t id, const int32_t *text, int32_t n, int nested, rx_run *r, rx_toks *v, void *ctx) {
	/* The text lies in one of the buffers, mostly the last. */
	int32_t b = r->nbufs - 1;
	while (b > 0 && !(text >= r->bufs[b].text && text + n <= r->bufs[b].text + r->bufs[b].n))
		b--;
	int32_t base = (int32_t)(text - r->bufs[b].text), *s = NULL;
	int32_t k = host_call(id, text, n, nested, r->depth + *(int32_t *)ctx, &s);
	if (k < 0)
		return -1;
	for (int32_t i = 0; i < k; i++)
		rx_tok(v, s[3 * i], b, base + s[3 * i + 1], base + s[3 * i + 2]);
	free(s);
	return 0;
}

/* run lexes t and leaves the triples in out, at[i] as the position of
   character i, or i where at is NULL. */
static int32_t run(const int32_t *t, int32_t n, const int32_t *at, int nested, int32_t depth) {
	rx_run r = {0};
	r.resolve = resolve, r.hostlex = hostlex, r.ctx = &depth;
	r.maxdepth = RX_MAX_DEPTH - depth;
	if (r.maxdepth <= 0 || rx_tokens(&r, &LEXER, t, n, nested)) {
		rx_run_free(&r);
		return -1;
	}
	int32_t k = 0, room = r.out.n + 16, *o = take(12 * room);
	for (int32_t i = 0; i < r.out.n; i++) {
		rx_token v = r.out.t[i];
		const int32_t *from = r.bufs[v.buf].from;
		for (int32_t p = v.start; p < v.end;) {
			int32_t a = p, b = v.end;
			if (from) {
				if (from[p] < 0) {
					p++;
					continue;
				}
				a = from[p], b = a + 1;
				while (++p < v.end && from[p] == b)
					b++;
			} else
				p = v.end;
			if (k == room) {
				room *= 2;
				if (!(o = realloc(o, 12 * (size_t)room)))
					abort();
			}
			o[3 * k] = v.type, o[3 * k + 1] = at ? at[a] : a, o[3 * k + 2] = at ? at[b] : b;
			k++;
		}
	}
	rx_run_free(&r);
	out = o;
	return k;
}

/* lex takes UTF-16 units and gives positions in them. \r\n and \r are lexed
   as \n, and a token that ends in a line end has both its characters. */
EXPORT("lex") int32_t lex(const uint16_t *u, int32_t n) {
	int32_t *t = take(4 * n), *at = take(4 * n), m = 0;
	for (int32_t i = 0; i < n; m++) {
		at[m] = i;
		int32_t c = u[i++];
		if (c >= 0xd800 && c < 0xdc00 && i < n && u[i] >= 0xdc00 && u[i] < 0xe000)
			c = 0x10000 + ((c - 0xd800) << 10) + (u[i++] - 0xdc00);
		else if (c >= 0xd800 && c < 0xe000)
			c = 0xfffd; /* half a pair, as where a page's text is UTF-8 */
		else if (c == '\r') {
			c = '\n';
			if (i < n && u[i] == '\n')
				i++;
		}
		t[m] = c;
	}
	at[m] = n;
	int32_t k = run(t, m, at, 0, 0);
	free(t), free(at);
	return k;
}

/* lex_points takes code points, for a call from another lexer. */
EXPORT("lex_points") int32_t lex_points(const int32_t *t, int32_t n, int32_t nested, int32_t depth) { return run(t, n, NULL, nested, depth); }
