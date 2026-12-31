/* reglex's C runtime, as package rt does it in Go. */
#include "reglex.h"

#include <stdlib.h>
#include <string.h>

/* How often chroma's loop stays at one position before it gives the
   character there as an error and moves on. */
#define MAX_STUCK 1000

static void *grow(void *p, int32_t *cap, size_t size) {
	if (*cap > INT32_MAX / 2)
		abort();
	int32_t c = *cap ? 2 * *cap : 16;
	p = realloc(p, (size_t)c * size);
	if (!p)
		abort();
	*cap = c;
	return p;
}

void rx_grow_stack(rx_m *m) { m->stack = grow(m->stack, &m->capstack, sizeof *m->stack); }

void rx_grow_trail(rx_m *m) { m->trail = grow(m->trail, &m->captrail, sizeof *m->trail); }

/* What the matches of one text note, as memory.go of package rt describes
   it. */

typedef struct part {
	int32_t from, to;
} part;

/* Bitmaps of positions, one for each split and each text of the groups it
   depends on. */
typedef struct bitmaps {
	uint64_t **at;
	int32_t n, cap;
} bitmaps;

/* What a rule keeps: where its splits were come to, and where they led to a
   match. */
typedef struct known {
	const rx_rule *rule;
	bitmaps seen, good;
} known;

/* A text of a group that a split depends on, by its number: the part of the
   text it stands in first, where it comes last, or -1 where that is not known
   yet, and where it comes last up to end. */
typedef struct word {
	part at;
	uint64_t hash;
	int32_t last, end, near;
} word;

/* The places of the pre of a need. at[k] is the last one up to end that
   the first len characters of the text from from on follow, or k is -1. */
typedef struct pres {
	const rx_need *need;
	int32_t *at;
	int32_t n, cap;
	int32_t from, end, len, k;
} pres;

/* The last long run of a loop. */
typedef struct taken {
	const rx_rule *rule;
	int32_t pc;
	part run;
} taken;

typedef struct rx_memory {
	/* Tables by hash, whose sizes are powers of two: the rules, the numbers
	   of the words plus one, and the loops. */
	known *known;
	int32_t nknown, capknown;
	int32_t *slots;
	int32_t capslots;
	taken *taken;
	int32_t ntaken, captaken;
	word *words;
	int32_t nwords, capwords;
	/* sums[i] is a sum of the first i characters of the text, from which that
	   of any part follows, and powers[i] what takes a sum i further. */
	uint64_t *sums, *powers;
	/* The group asked for last, and the number of its word. */
	part one;
	int32_t entry;
	/* ahead holds, for each part past aheadat, how much of what starts there
	   also comes from there on or later. */
	int32_t *ahead;
	int32_t nahead, aheadat, aheadend;
	/* The need asked for last, for the group at of and up to end, and where it
	   comes last there. */
	const rx_need *need;
	part of;
	int32_t end;
	/* The last part of the text that no way to a need with this stop can pass
	   the end of. */
	part reach;
	uint64_t stop[2];
	int32_t last;
	pres *pres;
	int32_t npres, cappres;
	int64_t *wasted; /* by state */
	int64_t size; /* words of all bitmaps */
	/* The bitmaps in use, of rule: its own, or those that serve each rule
	   that has none. */
	const rx_rule *rule;
	int kept; /* whether that rule keeps them */
	known cur, spare;
} rx_memory;

/* The most bitmaps of a rule. */
#define MAX_TABLES (1 << 20)

static void *zeroed(size_t n, size_t size) {
	void *p = calloc(n, size);
	if (!p)
		abort();
	return p;
}

static void free_seen(known *k) {
	for (int32_t i = 0; i < k->seen.n; i++)
		free(k->seen.at[i]);
	for (int32_t i = 0; i < k->good.n; i++)
		free(k->good.at[i]);
	free(k->seen.at), free(k->good.at);
}

/* forget drops what the matches of the last text noted. */
static void forget(rx_m *m) {
	rx_memory *y = m->memory;
	if (!y)
		return;
	int current = 0;
	for (int32_t i = 0; i < y->capknown; i++)
		if (y->known[i].rule) {
			/* The one in use may have grown. */
			if (y->known[i].rule == y->rule)
				free_seen(&y->cur), current = 1;
			else
				free_seen(&y->known[i]);
		}
	if (!current)
		free_seen(&y->cur);
	free_seen(&y->spare);
	for (int32_t i = 0; i < y->npres; i++)
		free(y->pres[i].at);
	free(y->known), free(y->slots), free(y->taken), free(y->words), free(y->sums), free(y->powers), free(y->ahead), free(y->pres), free(y->wasted);
	free(y);
	m->memory = NULL, m->took = 0, m->nnoted = 0;
}

static rx_memory *memory_of(rx_m *m) {
	if (!m->memory)
		m->memory = zeroed(1, sizeof *m->memory);
	return m->memory;
}

static uint32_t hash_ptr(const void *p, int32_t k) {
	uint64_t h = ((uint64_t)(uintptr_t)p >> 3 ^ (uint64_t)(uint32_t)k << 40) * 0x9E3779B97F4A7C15u;
	return (uint32_t)(h >> 32);
}

/* known_at gives the part of ru in the table of rules, which has one free. */
static known *known_at(rx_memory *y, const rx_rule *ru) {
	uint32_t mask = (uint32_t)y->capknown - 1, i = hash_ptr(ru, 0) & mask;
	while (y->known[i].rule && y->known[i].rule != ru)
		i = (i + 1) & mask;
	return &y->known[i];
}

static int is_known(rx_memory *y, const rx_rule *ru) { return y && y->nknown > 0 && known_at(y, ru)->rule == ru; }

/* m_begin readies m for a match of ru at pos. */
static void m_reset(rx_m *m, int32_t n, int32_t pos);
static void m_begin(rx_m *m, const rx_rule *ru, int32_t pos) {
	m_reset(m, ru->regs, pos);
	m->rule = ru;
	m->after = m->limit < RX_MEMO_AFTER ? m->limit : RX_MEMO_AFTER;
	if (m->memory && is_known(m->memory, ru))
		m->after = 0;
}

void rx_forget(rx_m *m, int32_t mark) {
	for (int32_t i = mark; i < m->nnoted; i++) {
		uint64_t k = m->noted[i];
		uint32_t at = (uint32_t)(k >> 32), pos = (uint32_t)k;
		m->memory->cur.seen.at[at][pos >> 6] &= ~((uint64_t)1 << (pos & 63));
	}
	m->nnoted = mark;
}

static void retain(const rx_m *m, rx_memory *y);
void rx_keep_slow(rx_m *m, int32_t mark) {
	rx_memory *y = m->memory;
	if (m->slow) {
		rx_forget(m, mark);
		return;
	}
	m->nnoted = mark;
	retain(m, y);
}

/* retain keeps the bitmaps in use for the rule that runs until the text ends. */
static void retain(const rx_m *m, rx_memory *y) {
	if (y->kept)
		return;
	if (2 * (y->nknown + 1) > y->capknown) {
		known *old = y->known;
		int32_t n = y->capknown;
		y->capknown = n ? 2 * n : 16;
		y->known = zeroed((size_t)y->capknown, sizeof *y->known);
		for (int32_t i = 0; i < n; i++)
			if (old[i].rule)
				*known_at(y, old[i].rule) = old[i];
		free(old);
	}
	/* The bitmaps stay in cur until another rule takes note. */
	known_at(y, m->rule)->rule = m->rule;
	y->nknown++, y->kept = 1;
}

/* bitmap makes bitmap at of b, and reports whether there is one. Past a size,
   matches note nothing new. */
static int bitmap(const rx_m *m, bitmaps *b, int64_t at) {
	if (at < b->n && b->at[at])
		return 1;
	int32_t words = m->n / 64 + 1;
	if (m->memory->size + words > ((int64_t)1 << 23) + 2 * (int64_t)m->n || at >= MAX_TABLES)
		return 0;
	while (at >= b->cap)
		b->at = grow(b->at, &b->cap, sizeof *b->at);
	while (b->n <= at)
		b->at[b->n++] = NULL;
	b->at[at] = zeroed((size_t)words, sizeof **b->at);
	m->memory->size += words;
	return 1;
}

void rx_hold_slow(rx_m *m, int32_t mark) {
	known *k = &m->memory->cur;
	for (int32_t i = mark; i < m->nnoted; i++) {
		uint32_t at = (uint32_t)(m->noted[i] >> 32), pos = (uint32_t)m->noted[i];
		uint64_t bit = (uint64_t)1 << (pos & 63);
		if (m->slow || !bitmap(m, &k->good, at))
			k->seen.at[at][pos >> 6] &= ~bit;
		else
			k->good.at[at][pos >> 6] |= bit;
	}
	rx_keep_slow(m, mark);
}

/* turn brings the bitmaps of the rule that runs. Those of a rule that
   keeps none are clear, since each of its runs has cleared them, and serve the
   next rule. */
static void turn(rx_m *m, rx_memory *y) {
	static const known none = {NULL, {NULL, 0, 0}, {NULL, 0, 0}};
	if (y->kept) {
		known *k = known_at(y, y->rule);
		*k = y->cur, k->rule = y->rule;
	} else if (y->rule)
		y->spare = y->cur;
	y->kept = is_known(y, m->rule);
	if (y->kept)
		y->cur = *known_at(y, m->rule);
	else
		y->cur = y->spare, y->spare = none;
	y->rule = m->rule;
}

/* judge has the matches of the rule note their splits from their start for the
   rest of the text, where the last one has taken many steps in vain: more than
   the length of the match, if any, accounts for. */
