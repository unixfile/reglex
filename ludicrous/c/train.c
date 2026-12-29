/* train.c: lex the files of DIR/LANGUAGE for each language, to record a
   profile. */
#include <dirent.h>
#include <stdio.h>
#include <string.h>
#include "reglex.h"

int main(int argc, char **argv) {
	static unsigned char s[1 << 23];
	static int32_t t[1 << 23];
	DIR *all = opendir(argv[1]), *d;
	if (argc < 2 || !all)
		return 1;
	long files = 0;
	for (struct dirent *l; (l = readdir(all));) {
		char path[4096];
		const rx_lexer *lexer = l->d_name[0] == '.' ? NULL : rx_find_lexer(l->d_name);
		snprintf(path, sizeof path, "%s/%s", argv[1], l->d_name);
		if (!lexer || !(d = opendir(path)))
			continue;
		for (struct dirent *e; (e = readdir(d));) {
			snprintf(path, sizeof path, "%s/%s/%s", argv[1], l->d_name, e->d_name);
			FILE *f = e->d_name[0] == '.' ? NULL : fopen(path, "r");
			if (!f)
				continue;
			size_t n = fread(s, 1, sizeof s, f);
			fclose(f);
			for (size_t i = 0; i < n; i++)
				t[i] = s[i] < 0x80 ? s[i] : 0xe9;
			rx_run r = {0};
			rx_tokens(&r, lexer, t, (int32_t)n, 0);
			rx_run_free(&r);
			files++;
		}
		closedir(d);
	}
	printf("trained on %ld files\n", files);
	return files == 0;
}
