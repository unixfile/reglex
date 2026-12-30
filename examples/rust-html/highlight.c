/* One call for Rust, so that it needs no copy of the structs of reglex.h. */
#include <stdlib.h>
#include "reglex.h"

/* highlight gives text as HTML, for free() to release, or NULL for a language
   that is not there. */
char *highlight(const char *language, const char *text, size_t size, size_t *n) {
	const rx_lexer *l = rx_find_lexer(language);
	rx_run r = {0};
	char *html = NULL;
	if (l && rx_tokens_utf8(&r, l, text, size) == 0)
		html = rx_html(&r, 1, n);
	rx_run_free(&r);
	return html;
}