static void judge(rx_m *m, int matched) {
	int64_t n = matched && m->regs[1] > m->start ? m->regs[1] - m->start : 0;
	if (m->slow || m->steps <= RX_MEMO_AFTER + RX_MEMO_PER_CHAR * n)
		return;
	rx_memory *y = memory_of(m);
	if (y->rule != m->rule)
		turn(m, y);
	retain(m, y);
}

/* word_of gives the number of the word of the group at of. */
static int32_t word_of(rx_m *m, rx_memory *y, part of) {
	const uint64_t mul = 0x9E3779B97F4A7C15u;
	const int32_t *t = m->text;
	if (y->nwords > 0 && y->one.from == of.from && y->one.to == of.to)
		return y->entry;
	if (!y->sums) {
		y->sums = zeroed((size_t)m->n + 1, sizeof *y->sums);
		y->powers = zeroed((size_t)m->n + 1, sizeof *y->powers);
		y->powers[0] = 1;
		for (int32_t i = 0; i < m->n; i++) {
			y->sums[i + 1] = y->sums[i] * mul + (uint32_t)t[i] + 1;
			y->powers[i + 1] = y->powers[i] * mul;
		}
	}
	int32_t n = of.to - of.from;
	uint64_t h = y->sums[of.to] - y->sums[of.from] * y->powers[n];
	h ^= h >> 32;
	if (2 * (y->nwords + 1) > y->capslots) {
		free(y->slots);
		y->capslots = y->capslots ? 2 * y->capslots : 64;
		y->slots = zeroed((size_t)y->capslots, sizeof *y->slots);
		for (int32_t k = 0; k < y->nwords; k++) {
			uint32_t i = (uint32_t)y->words[k].hash & ((uint32_t)y->capslots - 1);
			while (y->slots[i])
				i = (i + 1) & ((uint32_t)y->capslots - 1);
			y->slots[i] = k + 1;
		}
	}
	y->one = of;
	uint32_t i = (uint32_t)h & ((uint32_t)y->capslots - 1);
	for (; y->slots[i]; i = (i + 1) & ((uint32_t)y->capslots - 1)) {
		const word *w = &y->words[y->slots[i] - 1];
		if (w->hash == h && w->at.to - w->at.from == n && (w->at.from == of.from || n == 0 || memcmp(t + w->at.from, t + of.from, (size_t)n * sizeof *t) == 0))
			return y->entry = y->slots[i] - 1;
	}
	if (y->nwords == y->capwords)
		y->words = grow(y->words, &y->capwords, sizeof *y->words);
	word *w = &y->words[y->nwords];
	w->at = of, w->hash = h, w->last = w->end = w->near = -1;
	y->slots[i] = ++y->nwords;
	return y->entry = y->nwords - 1;
}

/* starts_with reports whether the k characters at s stand at pos. */
static int starts_with(const rx_m *m, int64_t pos, const int32_t *s, int32_t k) {
	return pos + k <= m->n && (k == 0 || memcmp(m->text + pos, s, (size_t)k * sizeof *s) == 0);
}

/* last_need gives where need with the text of its group, of, comes last up to
   end, or -1. */
static int32_t last_need(rx_m *m, rx_memory *y, const rx_need *need, part of, int32_t end) {
	/* A list of the places of pre spares a search for each text. */
	pres *p = NULL;
	for (int32_t i = 0; i < y->npres && !p; i++)
		if (y->pres[i].need == need)
			p = &y->pres[i];
	if (!p) {
		if (y->npres == y->cappres)
			y->pres = grow(y->pres, &y->cappres, sizeof *y->pres);
		p = &y->pres[y->npres++];
		memset(p, 0, sizeof *p);
		p->need = need, p->from = -1;
		for (int32_t at = 0; at <= m->n - need->npre; at++)
			if (starts_with(m, at, need->pre, need->npre)) {
				if (p->n == p->cap)
					p->at = grow(p->at, &p->cap, sizeof *p->at);
				p->at[p->n++] = at;
			}
	}
	int32_t n = of.to - of.from;
	if (p->from != of.from || p->end != end || p->len > n) {
		p->from = of.from, p->end = end, p->len = 0;
		int32_t lo = 0, hi = p->n;
		while (lo < hi) {
			int32_t mid = lo + (hi - lo) / 2;
			if (p->at[mid] <= end)
				lo = mid + 1;
			else
				hi = mid;
		}
		p->k = lo - 1;
	}
	/* A longer text comes only where the shorter one did, so the search goes on
	   from there, and what is known to match is not compared again. */
	for (; p->k >= 0; p->k--) {
		if (starts_with(m, (int64_t)p->at[p->k] + need->npre + p->len, m->text + of.from + p->len, n - p->len))
			break;
		p->len = 0;
	}
	p->len = n;
	for (int32_t i = p->k; i >= 0; i--) {
		int64_t at = (int64_t)p->at[i] + need->npre;
		if ((i == p->k || starts_with(m, at, m->text + of.from, n)) && starts_with(m, at + n, need->post, need->npost))
			return p->at[i];
	}
	return -1;
}

/* ahead_of sets ahead for the text from from on, t: ahead[i] is how many of
   its first characters come again at i or later, up to end. */
static void ahead_of(rx_m *m, rx_memory *y, int32_t from, int32_t end) {
	const int32_t *t = m->text + from;
	int32_t n = m->n - from, l = end - from < n ? end - from + 1 : n;
	if (!y->ahead)
		y->ahead = zeroed((size_t)m->n + 1, sizeof *y->ahead);
	int32_t *z = y->ahead;
	z[0] = n;
	/* lo and hi bound the part that is known to equal the start of t and that
	   ends last. */
	for (int32_t i = 1, lo = 0, hi = 0; i < l; i++) {
		int32_t k = 0;
		if (i < hi)
			k = hi - i < z[i - lo] ? hi - i : z[i - lo];
		while (i + k < n && t[k] == t[i + k])
			k++;
		if (i + k > hi)
			lo = i, hi = i + k;
		z[i] = k;
	}
	for (int32_t i = l - 2; i >= 0; i--)
		if (z[i] < z[i + 1])
			z[i] = z[i + 1];
	y->nahead = l, y->aheadat = from, y->aheadend = end;
}

/* last_of gives where the text at of comes last up to end. */
static int32_t last_of(rx_m *m, rx_memory *y, part of, int32_t end) {
	int32_t n = of.to - of.from;
	if (n <= 64) {
		int32_t at = m->n - n < end ? m->n - n : end;
		while (at > of.from && !(m->text[at] == m->text[of.from] && starts_with(m, at, m->text + of.from, n)))
			at--;
		return at;
	}
	/* A match asks for a long group again and again, a character shorter each
	   time. */
	if (y->nahead == 0 || y->aheadat != of.from || y->aheadend != end)
		ahead_of(m, y, of.from, end);
	int32_t lo = 0, hi = y->nahead;
	while (lo < hi) {
		int32_t mid = lo + (hi - lo) / 2;
		if (y->ahead[mid] >= n)
			lo = mid + 1;
		else
			hi = mid;
	}
	return of.from + lo - 1;
}

/* last_word gives where the text at of comes last, if that is at end or
   before, and else the last place up to end where it comes. */
static int32_t last_word(rx_m *m, rx_memory *y, part of, int32_t end) {
	int32_t id = word_of(m, y, of); /* which may move the words */
	word *w = &y->words[id];
	if (w->last < 0 && (end == m->n || of.to - of.from <= 64))
		w->last = last_of(m, y, of, m->n);
	if (w->last >= 0 && w->last <= end)
		return w->last;
	if (w->end != end)
		w->end = end, w->near = last_of(m, y, of, end);
	return w->near;
}

/* stop_of gives where the first character from pos on is that no way to need
   can take, or the end of the text. */
static int32_t stop_of(const rx_m *m, rx_memory *y, const rx_need *need, int32_t pos) {
	if (!need->stop[0] && !need->stop[1])
		return m->n;
	/* The part before the one that is known has to be read, and no more. */
	int32_t to = m->n, end = m->n;
	if (y->stop[0] == need->stop[0] && y->stop[1] == need->stop[1] && pos <= y->reach.to) {
		if (pos >= y->reach.from)
			return y->reach.to;
		to = y->reach.from, end = y->reach.to;
	}
	for (int32_t i = pos; i < to; i++) {
		uint32_t c = (uint32_t)m->text[i];
		if (c < 128 && need->stop[c >> 6] >> (c & 63) & 1) {
			end = i;
			break;
		}
	}
	y->reach.from = pos, y->reach.to = end;
	y->stop[0] = need->stop[0], y->stop[1] = need->stop[1];
	return end;
}

/* comes reports whether the text of need comes from pos on. */
static int comes(rx_m *m, rx_memory *y, const rx_need *need, int32_t pos) {
	part of = {m->regs[2 * need->group], m->regs[2 * need->group + 1]};
	if (need->from > 0) {
		of.from = m->regs[need->from], of.to = pos;
		if (of.from < 0)
			return 1;
	}
	if (of.from < 0)
		return 0;
	int32_t end = stop_of(m, y, need, pos);
	if (y->need != need || y->of.from != of.from || y->of.to != of.to || y->end != end) {
		y->need = need, y->of = of, y->end = end;
		if (need->npre > 0)
			y->last = last_need(m, y, need, of, end);
		else if (of.from == of.to)
			y->last = m->n;
		else
			y->last = last_word(m, y, of, end);
	}
	return y->last >= pos;
}

