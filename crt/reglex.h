/* reglex's C runtime: the state a matcher works in, and chroma's loop of
   states, its delegation and emitters. It does what package rt does. */
#ifndef REGLEX_H
#define REGLEX_H

#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

/* Steps one match may take by default, where chroma allows 2 s, and those
   added for each character of the text, so that a long literal has the steps
   to reach its end. */
#define RX_MAX_STEPS 5000000
#define RX_STEPS_PER_CHAR 64
/* Steps a match takes before it notes the splits it comes to, and those it
   takes more for each character it has come past, unless a match of its rule
   has taken more in vain before. */
#define RX_MEMO_AFTER 1000
#define RX_MEMO_PER_CHAR 16

/* RX_INLINED is for the small functions that run for each token: gcc puts them
   in line only where the function around them is small too. */
#ifdef __GNUC__
#define RX_INLINED static inline __attribute__((always_inline))
#else
#define RX_INLINED static inline
#endif

/* How far past the end of a match an automaton reads before the loop takes
   note, and how much a loop of a matcher takes. */
#define RX_FAR_AHEAD 1024
/* Calls to a lexer inside each other by default, each up to some 700
   bytes of the C stack with -O2, so that all fit in 1 MiB. */
#define RX_MAX_DEPTH 1024
/* The longest text rx_tokens takes, so that positions fit in int32_t. */
#define RX_MAX_TEXT (1 << 30)

/* A set of characters: a bitmap of ASCII and sorted pairs of first and
   last for the rest. */
typedef struct rx_set {
	uint64_t ascii[2];
	const int32_t *ranges;
	int32_t nranges; /* int32s in ranges, twice the pairs */
} rx_set;

/* A set of ASCII characters for a scan: the characters whose byte of in
   has bit. Eight sets share a table. */
typedef struct rx_span {
	const uint8_t *in;
	uint8_t bit;
} rx_span;

static inline int rx_in_span(const rx_span *s, int32_t c) { return (uint32_t)c < 128 && (s->in[c] & s->bit); }

/* rx_span_end gives the first position from pos, before n, whose
   character is not in s. It is written out for four characters, which
   saves the count and the test for the end at three of them. A test of
   four at once without branches was slower: what follows would wait for
   its result, which the CPU else predicts. */
RX_INLINED int64_t rx_span_end(const rx_span *s, const int32_t *t, int64_t pos, int64_t n) {
	for (; n - pos >= 4; pos += 4) {
		if (!rx_in_span(s, t[pos]))
			return pos;
		if (!rx_in_span(s, t[pos + 1]))
			return pos + 1;
		if (!rx_in_span(s, t[pos + 2]))
			return pos + 2;
		if (!rx_in_span(s, t[pos + 3]))
			return pos + 3;
	}
	while (pos < n && rx_in_span(s, t[pos]))
		pos++;
	return pos;
}

typedef struct rx_branch {
	int32_t pc, pos, trail, noted; /* noted: how many splits were noted then */
} rx_branch;

typedef struct rx_change {
	int32_t reg, old;
} rx_change;

/* What a matcher works on: the text, the position the rule starts at, and
   the registers of its groups and saves. */
typedef struct rx_m {
	const int32_t *text;
	int32_t n, start;
	int32_t *regs;
	int32_t nregs, capregs;
	rx_branch *stack;
	int32_t nstack, capstack;
	rx_change *trail;
	int32_t ntrail, captrail;
	int64_t steps, limit, after; /* after so many steps splits are noted */
	int slow, took; /* took: rx_take has noted a loop */
	const struct rx_rule *rule; /* the one that runs */
	uint64_t *noted;
	int32_t nnoted, capnoted;
	struct rx_memory *memory; /* what the matches of this text noted, or NULL */
	int32_t *wfound, *wwalk, *ends; /* rx_words_ends' pairs, stack and ends */
	int32_t capwfound, capwwalk, capends;
} rx_m;

/* A matcher runs a rule at pos on m, reset to the rule's registers, and
   leaves the groups in m->regs. */
typedef int (*rx_matchfn)(rx_m *m, int32_t pos);

