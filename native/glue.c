//go:build c

#include "reglex.h"
#include "_cgo_export.h"

static int resolve_cb(const char *name, void *ctx, const rx_lexer **lexer, int32_t *host) {
	return goResolve((char *)name, ctx, (rx_lexer **)lexer, host);
}

static int host_cb(int32_t host, const int32_t *text, int32_t n, int nested, rx_run *r, rx_toks *out, void *ctx) {
	return goHostLex(host, (int32_t *)text, n, nested, r, out, ctx);
}

void rx_go_setup(rx_run *r, void *ctx, int64_t limit) {
	r->resolve = resolve_cb;
	r->hostlex = host_cb;
	r->ctx = ctx;
	r->limit = limit;
}
