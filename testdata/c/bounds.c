/* Calls the C runtime at its bounds, with the RPMSpec lexer, whose tag
   rule lexes the rest of a line with the lexer itself, so that "Name:"
   repeated calls once for each repeat. It prints what fails. */
#include "reglex.h"

#include <stdio.h>
#include <string.h>

static int failed;

/* want lexes text and compares the trouble, NULL for none. */
static void want(const char *what, rx_run *r, const int32_t *text, int32_t n, const char *trouble) {
	int rc = rx_tokens(r, rx_find_lexer("RPMSpec"), text, n, 0);
	const char *got = r->trouble;
	if ((rc != 0) != (trouble != NULL) || (got != NULL) != (trouble != NULL) || (got && strcmp(got, trouble) != 0)) {
		printf("%s: gave %d and %s, want %s\n", what, rc, got ? got : "no trouble", trouble ? trouble : "no trouble");
		failed = 1;
	}
	rx_run_free(r);
}

/* lex_all lexes an exact block of n numbers and frees it, so that a read
   past it faults under a sanitizer. */
static void lex_all(const char *what, const int32_t *from, int32_t n) {
	int32_t *text = malloc((size_t)n * sizeof *text);
	memcpy(text, from, (size_t)n * sizeof *text);
	for (int32_t i = 0; i < rx_nlexers; i++) {
		rx_run r = {0};
		if (rx_tokens(&r, rx_lexers[i], text, n, 0) != 0) {
			printf("%s: %s gave %s\n", what, rx_lexers[i]->name, r.trouble);
			failed = 1;
		}
		rx_run_free(&r);
	}
	free(text);
}

int main(void) {
	enum { LEVELS = 40000, LEN = 5 * LEVELS };
	int32_t *deep = malloc(LEN * sizeof *deep);
	for (int32_t i = 0; i < LEN; i++)
		deep[i] = "Name:"[i % 5];
	rx_run r = {0};
	want("40,000 calls deep", &r, deep, LEN, "calls too deep");
	/* The same run takes another text. The last call is on empty text. */
	want("the default depth", &r, deep, 5 * (RX_MAX_DEPTH - 1), NULL);
	want("one past the default depth", &r, deep, 5 * RX_MAX_DEPTH, "calls too deep");
	r.maxdepth = 10;
	want("a depth of 10", &r, deep, 5 * 9, NULL);
	want("one past a depth of 10", &r, deep, 5 * 10, "calls too deep");
	r.maxdepth = 0;

	want("no text", &r, NULL, 0, NULL);
	want("a text past RX_MAX_TEXT", &r, deep, RX_MAX_TEXT + 1, "text too long");
	want("a negative length", &r, deep, -1, "text too long");
	free(deep);

	/* Numbers that are no code points, before, inside and after text. */
	static const int32_t odd[] = {-1, 'a', INT32_MIN, ' ', '"', -7, 'b', '"', '\n', INT32_MAX, 0x110000, '#', -1, '\r', '\n', 'i', 'f', -1};
	lex_all("odd numbers", odd, sizeof odd / sizeof *odd);
	return failed;
}