/* The instructions, for a rule too large to write as code. */
enum { RX_CHAR, RX_SPLIT, RX_JMP, RX_MATCH, RX_SAVE, RX_CAP, RX_MOVED, RX_LOOK, RX_CUT, RX_SAME, RX_AT };

/* A text that a match has to come to: that of a group with pre before it and
   post after it. from, where it is not 0, is the register with the start of
   the group, which has not ended yet: then the text is what it has taken so
   far. stop holds the characters below 128 that a match cannot take before it
   comes to the text. */
typedef struct rx_need {
	int32_t group;
	const int32_t *pre;
	int32_t npre;
	const int32_t *post;
	int32_t npost;
	int32_t from;
	uint64_t stop[2];
} rx_need;

/* What the outcome of a split depends on but its position: the text of the
   groups of, and that need still comes, where that is not NULL. */
typedef struct rx_dep {
	const int32_t *of;
	int32_t nof;
	const rx_need *need;
} rx_dep;

/* memo: the split may be noted; all: it takes all that its loop takes; yes: a
   split or a match in the body of a look of which only counts whether it
   matches. */
typedef struct rx_inst {
	uint8_t op, back, not_, fold, memo, all, yes;
	int32_t x, y;
	const rx_set *set;
	const rx_dep *dep;
} rx_inst;

int rx_prog_match(const rx_inst *code, int32_t n, rx_m *m, int32_t pos);

/* A list of words, each a sequence of sets of characters, as a trie: node
   n's edges are eset[off[n]..off[n+1]), indexes into sets, with the nodes
   they lead to in eto, and term[n] is the first word that ends at node n,
   or -1. Node 0 is the root. */
typedef struct rx_words {
	const int32_t *off, *eset, *eto, *term;
	const rx_set *const *sets;
} rx_words;

/* rx_words_ends gives the number of words of w that match at pos and
   leaves their ends in m->ends, in the order of the words, as a run of
   the instructions tries them. */
int32_t rx_words_ends(rx_m *m, const rx_words *w, int32_t pos);

/* Places for rx_at. */
enum { RX_LINE_START, RX_LINE_END, RX_TEXT_START, RX_TEXT_END, RX_LAST_LINE_END, RX_RULE_START, RX_WORD_EDGE, RX_NO_WORD_EDGE };

enum { RX_TOKEN, RX_BYGROUPS, RX_USING, RX_USINGSELF, RX_USINGBYGROUP };

/* A change of the stack of states: drop pop states, or push state, or the
   state the rule is in again when state is -1. A move from a pop element,
   check, is trouble on an empty stack. */
typedef struct rx_move {
	int32_t state, pop;
	uint8_t check;
} rx_move;

/* What a match gives its groups. */
typedef struct rx_emitter {
	uint8_t kind;
	int32_t type;
	const char *name; /* the lexer of using */
	int32_t state;    /* the state of usingself */
	const struct rx_emitter *const *kids;
	int32_t nkids;
	int32_t lexer, code; /* usingbygroup's groups */
	const int32_t *remap; /* pairs of token types, from and to */
	int32_t nremap;
} rx_emitter;

struct rx_run;
struct rx_lexer;
struct rx_toks;

/* A rule's tokens of a bygroups match, from its registers, as reglex
   writes them as code: buf and base give the text the registers count
   in. */
typedef void (*rx_tokensfn)(struct rx_run *r, const struct rx_lexer *l, const rx_emitter *e, const int32_t *regs, int32_t buf, int32_t base, struct rx_toks *out);

/* How a rule gives its tokens: none, eg a token of Ignore; one token of
   the match; those another lexer gives for the match; or as its emitter
   says. */
enum { RX_EMIT_NONE, RX_EMIT_TOKEN, RX_EMIT_WHOLE, RX_EMIT_OTHER };

typedef struct rx_rule {
	rx_matchfn match;
	int32_t regs, groups;
	const rx_move *moves;
	int32_t nmoves;
	const rx_emitter *emit;
	uint8_t emits; /* one of RX_EMIT_ */
	rx_tokensfn tokens; /* NULL, or the tokens of a bygroups match as code */
} rx_rule;

/* A run of a rule that matches one character of one, moves no state and
   gives at most one token: the loop takes the next characters in the same
   round while they are in ascii, or past ASCII when other holds and one
   has them, since no earlier rule of the state can start with them. */