int rx_been(rx_m *m, int32_t pc, int32_t pos, int32_t n, const rx_dep *dep) {
	if (m->after > 0) {
		/* A match that goes on and not back needs no notes. */
		int64_t most = RX_MEMO_AFTER + RX_MEMO_PER_CHAR * ((int64_t)pos - m->start);
		if (m->steps <= most) {
			m->after = most < m->limit ? most : m->limit;
			return 0;
		}
		m->after = 0;
	}
	rx_memory *y = memory_of(m);
	if (dep && dep->need && !comes(m, y, dep->need, pos))
		return RX_FAILS;
	if (dep && dep->need && dep->need->from > 0)
		return 0;
	if (y->rule != m->rule)
		turn(m, y);
	int64_t at = pc;
	if (dep) {
		/* The numbers of several groups at once make one. 0 stands for a group
		   that is not set. */
		int64_t id = 0;
		for (int32_t i = 0; i < dep->nof; i++) {
			part of = {m->regs[2 * dep->of[i]], m->regs[2 * dep->of[i] + 1]};
			int64_t a = id, b = of.from < 0 ? 0 : word_of(m, y, of) + 1;
			/* A pair of numbers as one: no two pairs give the same. */
			id = i == 0 ? b : (a + b) * (a + b + 1) / 2 + b;
			if (id > MAX_TABLES)
				return 0;
		}
		at += n * id;
	}
	known *k = &y->cur;
	if (!bitmap(m, &k->seen, at))
		return 0;
	uint64_t *w = &k->seen.at[at][pos >> 6], bit = (uint64_t)1 << (pos & 63);
	if (*w & bit)
		return at < k->good.n && k->good.at[at] && k->good.at[at][pos >> 6] & bit ? RX_HOLDS : RX_FAILS;
	*w |= bit;
	if (m->nnoted == m->capnoted)
		m->noted = grow(m->noted, &m->capnoted, sizeof *m->noted);
	m->noted[m->nnoted++] = (uint64_t)at << 32 | (uint32_t)pos;
	return 0;
}

/* taken_at gives the part of the loop at pc of ru, or a free one. */
static taken *taken_at(rx_memory *y, const rx_rule *ru, int32_t pc) {
	uint32_t mask = (uint32_t)y->captaken - 1, i = hash_ptr(ru, pc) & mask;
	while (y->taken[i].rule && !(y->taken[i].rule == ru && y->taken[i].pc == pc))
		i = (i + 1) & mask;
	return &y->taken[i];
}

int32_t rx_take(rx_m *m, int32_t pc, int32_t from, int32_t to) {
	rx_memory *y = memory_of(m);
	if (m->took) {
		const taken *k = taken_at(y, m->rule, pc);
		if (k->rule && k->run.from <= to && to < k->run.to)
			to = k->run.to;
		if (k->rule && k->run.from <= from && to <= k->run.to)
			return to;
	}
	if (to - from <= RX_FAR_AHEAD)
		return to;
	if (2 * (y->ntaken + 1) > y->captaken) {
		taken *old = y->taken;
		int32_t n = y->captaken;
		y->captaken = n ? 2 * n : 16;
		y->taken = zeroed((size_t)y->captaken, sizeof *y->taken);
		for (int32_t i = 0; i < n; i++)
			if (old[i].rule)
				*taken_at(y, old[i].rule, old[i].pc) = old[i];
		free(old);
	}
	taken *k = taken_at(y, m->rule, pc);
	if (!k->rule)
		y->ntaken++;
	k->rule = m->rule, k->pc = pc, k->run.from = from, k->run.to = to;
	m->took = 1;
	return to;
}

int32_t rx_taken(rx_m *m, int32_t pc, int32_t pos, int32_t *stop) {
	const taken *k = taken_at(m->memory, m->rule, pc);
	*stop = m->n;
	if (!k->rule || pos >= k->run.to)
		return pos;
	*stop = pos < k->run.from ? k->run.from : k->run.to;
	return pos < k->run.from ? pos : k->run.to;
}

/* The most characters the automaton of a state may read in vain, beyond eight
   for each character of the text, before the state goes without it: its rules
   are then tried in order. */
#define MAX_WASTE (1 << 20)

/* left reports whether the automaton of a state is left for this text. */
static int left(const rx_m *m, int32_t state) {
	return m->memory && m->memory->wasted && m->memory->wasted[state] > MAX_WASTE + 8 * (int64_t)m->n;
}

void rx_waste(const rx_sink *g, int64_t n) {
	rx_memory *y = memory_of(g->m);
	if (!y->wasted)
		y->wasted = zeroed((size_t)g->l->nstates, sizeof *y->wasted);
	y->wasted[g->state] += n;
	/* The loop's own sink is no constant. */
	if (left(g->m, g->state))
		((rx_sink *)g)->more = 0;
}

/* m_init readies m for another text. m is all zero or was used before. A limit
   of 0 is the default bound on steps. */
static void m_init(rx_m *m, const int32_t *text, int32_t n, int64_t limit) {
	forget(m);
	m->text = text, m->n = n;
	m->limit = limit ? limit : RX_MAX_STEPS + (int64_t)RX_STEPS_PER_CHAR * n;
}

static void m_free(rx_m *m) {
	forget(m);
	free(m->noted);
	free(m->regs), free(m->stack), free(m->trail);
	free(m->wfound), free(m->wwalk), free(m->ends);
}

int32_t rx_words_ends(rx_m *m, const rx_words *w, int32_t pos) {
	int32_t nfound = 0, nwalk = 0;
	/* wwalk holds pairs of node and position, wfound pairs of word and
	   end. */
	if (m->capwwalk < 2)
		m->wwalk = grow(m->wwalk, &m->capwwalk, sizeof *m->wwalk);
	m->wwalk[nwalk++] = 0, m->wwalk[nwalk++] = pos;
	while (nwalk > 0) {
		int32_t node = m->wwalk[nwalk - 2], ap = m->wwalk[nwalk - 1];
		nwalk -= 2;
		if (w->term[node] >= 0) {
			if (nfound + 2 > m->capwfound)
				m->wfound = grow(m->wfound, &m->capwfound, sizeof *m->wfound);
			m->wfound[nfound++] = w->term[node], m->wfound[nfound++] = ap;
		}
		if (ap >= m->n)
			continue;
		int32_t c = m->text[ap];
		for (int32_t e = w->off[node]; e < w->off[node + 1]; e++)
			if (rx_has(w->sets[w->eset[e]], c)) {
				while (nwalk + 2 > m->capwwalk)
					m->wwalk = grow(m->wwalk, &m->capwwalk, sizeof *m->wwalk);
				m->wwalk[nwalk++] = w->eto[e], m->wwalk[nwalk++] = ap + 1;
			}
	}
	int32_t n = nfound / 2;
	/* In the order of the words: an insertion sort, since the list is
	   short. */
	for (int32_t i = 1; i < n; i++)
		for (int32_t j = i; j > 0 && m->wfound[2 * (j - 1)] > m->wfound[2 * j]; j--) {
			int32_t a = m->wfound[2 * j], b = m->wfound[2 * j + 1];
			m->wfound[2 * j] = m->wfound[2 * (j - 1)], m->wfound[2 * j + 1] = m->wfound[2 * (j - 1) + 1];
			m->wfound[2 * (j - 1)] = a, m->wfound[2 * (j - 1) + 1] = b;
		}
	while (n > m->capends)
		m->ends = grow(m->ends, &m->capends, sizeof *m->ends);
	for (int32_t i = 0; i < n; i++)
		m->ends[i] = m->wfound[2 * i + 1];
	return n;
}

/* m_reset readies m for a match of a rule with n registers at pos. */
static void m_reset(rx_m *m, int32_t n, int32_t pos) {
	m->start = pos, m->steps = 0, m->slow = 0;
	m->nstack = 0, m->ntrail = 0;
	if (n > m->capregs) {
		m->regs = realloc(m->regs, (size_t)n * sizeof *m->regs);
		if (!m->regs)
			abort();
		m->capregs = n;
	}
	m->nregs = n;
	for (int32_t i = 0; i < n; i++)
		m->regs[i] = -1;
}

int rx_in_ranges(int32_t r, const int32_t *ranges, int32_t n) {
	int32_t lo = 0, hi = n / 2;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		if (ranges[2 * mid] <= r)
			lo = mid + 1;
		else
			hi = mid;
	}
	return lo > 0 && r <= ranges[2 * lo - 1];
}

int rx_is_word_wide(int32_t r) { return rx_in_ranges(r, rx_word_ranges, rx_nword_ranges); }

/* rx_fold gives one character for all that are r but for case. */
int32_t rx_fold(int32_t r) {
	int32_t lo = 0, hi = rx_nfolds;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		const int32_t *e = &rx_folds[3 * mid];
		if (r < e[0])
			hi = mid;
		else if (r > e[1])
			lo = mid + 1;
		else
			return r + e[2];
	}
	return r;
}

int32_t rx_same(rx_m *m, int32_t n, int back, int fold, int32_t pos) {
	int32_t from = m->regs[2 * n], to = m->regs[2 * n + 1];
	if (from < 0)
		return -1;
	int32_t k = to - from, at = pos, next = pos + k;
	if (back)
		at = pos - k, next = pos - k;
	if (at < 0 || at + k > m->n)
		return -1;
	const int32_t *t = m->text;
	if (!fold) {
		/* Texts of different sums differ, so a long one need not be read. */
		const rx_memory *y = m->memory;
		if (k > 16 && y && y->sums &&
			y->sums[to] - y->sums[from] * y->powers[k] != y->sums[at + k] - y->sums[at] * y->powers[k])
			return -1;
		return k == 0 || memcmp(t + from, t + at, (size_t)k * sizeof *t) == 0 ? next : -1;
	}
	for (int32_t i = 0; i < k; i++) {
		int32_t a = t[from + i], b = t[at + i];
		if (a != b && rx_fold(a) != rx_fold(b))
			return -1;
	}
	return next;
}

