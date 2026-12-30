/* main STYLESHEET <JSON: print the JSON as an HTML page. */
#include <stdio.h>
#include <stdlib.h>
#include "reglex.h"

int main(int argc, char **argv) {
	static char css[1 << 16], text[1 << 20];
	FILE *f = argc == 2 ? fopen(argv[1], "r") : NULL;
	if (!f) {
		fprintf(stderr, "usage: main STYLESHEET <JSON\n");
		return 1;
	}
	fread(css, 1, sizeof css - 1, f);
	fclose(f);
	size_t size = fread(text, 1, sizeof text, stdin);

	rx_run r = {0};
	if (rx_tokens_utf8(&r, rx_find_lexer("json"), text, size) != 0) {
		fprintf(stderr, "%s\n", r.trouble);
		return 1;
	}
	char *html = rx_html(&r, 1, NULL);
	printf("<!doctype html>\n<style>\n%s</style>\n%s\n", css, html);
	free(html);
	rx_run_free(&r);
	return 0;
}