typedef struct rx_onerun {
	rx_span ascii;
	uint8_t other;
	const rx_set *one;
} rx_onerun;

/* RX_LIKELY tells the compiler that x mostly holds. */
#ifdef __GNUC__
#define RX_LIKELY(x) __builtin_expect(!!(x), 1)
#else
#define RX_LIKELY(x) (x)
#endif

/* An automaton that names the first rule of a state that may match at a
   position, as package rt's DFA does. A character's class is ascii[c],
   or rclass[i] for the pair of ranges[2i], ranges[2i+1] that holds it, or
   other; end is the class of the end of the text. start gives the state
   to begin in by the class of the character before the position, and its
   last for none. win is the rule a state settles on, -1 for none, or -2
   while it reads on. named, when not NULL, is the rule rx_dfa_run gives,
   and then rx_dfa_run_end follows a rule's whole match. loop[s], when not
   -1, is the index in loops of the ASCII characters after which s stays s.
   flags holds rt's Accept, Exact and Past for each state, RX_NOTES,
   RX_SETTLED where win is not -2, RX_LOOPS where loop is not -1, RX_NAMED
   where rx_dfa_run stops and RX_GIVES where give has the tokens of the rule
   in win.

   The states after a state come in one of two forms. In tables row s is the
   template that starts at dense[tmpl[s]], a state for each class. Where the
   template holds RX_LISTED, the row has the class among
   keys[off[s]..off[s+1]) and its state in next. In rows, which take about
   twice the room and one load less a step, each state that reads on has
   nclasses cells, then itself and its loop. A cell has the flags of the state it leads
   to in the low byte, and above them where that state's row starts or, when
   it is settled, the state. rowed then has a cell for each of start. */
enum { RX_ACCEPT = 1, RX_EXACT = 2, RX_PAST = 4, RX_NOTES = 8, RX_SETTLED = 16, RX_LOOPS = 32, RX_NAMED = 64, RX_GIVES = 128 };
#define RX_LISTED 0xffff

struct rx_dfa;

/* What an automaton gives at pos: a rule or -1, and where the rule's match
   ends, or -1 when the automaton does not follow it. what holds the rule
   in its low half and the end in its high half: gcc builds a struct of
   three int32_t in memory to return it, which costs a stall. */
typedef struct rx_hit {
	uint64_t what;
	int64_t pos;
} rx_hit;

static inline rx_hit rx_hit_of(int32_t rule, int64_t end, int64_t pos) {
	rx_hit h = {(uint64_t)(uint32_t)end << 32 | (uint32_t)rule, pos};
	return h;
}

/* Where an automaton written as code puts the tokens it can give itself:
   the list, the buffer t lies in at base, the position a run of matches ends
   at, and the one it takes no more matches from. r and l are what the state's
   rules call other lexers with. m counts what the automaton of the state,
   of nstates, reads in vain. */
typedef struct rx_sink {
	struct rx_toks *out;
	int32_t buf, base, end, more;
	struct rx_run *r;
	const struct rx_lexer *l;
	rx_m *m;
	int32_t state;
} rx_sink;

/* rx_waste notes that an automaton read n characters past what it matched.
   When its state is to go without it for that, g takes no more matches. */
void rx_waste(const rx_sink *g, int64_t n);

static inline void rx_far(const rx_sink *g, int64_t at, int64_t end, int64_t pos) {
	if (pos - at > RX_FAR_AHEAD && pos - end > RX_FAR_AHEAD)
		rx_waste(g, pos - (end > at ? end : at));
}

/* An automaton written as code: it gives what rx_dfa_run_end gives, and
   what rx_dfa_run gives when named is NULL. Its positions have 64 bits, so
   that one needs no sign extension to index t. */
typedef rx_hit (*rx_dfafn)(const struct rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g);

/* Where an automaton in tables notes the edges of groups in slots, e, this
   gives the tokens of rule w's match from at to end, where w has any, and
   the match's end. */
#define RX_MAX_SLOTS 128
typedef int32_t (*rx_givefn)(const rx_sink *g, int32_t w, int32_t at, int32_t end, const int32_t *e);

