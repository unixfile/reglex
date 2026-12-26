#include <stdio.h>
#include "reglex.h"

int main(void) {
	static int32_t text[1 << 20];
	int32_t n = 0;
	for (int c; n < 1 << 20 && (c = getchar()) != EOF;)
		text[n++] = c;

	rx_run r = {0};
	if (rx_tokens(&r, rx_find_lexer("json"), text, n, 0) != 0)
		return 1;
	for (int32_t i = 0; i < r.out.n; i++)
		printf("%d %d to %d\n", r.out.t[i].type, r.out.t[i].start, r.out.t[i].end);
	rx_run_free(&r);
}
