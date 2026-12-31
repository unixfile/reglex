/* A libFuzzer target for the C lexers: it lexes a text of random bytes
   and checks that every token lies in its buffer. doc/c.md tells how to
   build and run it. REGLEX_FUZZ names the lexer; without it the first two
   bytes of the input pick one. */
#include "reglex.h"

#include <stdio.h>
#include <string.h>

/* Past RX_MEMO_AFTER, so that rx_been runs, and low enough for speed. */
#define STEPS 40000

/* decode turns UTF-8 into code points and gives their number. The bytes
   0xFF and 0xFE give numbers that are no code points, which a caller may
   pass too, and any other byte that fits none gives U+FFFD. */
static int32_t decode(const uint8_t *s, size_t n, int32_t *out) {
	int32_t k = 0;
	for (size_t i = 0; i < n;) {
		uint8_t b = s[i];
		int len = b < 0x80 ? 1 : b >= 0xF0 && b < 0xF5 ? 4 : b >= 0xE0 && b < 0xF0 ? 3 : b >= 0xC2 && b < 0xE0 ? 2 : 0;
		int32_t c = len == 4 ? b & 7 : len == 3 ? b & 15 : len == 2 ? b & 31 : b;
		int ok = len > 0 && i + (size_t)len <= n;
		for (int j = 1; ok && j < len; j++) {
			ok = (s[i + (size_t)j] & 0xC0) == 0x80;
			c = c << 6 | (s[i + (size_t)j] & 0x3F);
		}
		ok = ok && c <= 0x10FFFF;
		out[k++] = ok ? c : b == 0xFF ? -1 - (int32_t)(i & 0xFFFF) : b == 0xFE ? INT32_MAX : 0xFFFD;
		i += ok ? (size_t)len : 1;
	}
	return k;
}

int LLVMFuzzerTestOneInput(const uint8_t *data, size_t size) {
	static const rx_lexer *fixed;
	const rx_lexer *l = fixed;
	if (!l) {
		const char *name = getenv("REGLEX_FUZZ");
		if (name) {
			l = fixed = rx_find_lexer(name);
			if (!l) {
				fprintf(stderr, "no lexer %s\n", name);
				exit(2);
			}
		} else {
			if (size < 2)
				return 0;
			l = rx_lexers[(data[0] | data[1] << 8) % rx_nlexers];
			data += 2, size -= 2;
		}
	}
	/* A block of the text's exact size, so that a read past it faults. */
	int32_t *wide = malloc((size + 1) * sizeof *wide);
	int32_t n = decode(data, size, wide);
	int32_t *text = malloc((size_t)n * sizeof *text);
	if (n > 0)
		memcpy(text, wide, (size_t)n * sizeof *text);
	free(wide);
	rx_run r = {0};
	r.limit = STEPS;
	if (rx_tokens(&r, l, text, n, 0) == 0)
		for (int32_t i = 0; i < r.out.n; i++) {
			rx_token k = r.out.t[i];
			if (k.buf < 0 || k.buf >= r.nbufs || k.start < 0 || k.start > k.end || k.end > r.bufs[k.buf].n) {
				fprintf(stderr, "%s: token %d is %d..%d of buffer %d\n", l->name, i, k.start, k.end, k.buf);
				abort();
			}
		}
	rx_run_free(&r);
	free(text);
	return 0;
}