typedef struct rx_dfa {
	uint16_t ascii[128];
	const int32_t *ranges;
	const uint16_t *rclass;
	int32_t nranges; /* int32s in ranges, twice the pairs */
	uint16_t other, end;
	const uint16_t *start;
	int32_t nstart;
	const int16_t *win, *named;
	const uint8_t *flags;
	const uint32_t *off;
	const uint16_t *keys, *next;
	const int32_t *tmpl;
	const uint16_t *dense;
	const int32_t *loop;
	const rx_span *loops;
	rx_dfafn code; /* NULL, or the automaton as code */
	/* The slots of a state with RX_NOTES are at noted[notes[s]]: how many to
	   set to the position on the way in, those, how many to set past the
	   character read last, those. noted begins with how many are -1 at the
	   start, and those. */
	const uint16_t *notes;
	const uint8_t *noted;
	rx_givefn give; /* NULL, or as above */
	/* blocks[c >> 7], for c below 65,536, is how many pairs start before the
	   block of 128 characters that holds c. NULL where there are few. */
	const uint16_t *blocks;
	const uint32_t *rows, *rowed; /* NULL in tables */
	int32_t nclasses;
} rx_dfa;

/* rx_dfa_wide gives the class of character c past ASCII. */
uint16_t rx_dfa_wide(const rx_dfa *d, int32_t c);

/* rx_dfa_class gives the class of character c. */
static inline uint16_t rx_dfa_class(const rx_dfa *d, int32_t c) {
	return RX_LIKELY((uint32_t)c < 128) ? d->ascii[c] : rx_dfa_wide(d, c);
}

/* rx_dfa_run gives the first rule that may match in t at pos, or -1. */
int32_t rx_dfa_run(const rx_dfa *d, const int32_t *t, int32_t n, int32_t pos);

/* rx_dfa_run_end gives the rule win settles on from pos, as rx_dfa_run
   does, and the end of its match when the automaton follows it. */
rx_hit rx_dfa_run_end(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g);

/* rx_dfa_run_groups is rx_dfa_run_end for an automaton with give. */
rx_hit rx_dfa_run_groups(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g);

/* What a match of a rule does where that is simple: a token of type when
   token is set, those of the lexer its emitter calls when whole is, and a
   move of the stack by one state at most. RX_STEP_OTHER
   is anything else, which the loop does the long way. When run is set the
   match may go on over the next characters, as the state's runs say. */
enum { RX_STEP_STAY, RX_STEP_PUSH, RX_STEP_POP, RX_STEP_OTHER };

typedef struct rx_step {
	uint8_t kind, token, run, whole;
	int32_t type;
	int32_t state; /* the state RX_STEP_PUSH pushes */
} rx_step;

/* A state; nrules is -1 for a state a move names that the file lacks.
   lists[at[c]] is the number of rules that can match before character c,
   then their indexes in order; at[128] is for a character past ASCII.
   runs, when not NULL, holds a rule's run or NULL, by rule. steps, when
   not NULL, holds each rule's step, by rule; the automaton then follows
   whole matches, and follow is its code, or else rx_dfa_run_end or
   rx_dfa_run_groups. */
typedef struct rx_state {
	const char *name;
	const rx_rule *const *rules;
	int32_t nrules;
	const int32_t *lists;
	const uint32_t *at;
	const rx_onerun *const *runs;
	const rx_dfa *dfa;
	const rx_step *steps;
	rx_dfafn follow;
} rx_state;

typedef struct rx_lexer {
	const char *name;
	const char *delegate; /* the lexer that lexes this one's Other tokens */
	uint8_t ensure_nl;
	const rx_state *states;
	int32_t nstates, root;
} rx_lexer;

/* A token: a type and the text from start to end of buffer buf. Buffer 0
   is the text rx_tokens was given. */
typedef struct rx_token {
	int32_t type, buf, start, end;
} rx_token;

/* With RX_ORIGIN defined for every file, from[i] is where in buffer 0
   character i of a buffer the lexers made lies, or -1 for a newline they
   added. It is NULL in buffer 0 and in a host's. */
