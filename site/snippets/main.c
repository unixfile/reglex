#include <stdio.h>
#include "reglex.h"

int main(void) {
	static int32_t text[1 << 20];
	int32_t n = 0;
	// Each character is one number. This decodes valid UTF-8.
	for (int c; n < 1 << 20 && (c = getchar()) != EOF; text[n++] = c) {
		int more = c < 0xC0 ? 0 : c < 0xE0 ? 1 : c < 0xF0 ? 2 : 3;
		if (more)
			c &= 0x3F >> more;
		while (more--)
			c = c << 6 | (getchar() & 0x3F);
	}

	rx_run r = {0};
	if (rx_tokens(&r, rx_find_lexer("json"), text, n, 0) != 0)
		return 1;
	for (int32_t i = 0; i < r.out.n; i++)
		printf("%d %d to %d\n", r.out.t[i].type, r.out.t[i].start, r.out.t[i].end);
	rx_run_free(&r);
}
