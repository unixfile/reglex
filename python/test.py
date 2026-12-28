"""Tests an installed reglex: python3 python/test.py"""

import concurrent.futures
import pathlib
import unittest

import reglex


class Test(unittest.TestCase):
    def test_html(self):
        want = '<span class="n">x</span> <span class="o">=</span> <span class="s1">&#39;é&lt;&#39;</span>\n'
        self.assertEqual(reglex.html("x = 'é<'\n", "python", pre=False), want)
        self.assertEqual(reglex.html("x = 'é<'\n".encode(), "PY", pre=False), want)
        self.assertTrue(reglex.html("x\n", "python").startswith('<pre class="chroma"><code><span class="line">'))

    def test_filename(self):
        for name in ("a/setup.py", pathlib.Path("a") / "setup.py"):
            self.assertEqual(reglex.html("x\n", filename=name), reglex.html("x\n", "python"))

    def test_odd_texts(self):
        self.assertEqual(reglex.html("", "json", pre=False), "")
        self.assertIn("\ufffd", reglex.html(b'"\xff"', "json"))
        self.assertIn("\ufffd", reglex.html('"\ud800"', "json"))
        self.assertIn("\0", reglex.html('"a\0b"', "json"))
        self.assertIn("\U0001f600", reglex.html('"\ud83d\ude00"', "json"))

    def test_errors(self):
        for bad in ("nosuch", "", "py\0", "\ud800"):
            with self.assertRaises(LookupError):
                reglex.html("x", bad)
        with self.assertRaises(LookupError):
            reglex.html("x", filename="a.nosuch")
        with self.assertRaises(LookupError):
            reglex.css("../github")
        with self.assertRaises(TypeError):
            reglex.html("x")

    def test_lists(self):
        names = reglex.languages()
        self.assertEqual(len(names), len(set(names)))
        self.assertIn("Python", names)
        for name in names:
            reglex.html("a 'b' <c> 1\n", name)
        self.assertIn("github", reglex.themes())
        for theme in reglex.themes():
            self.assertIn(".chroma", reglex.css(theme))

    def test_threads(self):
        text = pathlib.Path(__file__).read_text("utf-8")
        want = reglex.html(text, "python")
        with concurrent.futures.ThreadPoolExecutor(8) as pool:
            for got in pool.map(lambda _: reglex.html(text, "python"), range(400)):
                self.assertEqual(got, want)


if __name__ == "__main__":
    unittest.main()