typedef struct rx_buf {
	int32_t *text;
#ifdef RX_ORIGIN
	int32_t *from;
#endif
	int32_t n;
	uint8_t owned;
} rx_buf;

typedef struct rx_toks {
	rx_token *t;
	int32_t n, cap;
} rx_toks;

/* A match that ran out of steps, in the text from start to end of buf. */
typedef struct rx_slow {
	const rx_lexer *lexer;
	int32_t state, rule, pos, buf, start, end;
} rx_slow;

struct rx_run;

/* A resolver gives the lexer a call names: a lexer here, or a lexer of
   the host as a number of its own. It returns 0 when there is none. The name
   is UTF-8, with a NUL in it as the bytes C0 80. */
typedef int (*rx_resolver)(const char *name, void *ctx, const rx_lexer **lexer, int32_t *host);

/* A host lexer lexes text and gives its tokens with rx_add_values. It
   returns 0, or not 0 for trouble. */
typedef int (*rx_hostlex)(int32_t host, const int32_t *text, int32_t n, int nested, struct rx_run *r, rx_toks *out, void *ctx);

/* What the lexers of one text share, and what they give. */
typedef struct rx_run {
	int64_t limit; /* steps a match may take, when 0 as RX_MAX_STEPS says */
	rx_resolver resolve; /* rx_find_lexer when NULL */
	rx_hostlex hostlex;
	void *ctx;
	rx_buf *bufs;
	int32_t nbufs, capbufs;
	rx_slow *slow;
	int32_t nslow, capslow;
	const char *trouble; /* where chroma panics, eg "no such lexer", or a bound of the C */
	rx_toks out;
	int32_t maxdepth; /* calls inside each other, RX_MAX_DEPTH when 0 */
	int32_t depth;
	/* The runtime's own: what the loop at each depth works in, kept for the
	   next call at that depth, and the lexers the using emitters call. */
	struct rx_frame **frames;
	int32_t nframes, capframes;
	struct rx_called *called;
	int32_t slots[RX_MAX_SLOTS]; /* of the match an automaton follows */
} rx_run;

/* rx_tokens lexes text from the root state, through the delegate when the
   lexer names one, into r->out. It returns 0, or -1 with r->trouble set,
   eg on a text longer than RX_MAX_TEXT or calls deeper than r->maxdepth.
   r keeps a pointer to text until rx_run_free, which readies r for
   another text. text may be NULL when n is 0. A number that is no code
   point is safe. */
int rx_tokens(rx_run *r, const rx_lexer *l, const int32_t *text, int32_t n, int nested);
/* rx_tokens_utf8 is rx_tokens for size bytes of UTF-8. Each byte of bad
   UTF-8 counts as U+FFFD, and \r\n and \r as \n, which rx_tokens leaves
   as they are. r keeps the text decoded, so text may go. Tokens still
   count code points. */
int rx_tokens_utf8(rx_run *r, const rx_lexer *l, const char *text, size_t size);

/* rx_html gives the tokens of r as HTML in UTF-8, the same as chroma's
   formatter gives with classes. With lines it is a pre element with the
   class chroma, which holds an element for each line, else the tokens
   alone. The string ends in a NUL, its length goes to *size unless size is
   NULL, and the caller frees it. */
char *rx_html(const rx_run *r, int lines, size_t *size);

void rx_run_free(rx_run *r);

/* rx_tok adds a token of type for the text from start to end of buf, and
   rx_emit_group gives the tokens of e for that text, as one group of a
   bygroups match. */
void rx_tok(rx_toks *out, int32_t type, int32_t buf, int32_t start, int32_t end);

/* rx_put adds a token of type for g's text from start to end. */
RX_INLINED void rx_put(const rx_sink *g, int32_t type, int32_t start, int32_t end) {
	rx_toks *v = g->out;
	if (v->n == v->cap) {
		rx_tok(v, type, g->buf, g->base + start, g->base + end);
		return;
	}
	rx_token *k = &v->t[v->n++];
	k->type = type, k->buf = g->buf, k->start = g->base + start, k->end = g->base + end;
}