static int32_t prog_run(const rx_inst *code, int32_t n, rx_m *m, int32_t pc, int32_t pos) {
	int32_t base = m->nstack, mark = rx_mark(m), noted = rx_enter(m);
	const int32_t *t = m->text;
	for (;;) {
		if (rx_tick(m)) {
			rx_leave(m, noted);
			return -1;
		}
		const rx_inst *in = &code[pc];
		int ok = 0;
		switch (in->op) {
		case RX_CHAR:
			if (in->back) {
				if ((ok = pos > 0 && rx_has(in->set, t[pos - 1])))
					pos--;
			} else if ((ok = pos < m->n && rx_has(in->set, t[pos])))
				pos++;
			pc++;
			break;
		case RX_SPLIT:
			if (in->all) {
				int32_t from = pos, stop = m->n;
				if (m->took)
					pos = rx_taken(m, pc, pos, &stop);
				while (pos < stop && rx_has(code[in->x].set, t[pos]))
					pos++;
				if (pos - from > RX_FAR_AHEAD || m->took)
					pos = rx_take(m, pc, from, pos);
				pc = in->y, ok = 1;
				break;
			}
			if (in->memo && m->steps > m->after) {
				int was = rx_been(m, pc, pos, n, in->dep);
				if (was == RX_FAILS)
					break;
				if (was == RX_HOLDS && in->yes) {
					m->nstack = base;
					rx_hold(m, noted);
					return pos;
				}
			}
			rx_push(m, in->y, pos);
			pc = in->x, ok = 1;
			break;
		case RX_JMP:
			pc = in->x, ok = 1;
			break;
		case RX_MATCH:
			m->nstack = base;
			if (in->yes)
				rx_hold(m, noted);
			rx_leave(m, noted);
			return pos;
		case RX_SAVE:
			rx_set_reg(m, in->x, pos);
			pc++, ok = 1;
			break;
		case RX_CAP:
			rx_group(m, in->x, in->y, pos);
			pc++, ok = 1;
			break;
		case RX_MOVED:
			ok = 1;
			if (pos != m->regs[in->x])
				pc = in->y;
			else
				pc++;
			break;
		case RX_LOOK: {
			int32_t before = rx_mark(m);
			int found = prog_run(code, n, m, in->x, pos) >= 0;
			if (found && in->not_)
				rx_undo(m, before);
			pc = in->y, ok = found != in->not_;
			break;
		}
		case RX_CUT: {
			int32_t to = prog_run(code, n, m, in->x, pos);
			if (to >= 0)
				pc = in->y, pos = to, ok = 1;
			break;
		}
		case RX_SAME: {
			int32_t p = rx_same(m, in->x, in->back, in->fold, pos);
			if (p >= 0)
				pos = p, ok = 1;
			pc++;
			break;
		}
		case RX_AT:
			ok = rx_at(m, in->x, pos);
			pc++;
			break;
		}
		if (ok)
			continue;
		if (m->nstack == base || m->slow) {
			m->nstack = base;
			rx_undo(m, mark);
			rx_keep(m, noted);
			return -1;
		}
		rx_branch b = rx_pop(m);
		pc = b.pc, pos = b.pos;
	}
}

int rx_prog_match(const rx_inst *code, int32_t n, rx_m *m, int32_t pos) { return prog_run(code, n, m, 0, pos) >= 0; }

int rx_match(const rx_rule *ru, const int32_t *text, int32_t n, int32_t pos, int64_t limit, int32_t *regs, int *slow) {
	rx_m m = {0};
	m_init(&m, text, n, limit);
	m_begin(&m, ru, pos);
	int ok = ru->match(&m, pos);
	memcpy(regs, m.regs, (size_t)ru->regs * sizeof *regs);
	*slow = m.slow;
	m_free(&m);
	return ok;
}

/* find_name gives the lexer rx_names has for the n bytes at name, in lower
   case when low is set, or NULL. */
static const rx_lexer *find_name(const char *name, size_t n, int low) {
	int32_t lo = 0, hi = rx_nnames;
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		const char *at = rx_names[mid].name;
		int d = 0;
		/* The NUL at the end is compared too. */
		for (size_t i = 0; i <= n && d == 0; i++) {
			unsigned char c = (unsigned char)name[i];
			if (low && c >= 'A' && c <= 'Z')
				c = (unsigned char)(c + ('a' - 'A'));
			d = (int)c - (int)(unsigned char)at[i];
		}
		if (d == 0)
			return rx_names[mid].lexer;
		if (d < 0)
			hi = mid;
		else
			lo = mid + 1;
	}
	return NULL;
}

const rx_lexer *rx_find_lexer(const char *name) {
	size_t n = strlen(name);
	const rx_lexer *l = find_name(name, n, 0);
	return l ? l : find_name(name, n, 1);
}

/* rune_of gives the character that starts the n bytes at s, n > 0, and its
   length in len. A byte that is not UTF-8 is U+FFFD, as in Go. */
static int32_t rune_of(const char *s, size_t n, size_t *len) {
	const unsigned char *b = (const unsigned char *)s;
	static const int32_t least[] = {0, 0, 0x80, 0x800, 0x10000};
	size_t k = b[0] < 0x80 ? 1 : b[0] >> 5 == 6 ? 2 : b[0] >> 4 == 14 ? 3 : b[0] >> 3 == 30 ? 4 : 0;
	*len = 1;
	if (k == 1)
		return b[0];
	if (k == 0 || k > n)
		return 0xFFFD;
	int32_t r = b[0] & (0x7F >> k);
	for (size_t i = 1; i < k; i++) {
		if (b[i] >> 6 != 2)
			return 0xFFFD;
		r = r << 6 | (b[i] & 0x3F);
	}
	if (r < least[k] || r > 0x10FFFF || (r >= 0xD800 && r < 0xE000))
		return 0xFFFD;
	*len = k;
	return r;
}

/* class_end reads one end of a range in a class of the pattern at *g. */
static int32_t class_end(const char **g) {
	size_t len = 0;
	if (**g == '\\' && (*g)[1])
		(*g)++;
	if (!**g)
		return -1;
	int32_t r = rune_of(*g, strlen(*g), &len);
	*g += len;
	return r;
}

/* glob_one matches the first element of the pattern at *g, which is not a
   star, with the start of the n bytes at s, n > 0. It gives the bytes it
   took, 0 for no match, and moves *g past the element on a match. */
static size_t glob_one(const char **g, const char *s, size_t n) {
	const char *p = *g;
	size_t len = 1;
	if (*p == '?') {
		rune_of(s, n, &len);
		p++;
	} else if (*p == '[') {
		int32_t r = rune_of(s, n, &len);
		int in = 0, not = *++p == '^';
		if (not)
			p++;
		do {
			int32_t lo = class_end(&p), hi = lo;
			if (*p == '-') {
				p++;
				hi = class_end(&p);
			}
			if (!*p)
				return 0;
			in |= lo <= r && r <= hi;
		} while (*p != ']');
		p++;
		if (in == not)
			return 0;
	} else {
		if (*p == '\\')
			p++;
		if (!*p || *p != *s)
			return 0;
		p++;
	}
	*g = p;
	return len;
}

/* glob_match tells whether the pattern g, in the form of Go's
   filepath.Match, matches all of the n bytes at s, which hold no slash. */
static int glob_match(const char *g, const char *s, size_t n) {
	const char *star = NULL;
	size_t i = 0, from = 0;
	while (i < n) {
		size_t len = 0;
		if (*g == '*') {
			star = ++g;
			from = i;
		} else if (*g && (len = glob_one(&g, s + i, n - i)) > 0) {
			i += len;
		} else if (star) {
			g = star;
			i = ++from;
		} else {
			return 0;
		}
	}
	while (*g == '*')
		g++;
	return !*g;
}

const rx_lexer *rx_match_filename(const char *filename) {
	/* The suffixes chroma's registry passes over. */
	static const char *const passed[] = {"~", ".bak", ".old", ".orig", ".dpkg-dist", ".dpkg-old", ".ucf-dist",
		".ucf-new", ".ucf-old", ".rpmnew", ".rpmorig", ".rpmsave", ".in"};
	enum { NPASSED = sizeof passed / sizeof *passed };
	size_t n = strlen(filename), sizes[NPASSED + 1];
	int nsizes = 0;
	while (n > 0 && filename[n - 1] == '/')
		n--;
	if (n == 0) {
		if (*filename)
			return NULL;
		filename = ".";
		n = 1;
	}
	const char *s = filename + n;
	while (s > filename && s[-1] != '/')
		s--;
	n -= (size_t)(s - filename);
	sizes[nsizes++] = n;
	for (int k = 0; k < NPASSED; k++) {
		size_t cut = strlen(passed[k]);
		if (cut <= n && memcmp(s + n - cut, passed[k], cut) == 0)
			sizes[nsizes++] = n - cut;
	}
	for (int32_t i = 0; i < rx_nglobs; i++)
		for (int k = 0; k < nsizes; k++)
			if (glob_match(rx_globs[i].name, s, sizes[k]))
				return rx_globs[i].lexer;
	return NULL;
}

/* The loop of states. */

typedef struct view {
	int32_t buf, start, end;
} view;

typedef struct callee {
	const rx_lexer *l;
	int32_t host;
} callee;

