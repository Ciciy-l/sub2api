from pathlib import Path
import sys, json, collections
from decimal import Decimal

c = sys.argv[1]


def tab(ext):
    return [l.rstrip("\n").split("|") for l in open(c + "." + ext)]


def read(f):
    return [json.loads(l) for l in open(f)]


up = collections.defaultdict(list)
for x in read("upstream.log"):
    if x["tag"].startswith("MX" + c + "x"):
        up[x["tag"]].append(x)
reqs = read(c + ".requests")
UL = tab("usage")
ML = tab("metrics")
u = {x[1]: x for x in UL}
m = {x[0]: x for x in ML}
cases = {r["tag"]: r for r in json.load(open("cases.json")) if r["combo"] == c}
bill = tab("bill")[0]
errors = []
out = []
charges = Decimal(0)
expectedrows = 0
assert len(reqs) == len(cases) == len(
    {x["rid"] for x in reqs}
) and cases.keys() == up.keys() == {r["tag"] for r in reqs}, (
    len(reqs),
    len(cases),
    len(up),
)
assert len(u) == len(UL) and len(m) == len(ML) and len(set(r[0] for r in UL)) == len(UL)
for r in reqs:
    tag = r["tag"]
    t = cases[tag]
    case = t["case"]
    a = up[tag]
    observed = "".join(x["code"] for x in a)
    row = u.get(r["rid"])
    met = m.get(row[0]) if row else None
    succ = case[-1] != "X"
    expectedrows += int(succ)
    g = int(tag.split("x")[1])
    amount = Decimal(row[5]) if row else Decimal(0)
    charges += amount
    try:
        assert [z["num"] for z in a] == list(range(1, len(a) + 1))
        assert a and all(z["bytes"] > 0 for z in a)
        if not succ:
            assert (
                observed.startswith(case[:-1])
                and all(x["status"] == 503 for x in a)
                and r["status"] >= 400
                and not row
            ), (observed, r["status"], row)
        else:
            assert observed == case and r["status"] == 200 and r["useful"], (
                observed,
                r["status"],
                r["error"],
            )
            assert a[-1]["status"] == 200 and all(z["status"] >= 400 for z in a[:-1])
            assert (
                row and int(row[4]) == t["accounts"][-1][0] and int(row[6]) == g - 1
            ), (row, t)
            assert (
                row[2]
                == "/v1/"
                + dict(cc="chat/completions", resp="responses", msg="messages")[
                    t["route"]
                ]
                and row[3]
                == dict(A="/v1/messages", G="/v1beta/models", O="/v1/responses")[
                    case[-1]
                ]
            ), row
            assert (
                row[7] == "gpt-4o"
                and row[8]
                == dict(O="gpt-4o", A="claude-sonnet-4-20250514", G="gemini-2.5-flash")[
                    case[-1]
                ]
                and (row[9] == "t") == bool(t["stream"])
            ), row
            assert amount == Decimal("0.000350" if case[-1] == "O" else "0.000035"), row
            if c != "000":
                expected = [
                    str(val) if b == "1" else ""
                    for b, val in zip(c, [r["n"], len(a), a[-1]["bytes"]])
                ]
                assert (
                    met
                    and len(met) == 6
                    and met[1] == "1"
                    and [met[2], met[4], met[5]] == expected
                ), (met, expected)
        out.append(
            dict(
                tag=tag,
                case=case,
                route=t["route"],
                stream=t["stream"],
                lap=t["lap"],
                status=r["status"],
                actual=observed,
                states=[x["status"] for x in a],
                lengths=[x["bytes"] for x in a],
                n=r["n"],
                stored_n=met[2] if met else "",
                stored_count=met[4] if met else "",
                stored_final=met[5] if met else "",
                fee=str(amount),
                usage=row[0] if row else "",
                account=row[4] if row else "",
                ms=r["ms"],
            )
        )
    except Exception as e:
        errors.append((tag, r["route"], str(e)[:220]))
print(
    "CHECK",
    c,
    "requests",
    len(reqs),
    "dispatches",
    sum(map(len, up.values())),
    "main",
    len(u),
    "measurements",
    len(m),
    "errors",
    len(errors),
    "billed",
    charges,
    "balance_change",
    bill[3],
    flush=True,
)
if errors:
    print(errors[:4])
    sys.exit(2)
assert (
    len(u) == expectedrows
    and len(m) == (expectedrows if c != "000" else 0)
    and charges == Decimal(bill[2] or "0") == Decimal(bill[3])
)
Path(c + ".verified").write_text(json.dumps(out, indent=1))
if c != "111" and Path("111.verified").exists():

    def values(rows):
        return sorted(
            (x["case"], x["route"], x["stream"], x["lap"], x["fee"], bool(x["usage"]))
            for x in rows
        )

    assert values(out) == values(json.loads(Path("111.verified").read_text()))