/* rx_extend makes the last token end at end. */
static inline void rx_extend(const rx_sink *g, int32_t end) {
	g->out->t[g->out->n - 1].end = g->base + end;
}
void rx_emit_group(rx_run *r, const rx_lexer *l, const rx_emitter *e, int32_t buf, int32_t start, int32_t end, rx_toks *out);

/* rx_call adds the tokens that e, an emitter of one group, gives for g's
   text from start to end. */
static inline void rx_call(const rx_sink *g, const rx_emitter *e, int32_t start, int32_t end) {
	rx_emit_group(g->r, g->l, e, g->buf, g->base + start, g->base + end, g->out);
}

/* rx_add_values gives a host lexer's tokens: their types and lengths, and
   their texts one after the other. */
void rx_add_values(rx_run *r, rx_toks *out, int32_t ntok, const int32_t *types, const int32_t *lens, const int32_t *text);

/* rx_match runs one rule at pos on a text of its own, and writes its
   groups' registers to regs. It returns 1 on a match, and sets *slow when
   the match ran out of steps. */
int rx_match(const rx_rule *ru, const int32_t *text, int32_t n, int32_t pos, int64_t limit, int32_t *regs, int *slow);

/* The version of reglex that wrote these files, eg "v0.3.0". */
extern const char rx_version[];

/* The lexers reglex wrote, by name. */
extern const rx_lexer *const rx_lexers[];
extern const int32_t rx_nlexers;

/* A name or alias a lexer goes by; rx_names is sorted by name. */
typedef struct rx_name {
	const char *name;
	const rx_lexer *lexer;
} rx_name;
extern const rx_name rx_names[];
extern const int32_t rx_nnames;

/* rx_find_lexer gives the lexer of a name or alias, as it is or else in
   lower case, or NULL. */
const rx_lexer *rx_find_lexer(const char *name);

/* Patterns of file names, the best first; the last entry is empty. */
extern const rx_name rx_globs[];
extern const int32_t rx_nglobs;

/* rx_match_filename gives the lexer for a file by its name, in UTF-8, or
   NULL. It takes the name after the last /, tries it as it is and without a
   suffix of a backup such as .orig, and reads no file. */
const rx_lexer *rx_match_filename(const char *filename);

/* Tables reglex writes from Go's: token types and their classes, \w and case folds. */
extern const int32_t rx_type_error, rx_type_other, rx_type_ignore;
extern const struct rx_class {
	int32_t type;
	const char *name;
} rx_classes[]; /* the CSS class of each token type that has its own, by type */
extern const int32_t rx_nclasses;
extern const int32_t rx_word_ranges[];
extern const int32_t rx_nword_ranges;
extern const int32_t rx_folds[]; /* triples: first, last, delta */
extern const int32_t rx_nfolds;

/* The helpers generated matchers call. */

void rx_grow_stack(rx_m *m);
void rx_grow_trail(rx_m *m);

/* rx_been tells what came of it when the rule was at the split at pc at pos
   before with the same dep, and notes it: 0 where that is not known, RX_FAILS
   where no way on leads to a match, and RX_HOLDS where one does, for a split
   of the body of a look. n is the number of the rule's instructions. */
enum { RX_FAILS = 1, RX_HOLDS };
int rx_been(rx_m *m, int32_t pc, int32_t pos, int32_t n, const rx_dep *dep);
void rx_forget(rx_m *m, int32_t mark);
void rx_keep_slow(rx_m *m, int32_t mark);
void rx_hold_slow(rx_m *m, int32_t mark);

/* rx_taken gives where the loop at pc has to go on from pos, and sets stop to
   where it may stop: at the end of a run that rx_take has noted where pos is
   in it, and else at its start, or where the text ends. rx_take gives where
   the loop ends that took all between from and to, which is the end of the
   noted run where it stopped at one, and notes a long run. */
int32_t rx_take(rx_m *m, int32_t pc, int32_t from, int32_t to);
int32_t rx_taken(rx_m *m, int32_t pc, int32_t pos, int32_t *stop);
int32_t rx_same(rx_m *m, int32_t n, int back, int fold, int32_t pos);
int rx_in_ranges(int32_t r, const int32_t *ranges, int32_t n);
int rx_is_word_wide(int32_t r);
int32_t rx_fold(int32_t r);