/* What the loop works in at one depth of calls: a matcher's state, the
   stack of states and the groups of a match. */
typedef struct rx_frame {
	rx_m m;
	int32_t *stack;
	int32_t capstack;
	view *groups;
	int32_t capgroups;
} rx_frame;

/* The lexer that a using emitter calls. */
typedef struct rx_called {
	const rx_emitter *e;
	callee c;
} rx_called;

#define NCALLED 16 /* a power of two */

static rx_frame *frame_of(rx_run *r, int32_t depth) {
	while (r->nframes <= depth) {
		if (r->nframes == r->capframes)
			r->frames = grow(r->frames, &r->capframes, sizeof *r->frames);
		rx_frame *f = calloc(1, sizeof *f);
		if (!f)
			abort();
		r->frames[r->nframes++] = f;
	}
	return r->frames[depth];
}

static void tok(rx_toks *v, int32_t type, int32_t buf, int32_t start, int32_t end) {
	if (v->n == v->cap)
		v->t = grow(v->t, &v->cap, sizeof *v->t);
	rx_token *t = &v->t[v->n++];
	t->type = type, t->buf = buf, t->start = start, t->end = end;
}

static int32_t add_buf(rx_run *r, int32_t *text, int32_t n, int owned) {
	if (r->nbufs == r->capbufs)
		r->bufs = grow(r->bufs, &r->capbufs, sizeof *r->bufs);
	rx_buf *b = &r->bufs[r->nbufs];
	b->text = text, b->n = n, b->owned = (uint8_t)owned;
#ifdef RX_ORIGIN
	b->from = NULL;
#endif
	return r->nbufs++;
}

static int32_t *new_text(int32_t n) {
	int32_t *t = malloc((size_t)(n ? n : 1) * sizeof *t);
	if (!t)
		abort();
	return t;
}

#ifdef RX_ORIGIN
/* origin gives where in buffer 0 character i of buf lies, or -1. */
static int32_t origin(const rx_run *r, int32_t buf, int32_t i) {
	const int32_t *f = r->bufs[buf].from;
	return f ? f[i] : buf == 0 ? i : -1;
}
#endif

static const int32_t *text_of(rx_run *r, view v) { return r->bufs[v.buf].text + v.start; }

void rx_add_values(rx_run *r, rx_toks *out, int32_t ntok, const int32_t *types, const int32_t *lens, const int32_t *text) {
	int32_t total = 0;
	for (int32_t i = 0; i < ntok; i++)
		total += lens[i];
	int32_t *t = new_text(total);
	if (total > 0)
		memcpy(t, text, (size_t)total * sizeof *t);
	int32_t buf = add_buf(r, t, total, 1), at = 0;
	for (int32_t i = 0; i < ntok; i++) {
		tok(out, types[i], buf, at, at + lens[i]);
		at += lens[i];
	}
}

static int utf8_len(uint32_t c) {
	if (c < 0x80)
		return 1;
	if (c < 0x800)
		return 2;
	if (c < 0x10000)
		return 3;
	return 4;
}

/* put_utf8 writes c at p and gives its length. */
static size_t put_utf8(char *p, uint32_t c) {
	size_t n = (size_t)utf8_len(c);
	static const uint32_t first[] = {0, 0, 0xC0, 0xE0, 0xF0};
	for (size_t i = n; i-- > 1; c >>= 6)
		p[i] = (char)(0x80 | (c & 0x3F));
	p[0] = (char)(first[n] | c);
	return n;
}

/* utf8 writes text as a NUL-terminated string of its own. A NUL in the text
   is C0 80, bytes that no UTF-8 holds, so that it does not end the string. */
static char *utf8(const int32_t *t, int32_t n) {
	size_t size = 1;
	for (int32_t i = 0; i < n; i++)
		size += t[i] ? (size_t)utf8_len((uint32_t)t[i]) : 2;
	char *s = malloc(size), *p = s;
	if (!s)
		abort();
	for (int32_t i = 0; i < n; i++)
		if (t[i])
			p += put_utf8(p, (uint32_t)t[i]);
		else
			*p++ = (char)0xC0, *p++ = (char)0x80;
	*p = 0;
	return s;
}

static int find(rx_run *r, const char *name, callee *c) {
	c->l = NULL, c->host = -1;
	if (r->resolve)
		return r->resolve(name, r->ctx, &c->l, &c->host);
	c->l = rx_find_lexer(name);
	return c->l != NULL;
}

/* find_using gives the lexer that e, a using emitter, calls. It asks for a
   name once in a run, as long as no other emitter takes its place. */
static int find_using(rx_run *r, const rx_emitter *e, callee *c) {
	if (!r->called) {
		r->called = calloc(NCALLED, sizeof *r->called);
		if (!r->called)
			abort();
	}
	rx_called *k = &r->called[(uintptr_t)e / sizeof *e % NCALLED];
	if (k->e != e) {
		if (!find(r, e->name, c))
			return 0;
		k->e = e, k->c = *c;
	}
	*c = k->c;
	return 1;
}

static void tokens(rx_run *r, const rx_lexer *l, view text, int nested, rx_toks *out);

/* call lexes text with c, as chroma's registry gives a lexer: a text that
   is not nested has its line ends made \n. */
static void call(rx_run *r, callee c, view text, int nested, rx_toks *out) {
	int32_t n = text.end - text.start;
	if (c.l) {
		if (!nested) {
			const int32_t *t = text_of(r, text);
			int cr = 0;
			for (int32_t i = 0; i < n && !cr; i++)
				cr = t[i] == '\r';
			if (cr) {
				int32_t *u = new_text(n), k = 0;
				for (int32_t i = 0; i < n; i++) {
					if (t[i] == '\r' && i + 1 < n && t[i + 1] == '\n')
						continue;
					u[k++] = t[i] == '\r' ? '\n' : t[i];
				}
				text.buf = add_buf(r, u, k, 1), text.start = 0, text.end = k;
			}
		}
		tokens(r, c.l, text, nested, out);
		return;
	}
	if (!r->hostlex || r->hostlex(c.host, text_of(r, text), n, nested, r, out, r->ctx))
		r->trouble = r->trouble ? r->trouble : "host";
}

static void lex(rx_run *r, const rx_lexer *l, view text, int32_t first, int nested, rx_toks *out);

static void emit(rx_run *r, const rx_lexer *l, const rx_emitter *e, const view *groups, int32_t ngroups, rx_toks *out);

void rx_tok(rx_toks *out, int32_t type, int32_t buf, int32_t start, int32_t end) { tok(out, type, buf, start, end); }

void rx_emit_group(rx_run *r, const rx_lexer *l, const rx_emitter *e, int32_t buf, int32_t start, int32_t end, rx_toks *out) {
	view g = {buf, start, end};
	emit(r, l, e, &g, 1, out);
}

static void emit(rx_run *r, const rx_lexer *l, const rx_emitter *e, const view *groups, int32_t ngroups, rx_toks *out) {
	switch (e->kind) {
	case RX_TOKEN:
		if (e->type != rx_type_ignore)
			tok(out, e->type, groups[0].buf, groups[0].start, groups[0].end);
		return;
	case RX_USINGSELF:
		lex(r, l, groups[0], e->state, 1, out);
		return;
	case RX_USING: {
		callee c;
		if (!find_using(r, e, &c)) {
			r->trouble = "no such lexer";
			return;
		}
		int32_t from = out->n;
		call(r, c, groups[0], 1, out);
		/* Only a host's lexer gives tokens of Ignore. */
		if (e->nremap == 0 && c.l)
			return;
		int32_t n = from;
		for (int32_t i = from; i < out->n; i++) {
			rx_token t = out->t[i];
			for (int32_t k = 0; k < e->nremap; k++)
				if (t.type == e->remap[2 * k]) {
					t.type = e->remap[2 * k + 1];
					break;
				}
			if (t.type != rx_type_ignore)
				out->t[n++] = t;
		}
		out->n = n;
		return;
	}
	}
	if (e->nkids != ngroups - 1) {
		tok(out, rx_type_error, groups[0].buf, groups[0].start, groups[0].end);
		return;
	}
	callee sub = {0};
	int has = 0;
	if (e->kind == RX_USINGBYGROUP) {
		char *name = utf8(NULL, 0);
		if (e->lexer < ngroups) {
			free(name);
			view g = groups[e->lexer];
			name = utf8(text_of(r, g), g.end - g.start);
		}
		has = find(r, name, &sub);
		free(name);
	}
	for (int32_t i = 0; i < e->nkids && !r->trouble; i++) {
		if (has && i == e->code - 1)
			call(r, sub, groups[i + 1], 0, out);
		else
			emit(r, l, e->kids[i], &groups[i + 1], 1, out);
	}
}

static inline uint16_t dfa_class(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos) {
	return pos < n ? rx_dfa_class(d, t[pos]) : d->end;
}

/* A place in an automaton in tables or rows: the flags of its state, in the
   low byte of f, and the state. In rows s is where the row of the state
   starts, unless the state is settled. rows is a constant to the functions
   below, and INLINED has gcc compile each caller for one form. */
typedef struct place {
	uint32_t s, f;
} place;

#ifdef __GNUC__
#define INLINED static inline __attribute__((always_inline))
#else
#define INLINED static inline
#endif

INLINED place dfa_place(const rx_dfa *d, uint32_t s) { return (place){s, d->flags[s]}; }

INLINED place dfa_cell(uint32_t cell) { return (place){cell >> 8, cell}; }

