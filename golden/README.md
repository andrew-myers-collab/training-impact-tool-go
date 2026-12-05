# Golden files

The original Python tool `training-impact-tool` made every file in `expected/`. Nothing here is typed by hand.

| Case | Inputs | What it covers |
|---|---|---|
| `clean` | small set with no defects | check and gaps with exit 0, impact for each change type, roster CSV |
| `planted` | the sample files of the original (`samples/`) | one planted case of each check, all three formats, demo, usage errors (exit 2) |
| `edge` | hand-made defects | BOM, quoted and multi-line fields, blank lines, extra and missing fields, Z < AA, 9 < 10, 010 = 10, letter against digit, non-ASCII name, duplicate register row, `--train-by-days 0` |

`runs.json` lists each run: its name, its arguments, and the exit code of the original. `<name>.out` is the
standard output of the original. `<name>.roster.csv` is the `--roster-out` file; `{roster}` in the arguments
is the place of that file path.

How the files were made: for each run, the original ran as `python -m trainimpact <args>` (Python 3.14),
with the case folder as the working folder, so that it read the four CSV files of the case by their default names.
The Go tests give the same arguments, after the four file options of the case folder.

For runs with exit code 2, the tests compare only the exit code, the empty standard output, and the
`error: ` prefix on standard error. The error text after the prefix is not the same in the two tools.

All data is synthetic.
