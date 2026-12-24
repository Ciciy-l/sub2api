import json, os, itertools
from pathlib import Path

# All pairs and triples, same-account retry then switch, pool exhaustion.
cases = "OA AO OG GO AG GA OAG OGA AOG AGO GOA GAO OOA AAG GGO OAGX".split()
laps = 1
routes = ["cc", "resp", "msg"]
streams = [0, 1]
masks = os.environ["MASKS"].split()
platforms = {
    "O": ("openai", "gpt-4o"),
    "A": ("anthropic", "claude-sonnet-4-20250514"),
    "G": ("gemini", "gemini-2.5-flash"),
}
print(
    "INSERT INTO users(id,email,password_hash,role,balance,concurrency) VALUES(1,'fixture@example.invalid','!','user',15000,128);"
)
print("UPDATE users SET balance=15000,concurrency=128 WHERE id=1;")
g = 1
aid = 0
rows = []
acc = []
ag = []
groups = []
keys = []
for mask, case, route, stream, lap in itertools.product(
    masks, cases, routes, streams, range(laps)
):
    g += 1
    tag = "MX" + mask + "x" + str(g) + "x" + case
    name = "pool" + str(g)
    groups.append((g, name, "composite", True))
    keys.append((1, "key-" + name, name, g))
    expected = []
    for i, code in enumerate(dict.fromkeys(case.rstrip("X"))):
        aid += 1
        platform, model = platforms[code]
        priority = i * 100 + 1
        creds = {
            "api_key": "fixture",
            "model_mapping": {"gpt-4o": model},
            "base_url": "http://mock:9000",
            "pool_mode": True,
            "pool_mode_retry_status_codes": [502],
            "pool_mode_retry_count": 1,
        }
        acc.append(
            (aid, name + code, platform, "apikey", json.dumps(creds), 16, priority)
        )
        ag.append((aid, g, priority))
        expected.append([aid, code])
    rows.append(
        dict(
            tag=tag,
            combo=mask,
            case=case,
            route=route,
            stream=int(stream),
            lap=lap,
            key="key-" + name,
            accounts=expected,
        )
    )


def ins(table, records):
    def cell(x):
        return repr(x) if type(x) != str else "'" + x.replace("'", "''") + "'"

    print(
        "INSERT INTO "
        + table
        + " VALUES "
        + ",\n".join("(" + ",".join(map(cell, r)) + ")" for r in records)
        + ";"
    )


ins("groups(id,name,platform,allow_messages_dispatch)", groups)
ins("accounts(id,name,platform,type,credentials,concurrency,priority)", acc)
ins("account_groups(account_id,group_id,priority)", ag)
ins("api_keys(user_id,key,name,group_id)", keys)
Path("cases.json").write_text(json.dumps(rows))