INLINED place dfa_first(const rx_dfa *d, const int32_t *t, int32_t pos, int rows) {
	int32_t i = pos == 0 ? d->nstart - 1 : rx_dfa_class(d, t[pos - 1]);
	return rows ? dfa_cell(d->rowed[i]) : dfa_place(d, d->start[i]);
}

INLINED place dfa_next(const rx_dfa *d, uint32_t s, uint16_t c, int rows) {
	if (rows)
		return dfa_cell(d->rows[s + c]);
	uint16_t to = d->dense[d->tmpl[s] + c];
	if (to != RX_LISTED)
		return dfa_place(d, to);
	uint32_t i = d->off[s];
	while (d->keys[i] != c)
		i++;
	return dfa_place(d, d->next[i]);
}

INLINED uint32_t dfa_state(const rx_dfa *d, place p, int rows) {
	return rows && !(p.f & RX_SETTLED) ? d->rows[p.s + d->nclasses] : p.s;
}

uint16_t rx_dfa_wide(const rx_dfa *d, int32_t c) {
	int32_t lo = 0, hi = d->nranges / 2;
	if (d->blocks && (uint32_t)c < 0x10000)
		lo = d->blocks[c >> 7], hi = d->blocks[(c >> 7) + 1];
	while (lo < hi) {
		int32_t mid = (int32_t)((uint32_t)(lo + hi) >> 1);
		if (d->ranges[2 * mid] <= c)
			lo = mid + 1;
		else
			hi = mid;
	}
	if (lo > 0 && c <= d->ranges[2 * lo - 1])
		return d->rclass[lo - 1];
	return d->other;
}

INLINED int32_t run(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos, int32_t *far, int rows) {
	place p = dfa_first(d, t, pos, rows);
	for (; !(p.f & RX_NAMED); pos++)
		p = dfa_next(d, p.s, dfa_class(d, t, n, pos), rows);
	*far = pos;
	return (d->named ? d->named : d->win)[dfa_state(d, p, rows)];
}

int32_t rx_dfa_run(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos) {
	int32_t far;
	return d->rows ? run(d, t, n, pos, &far, 1) : run(d, t, n, pos, &far, 0);
}

/* name is rx_dfa_run for the loop: g notes what it reads far ahead. */
static int32_t name(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos, const rx_sink *g) {
	int32_t far, w = d->rows ? run(d, t, n, pos, &far, 1) : run(d, t, n, pos, &far, 0);
	rx_far(g, pos, -1, far);
	return w;
}

/* note sets the slots of the list l to pos and gives where the next list
   is. */
static inline const uint8_t *note(const uint8_t *l, int32_t *e, int32_t pos) {
	for (int32_t k = *l++; k > 0; k--)
		e[*l++] = pos;
	return l;
}

/* run_end is rx_dfa_run_end, and with groups rx_dfa_run_groups. Most states
   on the way through a long word have no flag, so they cost one test. */
INLINED rx_hit run_end(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos, const rx_sink *g, int groups, int rows) {
	/* give reads all it needs of e before it calls a lexer, which may then
	   write there, so all calls share the slots and take no stack for them. */
	int32_t *e = groups ? g->r->slots : NULL;
	int32_t end = -1, at = pos;
	place p = dfa_first(d, t, pos, rows);
	if (groups)
		note(d->noted, e, -1);
	for (;;) {
		if (p.f & RX_SETTLED) {
			int32_t w = d->win[p.s];
			if (g)
				rx_far(g, at, p.f & RX_EXACT ? end : -1, pos);
			if (!(p.f & RX_EXACT))
				return rx_hit_of(w, -1, at);
			if (p.f & RX_PAST)
				end = pos;
			if (groups && p.f & RX_GIVES) {
				if (p.f & RX_NOTES) {
					const uint8_t *l = d->noted + d->notes[p.s];
					note(l + 1 + *l, e, pos);
				}
				end = d->give(g, w, at, end, e);
				if (g->r->trouble)
					return rx_hit_of(-1, -1, at);
			}
			return rx_hit_of(w, end, at);
		}
		if (p.f & RX_LOOPS) {
			/* Stay in the state over a run of its characters, as a
			   matcher's loop does. */
			int32_t from = pos;
			pos = rx_span_end(&d->loops[rows ? d->rows[p.s + d->nclasses + 1] : (uint32_t)d->loop[p.s]], t, pos, n);
			if (pos > from) {
				if (p.f & RX_ACCEPT)
					end = pos - 1;
				if (groups && p.f & RX_NOTES)
					note(d->noted + d->notes[dfa_state(d, p, rows)], e, pos - 1);
			}
		}
		int32_t from;
		do {
			uint16_t c = d->end;
			from = pos;
			if (RX_LIKELY(pos < n))
				c = rx_dfa_class(d, t[pos++]);
			p = dfa_next(d, p.s, c, rows);
		} while (!(p.f & (RX_ACCEPT | RX_EXACT | RX_PAST | RX_NOTES | RX_SETTLED | RX_LOOPS)));
		if (p.f & RX_ACCEPT)
			end = from;
		if (groups && p.f & RX_NOTES)
			note(d->noted + d->notes[dfa_state(d, p, rows)], e, from);
	}
}

rx_hit rx_dfa_run_end(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g) {
	return d->rows ? run_end(d, t, n, pos, g, 0, 1) : run_end(d, t, n, pos, g, 0, 0);
}

rx_hit rx_dfa_run_groups(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g) {
	return d->rows ? run_end(d, t, n, pos, g, 1, 1) : run_end(d, t, n, pos, g, 1, 0);
}

/* onerun gives where the run of rule i of st that starts at pos ends,
   before end: past each next character of its one where no earlier rule
   may match, by the lists of first characters or else by the automaton. */
static int32_t onerun(const rx_state *st, int32_t i, const int32_t *t, int32_t n, int32_t pos, int32_t end, const rx_sink *g) {
	const rx_onerun *ru = st->runs[i];
	while (pos < end) {
		pos = rx_span_end(&ru->ascii, t, pos, end);
		if (pos >= end)
			break;
		int32_t c = t[pos];
		if ((uint32_t)c >= 128 && ru->other && rx_has(ru->one, c)) {
			pos++;
			continue;
		}
		if (!st->dfa || left(g->m, g->state) || !rx_has(ru->one, c) || name(st->dfa, t, n, pos, g) != i)
			break;
		pos++;
	}
	return pos;
}

/* note_slow notes that rule i of state ran out of steps at pos. */
static void note_slow(rx_run *r, const rx_lexer *l, int32_t state, int32_t i, int32_t pos, int32_t buf, int32_t base, int32_t n) {
	if (r->nslow == r->capslow)
		r->slow = grow(r->slow, &r->capslow, sizeof *r->slow);
	rx_slow *s = &r->slow[r->nslow++];
	s->lexer = l, s->state = state, s->rule = i, s->pos = pos;
	s->buf = buf, s->start = base, s->end = base + n;
}

/* The round at one position from which the loop looks for rounds that
   repeat, and what it notes then: the round, the state and the depth of the
   stack, and the tokens given. */
#define FIRST_IDLE 8

typedef struct rounds {
	int32_t round, state, depth, out;
} rounds;

/* no_text reports whether the tokens of out from from on are all empty. */
static int no_text(const rx_toks *out, int32_t from) {
	for (int32_t i = from; i < out->n; i++)
		if (out->t[i].start != out->t[i].end)
			return 0;
	return out->n >= from;
}

/* skip is called at the start of round stuck at a position. What the loop does
   there depends on the top of the stack alone. So when the state noted is on
   top again, the loop has not gone below the depth noted, which low tells, and
   it gave no text, then the rounds since repeat and leave what they pushed
   each time. The empty tokens they would give are left out. skip gives the
   round after as many repeats as there is room for. */
static int32_t skip(rounds *o, int32_t stuck, int32_t **stack, int32_t *nstack, int32_t *capstack, int32_t *low, const rx_toks *out) {
	if (stuck > FIRST_IDLE && stuck > o->round && (*stack)[*nstack - 1] == o->state && *low >= o->depth && no_text(out, o->out)) {
		int32_t n = stuck - o->round, times = (MAX_STUCK - stuck) / n, pushed = *nstack - o->depth;
		for (int32_t i = 0; i < times * pushed; i++) {
			if (*nstack == *capstack)
				*stack = grow(*stack, capstack, sizeof **stack);
			(*stack)[*nstack] = (*stack)[*nstack - pushed];
			++*nstack;
		}
		stuck += times * n;
	}
	/* The rounds may take some before they repeat, and what they pop below the
	   depth noted they may push again. */
	if ((stuck & (stuck - 1)) == 0 || *low < o->depth) {
		o->round = stuck, o->state = (*stack)[*nstack - 1], o->depth = *nstack, o->out = out->n;
		*low = *nstack;
	}
	return stuck;
}

