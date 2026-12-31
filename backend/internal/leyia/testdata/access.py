"""Generate throwaway identities, and send only fixture data to the probe."""

import hashlib
import json
import secrets
import sys
from pathlib import Path

if sys.argv[1] == "init":
    password = secrets.token_hex(20)
    kid = secrets.token_hex(12)
    key = "adm_sc_" + kid + "_" + secrets.token_hex(32)
    digest = hashlib.sha256(key.encode()).hexdigest()
    Path("fixture.json").write_text(json.dumps(dict(password=password, scoped=key)))
    print(f"""
    CREATE EXTENSION IF NOT EXISTS pgcrypto;
    UPDATE users SET password_hash=crypt('{password}',gen_salt('bf',6)) WHERE id=1;
    INSERT INTO users(id,email,password_hash,role,balance,concurrency)
    VALUES(2,'full@example.invalid',crypt('{password}',gen_salt('bf',6)),'admin',0,1);
    INSERT INTO scoped_admin_api_keys(id,name,key_prefix,key_hash,policy,created_by)
    VALUES('{kid}','fixture','adm_sc_','{digest}','{{"global_permissions":["usage.read"]}}',2);
    """)
else:
    mode, rid, size, old = sys.argv[1:]
    print(
        json.dumps(
            dict(
                **json.loads(Path("fixture.json").read_text()),
                mode=mode,
                id=int(rid),
                bytes=int(size),
                old=int(old),
            )
        )
    )
