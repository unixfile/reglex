/* Compares the scans of the C runtime with one that tests a character at a
   time, on random texts.
   It prints which scans the build has, "simd" or "plain". */
#include <stdint.h>

/* The check of the CPU, in the test's hands. */
static int has_ssse3;
#define __builtin_cpu_supports(name) has_ssse3
#include "../../crt/rt.c"
#undef __builtin_cpu_supports

#include <stdio.h>

/* What the generated files give the runtime. */
const rx_lexer *const rx_lexers[] = {NULL};
const int32_t rx_nlexers = 0;
const rx_name rx_names[] = {{NULL, NULL}};
const int32_t rx_nnames = 0;
const int32_t rx_type_error = 0, rx_type_other = 1, rx_type_ignore = 2;
const int32_t rx_word_ranges[] = {0};
const int32_t rx_nword_ranges = 0;
const int32_t rx_lower[] = {0};
const int32_t rx_nlower = 0;

static uint64_t seed = 88172645463325252u;

static uint32_t rnd(uint32_t n) {
	seed ^= seed << 13, seed ^= seed >> 7, seed ^= seed << 17;
	return (uint32_t)(seed >> 32) % n;
}

static int check(const char *scan, int32_t got, int32_t want, int round) {
	if (got == want)
		return 0;
	printf("text %d: %s ends at %d, want %d\n", round, scan, got, want);
	return 1;
}

int main(void) {
	static const int32_t odd[] = {0, 127, 128, 255, 256, 32767, 32768, 65535, 65536 + 'a', 0x10ffff};
	int bad = 0;
#ifdef RX_SSSE3
	__builtin_cpu_init();
	int real = __builtin_cpu_supports("ssse3");
#endif
	for (int round = 0; round < 200000 && !bad; round++) {
		/* The other bits of the table are other sets'. */
		uint8_t table[128];
		rx_span s = {table, (uint8_t)(1 << rnd(8)), {0}};
		int32_t in[128], nin = 0;
		uint32_t dense = 1 + rnd(8);
		for (int32_t c = 0; c < 128; c++) {
			table[c] = (uint8_t)(rnd(256) & ~(uint32_t)s.bit);
			if (rnd(8) < dense) {
				table[c] |= s.bit;
				s.nib[c & 15] |= (uint8_t)(1 << (c >> 4));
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
		bad |= check("rx_span_plain", rx_span_plain(&s, t, pos, n), want, round);
		has_ssse3 = 0;
		bad |= check("rx_span_end without SSSE3", rx_span_end(&s, t, pos, n), want, round);
#ifdef RX_SSSE3
		if (real) {
			has_ssse3 = 1;
			bad |= check("rx_span_end with SSSE3", rx_span_end(&s, t, pos, n), want, round);
			bad |= check("rx_span_ssse3", rx_span_ssse3(&s, t, pos, n), want, round);
		}
#endif
		free(t);
	}
#ifdef RX_SSSE3
	puts("simd");
#else
	puts("plain");
#endif
	return bad;
}
