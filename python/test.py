"""Tests an installed reglex: python3 python/test.py"""

import concurrent.futures
import contextlib
import errno
import io
import pathlib
import subprocess
import sys
import tempfile
import unittest

import reglex
import reglex.__main__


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

    def command(self, *arguments, stdin=b""):
        """Give the exit code of the command, and its stdout and stderr."""
        # python -m looks in the current directory first, which may have the source.
        here = pathlib.Path(__file__).parent
        p = subprocess.run([sys.executable, "-m", "reglex", *arguments], input=stdin, capture_output=True, cwd=here)
        return p.returncode, p.stdout.decode("utf-8"), p.stderr.decode("utf-8", "replace").replace("\r\n", "\n")

    def test_command(self):
        with tempfile.TemporaryDirectory() as tmp:
            file = pathlib.Path(tmp, "a&b.py")
            file.write_bytes("x = 'é<'\n".encode())
            code, page, trouble = self.command(str(file))
            self.assertEqual((code, trouble), (0, ""))
            pre = reglex.html("x = 'é<'\n", "python")
            self.assertTrue(page.startswith("<!doctype html>\n"))
            for part in ('<meta charset="utf-8">', "<title>a&amp;b.py</title>", reglex.css("github"), pre):
                self.assertIn(part, page)
            self.assertIn(reglex.css("dracula"), self.command("--theme=dracula", str(file))[1])
            self.assertEqual(self.command("--fragment", str(file)), (0, pre, ""))
            self.assertEqual(self.command("--language=json", "--fragment", str(file))[1], reglex.html("x = 'é<'\n", "json"))
        self.assertEqual(self.command("--fragment", "--language", "PY", stdin=b"x\n"), (0, reglex.html("x\n", "python"), ""))
        self.assertIn("<title>py</title>", self.command("--language=py", stdin=b"x\n")[1])

    def test_command_help(self):
        self.assertEqual(self.command("-h"), (0, reglex.__main__.__doc__, ""))
        code, version, _ = self.command("--version")
        self.assertEqual(code, 0)
        self.assertRegex(version, r"^url=https://github\.com/unixfile/reglex\nrev=.*\nversion=.*\n")

    def test_command_errors(self):
        for arguments, want, says in (
            (["--colour", "a.py"], errno.EINVAL, "option --colour not recognized"),
            ([], errno.EINVAL, "give a FILE, or --language for stdin"),
            (["a.py", "b.py"], errno.EINVAL, "give one FILE"),
            (["--fragment", "--theme=dracula", "a.py"], errno.EINVAL, "--theme does nothing with --fragment"),
            (["a.nosuch"], errno.ENOENT, "no language for 'a.nosuch'; name one with --language"),
            (["--language=nosuch", "a.py"], errno.ENOENT, "no language for 'nosuch'\n"),
            (["--theme=nosuch", "a.py"], errno.ENOENT, "no theme 'nosuch'\n"),
            (["nosuch/a.py"], errno.ENOENT, "nosuch/a.py: "),
        ):
            trouble = io.StringIO()
            with contextlib.redirect_stderr(trouble):
                code = reglex.__main__.main(arguments)
            self.assertEqual(code, want, arguments)
            self.assertIn(f"E{want}: {says}", trouble.getvalue())
            self.assertEqual("Usage:" in trouble.getvalue(), want == errno.EINVAL)


if __name__ == "__main__":
    unittest.main()
