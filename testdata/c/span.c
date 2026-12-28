/* Compares the scan of the C runtime with one that tests a character at a
   time, on random texts. */
#include "../../crt/rt.c"

#include <stdio.h>

/* What the generated files give the runtime. */
const rx_lexer *const rx_lexers[] = {NULL};
const int32_t rx_nlexers = 0;
const rx_name rx_names[] = {{NULL, NULL}};
const int32_t rx_nnames = 0;
const rx_name rx_globs[] = {{NULL, NULL}};
const int32_t rx_nglobs = 0;
const int32_t rx_type_error = 0, rx_type_other = 1, rx_type_ignore = 2;
const struct rx_class rx_classes[] = {{0, NULL}};
const int32_t rx_nclasses = 0;
const int32_t rx_word_ranges[] = {0};
const int32_t rx_nword_ranges = 0;
const int32_t rx_folds[] = {0};
const int32_t rx_nfolds = 0;

static uint64_t seed = 88172645463325252u;

static uint32_t rnd(uint32_t n) {
	seed ^= seed << 13, seed ^= seed >> 7, seed ^= seed << 17;
	return (uint32_t)(seed >> 32) % n;
}

static int check(int32_t got, int32_t want, int round) {
	if (got == want)
		return 0;
	printf("text %d: rx_span_end gives %d, want %d\n", round, got, want);
	return 1;
}

int main(void) {
	static const int32_t odd[] = {0, 127, 128, 255, 256, 32767, 32768, 65535, 65536 + 'a', 0x10ffff};
	int bad = 0;
	for (int round = 0; round < 200000 && !bad; round++) {
		/* The other bits of the table are other sets'. */
		uint8_t table[128];
		rx_span s = {table, (uint8_t)(1 << rnd(8))};
		int32_t in[128], nin = 0;
		uint32_t dense = 1 + rnd(8);
		for (int32_t c = 0; c < 128; c++) {
			table[c] = (uint8_t)(rnd(256) & ~(uint32_t)s.bit);
			if (rnd(8) < dense) {
				table[c] |= s.bit;
				in[nin++] = c;
			}
		}
		/* A text of n characters, sized to n so a read past it shows under
		   a sanitizer. */
		int32_t n = (int32_t)rnd(100), pos = (int32_t)rnd((uint32_t)n + 1);
		int32_t *t = malloc(sizeof *t * (size_t)(n + 1));
		for (int32_t i = 0; i < n; i++)
			t[i] = nin && rnd(40) ? in[rnd((uint32_t)nin)] : rnd(2) ? (int32_t)rnd(128) : odd[rnd(sizeof odd / sizeof *odd)];
		int32_t want = pos;
		while (want < n && (uint32_t)t[want] < 128 && (table[t[want]] & s.bit))
			want++;
		bad |= check(rx_span_end(&s, t, pos, n), want, round);
		free(t);
	}
	return bad;
}