static inline int rx_has(const rx_set *s, int32_t r) {
	if ((uint32_t)r < 128)
		return (s->ascii[r >> 6] >> (r & 63)) & 1;
	return r >= 0 && rx_in_ranges(r, s->ranges, s->nranges);
}

/* rx_is_word_char is regexp2's test for \w and \b. */
static inline int rx_is_word_char(int32_t r) {
	static const uint64_t ascii[2] = {0x03ff000000000000, 0x07fffffe87fffffe};
	return (uint32_t)r < 128 ? (int)((ascii[r >> 6] >> (r & 63)) & 1) : rx_is_word_wide(r);
}

static inline int rx_tick(rx_m *m) {
	m->steps++;
	if (m->steps > m->limit)
		m->slow = 1;
	return m->slow;
}

/* rx_late counts a step and reports whether the match has taken so many that
   it notes its splits or runs out, which rx_spent then tells. */
static inline int rx_late(rx_m *m) { return ++m->steps > m->after; }

static inline int rx_spent(rx_m *m) {
	if (m->steps > m->limit)
		m->slow = 1;
	return m->slow;
}

static inline int32_t rx_next(rx_m *m, int32_t pos) { return pos < m->n ? m->text[pos] : -1; }

static inline void rx_push(rx_m *m, int32_t pc, int32_t pos) {
	if (m->nstack == m->capstack)
		rx_grow_stack(m);
	rx_branch *b = &m->stack[m->nstack++];
	b->pc = pc, b->pos = pos, b->trail = m->ntrail, b->noted = m->nnoted;
}

static inline int32_t rx_mark(rx_m *m) { return m->ntrail; }

static inline void rx_undo(rx_m *m, int32_t to) {
	for (int32_t i = m->ntrail - 1; i >= to; i--)
		m->regs[m->trail[i].reg] = m->trail[i].old;
	m->ntrail = to;
}

/* Each of these takes the splits noted since mark out of the list. rx_keep
   says that no way on from them leads to a match, which holds for the rest of
   the text, rx_hold that each led the body of a look to one, and rx_leave
   forgets that the rule was there. */
static inline void rx_keep(rx_m *m, int32_t mark) {
	if (m->nnoted != mark)
		rx_keep_slow(m, mark);
}

static inline void rx_hold(rx_m *m, int32_t mark) {
	if (m->nnoted != mark)
		rx_hold_slow(m, mark);
}

static inline void rx_leave(rx_m *m, int32_t mark) {
	if (m->nnoted != mark)
		rx_forget(m, mark);
}

static inline rx_branch rx_pop(rx_m *m) {
	rx_branch b = m->stack[--m->nstack];
	rx_undo(m, b.trail);
	rx_keep(m, b.noted);
	return b;
}

static inline void rx_set_reg(rx_m *m, int32_t reg, int32_t v) {
	if (m->ntrail == m->captrail)
		rx_grow_trail(m);
	rx_change *c = &m->trail[m->ntrail++];
	c->reg = reg, c->old = m->regs[reg];
	m->regs[reg] = v;
}

static inline void rx_group(rx_m *m, int32_t n, int32_t from, int32_t pos) {
	int32_t f = m->regs[from];
	rx_set_reg(m, 2 * n, f < pos ? f : pos);
	rx_set_reg(m, 2 * n + 1, f > pos ? f : pos);
}

static inline int32_t rx_enter(rx_m *m) { return m->nnoted; }

static inline int rx_at(rx_m *m, int where, int32_t pos) {
	const int32_t *t = m->text;
	int32_t n = m->n;
	switch (where) {
	case RX_LINE_START:
		return pos == 0 || t[pos - 1] == '\n';
	case RX_LINE_END:
		return pos == n || t[pos] == '\n';
	case RX_TEXT_START:
		return pos == 0;
	case RX_TEXT_END:
		return pos == n;
	case RX_LAST_LINE_END:
		return pos == n || (pos == n - 1 && t[pos] == '\n');
	case RX_RULE_START:
		return pos == m->start;
	}
	int edge = (pos > 0 && rx_is_word_char(t[pos - 1])) != (pos < n && rx_is_word_char(t[pos]));
	return edge == (where == RX_WORD_EDGE);
}

#endif
