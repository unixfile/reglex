/** A token: chroma's TokenType number, and the token's text. */
export type Token = [type: number, value: string];

/** The lexer of one language. */
export interface Lexer {
	/** chroma's name of the language, eg "JavaScript". */
	readonly name: string;
	readonly aliases: readonly string[];
	/**
	 * Three numbers for each token: its type, and where it starts and ends in
	 * text, in UTF-16 units.
	 */
	spans(text: string): Int32Array;
	/** chroma's tokens of text, with \n as the line ends. */
	tokens(text: string): Token[];
}

/** The lexer of a name or an alias among the modules loaded, or null. */
export function find(name: string): Lexer | null;

/** The lexer for a file by its name among the modules loaded, or null. */
export function matchFilename(filename: string): Lexer | null;

/** What a resolver gives: a lexer, or a function that gives a text's tokens. */
export type Resolved = Lexer | ((text: string, nested: boolean) => readonly Token[]) | null;

/**
 * Sets the function that finds the lexers that others call by name, in place
 * of find. null brings find back.
 */
export function setResolver(resolver: ((name: string) => Resolved) | null): void;

/** The name of each token type, eg "KeywordType". */
export const NAMES: Readonly<Record<number, string>>;

/** The CSS class that chroma's HTML gives a token type, eg "kt". */
export const CLASSES: Readonly<Record<number, string>>;

/** The version of reglex, eg "v0.3.0". */
export const VERSION: string;
