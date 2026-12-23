/* Lexes a text that calls the lexer T inside itself RX_MAX_DEPTH deep, on
   a thread with a stack of 1 MiB. It prints what fails; a stack that is
   too small is a fault. */
#include "reglex.h"

#include <pthread.h>
#include <stdio.h>

enum { N = 2 * RX_MAX_DEPTH };

static void *deep(void *ch) {
	int32_t text[N];
	rx_run r = {0};
	for (int32_t i = 0; i < N; i++)
		text[i] = *(const char *)ch;
	rx_tokens(&r, rx_find_lexer("T"), text, N, 1);
	int ok = r.trouble != NULL;
	rx_run_free(&r);
	return ok ? ch : NULL;
}

int main(void) {
	pthread_attr_t small;
	pthread_attr_init(&small);
	pthread_attr_setstacksize(&small, 1 << 20);
	for (char *ch = "ab"; *ch; ch++) {
		pthread_t t;
		void *ok = NULL;
		if (pthread_create(&t, &small, deep, ch) || pthread_join(t, &ok) || !ok) {
			printf("%c: not too deep\n", *ch);
			return 1;
		}
	}
	return 0;
}
