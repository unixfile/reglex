/** The lexer of one language. */
export interface Lexer {
	/** chroma's name of the language, eg "JavaScript". */
	readonly name: string;
	/** The other names that find takes for it. */
	readonly aliases: readonly string[];
	/**
	 * Three numbers for each token: its type, and where it starts and ends in
	 * text, in UTF-16 units. It loads this lexer and those that text calls,
	 * unless they are loaded.
	 */
	spans(text: string): Promise<Int32Array>;
	/** Loads the lexer ahead of its first text. */
	load(): Promise<void>;
}

/** The lexer of a name or an alias, or null. It loads nothing. */
export function find(name: string): Lexer | null;

/** The names of the languages. */
export function languages(): string[];

/** The name of each token type, eg "KeywordType". */
export const NAMES: Readonly<Record<number, string>>;

/** The CSS class that chroma's HTML gives a token type, eg "kt". */
export const CLASSES: Readonly<Record<number, string>>;

/** The version of reglex, eg "v0.3.0". */
export const VERSION: string;
