// main STYLESHEET JSON: print the JSON as an HTML page.
use std::ffi::{c_char, c_void, CString};
use std::{env, fs, slice};

#[link(name = "highlight", kind = "static")]
unsafe extern "C" {
    fn highlight(language: *const c_char, text: *const u8, size: usize, n: *mut usize) -> *mut u8;
    fn free(p: *mut c_void);
}

fn html(language: &str, text: &str) -> Option<String> {
    let language = CString::new(language).ok()?;
    let mut n = 0;
    unsafe {
        let p = highlight(language.as_ptr(), text.as_ptr(), text.len(), &mut n);
        if p.is_null() {
            return None;
        }
        let html = String::from_utf8_lossy(slice::from_raw_parts(p, n)).into_owned();
        free(p.cast());
        Some(html)
    }
}

fn main() {
    let args: Vec<String> = env::args().collect();
    let css = fs::read_to_string(&args[1]).expect("the style sheet");
    let text = fs::read_to_string(&args[2]).expect("the JSON");
    let html = html("json", &text).expect("a lexer for JSON");
    println!("<!doctype html>\n<style>\n{css}</style>\n{html}");
}