static void lex(rx_run *r, const rx_lexer *l, view text, int32_t first, int nested, rx_toks *out) {
	/* Each call inside a call takes C stack, which has no way to say that
	   it is full. */
	if (r->depth >= (r->maxdepth ? r->maxdepth : RX_MAX_DEPTH)) {
		r->trouble = "calls too deep";
		return;
	}
	rx_frame *f = frame_of(r, r->depth++);
	int32_t n = text.end - text.start;
	const int32_t *t = text_of(r, text);
	int32_t end = n;
	if (!nested && l->ensure_nl && !(n > 0 && t[n - 1] == '\n')) {
		int32_t *u = new_text(n + 1);
		if (n > 0)
			memcpy(u, t, (size_t)n * sizeof *u);
		u[n] = '\n';
#ifdef RX_ORIGIN
		int32_t *from = new_text(n + 1);
		for (int32_t i = 0; i < n; i++)
			from[i] = origin(r, text.buf, text.start + i);
		from[n] = -1;
#endif
		text.buf = add_buf(r, u, n + 1, 1), text.start = 0, text.end = n + 1;
#ifdef RX_ORIGIN
		r->bufs[text.buf].from = from;
#endif
		t = u, n++;
	}
	int32_t base = text.start, buf = text.buf;
	rx_m *m = &f->m;
	m_init(m, t, n, r->limit);
	int32_t *stack = f->stack, nstack = 0, capstack = f->capstack;
	if (!stack)
		stack = grow(stack, &capstack, sizeof *stack);
	stack[nstack++] = first;
	int32_t pos = 0, last = -1, stuck = 0;
	rx_sink sink = {out, buf, base, end, end, r, l, m, first};
	int32_t low = 0;
	rounds idle = {0, 0, 0, 0};
	while (pos < end && nstack > 0 && !r->trouble) {
		if (pos != last)
			last = pos, stuck = 0;
		else if (++stuck >= FIRST_IDLE)
			stuck = skip(&idle, stuck, &stack, &nstack, &capstack, &low, out);
		if (stuck >= MAX_STUCK) {
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++, stuck = 0;
			continue;
		}
		int32_t state = stack[nstack - 1];
		const rx_state *st = &l->states[state];
		if (st->nrules < 0) {
			r->trouble = "unknown state";
			break;
		}
		/* The automaton names the first rule that may match; the ones before
		   it cannot. Where it follows that rule's match to its end, the rule
		   needs no matcher. */
		int32_t w = -1, wend = -1;
		const rx_dfa *dfa = left(m, state) ? NULL : st->dfa;
		sink.state = state, sink.more = end;
		if (dfa && st->steps) {
			/* As long as it gives whole matches of rules that give one token
			   or none and move the stack by one state at most, the loop needs
			   nothing else, so it goes from a token straight on to the
			   next. */
			int stepped = 0;
			for (;;) {
				rx_hit h = st->follow(st->dfa, t, n, pos, &sink);
				pos = (int32_t)h.pos;
				/* A state that is left gives no rule for that. */
				if (pos >= end || (h.what >> 32 == UINT32_MAX && !sink.more)) {
					stepped = 1;
					if (pos == last)
						stuck--;
					break;
				}
				w = (int32_t)(uint32_t)h.what, wend = (int32_t)(h.what >> 32);
				if (wend <= pos)
					break;
				const rx_step *s = &st->steps[w];
				if (s->kind == RX_STEP_OTHER)
					break;
				if (s->run)
					wend = onerun(st, w, t, n, wend, end, &sink);
				if (s->token)
					tok(out, s->type, buf, base + pos, base + wend);
				else if (s->whole) {
					rx_call(&sink, st->rules[w]->emit, pos, wend);
					if (r->trouble) {
						stepped = 1;
						break;
					}
				}
				pos = wend;
				if (s->kind != RX_STEP_STAY) {
					if (s->kind == RX_STEP_POP) {
						if (--nstack == 0) {
							stepped = 1;
							break;
						}
					} else {
						if (nstack == capstack)
							stack = grow(stack, &capstack, sizeof *stack);
						stack[nstack++] = s->state;
					}
					state = stack[nstack - 1];
					st = &l->states[state];
					sink.state = state;
					stepped = pos >= end || !st->steps || left(m, state);
				} else
					stepped = pos >= end || !sink.more;
				if (stepped)
					break;
			}
			if (stepped)
				continue;
			if (pos != last)
				last = pos, stuck = 0;
		} else if (dfa)
			w = name(dfa, t, n, pos, &sink);
		const rx_rule *ru = NULL;
		int matched = 0;
		int32_t ri = -1;
		/* Only the rules that can start with the next character. */
		const int32_t *cands = NULL;
		int32_t ncands = st->nrules;
		if (st->at) {
			int32_t c = t[pos];
			cands = &st->lists[st->at[(uint32_t)c < 128 ? c : 128]];
			ncands = *cands++;
		}
		if (dfa) {
			if (w < 0)
				ncands = 0;
			else if (ru = st->rules[w], ri = w, wend >= 0 && ru->emits != RX_EMIT_OTHER) {
				matched = 1;
				m_reset(m, 2, pos);
				m->regs[0] = pos, m->regs[1] = wend;
			} else {
				m_begin(m, ru, pos);
				matched = ru->match(m, pos);
				if (m->steps > RX_MEMO_AFTER)
					judge(m, matched);
				if (m->slow)
					note_slow(r, l, state, w, pos, buf, base, n);
				/* The rules before w cannot match; w did not. */
				while (!matched && ncands > 0 && (cands ? cands[0] : st->nrules - ncands) <= w) {
					if (cands)
						cands++;
					ncands--;
				}
			}
		}
		for (int32_t k = 0; !matched && k < ncands; k++) {
			int32_t i = cands ? cands[k] : st->nrules - ncands + k;
			ru = st->rules[i];
			m_begin(m, ru, pos);
			matched = ru->match(m, pos);
			if (m->steps > RX_MEMO_AFTER)
				judge(m, matched);
			if (m->slow)
				note_slow(r, l, state, i, pos, buf, base, n);
			if (matched)
				ri = i;
		}
		if (!matched) {
			if (t[pos] == '\n' && state != first) {
				nstack = 0, low = 0;
				stack[nstack++] = first;
				continue;
			}
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++;
			continue;
		}
		int32_t *regs = m->regs;
		if (st->runs && st->runs[ri])
			regs[1] = onerun(st, ri, t, n, regs[1], end, &sink);
		pos = regs[1];
		int32_t depth = nstack;
		for (int32_t i = 0; i < ru->nmoves; i++) {
			const rx_move *mv = &ru->moves[i];
			if (mv->check && nstack == 0) {
				r->trouble = "pop of an empty stack";
				break;
			}
			if (mv->pop > 0) {
				nstack -= mv->pop < nstack ? mv->pop : nstack;
				if (low > nstack)
					low = nstack;
			}
			else if (mv->check)
				;
			else {
				if (nstack == capstack)
					stack = grow(stack, &capstack, sizeof *stack);
				stack[nstack++] = mv->state < 0 ? state : mv->state;
			}
		}
		if (r->trouble)
			break;
		/* A match of nothing that leaves the state as it was would never
		   move on, so chroma takes one character as an error. */
		if (regs[1] == regs[0] && nstack == depth && stack[nstack - 1] == state) {
			tok(out, rx_type_error, buf, base + pos, base + pos + 1);
			pos++;
		}
		if (ru->emits == RX_EMIT_TOKEN)
			tok(out, ru->emit->type, buf, base + regs[0], base + regs[1]);
		else if (ru->emits == RX_EMIT_WHOLE)
			rx_call(&sink, ru->emit, regs[0], regs[1]);
		else if (ru->emits == RX_EMIT_OTHER && ru->tokens)
			ru->tokens(r, l, ru->emit, regs, buf, base, out);
		else if (ru->emits == RX_EMIT_OTHER) {
			if (ru->groups > f->capgroups) {
				f->capgroups = ru->groups;
				f->groups = realloc(f->groups, (size_t)f->capgroups * sizeof *f->groups);
				if (!f->groups)
					abort();
			}
			view *groups = f->groups;
			for (int32_t i = 0; i < ru->groups; i++) {
				groups[i].buf = buf;
				if (regs[2 * i] >= 0)
					groups[i].start = base + regs[2 * i], groups[i].end = base + regs[2 * i + 1];
				else
					groups[i].start = groups[i].end = base;
			}
			emit(r, l, ru->emit, groups, ru->groups, out);
		}
	}
	if (!r->trouble && pos < end && nstack == 0)
		tok(out, rx_type_error, buf, base + pos, base + end);
	f->stack = stack, f->capstack = capstack;
	r->depth--;
}

/* coalesce joins tokens of one type that follow each other in one
   buffer, as chroma does before it delegates, and drops empty ones. */
static void coalesce(rx_run *r, rx_toks *v) {
	int32_t n = 0;
	int64_t bytes = 0;
	for (int32_t i = 0; i < v->n; i++) {
		rx_token t = v->t[i];
		if (t.start == t.end)
			continue;
		int64_t tb = 0;
		const int32_t *s = r->bufs[t.buf].text;
		for (int32_t k = t.start; k < t.end; k++)
			tb += utf8_len((uint32_t)s[k]);
		if (n > 0) {
			rx_token *p = &v->t[n - 1];
			if (p->type == t.type && p->buf == t.buf && p->end == t.start && bytes < 8192) {
				p->end = t.end;
				bytes += tb;
				continue;
			}
		}
		v->t[n++] = t;
		bytes = tb;
	}
	v->n = n;
}

static int32_t root_of(const rx_lexer *l) { return l->root; }

/* tokens lexes text from the root state, through the delegate when the
   lexer names one. */
