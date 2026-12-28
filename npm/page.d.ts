/**
 * Colours the blocks <pre><code class="language-NAME"> in root, by default the
 * whole page, and loads the lexers they need. Importing this module does it
 * once for the page. A block that is coloured already is left as it is.
 */
export function highlight(root?: Document | DocumentFragment | Element): Promise<void>;
