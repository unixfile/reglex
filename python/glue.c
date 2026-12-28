/* What the Python package calls: one text in, one string out. */
#include "reglex.h"

#include <stdlib.h>

#ifdef _WIN32
#define API __declspec(dllexport)
#else
#define API __attribute__((visibility("default")))
#endif

API const void *reglex_find(const char *name) { return rx_find_lexer(name); }

API const void *reglex_match(const char *filename) { return rx_match_filename(filename); }

/* reglex_language gives the name of lexer i, or NULL past the last. */
API const char *reglex_language(int i) { return i >= 0 && i < rx_nlexers ? rx_lexers[i]->name : NULL; }

/* reglex_html gives text as HTML, or NULL with *trouble set. */
API char *reglex_html(const void *lexer, const char *text, size_t n, int lines, size_t *size, const char **trouble) {
	rx_run r = {0};
	char *s = NULL;
	if (rx_tokens_utf8(&r, lexer, text, n) == 0)
		s = rx_html(&r, lines, size);
	else
		*trouble = r.trouble;
	rx_run_free(&r);
	return s;
}

/* The library's own free, since on Windows Python's may be another's. */
API void reglex_free(void *p) { free(p); }