static void tokens(rx_run *r, const rx_lexer *l, view text, int nested, rx_toks *out) {
	if (!l->delegate) {
		lex(r, l, text, root_of(l), nested, out);
		return;
	}
	callee root;
	if (!find(r, l->delegate, &root)) {
		r->trouble = "no such lexer";
		return;
	}
	rx_toks lang = {0}, rest = {0};
	lex(r, l, text, root_of(l), nested, &lang);
	if (r->trouble)
		goto done;
	coalesce(r, &lang);
	int mixed = 0;
	int32_t total = 0;
	for (int32_t i = 0; i < lang.n; i++) {
		if (lang.t[i].type == rx_type_other)
			total += lang.t[i].end - lang.t[i].start;
		else
			mixed = 1;
	}
	if (!mixed) {
		call(r, root, text, nested, out);
		goto done;
	}
	int32_t *b = new_text(total), k = 0;
	for (int32_t i = 0; i < lang.n; i++)
		if (lang.t[i].type == rx_type_other) {
			const int32_t *s = r->bufs[lang.t[i].buf].text;
			for (int32_t j = lang.t[i].start; j < lang.t[i].end; j++)
				b[k++] = s[j];
		}
	view bv = {add_buf(r, b, total, 1), 0, total};
#ifdef RX_ORIGIN
	int32_t *from = new_text(total), at = 0;
	for (int32_t i = 0; i < lang.n; i++)
		if (lang.t[i].type == rx_type_other)
			for (int32_t j = lang.t[i].start; j < lang.t[i].end; j++)
				from[at++] = origin(r, lang.t[i].buf, j);
	r->bufs[bv.buf].from = from;
#endif
	call(r, root, bv, nested, &rest);
	if (r->trouble)
		goto done;
	coalesce(r, &rest);
	/* Each Other token takes its types from the root lexer's tokens of
	   the Other text, cut to its length. */
	rx_token cur = {0}, pending = {0};
	int32_t next = 0;
	for (int32_t i = 0; i < lang.n; i++) {
		rx_token t = lang.t[i];
		if (t.type != rx_type_other) {
			if (pending.end > pending.start) {
				tok(out, pending.type, pending.buf, pending.start, pending.end);
				pending.start = pending.end = 0;
			}
			tok(out, t.type, t.buf, t.start, t.end);
			continue;
		}
		for (int32_t left = t.end - t.start; left > 0;) {
			if (cur.end == cur.start) {
				if (next == rest.n)
					break;
				cur = rest.t[next++];
				continue;
			}
			int32_t n = cur.end - cur.start;
			if (left < n)
				n = left;
			if (pending.end == pending.start)
				pending = cur, pending.end = cur.start + n;
			else
				pending.end += n;
			cur.start += n;
			left -= n;
			if (cur.end == cur.start) {
				tok(out, pending.type, pending.buf, pending.start, pending.end);
				pending.start = pending.end = 0;
			}
		}
	}
	if (pending.end > pending.start)
		tok(out, pending.type, pending.buf, pending.start, pending.end);
done:
	free(lang.t);
	free(rest.t);
}

int rx_tokens(rx_run *r, const rx_lexer *l, const int32_t *text, int32_t n, int nested) {
	static const int32_t none[1];
	if (n < 0 || n > RX_MAX_TEXT) {
		r->trouble = "text too long";
		return -1;
	}
	int32_t buf = add_buf(r, (int32_t *)(text ? text : none), n, 0);
	view v = {buf, 0, n};
	tokens(r, l, v, nested, &r->out);
	return r->trouble ? -1 : 0;
}

/* decode writes the n bytes of UTF-8 at s to t, and gives how many code
   points, or RX_MAX_TEXT + 1 where there are more than RX_MAX_TEXT. As in
   Go, each byte that starts no character is U+FFFD, and as in chroma, \r\n
   and \r are \n. */
static int32_t decode(const unsigned char *s, size_t n, int32_t *t) {
	int32_t k = 0;
	for (size_t i = 0; i < n && k <= RX_MAX_TEXT;) {
		int32_t c = s[i++], least = 0;
		size_t more = 0;
		if (c >= 0x80) {
			if (c >= 0xC2 && c < 0xE0)
				more = 1, c &= 0x1F, least = 0x80;
			else if (c >= 0xE0 && c < 0xF0)
				more = 2, c &= 0x0F, least = 0x800;
			else if (c >= 0xF0 && c < 0xF5)
				more = 3, c &= 0x07, least = 0x10000;
			size_t j = 0;
			if (more <= n - i)
				for (; j < more && (s[i + j] & 0xC0) == 0x80; j++)
					c = c << 6 | (s[i + j] & 0x3F);
			if (more == 0 || j < more || c < least || c > 0x10FFFF || (c >= 0xD800 && c < 0xE000))
				c = 0xFFFD;
			else
				i += more;
		} else if (c == '\r') {
			c = '\n';
			if (i < n && s[i] == '\n')
				i++;
		}
		t[k++] = c;
	}
	return k;
}

int rx_tokens_utf8(rx_run *r, const rx_lexer *l, const char *text, size_t size) {
	if (size / 4 > RX_MAX_TEXT || size >= SIZE_MAX / sizeof(int32_t)) {
		r->trouble = "text too long";
		return -1;
	}
	int32_t *t = malloc((size + 1) * sizeof *t);
	if (!t)
		abort();
	int32_t n = decode((const unsigned char *)text, size, t), buf = r->nbufs;
	int failed = rx_tokens(r, l, t, n, 0);
	if (r->nbufs > buf)
		r->bufs[buf].owned = 1;
	else
		free(t);
	return failed;
}

/* class_of gives the class of type, its own or its nearest parent's, "" for
   none. */
static const char *class_of(int32_t type) {
	for (;;) {
		int32_t lo = 0, hi = rx_nclasses;
		while (lo < hi) {
			int32_t mid = lo + (hi - lo) / 2;
			if (rx_classes[mid].type < type)
				lo = mid + 1;
			else
				hi = mid;
		}
		if (lo < rx_nclasses && rx_classes[lo].type == type)
			return rx_classes[lo].name;
		if (type == 0)
			return "";
		type = type % 100 ? type / 100 * 100 : type % 1000 ? type / 1000 * 1000 : 0;
	}
}

/* page is the HTML written so far. */
typedef struct page {
	char *s;
	size_t n, cap;
} page;

/* room makes room for more bytes. */
static void room(page *p, size_t more) {
	if (p->cap - p->n >= more)
		return;
	if (p->cap > SIZE_MAX / 2 - more)
		abort();
	p->cap = 2 * p->cap + more;
	p->s = realloc(p->s, p->cap);
	if (!p->s)
		abort();
}

static void put(page *p, const char *s) {
	size_t n = strlen(s);
	room(p, n);
	memcpy(p->s + p->n, s, n);
	p->n += n;
}

/* put_char writes c as HTML, at most 5 bytes, which there is room for. */
static void put_char(page *p, int32_t c) {
	char *s = p->s + p->n;
	const char *e = c == '&' ? "&amp;" : c == '<' ? "&lt;" : c == '>' ? "&gt;" : c == '"' ? "&#34;" : c == '\'' ? "&#39;" : NULL;
	if (e) {
		size_t n = strlen(e);
		memcpy(s, e, n);
		p->n += n;
	} else if (c >= 0 && c < 0x80) {
		s[0] = (char)c;
		p->n++;
	} else {
		if (c < 0 || c > 0x10FFFF || (c >= 0xD800 && c < 0xE000))
			c = 0xFFFD;
		p->n += put_utf8(s, (uint32_t)c);
	}
}

char *rx_html(const rx_run *r, int lines, size_t *size) {
	static const char line[] = "<span class=\"line\"><span class=\"cl\">", line_end[] = "</span></span>";
	page p = {0};
	/* What is open: a line, and an element for tokens of type. */
	int in_line = 0, in_type = 0, tagged = 0;
	int32_t type = 0;
	room(&p, 256);
	if (lines)
		put(&p, "<pre class=\"chroma\"><code>");
	for (int32_t i = 0; i < r->out.n; i++) {
		const rx_token *k = &r->out.t[i];
		const int32_t *t = r->bufs[k->buf].text;
		for (int32_t at = k->start; at < k->end;) {
			if (!in_type || type != k->type) {
				if (in_type && tagged)
					put(&p, "</span>");
				if (lines && !in_line)
					put(&p, line), in_line = 1;
				const char *class = class_of(k->type);
				type = k->type, in_type = 1, tagged = *class != 0;
				if (tagged)
					put(&p, "<span class=\""), put(&p, class), put(&p, "\">");
			}
			int32_t end = k->end - at > 256 ? at + 256 : k->end;
			room(&p, 5 * (size_t)(end - at));
			while (at < end && t[at] != '\n')
				put_char(&p, t[at++]);
			if (at == end)
				continue;
			/* chroma's formatter cuts a token at each line end. */
			put_char(&p, t[at++]);
			if (tagged)
				put(&p, "</span>");
			in_type = 0;
			if (lines)
				put(&p, line_end), in_line = 0;
		}
	}
	if (in_type && tagged)
		put(&p, "</span>");
	if (lines) {
		if (in_line)
			put(&p, line_end);
		put(&p, "</code></pre>");
	}
	room(&p, 1);
	p.s[p.n] = 0;
	if (size)
		*size = p.n;
	return p.s;
}

void rx_run_free(rx_run *r) {
	for (int32_t i = 0; i < r->nbufs; i++) {
#ifdef RX_ORIGIN
		free(r->bufs[i].from);
#endif
		if (r->bufs[i].owned)
			free(r->bufs[i].text);
	}
	for (int32_t i = 0; i < r->nframes; i++) {
		m_free(&r->frames[i]->m);
		free(r->frames[i]->stack), free(r->frames[i]->groups), free(r->frames[i]);
	}
	free(r->frames), free(r->called);
	r->frames = NULL, r->called = NULL;
	r->nframes = r->capframes = 0;
	free(r->bufs), free(r->slow), free(r->out.t);
	r->bufs = NULL, r->slow = NULL, r->out.t = NULL;
	r->nbufs = r->capbufs = r->nslow = r->capslow = 0;
	r->out.n = r->out.cap = 0;
	r->trouble = NULL;
}
